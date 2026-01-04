"""
Realtime client for GoSupabase Python SDK
"""

import requests
import websocket
import json
from typing import Dict, Any, List, Callable, Optional
from .base import BaseClient


class RealtimeClient(BaseClient):
    def __init__(self, url: str, api_key: str, project_id: Optional[str] = None):
        super().__init__(url, api_key, project_id)
        self.ws_url = self._get_websocket_url()
        self.ws = None
        self.subscriptions = {}
        self.reconnect_attempts = 0
        self.max_reconnect_attempts = 5
        self.reconnect_interval = 5  # seconds

    def _get_websocket_url(self) -> str:
        """Get the WebSocket URL from the API URL"""
        if self.url.startswith('https'):
            ws_protocol = 'wss'
        else:
            ws_protocol = 'ws'
            
        # Extract host from URL
        if '://' in self.url:
            host = self.url.split('://', 1)[1]
        else:
            host = self.url
            
        return f"{ws_protocol}://{host}/api/v1/projects/{self.project_id}/realtime/ws"

    def connect(self) -> None:
        """Connect to the realtime service"""
        if self.ws:
            self.disconnect()
            
        self.ws = websocket.WebSocketApp(
            self.ws_url,
            header=[f"Authorization: Bearer {self.api_key}"],
            on_open=self._on_open,
            on_message=self._on_message,
            on_error=self._on_error,
            on_close=self._on_close
        )
        
        # Run the WebSocket in a separate thread
        self.ws.run_forever()

    def disconnect(self) -> None:
        """Disconnect from the realtime service"""
        if self.ws:
            self.ws.close()
            self.ws = None

    def _on_open(self, ws) -> None:
        """Handle WebSocket open event"""
        self.reconnect_attempts = 0
        print("Connected to GoSupabase realtime service")

    def _on_message(self, ws, message) -> None:
        """Handle incoming WebSocket messages"""
        try:
            data = json.loads(message)
            topic = data.get('topic')
            
            if topic in self.subscriptions:
                callback = self.subscriptions[topic]
                callback(data.get('payload'))
        except json.JSONDecodeError:
            print(f"Error decoding WebSocket message: {message}")

    def _on_error(self, ws, error) -> None:
        """Handle WebSocket errors"""
        print(f"Realtime connection error: {error}")

    def _on_close(self, ws, close_status_code, close_msg) -> None:
        """Handle WebSocket close event"""
        print("Disconnected from GoSupabase realtime service")
        # Attempt to reconnect if we haven't exceeded max attempts
        if self.reconnect_attempts < self.max_reconnect_attempts:
            import time
            time.sleep(self.reconnect_interval)
            self.reconnect_attempts += 1
            self.connect()

    def subscribe(self, topic: str, callback: Callable[[Any], None]) -> None:
        """Subscribe to a topic"""
        self.subscriptions[topic] = callback
        
        # Send subscription message if connected
        if self.ws and hasattr(self.ws, 'send'):
            self.ws.send(json.dumps({
                'event': 'subscribe',
                'topic': topic,
                'payload': {}
            }))

    def unsubscribe(self, topic: str) -> None:
        """Unsubscribe from a topic"""
        if topic in self.subscriptions:
            del self.subscriptions[topic]
            
        # Send unsubscribe message if connected
        if self.ws and hasattr(self.ws, 'send'):
            self.ws.send(json.dumps({
                'event': 'unsubscribe',
                'topic': topic,
                'payload': {}
            }))

    def broadcast(self, topic: str, payload: Any) -> None:
        """Broadcast a message to a topic"""
        endpoint = self._get_project_endpoint_path('/realtime/broadcast')
        self._request(endpoint, method='POST', data={
            'topic': topic,
            'payload': payload
        })

    def get_presence(self, topic: str) -> List[Dict[str, Any]]:
        """Get presence information for a topic"""
        endpoint = self._get_project_endpoint_path(f'/realtime/presence/{topic}')
        response = self._request(endpoint, method='GET')
        return response

    def subscribe_to_table_changes(
        self, 
        table_name: str, 
        callback: Callable[[Any], None]
    ) -> None:
        """Subscribe to database changes for a specific table"""
        topic = f"db:{table_name}"
        self.subscribe(topic, callback)

    def listen_for_db_changes(self, table_name: str) -> None:
        """Listen for database changes on a specific table"""
        endpoint = self._get_project_endpoint_path(f'/realtime/db/listen/{table_name}')
        self._request(endpoint, method='POST', data={})