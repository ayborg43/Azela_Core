export interface GoSupabaseConfig {
  url: string;
  apiKey: string;
  projectID?: string;
}

export class BaseClient {
  protected config: GoSupabaseConfig;
  protected headers: Record<string, string>;

  constructor(config: GoSupabaseConfig) {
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
  setProjectID(projectID: string): void {
    this.config.projectID = projectID;
  }

  /**
   * Get the current project ID
   */
  getProjectID(): string | undefined {
    return this.config.projectID;
  }

  /**
   * Make an HTTP request to the GoSupabase API
   */
  protected async request(
    endpoint: string,
    options: RequestInit = {}
  ): Promise<Response> {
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
  protected getProjectEndpointPath(endpoint: string): string {
    if (!this.config.projectID) {
      throw new Error('Project ID is required for this operation');
    }
    return `/projects/${this.config.projectID}${endpoint}`;
  }
}