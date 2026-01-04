import { BaseClient, GoSupabaseConfig } from './base';

export interface Function {
  id: string;
  name: string;
  slug: string;
  code: string;
  language: string;
  created_at: string;
  updated_at: string;
  enabled: boolean;
}

export interface FunctionVersion {
  id: string;
  function_id: string;
  version: string;
  code: string;
  created_at: string;
  active: boolean;
}

export interface FunctionSecret {
  name: string;
  created_at: string;
  updated_at: string;
}

export interface FunctionInvocation {
  function_id: string;
  payload?: any;
}

export class FunctionsClient extends BaseClient {
  constructor(config: GoSupabaseConfig) {
    super(config);
  }

  /**
   * Create a new function
   */
  async createFunction(
    name: string,
    code: string,
    language: string = 'javascript'
  ): Promise<Function> {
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
  async getFunction(slug: string): Promise<Function> {
    const endpoint = this.getProjectEndpointPath(`/functions/${slug}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Update a function
   */
  async updateFunction(
    slug: string,
    updates: Partial<Omit<Function, 'id' | 'created_at' | 'updated_at'>>
  ): Promise<Function> {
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
  async deleteFunction(slug: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/functions/${slug}`);
    await this.request(endpoint, {
      method: 'DELETE',
    });
  }

  /**
   * List all functions
   */
  async listFunctions(): Promise<Function[]> {
    const endpoint = this.getProjectEndpointPath('/functions');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Invoke a function
   */
  async invokeFunction(slug: string, payload?: any): Promise<any> {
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
  async createFunctionSecret(
    functionId: string,
    secretName: string,
    secretValue: string
  ): Promise<FunctionSecret> {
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
  async getFunctionSecrets(functionId: string): Promise<FunctionSecret[]> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Get a specific secret by name
   */
  async getFunctionSecretByName(
    functionId: string,
    secretName: string
  ): Promise<FunctionSecret> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets/${secretName}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Update a function secret
   */
  async updateFunctionSecret(
    functionId: string,
    secretName: string,
    secretValue: string
  ): Promise<FunctionSecret> {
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
  async deleteFunctionSecret(
    functionId: string,
    secretName: string
  ): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/secrets/${secretName}`);
    await this.request(endpoint, {
      method: 'DELETE',
    });
  }

  /**
   * Create a new version of a function
   */
  async createFunctionVersion(
    functionId: string,
    code: string,
    version: string
  ): Promise<FunctionVersion> {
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
  async getFunctionVersions(functionId: string): Promise<FunctionVersion[]> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Get a function by specific version
   */
  async getFunctionByVersion(
    functionId: string,
    version: string
  ): Promise<FunctionVersion> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/${version}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Activate a specific version of a function
   */
  async activateVersion(
    functionId: string,
    versionId: string
  ): Promise<{ success: boolean }> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/activate/${versionId}`);
    const response = await this.request(endpoint, {
      method: 'POST',
    });
    return response.json();
  }

  /**
   * Deploy a function version
   */
  async deployVersion(
    functionId: string,
    versionId: string
  ): Promise<{ success: boolean }> {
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
  async rollbackVersion(
    functionId: string,
    versionId: string
  ): Promise<{ success: boolean }> {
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
  async getActiveVersion(functionId: string): Promise<FunctionVersion> {
    const endpoint = this.getProjectEndpointPath(`/functions/${functionId}/versions/active`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }
}