"""
Authentication client for GoSupabase Python SDK
"""

import requests
from typing import Dict, Any, Optional
from .base import BaseClient


class AuthClient(BaseClient):
    def register(self, email: str, password: str, confirm_password: Optional[str] = None) -> Dict[str, Any]:
        """Register a new user"""
        url = f"{self.url}/api/v1/auth/register"
        response = requests.post(
            url,
            headers=self.headers,
            json={
                "email": email,
                "password": password,
                "confirmPassword": confirm_password
            }
        )
        response.raise_for_status()
        return response.json()

    def login(self, email: str, password: str) -> Dict[str, Any]:
        """Login a user"""
        url = f"{self.url}/api/v1/auth/login"
        response = requests.post(
            url,
            headers=self.headers,
            json={
                "email": email,
                "password": password
            }
        )
        response.raise_for_status()
        return response.json()

    def get_user_profile(self) -> Dict[str, Any]:
        """Get current user profile"""
        url = f"{self.url}/api/v1/auth/profile"
        response = requests.get(
            url,
            headers=self.headers
        )
        response.raise_for_status()
        return response.json()

    def update_profile(self, profile_data: Dict[str, Any]) -> Dict[str, Any]:
        """Update user profile"""
        url = f"{self.url}/api/v1/auth/profile"
        response = requests.put(
            url,
            headers=self.headers,
            json=profile_data
        )
        response.raise_for_status()
        return response.json()

    def change_password(self, current_password: str, new_password: str) -> None:
        """Change user password"""
        url = f"{self.url}/api/v1/auth/change-password"
        response = requests.put(
            url,
            headers=self.headers,
            json={
                "current_password": current_password,
                "new_password": new_password
            }
        )
        response.raise_for_status()

    def send_password_reset(self, email: str) -> None:
        """Send password reset email"""
        url = f"{self.url}/api/v1/auth/forgot-password"
        response = requests.post(
            url,
            headers=self.headers,
            json={"email": email}
        )
        response.raise_for_status()

    def reset_password(self, token: str, new_password: str) -> None:
        """Reset password with token"""
        url = f"{self.url}/api/v1/auth/reset-password"
        response = requests.post(
            url,
            headers=self.headers,
            json={
                "token": token,
                "new_password": new_password
            }
        )
        response.raise_for_status()

    def confirm_email(self, token: str) -> None:
        """Confirm user email"""
        url = f"{self.url}/api/v1/auth/confirm-email"
        response = requests.post(
            url,
            headers=self.headers,
            json={"token": token}
        )
        response.raise_for_status()

    def generate_otp(self) -> Dict[str, Any]:
        """Generate OTP"""
        url = f"{self.url}/api/v1/auth/otp/generate"
        response = requests.post(
            url,
            headers=self.headers
        )
        response.raise_for_status()
        return response.json()

    def verify_otp(self, otp: str) -> Dict[str, Any]:
        """Verify OTP"""
        url = f"{self.url}/api/v1/auth/otp/verify"
        response = requests.post(
            url,
            headers=self.headers,
            json={"otp": otp}
        )
        response.raise_for_status()
        return response.json()