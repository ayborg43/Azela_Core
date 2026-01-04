"""
Functions client for GoSupabase Python SDK
"""

import requests
from typing import Dict, Any, List, Optional
from .base import BaseClient


class FunctionsClient(BaseClient):
    def create_function(
        self, 
        name: str, 
        code: str, 
        language: str = 'javascript'
    ) -> Dict[str, Any]:
        """Create a new function"""
        endpoint = self._get_project_endpoint_path('/functions')
        return self._request(endpoint, method='POST', data={
            'name': name,
            'code': code,
            'language': language
        })

    def get_function(self, slug: str) -> Dict[str, Any]:
        """Get a function by slug"""
        endpoint = self._get_project_endpoint_path(f'/functions/{slug}')
        return self._request(endpoint, method='GET')

    def update_function(
        self, 
        slug: str, 
        updates: Dict[str, Any]
    ) -> Dict[str, Any]:
        """Update a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{slug}')
        return self._request(endpoint, method='PUT', data=updates)

    def delete_function(self, slug: str) -> None:
        """Delete a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{slug}')
        self._request(endpoint, method='DELETE')

    def list_functions(self) -> List[Dict[str, Any]]:
        """List all functions"""
        endpoint = self._get_project_endpoint_path('/functions')
        response = self._request(endpoint, method='GET')
        return response

    def invoke_function(self, slug: str, payload: Optional[Dict[str, Any]] = None) -> Any:
        """Invoke a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{slug}/invoke')
        return self._request(endpoint, method='POST', data=payload or {})

    def create_function_secret(
        self, 
        function_id: str, 
        secret_name: str, 
        secret_value: str
    ) -> Dict[str, Any]:
        """Create a function secret"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/secrets')
        return self._request(endpoint, method='POST', data={
            'name': secret_name,
            'value': secret_value
        })

    def get_function_secrets(self, function_id: str) -> List[Dict[str, Any]]:
        """Get all secrets for a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/secrets')
        response = self._request(endpoint, method='GET')
        return response

    def get_function_secret_by_name(
        self, 
        function_id: str, 
        secret_name: str
    ) -> Dict[str, Any]:
        """Get a specific secret by name"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/secrets/{secret_name}')
        return self._request(endpoint, method='GET')

    def update_function_secret(
        self, 
        function_id: str, 
        secret_name: str, 
        secret_value: str
    ) -> Dict[str, Any]:
        """Update a function secret"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/secrets/{secret_name}')
        return self._request(endpoint, method='PUT', data={
            'value': secret_value
        })

    def delete_function_secret(
        self, 
        function_id: str, 
        secret_name: str
    ) -> None:
        """Delete a function secret"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/secrets/{secret_name}')
        self._request(endpoint, method='DELETE')

    def create_function_version(
        self, 
        function_id: str, 
        code: str, 
        version: str
    ) -> Dict[str, Any]:
        """Create a new version of a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions')
        return self._request(endpoint, method='POST', data={
            'code': code,
            'version': version
        })

    def get_function_versions(self, function_id: str) -> List[Dict[str, Any]]:
        """Get all versions of a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions')
        response = self._request(endpoint, method='GET')
        return response

    def get_function_by_version(
        self, 
        function_id: str, 
        version: str
    ) -> Dict[str, Any]:
        """Get a function by specific version"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions/{version}')
        return self._request(endpoint, method='GET')

    def activate_version(
        self, 
        function_id: str, 
        version_id: str
    ) -> Dict[str, bool]:
        """Activate a specific version of a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions/activate/{version_id}')
        return self._request(endpoint, method='POST')

    def deploy_version(
        self, 
        function_id: str, 
        version_id: str
    ) -> Dict[str, bool]:
        """Deploy a function version"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions/deploy')
        return self._request(endpoint, method='POST', data={
            'version_id': version_id
        })

    def rollback_version(
        self, 
        function_id: str, 
        version_id: str
    ) -> Dict[str, bool]:
        """Rollback to a previous version"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions/rollback')
        return self._request(endpoint, method='POST', data={
            'version_id': version_id
        })

    def get_active_version(self, function_id: str) -> Dict[str, Any]:
        """Get the active version of a function"""
        endpoint = self._get_project_endpoint_path(f'/functions/{function_id}/versions/active')
        return self._request(endpoint, method='GET')