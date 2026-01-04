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

export class GoSupabase {
  private config: GoSupabaseConfig;
  public auth: AuthClient;
  public database: DatabaseClient;
  public storage: StorageClient;
  public functions: FunctionsClient;
  public realtime: RealtimeClient;

  constructor(config: GoSupabaseConfig) {
    this.config = config;
    this.auth = new AuthClient(config);
    this.database = new DatabaseClient(config);
    this.storage = new StorageClient(config);
    this.functions = new FunctionsClient(config);
    this.realtime = new RealtimeClient(config);
  }

  /**
   * Set the project ID for subsequent requests
   */
  setProjectID(projectID: string): void {
    this.config.projectID = projectID;
    this.auth.setProjectID(projectID);
    this.database.setProjectID(projectID);
    this.storage.setProjectID(projectID);
    this.functions.setProjectID(projectID);
    this.realtime.setProjectID(projectID);
  }

  /**
   * Get the current project ID
   */
  getProjectID(): string | undefined {
    return this.config.projectID;
  }
}

export { AuthClient } from './auth';
export { DatabaseClient } from './database';
export { StorageClient } from './storage';
export { FunctionsClient } from './functions';
export { RealtimeClient } from './realtime';