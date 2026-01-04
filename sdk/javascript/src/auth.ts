import { BaseClient, GoSupabaseConfig } from './base';

export interface User {
  id: string;
  email: string;
  created_at: string;
  updated_at: string;
  email_confirmed: boolean;
  custom_attributes?: Record<string, any>;
}

export interface LoginCredentials {
  email: string;
  password: string;
}

export interface RegisterCredentials {
  email: string;
  password: string;
  confirmPassword?: string;
}

export interface UserProfile {
  id: string;
  email: string;
  full_name?: string;
  avatar_url?: string;
  phone?: string;
  created_at: string;
  updated_at: string;
}

export class AuthClient extends BaseClient {
  constructor(config: GoSupabaseConfig) {
    super(config);
  }

  /**
   * Register a new user
   */
  async register(credentials: RegisterCredentials): Promise<User> {
    const response = await this.request('/auth/register', {
      method: 'POST',
      body: JSON.stringify(credentials),
    });
    return response.json();
  }

  /**
   * Login a user
   */
  async login(credentials: LoginCredentials): Promise<{ user: User; token: string }> {
    const response = await this.request('/auth/login', {
      method: 'POST',
      body: JSON.stringify(credentials),
    });
    return response.json();
  }

  /**
   * Get current user profile
   */
  async getUserProfile(): Promise<UserProfile> {
    const response = await this.request('/auth/profile', {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Update user profile
   */
  async updateProfile(profile: Partial<UserProfile>): Promise<UserProfile> {
    const response = await this.request('/auth/profile', {
      method: 'PUT',
      body: JSON.stringify(profile),
    });
    return response.json();
  }

  /**
   * Change user password
   */
  async changePassword(currentPassword: string, newPassword: string): Promise<void> {
    await this.request('/auth/change-password', {
      method: 'PUT',
      body: JSON.stringify({
        current_password: currentPassword,
        new_password: newPassword,
      }),
    });
  }

  /**
   * Send password reset email
   */
  async sendPasswordReset(email: string): Promise<void> {
    await this.request('/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  }

  /**
   * Reset password with token
   */
  async resetPassword(token: string, newPassword: string): Promise<void> {
    await this.request('/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({
        token,
        new_password: newPassword,
      }),
    });
  }

  /**
   * Confirm user email
   */
  async confirmEmail(token: string): Promise<void> {
    await this.request('/auth/confirm-email', {
      method: 'POST',
      body: JSON.stringify({ token }),
    });
  }

  /**
   * Generate OTP
   */
  async generateOTP(): Promise<{ otp_secret: string; qr_code: string }> {
    const response = await this.request('/auth/otp/generate', {
      method: 'POST',
    });
    return response.json();
  }

  /**
   * Verify OTP
   */
  async verifyOTP(otp: string): Promise<{ success: boolean }> {
    const response = await this.request('/auth/otp/verify', {
      method: 'POST',
      body: JSON.stringify({ otp }),
    });
    return response.json();
  }
}