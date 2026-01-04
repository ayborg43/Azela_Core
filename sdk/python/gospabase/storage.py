"""
Storage client for GoSupabase Python SDK
"""

import requests
from typing import Dict, Any, List, Optional, Union
from .base import BaseClient


class StorageClient(BaseClient):
    def create_bucket(self, bucket_name: str, is_public: bool = False) -> Dict[str, Any]:
        """Create a storage bucket"""
        endpoint = self._get_project_endpoint_path('/storage/buckets')
        return self._request(endpoint, method='POST', data={
            'name': bucket_name,
            'public': is_public
        })

    def get_bucket(self, bucket_name: str) -> Dict[str, Any]:
        """Get a storage bucket by name"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}')
        return self._request(endpoint, method='GET')

    def list_buckets(self) -> List[Dict[str, Any]]:
        """List all storage buckets"""
        endpoint = self._get_project_endpoint_path('/storage/buckets')
        response = self._request(endpoint, method='GET')
        return response

    def delete_bucket(self, bucket_name: str) -> None:
        """Delete a storage bucket"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}')
        self._request(endpoint, method='DELETE')

    def upload_file(
        self, 
        bucket_name: str, 
        file_path: str, 
        file_content: Union[str, bytes], 
        content_type: Optional[str] = None,
        metadata: Optional[Dict[str, Any]] = None
    ) -> Dict[str, str]:
        """Upload a file to a bucket"""
        url = f"{self.url}/api/v1/projects/{self.project_id}/storage/buckets/{bucket_name}/files"
        
        # Create multipart form data
        files = {'file': (file_path, file_content, content_type or 'application/octet-stream')}
        data = {'path': file_path}
        if metadata:
            data['metadata'] = metadata
            
        response = requests.post(
            url,
            headers={'Authorization': f"Bearer {self.api_key}"},
            files=files,
            data=data
        )
        response.raise_for_status()
        return response.json()

    def get_file(self, bucket_name: str, file_path: str) -> bytes:
        """Download a file from a bucket"""
        url = f"{self.url}/api/v1/projects/{self.project_id}/storage/buckets/{bucket_name}/files/{file_path}"
        response = requests.get(url, headers=self.headers)
        response.raise_for_status()
        return response.content

    def delete_file(self, bucket_name: str, file_path: str) -> None:
        """Delete a file from a bucket"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}/files/{file_path}')
        self._request(endpoint, method='DELETE')

    def list_files(self, bucket_name: str, prefix: Optional[str] = None) -> List[Dict[str, Any]]:
        """List files in a bucket"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}/files')
        
        params = {}
        if prefix:
            params['prefix'] = prefix
            
        url = f"{self.url}/api/v1/projects/{self.project_id}{endpoint}"
        if params:
            import urllib.parse
            query_string = urllib.parse.urlencode(params)
            url = f"{url}?{query_string}"
            
        response = requests.get(url, headers=self.headers)
        response.raise_for_status()
        return response.json()

    def get_presigned_url(
        self, 
        bucket_name: str, 
        file_path: str, 
        expires_in: int = 3600
    ) -> Dict[str, str]:
        """Get a presigned URL for a file"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}/files/{file_path}/presigned')
        return self._request(endpoint, method='POST', data={
            'expires_in': expires_in
        })

    def transform_image(
        self, 
        bucket_name: str, 
        file_path: str, 
        width: Optional[int] = None,
        height: Optional[int] = None,
        quality: Optional[int] = None,
        format: Optional[str] = None,  # 'jpeg', 'png', 'webp', 'avif'
        fit: Optional[str] = None,  # 'cover', 'contain', 'fill', 'inside', 'outside'
        position: Optional[str] = None  # 'top', 'bottom', 'left', 'right', 'center'
    ) -> bytes:
        """Transform an image from storage"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}/files/{file_path}/transform')
        
        params = {}
        if width is not None:
            params['width'] = width
        if height is not None:
            params['height'] = height
        if quality is not None:
            params['quality'] = quality
        if format:
            params['format'] = format
        if fit:
            params['fit'] = fit
        if position:
            params['position'] = position
            
        url = f"{self.url}/api/v1/projects/{self.project_id}{endpoint}"
        if params:
            import urllib.parse
            query_string = urllib.parse.urlencode(params)
            url = f"{url}?{query_string}"
            
        response = requests.get(url, headers=self.headers)
        response.raise_for_status()
        return response.content

    def transform_image_from_url(
        self, 
        url: str,
        width: Optional[int] = None,
        height: Optional[int] = None,
        quality: Optional[int] = None,
        format: Optional[str] = None,  # 'jpeg', 'png', 'webp', 'avif'
        fit: Optional[str] = None,  # 'cover', 'contain', 'fill', 'inside', 'outside'
        position: Optional[str] = None  # 'top', 'bottom', 'left', 'right', 'center'
    ) -> bytes:
        """Transform an image from a URL"""
        endpoint = self._get_project_endpoint_path('/transform-url')
        
        data = {'url': url}
        if width is not None:
            data['width'] = width
        if height is not None:
            data['height'] = height
        if quality is not None:
            data['quality'] = quality
        if format:
            data['format'] = format
        if fit:
            data['fit'] = fit
        if position:
            data['position'] = position
            
        response = self._request(endpoint, method='POST', data=data)
        # This would typically return the transformed image as bytes
        # But the API might return a URL to the transformed image
        return response.content if hasattr(response, 'content') else response

    def get_image_metadata(self, bucket_name: str, file_path: str) -> Dict[str, Any]:
        """Get image metadata"""
        endpoint = self._get_project_endpoint_path(f'/storage/buckets/{bucket_name}/files/{file_path}/metadata')
        return self._request(endpoint, method='GET')