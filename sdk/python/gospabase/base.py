"""
Base client for GoSupabase Python SDK
"""

import requests
from typing import Dict, Any, Optional


class BaseClient:
    def __init__(self, url: str, api_key: str, project_id: Optional[str] = None):
        self.url = url
        self.api_key = api_key
        self.project_id = project_id
        self.headers = {
            "Content-Type": "application/json",
            "Authorization": f"Bearer {api_key}",
            "Accept": "application/json"
        }

    def set_project_id(self, project_id: str) -> None:
        """Set the project ID for subsequent requests"""
        self.project_id = project_id

    def get_project_id(self) -> Optional[str]:
        """Get the current project ID"""
        return self.project_id

    def _request(self, endpoint: str, method: str = "GET", data: Optional[Dict[str, Any]] = None) -> Dict[str, Any]:
        """Make an HTTP request to the GoSupabase API"""
        if not self.project_id:
            raise ValueError("Project ID is required for this operation")
        
        url = f"{self.url}/api/v1/projects/{self.project_id}{endpoint}"
        
        response = requests.request(
            method=method,
            url=url,
            headers=self.headers,
            json=data
        )
        
        response.raise_for_status()
        return response.json()

    def _get_project_endpoint_path(self, endpoint: str) -> str:
        """Get the project-specific endpoint path"""
        if not self.project_id:
            raise ValueError("Project ID is required for this operation")
        return f"/projects/{self.project_id}{endpoint}"