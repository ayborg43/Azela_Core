"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.BaseClient = void 0;
class BaseClient {
    constructor(config) {
        this.config = config;
        this.headers = {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${config.apiKey}`,
            'Accept': 'application/json',
        };
    }
    /**
     * Set the project ID for subsequent requests
     */
    setProjectID(projectID) {
        this.config.projectID = projectID;
    }
    /**
     * Get the current project ID
     */
    getProjectID() {
        return this.config.projectID;
    }
    /**
     * Make an HTTP request to the GoSupabase API
     */
    async request(endpoint, options = {}) {
        const url = `${this.config.url}/api/v1${endpoint}`;
        const requestHeaders = {
            ...this.headers,
            ...options.headers,
        };
        // Use global fetch (available in both browser and Node.js with cross-fetch polyfill)
        const response = await fetch(url, {
            ...options,
            headers: requestHeaders,
        });
        if (!response.ok) {
            throw new Error(`HTTP error! status: ${response.status}`);
        }
        return response;
    }
    /**
     * Get the project-specific endpoint path
     */
    getProjectEndpointPath(endpoint) {
        if (!this.config.projectID) {
            throw new Error('Project ID is required for this operation');
        }
        return `/projects/${this.config.projectID}${endpoint}`;
    }
}
exports.BaseClient = BaseClient;
//# sourceMappingURL=base.js.map