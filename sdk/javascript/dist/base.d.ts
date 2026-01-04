export interface GoSupabaseConfig {
    url: string;
    apiKey: string;
    projectID?: string;
}
export declare class BaseClient {
    protected config: GoSupabaseConfig;
    protected headers: Record<string, string>;
    constructor(config: GoSupabaseConfig);
    /**
     * Set the project ID for subsequent requests
     */
    setProjectID(projectID: string): void;
    /**
     * Get the current project ID
     */
    getProjectID(): string | undefined;
    /**
     * Make an HTTP request to the GoSupabase API
     */
    protected request(endpoint: string, options?: RequestInit): Promise<Response>;
    /**
     * Get the project-specific endpoint path
     */
    protected getProjectEndpointPath(endpoint: string): string;
}
//# sourceMappingURL=base.d.ts.map