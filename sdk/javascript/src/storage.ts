import { BaseClient, GoSupabaseConfig } from './base';

export interface Bucket {
  name: string;
  created_at: string;
  updated_at: string;
  public: boolean;
}

export interface File {
  name: string;
  size: number;
  mimetype: string;
  created_at: string;
  updated_at: string;
}

export interface UploadOptions {
  contentType?: string;
  metadata?: Record<string, any>;
}

export interface TransformOptions {
  width?: number;
  height?: number;
  quality?: number;
  format?: 'jpeg' | 'png' | 'webp' | 'avif';
  fit?: 'cover' | 'contain' | 'fill' | 'inside' | 'outside';
  position?: 'top' | 'bottom' | 'left' | 'right' | 'center';
}

export class StorageClient extends BaseClient {
  constructor(config: GoSupabaseConfig) {
    super(config);
  }

  /**
   * Create a storage bucket
   */
  async createBucket(
    bucketName: string,
    isPublic: boolean = false
  ): Promise<Bucket> {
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
  async getBucket(bucketName: string): Promise<Bucket> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * List all storage buckets
   */
  async listBuckets(): Promise<Bucket[]> {
    const endpoint = this.getProjectEndpointPath('/storage/buckets');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Delete a storage bucket
   */
  async deleteBucket(bucketName: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}`);
    await this.request(endpoint, {
      method: 'DELETE',
    });
  }

  /**
   * Upload a file to a bucket
   */
  async uploadFile(
    bucketName: string,
    filePath: string,
    fileContent: Blob | Buffer | ArrayBuffer | string,
    options?: UploadOptions
  ): Promise<{ path: string }> {
    // For browser environments, we need to handle FormData differently
    if (typeof FormData !== 'undefined' && typeof fileContent !== 'string' && !(fileContent instanceof ArrayBuffer)) {
      const formData = new FormData();
      formData.append('file', fileContent as Blob);
      formData.append('path', filePath);
      
      if (options?.metadata) {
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
    } else {
      // For Node.js environments
      const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files`);
      
      const response = await fetch(`${this.config.url}/api/v1${endpoint}`, {
        method: 'POST',
        body: fileContent as any,
        headers: {
          'Authorization': `Bearer ${this.config.apiKey}`,
          'Content-Type': options?.contentType || 'application/octet-stream',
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
  async getFile(bucketName: string, filePath: string): Promise<Blob> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.blob();
  }

  /**
   * Delete a file from a bucket
   */
  async deleteFile(bucketName: string, filePath: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}`);
    await this.request(endpoint, {
      method: 'DELETE',
    });
  }

  /**
   * List files in a bucket
   */
  async listFiles(bucketName: string, prefix?: string): Promise<File[]> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files`);
    const params = new URLSearchParams();
    if (prefix) params.append('prefix', prefix);
    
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
  async getPresignedURL(
    bucketName: string,
    filePath: string,
    expiresIn: number = 3600
  ): Promise<{ url: string }> {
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
  async transformImage(
    bucketName: string,
    filePath: string,
    options: TransformOptions
  ): Promise<Blob> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}/transform`);
    const params = new URLSearchParams();
    
    if (options.width) params.append('width', options.width.toString());
    if (options.height) params.append('height', options.height.toString());
    if (options.quality) params.append('quality', options.quality.toString());
    if (options.format) params.append('format', options.format);
    if (options.fit) params.append('fit', options.fit);
    if (options.position) params.append('position', options.position);
    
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
  async transformImageFromURL(
    url: string,
    options: TransformOptions
  ): Promise<Blob> {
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
  async getImageMetadata(bucketName: string, filePath: string): Promise<any> {
    const endpoint = this.getProjectEndpointPath(`/storage/buckets/${bucketName}/files/${filePath}/metadata`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }
}