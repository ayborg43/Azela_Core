"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.StorageClient = void 0;
const base_1 = require("./base");
class StorageClient extends base_1.BaseClient {
    constructor(config) {
        super(config);
    }
    /**
     * Create a storage bucket
     */
    async createBucket(bucketName, isPublic = false) {
        const endpoint = this.getProjectEndpointPath('/storage/buckets');
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                name: bucketName,
                public: isPublic,
            }),
        });
        return response.json();
    }
    /**
     * Get a storage bucket by name
     */
    async getBucket(bucketName) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * List all storage buckets
     */
    async listBuckets() {
        const endpoint = this.getProjectEndpointPath('/storage/buckets');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Delete a storage bucket
     */
    async deleteBucket(bucketName) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}`);
        await this.request(endpoint, {
            method: 'DELETE',
        });
    }
    /**
     * Upload a file to a bucket
     */
    async uploadFile(bucketName, filePath, fileContent, options) {
        // For browser environments, we need to handle FormData differently
        if (typeof FormData !== 'undefined' && typeof fileContent !== 'string' && !(fileContent instanceof ArrayBuffer)) {
            const formData = new FormData();
            formData.append('file', fileContent);
            formData.append('path', filePath);
            if (options === null || options === void 0 ? void 0 : options.metadata) {
                formData.append('metadata', JSON.stringify(options.metadata));
            }
            const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files`);
            const response = await fetch(`${this.config.url}/api/v1${endpoint}`, {
                method: 'POST',
                body: formData,
                headers: {
                    'Authorization': `Bearer ${this.config.apiKey}`,
                },
            });
            if (!response.ok) {
                throw new Error(`HTTP error! status: ${response.status}`);
            }
            return response.json();
        }
        else {
            // For Node.js environments
            const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files`);
            const response = await fetch(`${this.config.url}/api/v1${endpoint}`, {
                method: 'POST',
                body: fileContent,
                headers: {
                    'Authorization': `Bearer ${this.config.apiKey}`,
                    'Content-Type': (options === null || options === void 0 ? void 0 : options.contentType) || 'application/octet-stream',
                },
            });
            if (!response.ok) {
                throw new Error(`HTTP error! status: ${response.status}`);
            }
            return response.json();
        }
    }
    /**
     * Download a file from a bucket
     */
    async getFile(bucketName, filePath) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.blob();
    }
    /**
     * Delete a file from a bucket
     */
    async deleteFile(bucketName, filePath) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}`);
        await this.request(endpoint, {
            method: 'DELETE',
        });
    }
    /**
     * List files in a bucket
     */
    async listFiles(bucketName, prefix) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files`);
        const params = new URLSearchParams();
        if (prefix)
            params.append('prefix', prefix);
        const queryString = params.toString();
        const fullEndpoint = queryString ? `${endpoint}?${queryString}` : endpoint;
        const response = await this.request(fullEndpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get a presigned URL for a file
     */
    async getPresignedURL(bucketName, filePath, expiresIn = 3600) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}/presigned`);
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify({
                expires_in: expiresIn,
            }),
        });
        return response.json();
    }
    /**
     * Transform an image from storage
     */
    async transformImage(bucketName, filePath, options) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}/transform`);
        const params = new URLSearchParams();
        if (options.width)
            params.append('width', options.width.toString());
        if (options.height)
            params.append('height', options.height.toString());
        if (options.quality)
            params.append('quality', options.quality.toString());
        if (options.format)
            params.append('format', options.format);
        if (options.fit)
            params.append('fit', options.fit);
        if (options.position)
            params.append('position', options.position);
        const queryString = params.toString();
        const fullEndpoint = queryString ? `${endpoint}?${queryString}` : endpoint;
        const response = await this.request(fullEndpoint, {
            method: 'GET',
        });
        return response.blob();
    }
    /**
     * Transform an image from a URL
     */
    async transformImageFromURL(url, options) {
        const endpoint = this.getProjectEndpointPath('/transform-url');
        const body = {
            url,
            ...options
        };
        const response = await this.request(endpoint, {
            method: 'POST',
            body: JSON.stringify(body),
        });
        return response.blob();
    }
    /**
     * Get image metadata
     */
    async getImageMetadata(bucketName, filePath) {
        const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}/metadata`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
}
exports.StorageClient = StorageClient;
//# sourceMappingURL=storage.js.map