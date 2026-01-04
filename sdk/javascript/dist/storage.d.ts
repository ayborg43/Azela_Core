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
export declare class StorageClient extends BaseClient {
    constructor(config: GoSupabaseConfig);
    /**
     * Create a storage bucket
     */
    createBucket(bucketName: string, isPublic?: boolean): Promise<Bucket>;
    /**
     * Get a storage bucket by name
     */
    getBucket(bucketName: string): Promise<Bucket>;
    /**
     * List all storage buckets
     */
    listBuckets(): Promise<Bucket[]>;
    /**
     * Delete a storage bucket
     */
    deleteBucket(bucketName: string): Promise<void>;
    /**
     * Upload a file to a bucket
     */
    uploadFile(bucketName: string, filePath: string, fileContent: Blob | Buffer | ArrayBuffer | string, options?: UploadOptions): Promise<{
        path: string;
    }>;
    /**
     * Download a file from a bucket
     */
    getFile(bucketName: string, filePath: string): Promise<Blob>;
    /**
     * Delete a file from a bucket
     */
    deleteFile(bucketName: string, filePath: string): Promise<void>;
    /**
     * List files in a bucket
     */
    listFiles(bucketName: string, prefix?: string): Promise<File[]>;
    /**
     * Get a presigned URL for a file
     */
    getPresignedURL(bucketName: string, filePath: string, expiresIn?: number): Promise<{
        url: string;
    }>;
    /**
     * Transform an image from storage
     */
    transformImage(bucketName: string, filePath: string, options: TransformOptions): Promise<Blob>;
    /**
     * Transform an image from a URL
     */
    transformImageFromURL(url: string, options: TransformOptions): Promise<Blob>;
    /**
     * Get image metadata
     */
    getImageMetadata(bucketName: string, filePath: string): Promise<any>;
}
//# sourceMappingURL=storage.d.ts.map