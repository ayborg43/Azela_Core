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
export declare class FunctionsClient extends BaseClient {
    constructor(config: GoSupabaseConfig);
    /**
     * Create a new function
     */
    createFunction(name: string, code: string, language?: string): Promise<Function>;
    /**
     * Get a function by slug
     */
    getFunction(slug: string): Promise<Function>;
    /**
     * Update a function
     */
    updateFunction(slug: string, updates: Partial<Omit<Function, 'id' | 'created_at' | 'updated_at'>>): Promise<Function>;
    /**
     * Delete a function
     */
    deleteFunction(slug: string): Promise<void>;
    /**
     * List all functions
     */
    listFunctions(): Promise<Function[]>;
    /**
     * Invoke a function
     */
    invokeFunction(slug: string, payload?: any): Promise<any>;
    /**
     * Create a function secret
     */
    createFunctionSecret(functionId: string, secretName: string, secretValue: string): Promise<FunctionSecret>;
    /**
     * Get all secrets for a function
     */
    getFunctionSecrets(functionId: string): Promise<FunctionSecret[]>;
    /**
     * Get a specific secret by name
     */
    getFunctionSecretByName(functionId: string, secretName: string): Promise<FunctionSecret>;
    /**
     * Update a function secret
     */
    updateFunctionSecret(functionId: string, secretName: string, secretValue: string): Promise<FunctionSecret>;
    /**
     * Delete a function secret
     */
    deleteFunctionSecret(functionId: string, secretName: string): Promise<void>;
    /**
     * Create a new version of a function
     */
    createFunctionVersion(functionId: string, code: string, version: string): Promise<FunctionVersion>;
    /**
     * Get all versions of a function
     */
    getFunctionVersions(functionId: string): Promise<FunctionVersion[]>;
    /**
     * Get a function by specific version
     */
    getFunctionByVersion(functionId: string, version: string): Promise<FunctionVersion>;
    /**
     * Activate a specific version of a function
     */
    activateVersion(functionId: string, versionId: string): Promise<{
        success: boolean;
    }>;
    /**
     * Deploy a function version
     */
    deployVersion(functionId: string, versionId: string): Promise<{
        success: boolean;
    }>;
    /**
     * Rollback to a previous version
     */
    rollbackVersion(functionId: string, versionId: string): Promise<{
        success: boolean;
    }>;
    /**
     * Get the active version of a function
     */
    getActiveVersion(functionId: string): Promise<FunctionVersion>;
}
//# sourceMappingURL=functions.d.ts.map