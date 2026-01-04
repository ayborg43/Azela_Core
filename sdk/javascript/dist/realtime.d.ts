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
export declare class RealtimeClient extends BaseClient {
    private ws;
    private url;
    private subscriptions;
    private reconnectAttempts;
    private maxReconnectAttempts;
    private reconnectInterval;
    constructor(config: GoSupabaseConfig);
    /**
     * Connect to the realtime service
     */
    connect(): Promise<void>;
    /**
     * Disconnect from the realtime service
     */
    disconnect(): void;
    /**
     * Subscribe to a topic
     */
    subscribe(topic: string, callback: (payload: any) => void): void;
    /**
     * Unsubscribe from a topic
     */
    unsubscribe(topic: string): void;
    /**
     * Broadcast a message to a topic
     */
    broadcast(topic: string, payload: any): Promise<void>;
    /**
     * Get presence information for a topic
     */
    getPresence(topic: string): Promise<Presence[]>;
    /**
     * Subscribe to database changes for a specific table
     */
    subscribeToTableChanges(tableName: string, callback: (payload: any) => void): void;
    /**
     * Listen for database changes on a specific table
     */
    listenForDBChanges(tableName: string): Promise<void>;
}
//# sourceMappingURL=realtime.d.ts.map