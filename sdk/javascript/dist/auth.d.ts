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
export declare class AuthClient extends BaseClient {
    constructor(config: GoSupabaseConfig);
    /**
     * Register a new user
     */
    register(credentials: RegisterCredentials): Promise<User>;
    /**
     * Login a user
     */
    login(credentials: LoginCredentials): Promise<{
        user: User;
        token: string;
    }>;
    /**
     * Get current user profile
     */
    getUserProfile(): Promise<UserProfile>;
    /**
     * Update user profile
     */
    updateProfile(profile: Partial<UserProfile>): Promise<UserProfile>;
    /**
     * Change user password
     */
    changePassword(currentPassword: string, newPassword: string): Promise<void>;
    /**
     * Send password reset email
     */
    sendPasswordReset(email: string): Promise<void>;
    /**
     * Reset password with token
     */
    resetPassword(token: string, newPassword: string): Promise<void>;
    /**
     * Confirm user email
     */
    confirmEmail(token: string): Promise<void>;
    /**
     * Generate OTP
     */
    generateOTP(): Promise<{
        otp_secret: string;
        qr_code: string;
    }>;
    /**
     * Verify OTP
     */
    verifyOTP(otp: string): Promise<{
        success: boolean;
    }>;
}
//# sourceMappingURL=auth.d.ts.map