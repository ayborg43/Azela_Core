"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.RealtimeClient = exports.FunctionsClient = exports.StorageClient = exports.DatabaseClient = exports.AuthClient = exports.GoSupabase = void 0;
const auth_1 = require("./auth");
const database_1 = require("./database");
const storage_1 = require("./storage");
const functions_1 = require("./functions");
const realtime_1 = require("./realtime");
class GoSupabase {
    constructor(config) {
        this.config = config;
        this.auth = new auth_1.AuthClient(config);
        this.database = new database_1.DatabaseClient(config);
        this.storage = new storage_1.StorageClient(config);
        this.functions = new functions_1.FunctionsClient(config);
        this.realtime = new realtime_1.RealtimeClient(config);
    }
    /**
     * Set the project ID for subsequent requests
     */
    setProjectID(projectID) {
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
    getProjectID() {
        return this.config.projectID;
    }
}
exports.GoSupabase = GoSupabase;
var auth_2 = require("./auth");
Object.defineProperty(exports, "AuthClient", { enumerable: true, get: function () { return auth_2.AuthClient; } });
var database_2 = require("./database");
Object.defineProperty(exports, "DatabaseClient", { enumerable: true, get: function () { return database_2.DatabaseClient; } });
var storage_2 = require("./storage");
Object.defineProperty(exports, "StorageClient", { enumerable: true, get: function () { return storage_2.StorageClient; } });
var functions_2 = require("./functions");
Object.defineProperty(exports, "FunctionsClient", { enumerable: true, get: function () { return functions_2.FunctionsClient; } });
var realtime_2 = require("./realtime");
Object.defineProperty(exports, "RealtimeClient", { enumerable: true, get: function () { return realtime_2.RealtimeClient; } });
//# sourceMappingURL=index.js.map