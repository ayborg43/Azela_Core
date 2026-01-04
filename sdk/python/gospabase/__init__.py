"""
GoSupabase Python SDK
A Python client library for GoSupabase - a Supabase alternative built with Go
"""

from .client import GoSupabase
from .auth import AuthClient
from .database import DatabaseClient
from .storage import StorageClient
from .functions import FunctionsClient
from .realtime import RealtimeClient

__version__ = "1.0.0"
__author__ = "GoSupabase Team"
__all__ = [
    "GoSupabase",
    "AuthClient",
    "DatabaseClient", 
    "StorageClient",
    "FunctionsClient",
    "RealtimeClient"
]