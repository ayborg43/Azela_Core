"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.FunctionsClient = void 0;
const base_1 = require("./base");
class FunctionsClient extends base_1.BaseClient {
    constructor(config) {
        super(config);
    }
    /**
     * Create a new function
     */
    async createFunction(name, code, language = 'javascript') {
        const endpoint = this.getProjectEndpointPath('/functions');
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                name,
                code,
                language,
            }),
        });
        return response.json();
    }
    /**
     * Get a function by slug
     */
    async getFunction(slug) {
        const endpoint = this.getProjectEndpointPath(`/functions/${slug}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Update a function
     */
    async updateFunction(slug, updates) {
        const endpoint = this.getProjectEndpointPath(`/functions/${slug}`);
        const response = await this.request(endpoint, {
            method: 'PUT',
            body: JSON.stringify(updates),
        });
        return response.json();
    }
    /**
     * Delete a function
     */
    async deleteFunction(slug) {
        const endpoint = this.getProjectEndpointPath(`/functions/${slug}`);
        await this.request(endpoint, {
            method: 'DELETE',
        });
    }
    /**
     * List all functions
     */
    async listFunctions() {
        const endpoint = this.getProjectEndpointPath('/functions');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Invoke a function
     */
    async invokeFunction(slug, payload) {
        const endpoint = this.getProjectEndpointPath(`/functions/${slug}/invoke`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify(payload || {}),
        });
        return response.json();
    }
    /**
     * Create a function secret
     */
    async createFunctionSecret(functionId, secretName, secretValue) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                name: secretName,
                value: secretValue,
            }),
        });
        return response.json();
    }
    /**
     * Get all secrets for a function
     */
    async getFunctionSecrets(functionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get a specific secret by name
     */
    async getFunctionSecretByName(functionId, secretName) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets/${secretName}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Update a function secret
     */
    async updateFunctionSecret(functionId, secretName, secretValue) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets/${secretName}`);
        const response = await this.request(endpoint, {
            method: 'PUT',
            body: JSON.stringify({
                value: secretValue,
            }),
        });
        return response.json();
    }
    /**
     * Delete a function secret
     */
    async deleteFunctionSecret(functionId, secretName) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets/${secretName}`);
        await this.request(endpoint, {
            method: 'DELETE',
        });
    }
    /**
     * Create a new version of a function
     */
    async createFunctionVersion(functionId, code, version) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                code,
                version,
            }),
        });
        return response.json();
    }
    /**
     * Get all versions of a function
     */
    async getFunctionVersions(functionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get a function by specific version
     */
    async getFunctionByVersion(functionId, version) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/${version}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Activate a specific version of a function
     */
    async activateVersion(functionId, versionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/activate/${versionId}`);
        const response = await this.request(endpoint, {
            method: 'POST',
        });
        return response.json();
    }
    /**
     * Deploy a function version
     */
    async deployVersion(functionId, versionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/deploy`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                version_id: versionId,
            }),
        });
        return response.json();
    }
    /**
     * Rollback to a previous version
     */
    async rollbackVersion(functionId, versionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/rollback`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                version_id: versionId,
            }),
        });
        return response.json();
    }
    /**
     * Get the active version of a function
     */
    async getActiveVersion(functionId) {
        const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/active`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
}
exports.FunctionsClient = FunctionsClient;
//# sourceMappingURL=functions.js.map