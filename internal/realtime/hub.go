package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"gospabase/internal/database"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MessageType defines the type of message
type MessageType string

const (
	MessageTypeBroadcast MessageType = "broadcast"
	MessageTypePresence  MessageType = "presence"
	MessageTypeDBChange  MessageType = "db_change"
	MessageTypeJoin      MessageType = "join"
	MessageTypeLeave     MessageType = "leave"
	MessageTypePing      MessageType = "ping"
	MessageTypePong      MessageType = "pong"
)

// Message represents a message sent over the realtime connection
type Message struct {
	Type      MessageType            `json:"type"`
	Event     string                 `json:"event"`
	Topic     string                 `json:"topic"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp time.Time              `json:"timestamp"`
	UserID    *uuid.UUID             `json:"user_id,omitempty"`
}

// Client represents a connected client
type Client struct {
	ID     uuid.UUID
	Conn   *websocket.Conn
	Send   chan []byte
	UserID *uuid.UUID
	Topics map[string]bool
	Mutex  sync.RWMutex
}

// Hub maintains the set of active clients and broadcasts messages to them
type Hub struct {
	// Registered clients
	clients map[*Client]bool

	// Inbound messages from the clients
	broadcast chan []byte

	// Register requests from the clients
	register chan *Client

	// Unregister requests from clients
	unregister chan *Client

	// Topic-based message routing
	topicClients map[string]map[*Client]bool

	// Database change listeners
	dbListeners map[string]map[*Client]bool

	// Presence tracking
	presence map[string]map[uuid.UUID]*Client

	// Mutex for thread safety
	mutex sync.RWMutex

	// Database connection
	db *pgxpool.Pool

	// Database change tracker
	dbTracker *DBChangeTracker

	// Realtime permissions manager
	permissions *RealtimePermissions
}

// NewHub creates a new realtime hub
func NewHub() *Hub {
	dbTracker := NewDBChangeTracker(database.DB)

	// Set up change tracking for all tables
	if err := dbTracker.SetupChangeTracking(); err != nil {
		log.Printf("Warning: failed to set up change tracking function: %v", err)
	}

	if err := dbTracker.SetupAllTableChangeTracking(); err != nil {
		log.Printf("Warning: failed to set up change tracking for all tables: %v", err)
	}

	hub := &Hub{
		broadcast:    make(chan []byte),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		clients:      make(map[*Client]bool),
		topicClients: make(map[string]map[*Client]bool),
		dbListeners:  make(map[string]map[*Client]bool),
		presence:     make(map[string]map[uuid.UUID]*Client),
		db:           database.DB,
		dbTracker:    dbTracker,
		permissions:  NewRealtimePermissions(database.DB), // Add permissions manager
	}

	return hub
}

// Run starts the hub and handles client connections
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mutex.Lock()
			h.clients[client] = true

			// Register client for their topics
			for topic := range client.Topics {
				if h.topicClients[topic] == nil {
					h.topicClients[topic] = make(map[*Client]bool)
				}
				h.topicClients[topic][client] = true
			}

			// Update presence
			h.updatePresence(client, true)
			h.mutex.Unlock()

			// Notify others about the join
			h.broadcastToTopic(client, Message{
				Type:      MessageTypeJoin,
				Event:     "user_joined",
				Topic:     "presence",
				Payload:   map[string]interface{}{"user_id": client.UserID},
				Timestamp: time.Now(),
				UserID:    client.UserID,
			})

		case client := <-h.unregister:
			h.mutex.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)

				// Remove from topic mappings
				for topic := range client.Topics {
					if topicClients, exists := h.topicClients[topic]; exists {
						delete(topicClients, client)
						if len(topicClients) == 0 {
							delete(h.topicClients, topic)
						}
					}
				}

				// Remove from presence
				h.updatePresence(client, false)
				h.mutex.Unlock()

				// Notify others about the leave
				h.broadcastToTopic(client, Message{
					Type:      MessageTypeLeave,
					Event:     "user_left",
					Topic:     "presence",
					Payload:   map[string]interface{}{"user_id": client.UserID},
					Timestamp: time.Now(),
					UserID:    client.UserID,
				})

				close(client.Send)
			} else {
				h.mutex.Unlock()
			}

		case message := <-h.broadcast:
			h.mutex.RLock()
			for client := range h.clients {
				select {
				case client.Send <- message:
				default:
					close(client.Send)
					delete(h.clients, client)
				}
			}
			h.mutex.RUnlock()
		}
	}
}

// RegisterClient registers a new client with the hub
func (h *Hub) RegisterClient(conn *websocket.Conn, userID *uuid.UUID) *Client {
	client := &Client{
		ID:     uuid.New(),
		Conn:   conn,
		Send:   make(chan []byte, 256),
		UserID: userID,
		Topics: make(map[string]bool),
	}

	h.register <- client
	return client
}

// UnregisterClient unregisters a client from the hub
func (h *Hub) UnregisterClient(client *Client) {
	h.unregister <- client
}

// BroadcastToTopic sends a message to all clients subscribed to a topic
func (h *Hub) BroadcastToTopic(topic string, message Message) {
	h.broadcastToTopic(nil, message)
}

// broadcastToTopic is the internal method to broadcast to a topic
func (h *Hub) broadcastToTopic(sender *Client, message Message) {
	messageJSON, err := json.Marshal(message)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return
	}

	h.mutex.RLock()
	defer h.mutex.RUnlock()

	// Get clients for this topic
	clients, exists := h.topicClients[message.Topic]
	if !exists {
		return
	}

	// Send to all clients in the topic except the sender
	for client := range clients {
		if sender != nil && client.ID == sender.ID {
			continue // Don't send back to sender for broadcast messages
		}

		// Check permissions before sending the message to the client
		if client.UserID != nil {
			hasAccess, err := h.permissions.CheckMessageAccess(*client.UserID, message.Topic, message.Payload)
			if err != nil || !hasAccess {
				continue // Skip sending to this client if no access
			}
		}

		select {
		case client.Send <- messageJSON:
		default:
			// Client's send channel is full, close the connection
			close(client.Send)
			delete(h.clients, client)
		}
	}
}

// SubscribeToTopic subscribes a client to a topic
func (h *Hub) SubscribeToTopic(client *Client, topic string) error {
	// Check permissions before allowing subscription
	if client.UserID != nil {
		hasAccess, err := h.permissions.CheckTopicAccess(*client.UserID, topic)
		if err != nil || !hasAccess {
			return fmt.Errorf("access denied to topic: %s", topic)
		}
	}

	client.Mutex.Lock()
	client.Topics[topic] = true
	client.Mutex.Unlock()

	h.mutex.Lock()
	defer h.mutex.Unlock()

	if h.topicClients[topic] == nil {
		h.topicClients[topic] = make(map[*Client]bool)
	}
	h.topicClients[topic][client] = true

	// Update presence for this topic
	h.updatePresence(client, true)

	return nil
}

// UnsubscribeFromTopic unsubscribes a client from a topic
func (h *Hub) UnsubscribeFromTopic(client *Client, topic string) {
	client.Mutex.Lock()
	delete(client.Topics, topic)
	client.Mutex.Unlock()

	h.mutex.Lock()
	defer h.mutex.Unlock()

	if topicClients, exists := h.topicClients[topic]; exists {
		delete(topicClients, client)
		if len(topicClients) == 0 {
			delete(h.topicClients, topic)
		}
	}

	// Update presence for this topic
	h.updatePresence(client, false)
}

// updatePresence updates the presence information for a client
func (h *Hub) updatePresence(client *Client, online bool) {
	if client.UserID == nil {
		return // Anonymous clients don't have presence
	}

	for topic := range client.Topics {
		if h.presence[topic] == nil {
			h.presence[topic] = make(map[uuid.UUID]*Client)
		}

		if online {
			h.presence[topic][*client.UserID] = client
		} else {
			delete(h.presence[topic], *client.UserID)
			if len(h.presence[topic]) == 0 {
				delete(h.presence, topic)
			}
		}
	}
}

// GetPresence returns the presence information for a topic
func (h *Hub) GetPresence(topic string) map[uuid.UUID]*Client {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	presence, exists := h.presence[topic]
	if !exists {
		return make(map[uuid.UUID]*Client)
	}

	// Create a copy to avoid race conditions
	result := make(map[uuid.UUID]*Client)
	for userID, client := range presence {
		result[userID] = client
	}

	return result
}

// GetOnlineUsers returns all currently online users
func (h *Hub) GetOnlineUsers() map[uuid.UUID]*Client {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	// Get all unique users from all presence maps
	onlineUsers := make(map[uuid.UUID]*Client)
	for _, topicPresence := range h.presence {
		for userID, client := range topicPresence {
			onlineUsers[userID] = client
		}
	}

	return onlineUsers
}

// ListenForDBChanges sets up a listener for database changes using PostgreSQL LISTEN/NOTIFY
func (h *Hub) ListenForDBChanges(tableName string) error {
	// Set up change tracking for the table if not already done
	if err := h.dbTracker.SetupTableChangeTracking(tableName); err != nil {
		log.Printf("Warning: failed to set up change tracking for table %s: %v", tableName, err)
	}

	// Create a dedicated connection for LISTEN/NOTIFY
	conn, err := h.db.Acquire(context.Background())
	if err != nil {
		return fmt.Errorf("failed to acquire connection: %v", err)
	}

	// Listen to the table's notification channel
	listenQuery := fmt.Sprintf("LISTEN %s_changes", tableName)
	_, err = conn.Exec(context.Background(), listenQuery)
	if err != nil {
		conn.Release()
		return fmt.Errorf("failed to listen to table changes: %v", err)
	}

	// Start a goroutine to listen for notifications
	go func(conn *pgxpool.Conn) {
		defer conn.Release()
		for {
			notification, err := conn.Conn().WaitForNotification(context.Background())
			if err != nil {
				log.Printf("Error waiting for notification: %v", err)
				time.Sleep(1 * time.Second) // Wait before retrying
				continue
			}

			// Parse the payload and broadcast to WebSocket clients
			if notification.Channel == fmt.Sprintf("%s_changes", tableName) {
				// Create a message with the change information
				message := Message{
					Type:      MessageTypeDBChange,
					Event:     fmt.Sprintf("%s_changed", tableName),
					Topic:     fmt.Sprintf("db:%s", tableName),
					Payload:   map[string]interface{}{"operation": notification.Payload, "timestamp": time.Now()},
					Timestamp: time.Now(),
				}

				// Filter recipients based on permissions
				h.broadcastDBChangeToAuthorizedClients(message, tableName)
			}
		}
	}(conn)

	return nil
}

// broadcastDBChangeToAuthorizedClients broadcasts a database change only to clients
// that have permission to see the change
func (h *Hub) broadcastDBChangeToAuthorizedClients(message Message, tableName string) {
	messageJSON, err := json.Marshal(message)
	if err != nil {
		log.Printf("Error marshaling DB change message: %v", err)
		return
	}

	h.mutex.RLock()
	defer h.mutex.RUnlock()

	// Get clients for this database change topic
	clients, exists := h.topicClients[message.Topic]
	if !exists {
		return
	}

	// Send to all clients in the topic that have permission to see this change
	for client := range clients {
		// Check if the user has permission to see this specific database change
		if client.UserID != nil {
			hasAccess, err := h.permissions.ValidateDBChangePermission(*client.UserID, tableName, "SELECT", message.Payload)
			if err != nil || !hasAccess {
				continue // Skip sending to this client if no access
			}
		}

		select {
		case client.Send <- messageJSON:
		default:
			// Client's send channel is full, close the connection
			close(client.Send)
			delete(h.clients, client)
		}
	}
}

// getDBChangesSince gets database changes since a specific time
func (h *Hub) getDBChangesSince(tableName string, since time.Time) ([]map[string]interface{}, error) {
	// This is a simplified implementation
	// In a real implementation, you would use PostgreSQL's logical replication
	// or implement a change tracking system

	query := fmt.Sprintf(`
		SELECT * FROM %s 
		WHERE updated_at > $1 
		ORDER BY updated_at DESC 
		LIMIT 100
	`, tableName)

	rows, err := h.db.Query(context.Background(), query, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var changes []map[string]interface{}
	for rows.Next() {
		// In a real implementation, you would scan the row into a map
		// For this demo, we'll return an empty slice
		// The actual implementation would depend on the table structure
	}

	return changes, nil
}

// HandleClientMessages handles messages from a client
func (h *Hub) HandleClientMessages(client *Client) {
	defer func() {
		h.UnregisterClient(client)
		client.Conn.Close()
	}()

	for {
		_, messageData, err := client.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Error: %v", err)
			}
			break
		}

		var message Message
		if err := json.Unmarshal(messageData, &message); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			continue
		}

		// Handle different message types
		switch message.Type {
		case MessageTypeJoin:
			// Check permissions before allowing to join topic
			if client.UserID != nil {
				hasAccess, err := h.permissions.CheckTopicAccess(*client.UserID, message.Topic)
				if err != nil || !hasAccess {
					// Send error message to client
					errorMsg := Message{
						Type:      MessageTypePresence,
						Event:     "error",
						Topic:     message.Topic,
						Payload:   map[string]interface{}{"error": "access_denied", "message": "You don't have permission to join this topic"},
						Timestamp: time.Now(),
					}
					errorData, _ := json.Marshal(errorMsg)
					client.Conn.WriteMessage(websocket.TextMessage, errorData)
					continue
				}
			}

			err := h.SubscribeToTopic(client, message.Topic)
			if err != nil {
				// Send error message to client
				errorMsg := Message{
					Type:      MessageTypePresence,
					Event:     "error",
					Topic:     message.Topic,
					Payload:   map[string]interface{}{"error": "subscription_failed", "message": err.Error()},
					Timestamp: time.Now(),
				}
				errorData, _ := json.Marshal(errorMsg)
				client.Conn.WriteMessage(websocket.TextMessage, errorData)
			}
		case MessageTypeLeave:
			h.UnsubscribeFromTopic(client, message.Topic)
		case MessageTypeBroadcast:
			// Check permissions before allowing to broadcast
			if client.UserID != nil {
				hasAccess, err := h.permissions.CheckMessageAccess(*client.UserID, message.Topic, message.Payload)
				if err != nil || !hasAccess {
					// Send error message to client
					errorMsg := Message{
						Type:      MessageTypePresence,
						Event:     "error",
						Topic:     message.Topic,
						Payload:   map[string]interface{}{"error": "access_denied", "message": "You don't have permission to send messages to this topic"},
						Timestamp: time.Now(),
					}
					errorData, _ := json.Marshal(errorMsg)
					client.Conn.WriteMessage(websocket.TextMessage, errorData)
					continue
				}
			}

			// Add sender info to the message
			message.UserID = &client.ID
			h.broadcastToTopic(client, message)
		case MessageTypeDBChange:
			// Handle database change subscription requests
			if message.Event == "subscribe_db_changes" {
				tableName, ok := message.Payload["table"].(string)
				if !ok {
					log.Printf("Invalid table name in DB change subscription request")
					continue
				}

				if isValidDBTableName(tableName) {
					// Check if user has access to this table
					if client.UserID != nil {
						hasAccess, err := h.permissions.checkDatabaseAccess(*client.UserID, tableName, "SELECT")
						if err != nil || !hasAccess {
							// Send error message to client
							errorMsg := Message{
								Type:      MessageTypePresence,
								Event:     "error",
								Topic:     message.Topic,
								Payload:   map[string]interface{}{"error": "access_denied", "message": "You don't have permission to subscribe to changes for this table"},
								Timestamp: time.Now(),
							}
							errorData, _ := json.Marshal(errorMsg)
							client.Conn.WriteMessage(websocket.TextMessage, errorData)
							continue
						}
					}

					// Set up database change tracking for this table
					if err := h.dbTracker.SetupTableChangeTracking(tableName); err != nil {
						log.Printf("Warning: failed to set up change tracking for table %s: %v", tableName, err)
					}

					// Subscribe client to the database change topic
					dbTopic := fmt.Sprintf("db:%s", tableName)
					err := h.SubscribeToTopic(client, dbTopic)
					if err != nil {
						log.Printf("Error subscribing to DB changes: %v", err)
					}
				}
			} else if message.Event == "unsubscribe_db_changes" {
				tableName, ok := message.Payload["table"].(string)
				if !ok {
					log.Printf("Invalid table name in DB change unsubscription request")
					continue
				}

				if isValidDBTableName(tableName) {
					// Unsubscribe client from the database change topic
					dbTopic := fmt.Sprintf("db:%s", tableName)
					h.UnsubscribeFromTopic(client, dbTopic)
				}
			}
		case MessageTypePing:
			// Respond with pong
			pongMessage := Message{
				Type:      MessageTypePong,
				Timestamp: time.Now(),
			}
			pongData, _ := json.Marshal(pongMessage)
			client.Conn.WriteMessage(websocket.TextMessage, pongData)
		default:
			// Unknown message type, ignore
		}
	}
}

// isValidDBTableName checks if a table name is valid
func isValidDBTableName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// CreateRealtimeTables creates the necessary tables for realtime functionality
func (h *Hub) CreateRealtimeTables() error {
	// In a real implementation, you might need tables for tracking connections
	// and presence, but for this implementation we'll just return nil
	return nil
}

// GetPermissions returns the permissions manager
func (h *Hub) GetPermissions() *RealtimePermissions {
	return h.permissions
}
