"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.DatabaseClient = void 0;
const base_1 = require("./base");
class DatabaseClient extends base_1.BaseClient {
    constructor(config) {
        super(config);
    }
    /**
     * Execute a SQL query against the project database
     */
    async executeQuery(sql, params) {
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
    async getTables() {
        const endpoint = this.getProjectEndpointPath('/sql/tables');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get schema for a specific table
     */
    async getTableSchema(tableName) {
        const endpoint = this.getProjectEndpointPath(`/sql/tables/${tableName}`);
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get autocomplete suggestions for SQL queries
     */
    async getAutocompleteSuggestions(query) {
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
    async getTableData(tableName, options) {
        const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data`);
        const queryParams = new URLSearchParams();
        if (options === null || options === void 0 ? void 0 : options.limit)
            queryParams.append('limit', options.limit.toString());
        if (options === null || options === void 0 ? void 0 : options.offset)
            queryParams.append('offset', options.offset.toString());
        if (options === null || options === void 0 ? void 0 : options.order)
            queryParams.append('order', options.order);
        if (options === null || options === void 0 ? void 0 : options.filter)
            queryParams.append('filter', JSON.stringify(options.filter));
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
    async insertRow(tableName, rowData) {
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
    async updateRow(tableName, rowId, rowData) {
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
    async deleteRow(tableName, rowId) {
        const endpoint = this.getProjectEndpointPath(`/tables/${tableName}/data/${rowId}`);
        await this.request(endpoint, {
            method: 'DELETE',
        });
    }
    /**
     * Run database migrations
     */
    async runMigrations() {
        const endpoint = this.getProjectEndpointPath('/migrations/run');
        const response = await this.request(endpoint, {
            method: 'POST',
        });
        return response.json();
    }
    /**
     * Get applied migrations
     */
    async getAppliedMigrations() {
        const endpoint = this.getProjectEndpointPath('/migrations');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Get migration status
     */
    async getMigrationStatus() {
        const endpoint = this.getProjectEndpointPath('/migrations/status');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
    /**
     * Create a table
     */
    async createTable(tableName, columns) {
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
    async dropTable(tableName) {
        const endpoint = this.getProjectEndpointPath('/migrations/table');
        await this.request(endpoint, {
            method: 'DELETE',
            body: JSON.stringify({ table_name: tableName }),
        });
    }
    /**
     * Add a column to a table
     */
    async addColumn(tableName, columnName, columnType, nullable = true) {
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
    async dropColumn(tableName, columnName) {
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
    async createBackup(name, description) {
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
    async restoreBackup(backupId) {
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
    async listBackups() {
        const endpoint = this.getProjectEndpointPath('/backup/list');
        const response = await this.request(endpoint, {
            method: 'GET',
        });
        return response.json();
    }
}
exports.DatabaseClient = DatabaseClient;
//# sourceMappingURL=database.js.map