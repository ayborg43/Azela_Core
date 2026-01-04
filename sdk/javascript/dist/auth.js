"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.AuthClient = void 0;
const base_1 = require("./base");
class AuthClient extends base_1.BaseClient {
    constructor(config) {
        super(config);
    }
    /**
     * Register a new user
     */
    async register(credentials) {
        const response = await this.request('/auth/register', {
            method: 'POST',
            body: JSON.stringify(credentials),
        });
        return response.json();
    }
    /**
     * Login a user
     */
    async login(credentials) {
        const response = await this.request('/auth/login', {
            method: 'POST',
            body: JSON.stringify(credentials),
        });
        return response.json();
    }
    /**
     * Get current user profile
     */
    async getUserProfile() {
        const response = await this.request('/auth/profile', {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Update user profile
     */
    async updateProfile(profile) {
        const response = await this.request('/auth/profile', {
            method: 'PUT',
            body: JSON.stringify(profile),
        });
        return response.json();
    }
    /**
     * Change user password
     */
    async changePassword(currentPassword, newPassword) {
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
    async sendPasswordReset(email) {
        await this.request('/auth/forgot-password', {
            method: 'POST',
            body: JSON.stringify({ email }),
        });
    }
    /**
     * Reset password with token
     */
    async resetPassword(token, newPassword) {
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
    async confirmEmail(token) {
        await this.request('/auth/confirm-email', {
            method: 'POST',
            body: JSON.stringify({ token }),
        });
    }
    /**
     * Generate OTP
     */
    async generateOTP() {
        const response = await this.request('/auth/otp/generate', {
            method: 'POST',
        });
        return response.json();
    }
    /**
     * Verify OTP
     */
    async verifyOTP(otp) {
        const response = await this.request('/auth/otp/verify', {
            method: 'POST',
            body: JSON.stringify({ otp }),
        });
        return response.json();
    }
}
exports.AuthClient = AuthClient;
//# sourceMappingURL=auth.js.map