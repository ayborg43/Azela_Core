import { AuthClient } from './auth';
import { DatabaseClient } from './database';
import { StorageClient } from './storage';
import { FunctionsClient } from './functions';
import { RealtimeClient } from './realtime';
export interface GoSupabaseConfig {
    url: string;
    apiKey: string;
    projectID?: string;
}
export declare class GoSupabase {
    private config;
    auth: AuthClient;
    database: DatabaseClient;
    storage: StorageClient;
    functions: FunctionsClient;
    realtime: RealtimeClient;
    constructor(config: GoSupabaseConfig);
    /**
     * Set the project ID for subsequent requests
     */
    setProjectID(projectID: string): void;
    /**
     * Get the current project ID
     */
    getProjectID(): string | undefined;
}
export { AuthClient } from './auth';
export { DatabaseClient } from './database';
export { StorageClient } from './storage';
export { FunctionsClient } from './functions';
export { RealtimeClient } from './realtime';
//# sourceMappingURL=index.d.ts.map