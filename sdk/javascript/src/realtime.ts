import { BaseClient, GoSupabaseConfig } from './base';

export interface RealtimeMessage {
  event: string;
  topic: string;
  payload: any;
}

export interface Presence {
  user_id: string;
  username?: string;
  metadata?: Record<string, any>;
}

export interface RealtimeSubscription {
  topic: string;
  event: string;
  callback: (payload: any) => void;
}

export class RealtimeClient extends BaseClient {
  private ws: any | null = null;
  private url: string;
  private subscriptions: Map<string, (payload: any) => void> = new Map();
  private reconnectAttempts: number = 0;
  private maxReconnectAttempts: number = 5;
  private reconnectInterval: number = 5000; // 5 seconds

  constructor(config: GoSupabaseConfig) {
    super(config);
    // Construct the WebSocket URL from the API URL
    const apiUrl = new URL(config.url);
    const protocol = apiUrl.protocol === 'https:' ? 'wss:' : 'ws:';
    this.url = `${protocol}//${apiUrl.host}/api/v1/projects/${config.projectID}/realtime/ws`;
  }

  /**
   * Connect to the realtime service
   */
  async connect(): Promise<void> {
    if (this.ws) {
      this.disconnect();
    }

    return new Promise((resolve, reject) => {
      try {
        // Use global WebSocket in browser or dynamic import for Node.js
        let WSConstructor: any;
        
        if (typeof WebSocket !== 'undefined') {
          // Browser environment
          WSConstructor = WebSocket;
        } else {
          // Node.js environment - dynamically import ws
          WSConstructor = require('ws');
        }

        this.ws = new WSConstructor(this.url, {
          headers: {
            'Authorization': `Bearer ${this.config.apiKey}`,
          }
        });

        this.ws.onopen = () => {
          this.reconnectAttempts = 0;
          console.log('Connected to GoSupabase realtime service');
          resolve();
        };

        this.ws.onmessage = (event: any) => {
          try {
            const message: RealtimeMessage = typeof event.data === 'string' 
              ? JSON.parse(event.data) 
              : event.data;
            
            // Call the appropriate subscription callback
            if (this.subscriptions.has(message.topic)) {
              const callback = this.subscriptions.get(message.topic);
              if (callback) {
                callback(message.payload);
              }
            }
          } catch (error) {
            console.error('Error processing realtime message:', error);
          }
        };

        this.ws.onclose = () => {
          console.log('Disconnected from GoSupabase realtime service');
          // Attempt to reconnect if we haven't exceeded max attempts
          if (this.reconnectAttempts < this.maxReconnectAttempts) {
            setTimeout(() => {
              this.reconnectAttempts++;
              this.connect().catch(err => console.error('Reconnection failed:', err));
            }, this.reconnectInterval);
          }
        };

        this.ws.onerror = (error: any) => {
          console.error('Realtime connection error:', error);
          reject(error);
        };
      } catch (error) {
        console.error('Failed to create WebSocket connection:', error);
        reject(error);
      }
    });
  }

  /**
   * Disconnect from the realtime service
   */
  disconnect(): void {
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
  }

  /**
   * Subscribe to a topic
   */
  subscribe(topic: string, callback: (payload: any) => void): void {
    this.subscriptions.set(topic, callback);
    
    // Send subscription message if connected
    if (this.ws && this.ws.readyState === this.ws.OPEN) {
      this.ws.send(JSON.stringify({
        event: 'subscribe',
        topic,
        payload: {}
      }));
    }
  }

  /**
   * Unsubscribe from a topic
   */
  unsubscribe(topic: string): void {
    this.subscriptions.delete(topic);
    
    // Send unsubscribe message if connected
    if (this.ws && this.ws.readyState === this.ws.OPEN) {
      this.ws.send(JSON.stringify({
        event: 'unsubscribe',
        topic,
        payload: {}
      }));
    }
  }

  /**
   * Broadcast a message to a topic
   */
  async broadcast(topic: string, payload: any): Promise<void> {
    const endpoint = this.getProjectEndpointPath('/realtime/broadcast');
    await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({
        topic,
        payload,
      }),
    });
  }

  /**
   * Get presence information for a topic
   */
  async getPresence(topic: string): Promise<Presence[]> {
    const endpoint = this.getProjectEndpointPath(`/realtime/presence/${topic}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Subscribe to database changes for a specific table
   */
  subscribeToTableChanges(
    tableName: string, 
    callback: (payload: any) => void
  ): void {
    const topic = `db:${tableName}`;
    this.subscribe(topic, callback);
  }

  /**
   * Listen for database changes on a specific table
   */
  async listenForDBChanges(tableName: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/realtime/db/listen/${tableName}`);
    await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({}),
    });
  }
}