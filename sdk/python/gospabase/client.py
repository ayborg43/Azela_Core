"""
Main client for GoSupabase Python SDK
"""

from typing import Optional
from .auth import AuthClient
from .database import DatabaseClient
from .storage import StorageClient
from .functions import FunctionsClient
from .realtime import RealtimeClient


class GoSupabase:
    def __init__(self, url: str, api_key: str, project_id: Optional[str] = None):
        self.url = url
        self.api_key = api_key
        self.project_id = project_id
        
        # Initialize all clients
        self.auth = AuthClient(url, api_key, project_id)
        self.database = DatabaseClient(url, api_key, project_id)
        self.storage = StorageClient(url, api_key, project_id)
        self.functions = FunctionsClient(url, api_key, project_id)
        self.realtime = RealtimeClient(url, api_key, project_id)

    def set_project_id(self, project_id: str) -> None:
        """Set the project ID for subsequent requests"""
        self.project_id = project_id
        self.auth.set_project_id(project_id)
        self.database.set_project_id(project_id)
        self.storage.set_project_id(project_id)
        self.functions.set_project_id(project_id)
        self.realtime.set_project_id(project_id)

    def get_project_id(self) -> Optional[str]:
        """Get the current project ID"""
        return self.project_id