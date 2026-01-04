"""
Database client for GoSupabase Python SDK
"""

import requests
from typing import Dict, Any, List, Optional
from .base import BaseClient


class DatabaseClient(BaseClient):
    def execute_query(self, sql: str, params: Optional[List[Any]] = None) -> Dict[str, Any]:
        """Execute a SQL query against the project database"""
        endpoint = self._get_project_endpoint_path('/sql/execute')
        return self._request(endpoint, method='POST', data={
            'query': sql,
            'params': params or []
        })

    def get_tables(self) -> List[str]:
        """Get list of tables in the project database"""
        endpoint = self._get_project_endpoint_path('/sql/tables')
        response = self._request(endpoint, method='GET')
        # Assuming the API returns a list of table names
        return response

    def get_table_schema(self, table_name: str) -> Dict[str, Any]:
        """Get schema for a specific table"""
        endpoint = self._get_project_endpoint_path(f'/sql/tables/{table_name}')
        return self._request(endpoint, method='GET')

    def get_autocomplete_suggestions(self, query: str) -> List[str]:
        """Get autocomplete suggestions for SQL queries"""
        endpoint = self._get_project_endpoint_path('/sql/autocomplete')
        # This might need to be handled differently based on API implementation
        response = requests.get(
            f"{self.url}/api/v1/projects/{self.project_id}/sql/autocomplete",
            headers=self.headers
        )
        response.raise_for_status()
        return response.json()

    def get_table_data(
        self, 
        table_name: str, 
        limit: Optional[int] = None, 
        offset: Optional[int] = None, 
        order: Optional[str] = None,
        filter: Optional[Dict[str, Any]] = None
    ) -> Dict[str, Any]:
        """Get data from a specific table"""
        endpoint = self._get_project_endpoint_path(f'/tables/{table_name}/data')
        
        params = {}
        if limit is not None:
            params['limit'] = limit
        if offset is not None:
            params['offset'] = offset
        if order:
            params['order'] = order
        if filter:
            params['filter'] = filter
            
        # Build URL with query parameters
        url = f"{self.url}/api/v1/projects/{self.project_id}{endpoint}"
        if params:
            import urllib.parse
            query_string = urllib.parse.urlencode(params)
            url = f"{url}?{query_string}"
            
        response = requests.get(url, headers=self.headers)
        response.raise_for_status()
        return response.json()

    def insert_row(self, table_name: str, row_data: Dict[str, Any]) -> Any:
        """Insert a row into a table"""
        endpoint = self._get_project_endpoint_path(f'/tables/{table_name}/data')
        return self._request(endpoint, method='POST', data=row_data)

    def update_row(self, table_name: str, row_id: str, row_data: Dict[str, Any]) -> Any:
        """Update a row in a table"""
        endpoint = self._get_project_endpoint_path(f'/tables/{table_name}/data/{row_id}')
        return self._request(endpoint, method='PUT', data=row_data)

    def delete_row(self, table_name: str, row_id: str) -> None:
        """Delete a row from a table"""
        endpoint = self._get_project_endpoint_path(f'/tables/{table_name}/data/{row_id}')
        self._request(endpoint, method='DELETE')

    def run_migrations(self) -> Dict[str, Any]:
        """Run database migrations"""
        endpoint = self._get_project_endpoint_path('/migrations/run')
        return self._request(endpoint, method='POST')

    def get_applied_migrations(self) -> List[str]:
        """Get applied migrations"""
        endpoint = self._get_project_endpoint_path('/migrations')
        response = self._request(endpoint, method='GET')
        return response

    def get_migration_status(self) -> Any:
        """Get migration status"""
        endpoint = self._get_project_endpoint_path('/migrations/status')
        return self._request(endpoint, method='GET')

    def create_table(self, table_name: str, columns: List[Dict[str, Any]]) -> None:
        """Create a table"""
        endpoint = self._get_project_endpoint_path('/migrations/table')
        self._request(endpoint, method='POST', data={
            'table_name': table_name,
            'columns': columns
        })

    def drop_table(self, table_name: str) -> None:
        """Drop a table"""
        endpoint = self._get_project_endpoint_path('/migrations/table')
        self._request(endpoint, method='DELETE', data={
            'table_name': table_name
        })

    def add_column(
        self, 
        table_name: str, 
        column_name: str, 
        column_type: str, 
        nullable: bool = True
    ) -> None:
        """Add a column to a table"""
        endpoint = self._get_project_endpoint_path('/migrations/column')
        self._request(endpoint, method='POST', data={
            'table_name': table_name,
            'column_name': column_name,
            'column_type': column_type,
            'nullable': nullable
        })

    def drop_column(self, table_name: str, column_name: str) -> None:
        """Drop a column from a table"""
        endpoint = self._get_project_endpoint_path('/migrations/column')
        self._request(endpoint, method='DELETE', data={
            'table_name': table_name,
            'column_name': column_name
        })

    def create_backup(self, name: str, description: Optional[str] = None) -> Dict[str, str]:
        """Create a backup of the database"""
        endpoint = self._get_project_endpoint_path('/backup/create')
        return self._request(endpoint, method='POST', data={
            'name': name,
            'description': description
        })

    def restore_backup(self, backup_id: str) -> Dict[str, bool]:
        """Restore database from backup"""
        endpoint = self._get_project_endpoint_path('/backup/restore')
        return self._request(endpoint, method='POST', data={
            'backup_id': backup_id
        })

    def list_backups(self) -> List[Any]:
        """List available backups"""
        endpoint = self._get_project_endpoint_path('/backup/list')
        response = self._request(endpoint, method='GET')
        return response