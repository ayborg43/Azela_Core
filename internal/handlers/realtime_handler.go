package handlers

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
	"gospabase/internal/realtime"
)

// RealtimeHandler handles realtime API requests
type RealtimeHandler struct {
	hub *realtime.Hub
}

// NewRealtimeHandler creates a new realtime handler
func NewRealtimeHandler(hub *realtime.Hub) *RealtimeHandler {
	return &RealtimeHandler{
		hub: hub,
	}
}

// WebSocketEndpoint handles WebSocket connections
func (h *RealtimeHandler) WebSocketEndpoint(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Upgrade the HTTP connection to a WebSocket connection
	var upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// In production, implement proper origin checking
			return true
		},
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	var userUUID *uuid.UUID

	if exists {
		if id, ok := userID.(uuid.UUID); ok {
			userUUID = &id
		}
	}

	// Register the client with the hub
	client := h.hub.RegisterClient(conn, userUUID)

	// Start listening for messages from the client
	go h.hub.HandleClientMessages(client)
}

// BroadcastProjectMessage handles broadcasting a message to a topic within a project
func (h *RealtimeHandler) BroadcastProjectMessage(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Topic   string                 `json:"topic" binding:"required"`
		Event   string                 `json:"event" binding:"required"`
		Payload map[string]interface{} `json:"payload" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Create the message with project context
	message := realtime.Message{
		Type:      realtime.MessageTypeBroadcast,
		Event:     req.Event,
		Topic:     req.Topic,
		Payload:   req.Payload,
		Timestamp: time.Now(),
		UserID:    &userUUID,
	}

	// In a real implementation, you'd broadcast to the topic within the project context
	h.hub.BroadcastToTopic(req.Topic, message)

	c.JSON(http.StatusOK, gin.H{
		"message": "Message broadcasted successfully",
		"topic":   req.Topic,
	})
}

// GetProjectPresence handles getting presence information for a topic within a project
func (h *RealtimeHandler) GetProjectPresence(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	topic := c.Param("topic")

	if topic == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Topic is required"})
		return
	}

	// In a real implementation, you'd get presence within the project context
	presence := h.hub.GetPresence(topic)

	// Convert presence to a serializable format
	presenceList := make([]map[string]interface{}, 0)
	for _, client := range presence {
		userPresence := map[string]interface{}{
			"user_id": client.UserID,
			"client_id": client.ID,
			"connected_at": client.Conn.RemoteAddr().String(), // This is just an example
		}
		presenceList = append(presenceList, userPresence)
	}

	c.JSON(http.StatusOK, gin.H{
		"topic":    topic,
		"presence": presenceList,
		"count":    len(presenceList),
	})
}

// SubscribeToProjectTopic handles subscribing to a topic within a project
func (h *RealtimeHandler) SubscribeToProjectTopic(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	_, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Topic string `json:"topic" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you would need to get the client from the request context
	// For this implementation, we'll just return a success message
	// The actual subscription happens when a client connects via WebSocket

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription request received. Connect via WebSocket to subscribe.",
		"topic":   req.Topic,
	})
}

// ListenForProjectDBChanges handles setting up database change listeners within a project
func (h *RealtimeHandler) ListenForProjectDBChanges(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	_, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	tableName := c.Param("table_name")

	if tableName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Table name is required"})
		return
	}

	// Validate table name to prevent SQL injection
	if !isValidDBTableName(tableName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name"})
		return
	}

	// In a real implementation, you'd set up the listener within the project context
	err := h.hub.ListenForDBChanges(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Database change listener set up successfully",
		"table":     tableName,
		"listening": true,
	})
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