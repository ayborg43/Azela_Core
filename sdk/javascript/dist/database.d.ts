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
export declare class DatabaseClient extends BaseClient {
    constructor(config: GoSupabaseConfig);
    /**
     * Execute a SQL query against the project database
     */
    executeQuery(sql: string, params?: any[]): Promise<QueryResult>;
    /**
     * Get list of tables in the project database
     */
    getTables(): Promise<string[]>;
    /**
     * Get schema for a specific table
     */
    getTableSchema(tableName: string): Promise<TableSchema>;
    /**
     * Get autocomplete suggestions for SQL queries
     */
    getAutocompleteSuggestions(query: string): Promise<string[]>;
    /**
     * Get data from a specific table
     */
    getTableData(tableName: string, options?: TableDataOptions): Promise<QueryResult>;
    /**
     * Insert a row into a table
     */
    insertRow(tableName: string, rowData: Record<string, any>): Promise<any>;
    /**
     * Update a row in a table
     */
    updateRow(tableName: string, rowId: string, rowData: Record<string, any>): Promise<any>;
    /**
     * Delete a row from a table
     */
    deleteRow(tableName: string, rowId: string): Promise<void>;
    /**
     * Run database migrations
     */
    runMigrations(): Promise<{
        success: boolean;
        applied_migrations: string[];
    }>;
    /**
     * Get applied migrations
     */
    getAppliedMigrations(): Promise<string[]>;
    /**
     * Get migration status
     */
    getMigrationStatus(): Promise<any>;
    /**
     * Create a table
     */
    createTable(tableName: string, columns: TableColumn[]): Promise<void>;
    /**
     * Drop a table
     */
    dropTable(tableName: string): Promise<void>;
    /**
     * Add a column to a table
     */
    addColumn(tableName: string, columnName: string, columnType: string, nullable?: boolean): Promise<void>;
    /**
     * Drop a column from a table
     */
    dropColumn(tableName: string, columnName: string): Promise<void>;
    /**
     * Create a backup of the database
     */
    createBackup(name: string, description?: string): Promise<{
        backup_id: string;
    }>;
    /**
     * Restore database from backup
     */
    restoreBackup(backupId: string): Promise<{
        success: boolean;
    }>;
    /**
     * List available backups
     */
    listBackups(): Promise<any[]>;
}
//# sourceMappingURL=database.d.ts.map