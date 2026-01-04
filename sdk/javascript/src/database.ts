import { BaseClient, GoSupabaseConfig } from './base';

export interface QueryResult {
  data: any[];
  count?: number;
  error?: string;
}

export interface TableSchema {
  name: string;
  columns: TableColumn[];
  indexes: TableIndex[];
}

export interface TableColumn {
  name: string;
  type: string;
  nullable: boolean;
  default?: string;
  constraints?: string;
}

export interface TableIndex {
  name: string;
  columns: string[];
  unique: boolean;
}

export interface TableDataOptions {
  limit?: number;
  offset?: number;
  order?: string;
  filter?: Record<string, any>;
}

export class DatabaseClient extends BaseClient {
  constructor(config: GoSupabaseConfig) {
    super(config);
  }

  /**
   * Execute a SQL query against the project database
   */
  async executeQuery(sql: string, params?: any[]): Promise<QueryResult> {
    const endpoint = this.getProjectEndpointPath('/sql/execute');
    const response = await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({ query: sql, params }),
    });
    return response.json();
  }

  /**
   * Get list of tables in the project database
   */
  async getTables(): Promise<string[]> {
    const endpoint = this.getProjectEndpointPath('/sql/tables');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Get schema for a specific table
   */
  async getTableSchema(tableName: string): Promise<TableSchema> {
    const endpoint = this.getProjectEndpointPath(`/sql/tables/${tableName}`);
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Get autocomplete suggestions for SQL queries
   */
  async getAutocompleteSuggestions(query: string): Promise<string[]> {
    const endpoint = this.getProjectEndpointPath('/sql/autocomplete');
    const response = await this.request(endpoint, {
      method: 'GET',
      headers: {
        ...this.headers,
        'Content-Type': 'application/x-www-form-urlencoded',
      },
    });
    return response.json();
  }

  /**
   * Get data from a specific table
   */
  async getTableData(
    tableName: string,
    options?: TableDataOptions
  ): Promise<QueryResult> {
    const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data`);
    const queryParams = new URLSearchParams();
    
    if (options?.limit) queryParams.append('limit', options.limit.toString());
    if (options?.offset) queryParams.append('offset', options.offset.toString());
    if (options?.order) queryParams.append('order', options.order);
    if (options?.filter) queryParams.append('filter', JSON.stringify(options.filter));
    
    const queryString = queryParams.toString();
    const fullEndpoint = queryString ? `${endpoint}?${queryString}` : endpoint;
    
    const response = await this.request(fullEndpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Insert a row into a table
   */
  async insertRow(tableName: string, rowData: Record<string, any>): Promise<any> {
    const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data`);
    const response = await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify(rowData),
    });
    return response.json();
  }

  /**
   * Update a row in a table
   */
  async updateRow(
    tableName: string,
    rowId: string,
    rowData: Record<string, any>
  ): Promise<any> {
    const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data/${rowId}`);
    const response = await this.request(endpoint, {
      method: 'PUT',
      body: JSON.stringify(rowData),
    });
    return response.json();
  }

  /**
   * Delete a row from a table
   */
  async deleteRow(tableName: string, rowId: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data/${rowId}`);
    await this.request(endpoint, {
      method: 'DELETE',
    });
  }

  /**
   * Run database migrations
   */
  async runMigrations(): Promise<{ success: boolean; applied_migrations: string[] }> {
    const endpoint = this.getProjectEndpointPath('/migrations/run');
    const response = await this.request(endpoint, {
      method: 'POST',
    });
    return response.json();
  }

  /**
   * Get applied migrations
   */
  async getAppliedMigrations(): Promise<string[]> {
    const endpoint = this.getProjectEndpointPath('/migrations');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Get migration status
   */
  async getMigrationStatus(): Promise<any> {
    const endpoint = this.getProjectEndpointPath('/migrations/status');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }

  /**
   * Create a table
   */
  async createTable(tableName: string, columns: TableColumn[]): Promise<void> {
    const endpoint = this.getProjectEndpointPath('/migrations/table');
    await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({
        table_name: tableName,
        columns,
      }),
    });
  }

  /**
   * Drop a table
   */
  async dropTable(tableName: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath('/migrations/table');
    await this.request(endpoint, {
      method: 'DELETE',
      body: JSON.stringify({ table_name: tableName }),
    });
  }

  /**
   * Add a column to a table
   */
  async addColumn(
    tableName: string,
    columnName: string,
    columnType: string,
    nullable: boolean = true
  ): Promise<void> {
    const endpoint = this.getProjectEndpointPath('/migrations/column');
    await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({
        table_name: tableName,
        column_name: columnName,
        column_type: columnType,
        nullable,
      }),
    });
  }

  /**
   * Drop a column from a table
   */
  async dropColumn(tableName: string, columnName: string): Promise<void> {
    const endpoint = this.getProjectEndpointPath('/migrations/column');
    await this.request(endpoint, {
      method: 'DELETE',
      body: JSON.stringify({
        table_name: tableName,
        column_name: columnName,
      }),
    });
  }

  /**
   * Create a backup of the database
   */
  async createBackup(name: string, description?: string): Promise<{ backup_id: string }> {
    const endpoint = this.getProjectEndpointPath('/backup/create');
    const response = await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({
        name,
        description,
      }),
    });
    return response.json();
  }

  /**
   * Restore database from backup
   */
  async restoreBackup(backupId: string): Promise<{ success: boolean }> {
    const endpoint = this.getProjectEndpointPath('/backup/restore');
    const response = await this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify({
        backup_id: backupId,
      }),
    });
    return response.json();
  }

  /**
   * List available backups
   */
  async listBackups(): Promise<any[]> {
    const endpoint = this.getProjectEndpointPath('/backup/list');
    const response = await this.request(endpoint, {
      method: 'GET',
    });
    return response.json();
  }
}