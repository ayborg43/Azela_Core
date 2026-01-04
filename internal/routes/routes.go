package routes

import (
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"gospabase/internal/backup"
	"gospabase/internal/database"
	"gospabase/internal/dbfunctions"
	"gospabase/internal/functions"
	"gospabase/internal/handlers"
	"gospabase/internal/middleware"
	"gospabase/internal/migrations"
	"gospabase/internal/monitoring"
	"gospabase/internal/pooling"
	"gospabase/internal/realtime"
	"gospabase/internal/restapi"
	"gospabase/internal/storage"
)

// SetupRoutes configures all API routes
func SetupRoutes(r *gin.Engine, storageService *storage.StorageService) {
	// API version 1 group
	v1 := r.Group("/api/v1")
	{
		// SQL Editor routes (project-scoped)
		sqlEditorHandler := handlers.NewSQLEditorHandler()
		projectAuthMiddleware := middleware.NewProjectAuthMiddleware()
		v1.POST("/projects/:project_id/sql/execute", projectAuthMiddleware.RequireProjectAuth, sqlEditorHandler.ExecuteProjectQuery)
		v1.GET("/projects/:project_id/sql/tables", projectAuthMiddleware.RequireProjectAuth, sqlEditorHandler.GetProjectTables)
		v1.GET("/projects/:project_id/sql/tables/:table_name", projectAuthMiddleware.RequireProjectAuth, sqlEditorHandler.GetProjectTableSchema)
		v1.GET("/projects/:project_id/sql/autocomplete", projectAuthMiddleware.RequireProjectAuth, sqlEditorHandler.GetProjectAutocompleteSuggestions)

		// Table Editor routes (project-scoped)
		tableEditorHandler := handlers.NewTableEditorHandler()
		projectAuthMiddleware = middleware.NewProjectAuthMiddleware()
		v1.GET("/projects/:project_id/tables/:table_name/data", projectAuthMiddleware.RequireProjectAuth, tableEditorHandler.GetProjectTableData)
		v1.POST("/projects/:project_id/tables/:table_name/data", projectAuthMiddleware.RequireProjectAuth, tableEditorHandler.InsertProjectRow)
		v1.PUT("/projects/:project_id/tables/:table_name/data/:row_id", projectAuthMiddleware.RequireProjectAuth, tableEditorHandler.UpdateProjectRow)
		v1.DELETE("/projects/:project_id/tables/:table_name/data/:row_id", projectAuthMiddleware.RequireProjectAuth, tableEditorHandler.DeleteProjectRow)


		// Authentication routes
		authHandler := handlers.NewAuthHandler()
		authMiddleware := middleware.NewAuthMiddleware()
		v1.POST("/auth/register", authHandler.Register)
		v1.POST("/auth/login", authHandler.Login)
		v1.POST("/auth/confirm-email", authHandler.ConfirmEmail)
		v1.POST("/auth/forgot-password", authHandler.SendPasswordReset)
		v1.POST("/auth/reset-password", authHandler.ResetPassword)
		v1.PUT("/auth/change-password", authMiddleware.RequireAuth, authHandler.ChangePassword)
		v1.GET("/auth/profile", authMiddleware.RequireAuth, authHandler.GetUserProfile)
		v1.POST("/auth/otp/generate", authHandler.GenerateOTP)
		v1.POST("/auth/otp/verify", authHandler.VerifyOTP)

		// OAuth routes
		oauthHandler := handlers.NewOAuthHandler()
		v1.GET("/auth/oauth/google", oauthHandler.GoogleAuth)
		v1.GET("/auth/oauth/github", oauthHandler.GithubAuth)
		v1.GET("/auth/oauth/callback/:provider", oauthHandler.OAuthCallback)

		// MFA routes
		mfaHandler := handlers.NewMFAHandler()
		authMiddleware = middleware.NewAuthMiddleware()
		v1.POST("/auth/mfa/totp/enable", authMiddleware.RequireAuth, mfaHandler.EnableTOTP)
		v1.POST("/auth/mfa/totp/verify", authMiddleware.RequireAuth, mfaHandler.VerifyTOTP)
		v1.POST("/auth/mfa/totp/disable", authMiddleware.RequireAuth, mfaHandler.DisableTOTP)
		v1.POST("/auth/mfa/sms/enable", authMiddleware.RequireAuth, mfaHandler.EnableSMS)
		v1.POST("/auth/mfa/sms/verify", authMiddleware.RequireAuth, mfaHandler.VerifySMS)
		v1.GET("/auth/mfa/info", authMiddleware.RequireAuth, mfaHandler.GetUserMFAInfo)
		v1.POST("/auth/password/strength", mfaHandler.CheckPasswordStrength)

		// Functions routes (project-scoped)
		functionsHandler := handlers.NewFunctionsHandler()
		projectAuthMiddleware = middleware.NewProjectAuthMiddleware()
		v1.POST("/projects/:project_id/functions", projectAuthMiddleware.RequireProjectAuth, functionsHandler.CreateProjectFunction)
		v1.GET("/projects/:project_id/functions/:slug", projectAuthMiddleware.RequireProjectAuth, functionsHandler.GetProjectFunction)
		v1.PUT("/projects/:project_id/functions/:slug", projectAuthMiddleware.RequireProjectAuth, functionsHandler.UpdateProjectFunction)
		v1.DELETE("/projects/:project_id/functions/:slug", projectAuthMiddleware.RequireProjectAuth, functionsHandler.DeleteProjectFunction)
		v1.GET("/projects/:project_id/functions", projectAuthMiddleware.RequireProjectAuth, functionsHandler.ListProjectFunctions)
		v1.POST("/projects/:project_id/functions/:slug/invoke", projectAuthMiddleware.RequireProjectAuth, functionsHandler.ExecuteProjectFunction)

		// Function Secrets API routes (project-scoped)
		secretManager := functions.NewFunctionSecretManager(database.DB)
		secretsHandler := handlers.NewSecretsHandler(secretManager)
		secretProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.POST("/projects/:project_id/functions/:function_id/secrets", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.CreateFunctionSecret)
		v1.GET("/projects/:project_id/functions/:function_id/secrets", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.GetFunctionSecrets)
		v1.GET("/projects/:project_id/functions/:function_id/secrets/:secret_name", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.GetFunctionSecretByName)
		v1.PUT("/projects/:project_id/functions/:function_id/secrets/:secret_name", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.UpdateFunctionSecret)
		v1.DELETE("/projects/:project_id/functions/:function_id/secrets/:secret_name", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.DeleteFunctionSecret)
		v1.GET("/projects/:project_id/functions/:function_id/secrets/:secret_name/value", secretProjectAuthMiddleware.RequireProjectAuth, secretsHandler.GetFunctionSecretValueByName)

		// Storage routes (project-scoped)
		storageHandler := handlers.NewStorageHandler(storageService)
		projectAuthMiddleware = middleware.NewProjectAuthMiddleware()
		v1.POST("/projects/:project_id/storage/buckets", projectAuthMiddleware.RequireProjectAuth, storageHandler.CreateProjectBucket)
		v1.GET("/projects/:project_id/storage/buckets/:bucket_name", projectAuthMiddleware.RequireProjectAuth, storageHandler.GetProjectBucket)
		v1.GET("/projects/:project_id/storage/buckets", projectAuthMiddleware.RequireProjectAuth, storageHandler.ListProjectBuckets)
		v1.DELETE("/projects/:project_id/storage/buckets/:bucket_name", projectAuthMiddleware.RequireProjectAuth, storageHandler.DeleteProjectBucket)
		v1.POST("/projects/:project_id/storage/buckets/:bucket_name/files", projectAuthMiddleware.RequireProjectAuth, storageHandler.UploadProjectFile)
		v1.GET("/projects/:project_id/storage/buckets/:bucket_name/files/:file_path", projectAuthMiddleware.RequireProjectAuth, storageHandler.GetProjectFile)
		v1.DELETE("/projects/:project_id/storage/buckets/:bucket_name/files/:file_path", projectAuthMiddleware.RequireProjectAuth, storageHandler.DeleteProjectFile)
		v1.GET("/projects/:project_id/storage/buckets/:bucket_name/files", projectAuthMiddleware.RequireProjectAuth, storageHandler.ListProjectFiles)
		v1.POST("/projects/:project_id/storage/buckets/:bucket_name/files/:file_path/presigned", projectAuthMiddleware.RequireProjectAuth, storageHandler.GetProjectPresignedURL)

		// Image transformation routes (project-scoped)
		imageTransformService := storage.NewImageTransformService()
		imageTransformHandler := handlers.NewImageTransformHandler(imageTransformService, storageService)
		v1.GET("/projects/:project_id/storage/buckets/:bucket_name/files/:file_path/transform", projectAuthMiddleware.RequireProjectAuth, imageTransformHandler.TransformImageFromStorage)
		v1.POST("/projects/:project_id/transform-url", projectAuthMiddleware.RequireProjectAuth, imageTransformHandler.TransformImageFromURL)
		v1.GET("/projects/:project_id/storage/buckets/:bucket_name/files/:file_path/metadata", projectAuthMiddleware.RequireProjectAuth, imageTransformHandler.GetImageMetadata)

		// Security routes (project-scoped)
		securityHandler := handlers.NewSecurityHandler(database.DB)
		securityProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()
		v1.POST("/projects/:project_id/api-keys", securityProjectAuthMiddleware.RequireProjectAuth, securityHandler.CreateAPIKey)
		v1.GET("/projects/:project_id/api-keys", securityProjectAuthMiddleware.RequireProjectAuth, securityHandler.ListProjectAPIKeys)
		v1.DELETE("/api-keys/:key_id", securityProjectAuthMiddleware.RequireProjectAuth, securityHandler.DeleteAPIKey)
		v1.PUT("/api-keys/:key_id/rotate", securityProjectAuthMiddleware.RequireProjectAuth, securityHandler.RotateAPIKey)
		v1.GET("/api-keys/:key_id/stats", securityProjectAuthMiddleware.RequireProjectAuth, securityHandler.GetAPIKeyStats)

		// Billing routes (project-scoped)
		billingHandler := handlers.NewBillingHandler()
		v1.GET("/projects/:project_id/billing/subscription", projectAuthMiddleware.RequireProjectAuth, billingHandler.GetSubscription)
		v1.POST("/projects/:project_id/billing/subscription", projectAuthMiddleware.RequireProjectAuth, billingHandler.CreateSubscription)
		v1.PUT("/projects/:project_id/billing/subscription", projectAuthMiddleware.RequireProjectAuth, billingHandler.UpdateSubscription)
		v1.DELETE("/projects/:project_id/billing/subscription", projectAuthMiddleware.RequireProjectAuth, billingHandler.CancelSubscription)
		v1.GET("/projects/:project_id/billing/invoices", projectAuthMiddleware.RequireProjectAuth, billingHandler.GetProjectInvoices)
		v1.GET("/projects/:project_id/billing/usage", projectAuthMiddleware.RequireProjectAuth, billingHandler.GetUsageStats)
		v1.GET("/projects/:project_id/billing/limits", projectAuthMiddleware.RequireProjectAuth, billingHandler.GetSubscriptionLimits)
		v1.GET("/billing/tiers/:tier_id", billingHandler.GetSubscriptionTier) // This one doesn't need project auth

		// Monitoring and Health routes
		healthHandler := handlers.NewHealthCheckHandler(database.DB)
		v1.GET("/health", healthHandler.HealthCheck)
		v1.GET("/live", healthHandler.Liveness)
		v1.GET("/ready", healthHandler.Readiness)

		// Metrics endpoint (serves Prometheus metrics)
		metricsHandler := handlers.NewMetricsHandler(monitoring.NewMetricsService(database.DB))
		v1.GET("/metrics", metricsHandler.Metrics)

		// Project routes
		projectHandler := handlers.NewProjectHandler()
		authMiddleware = middleware.NewAuthMiddleware()
		v1.POST("/projects", authMiddleware.RequireAuth, projectHandler.CreateProject)
		v1.GET("/projects", authMiddleware.RequireAuth, projectHandler.GetProjects)
		v1.GET("/projects/:project_id", authMiddleware.RequireAuth, projectHandler.GetProject)
		v1.PUT("/projects/:project_id", authMiddleware.RequireAuth, projectHandler.UpdateProject)
		v1.DELETE("/projects/:project_id", authMiddleware.RequireAuth, projectHandler.DeleteProject)
		v1.POST("/projects/:project_id/members", authMiddleware.RequireAuth, projectHandler.AddProjectMember)
		v1.DELETE("/projects/:project_id/members/:user_id", authMiddleware.RequireAuth, projectHandler.RemoveProjectMember)
		v1.GET("/projects/:project_id/members", authMiddleware.RequireAuth, projectHandler.GetProjectMembers)

		// Realtime routes (project-scoped)
		realtimeHub := realtime.NewHub()
		realtimeHandler := handlers.NewRealtimeHandler(realtimeHub)
		realtimeProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		// Start the realtime hub in a goroutine
		go realtimeHub.Run()

		v1.GET("/projects/:project_id/realtime/ws", realtimeProjectAuthMiddleware.RequireProjectAuth, realtimeHandler.WebSocketEndpoint)
		v1.POST("/projects/:project_id/realtime/broadcast", realtimeProjectAuthMiddleware.RequireProjectAuth, realtimeHandler.BroadcastProjectMessage)
		v1.GET("/projects/:project_id/realtime/presence/:topic", realtimeProjectAuthMiddleware.RequireProjectAuth, realtimeHandler.GetProjectPresence)
		v1.POST("/projects/:project_id/realtime/subscribe", realtimeProjectAuthMiddleware.RequireProjectAuth, realtimeHandler.SubscribeToProjectTopic)
		v1.POST("/projects/:project_id/realtime/db/listen/:table_name", realtimeProjectAuthMiddleware.RequireProjectAuth, realtimeHandler.ListenForProjectDBChanges)

		// Database Functions API routes (project-scoped)
		dbFunctionExecutor := dbfunctions.NewDBFunctionExecutor(database.DB)
		dbFunctionHandler := dbfunctions.NewDBFunctionHandler(dbFunctionExecutor)
		dbFunctionProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.POST("/projects/:project_id/db/functions/:function_name", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.ExecuteFunction)
		v1.GET("/projects/:project_id/db/functions", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.ListFunctions)
		v1.GET("/projects/:project_id/db/functions/:function_name", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.GetFunctionInfo)
		v1.POST("/projects/:project_id/db/functions/:function_name/invoke", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.ExecuteFunctionByName)
		v1.POST("/projects/:project_id/db/functions", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.CreateFunction)
		v1.DELETE("/projects/:project_id/db/functions/:function_name", dbFunctionProjectAuthMiddleware.RequireProjectAuth, dbFunctionHandler.DropFunction)

		// Database Schema Migration API routes (project-scoped)
		migrationManager := migrations.NewMigrationManager(database.DB)
		migrationHandler := migrations.NewMigrationHandler(migrationManager)
		migrationProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.POST("/projects/:project_id/migrations/run", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.RunMigrations)
		v1.GET("/projects/:project_id/migrations", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.GetAppliedMigrations)
		v1.GET("/projects/:project_id/migrations/status", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.GetMigrationStatus)
		v1.POST("/projects/:project_id/migrations/schema-change", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.CreateSchemaChange)
		v1.POST("/projects/:project_id/migrations/table", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.CreateTable)
		v1.DELETE("/projects/:project_id/migrations/table", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.DropTable)
		v1.POST("/projects/:project_id/migrations/column", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.AddColumn)
		v1.DELETE("/projects/:project_id/migrations/column", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.DropColumn)
		v1.PUT("/projects/:project_id/migrations/table/rename", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.RenameTable)
		v1.POST("/projects/:project_id/migrations/index", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.AddIndex)
		v1.POST("/projects/:project_id/migrations/generate", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.GenerateMigration)
		v1.POST("/projects/:project_id/migrations/rollback/:migration_name", migrationProjectAuthMiddleware.RequireProjectAuth, migrationHandler.RollbackMigration)

		// Database Backup/Restore API routes (project-scoped)
		backupManager := backup.NewBackupManager(database.DB, nil)
		backupHandler := backup.NewBackupHandler(backupManager)
		backupProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.POST("/projects/:project_id/backup/create", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.CreateBackup)
		v1.POST("/projects/:project_id/backup/restore", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.RestoreBackup)
		v1.GET("/projects/:project_id/backup/list", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.ListBackups)
		v1.GET("/projects/:project_id/backup/:backup_id", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.GetBackup)
		v1.DELETE("/projects/:project_id/backup/:backup_id", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.DeleteBackup)
		v1.POST("/projects/:project_id/backup/cleanup", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.CleanupOldBackups)
		v1.GET("/projects/:project_id/backup/:backup_id/status", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.GetBackupStatus)
		v1.POST("/projects/:project_id/backup/pitr/setup", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.SetupPITR)
		v1.POST("/projects/:project_id/backup/pitr/restore", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.RestoreToPointInTime)
		v1.POST("/projects/:project_id/backup/pitr/wal", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.CreateWALBackup)
		v1.POST("/projects/:project_id/backup/pitr/wal/list", backupProjectAuthMiddleware.RequireProjectAuth, backupHandler.GetWALFiles)

		// Database Connection Pooling API routes (project-scoped)
		poolManager := pooling.NewConnectionPoolManager(&pooling.ConnectionPoolConfig{
			Host:                getEnv("DB_HOST", "localhost"),
			Port:                getEnv("DB_PORT", "5432"),
			User:                getEnv("DB_USER", "postgres"),
			Password:            getEnv("DB_PASSWORD", "postgres"),
			Database:            getEnv("DB_NAME", "gospabase"),
			SSLMode:             getEnv("DB_SSLMODE", "disable"),
			MaxConns:            20,
			MinConns:            5,
			MaxConnLifetime:     30 * time.Minute,
			MaxConnIdleTime:     10 * time.Minute,
			HealthCheckPeriod:   1 * time.Minute,
		})
		poolHandler := pooling.NewPoolHandler(poolManager)
		poolProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.GET("/projects/:project_id/db/pool/stats", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.GetPoolStats)
		v1.GET("/projects/:project_id/db/pool/config", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.GetPoolConfiguration)
		v1.POST("/projects/:project_id/db/pool/config", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.UpdatePoolConfiguration)
		v1.POST("/projects/:project_id/db/pool/resize", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.ResizePool)
		v1.GET("/projects/:project_id/db/pool/health", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.HealthCheck)
		v1.GET("/projects/:project_id/db/pool/utilization", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.GetPoolUtilization)
		v1.GET("/projects/:project_id/db/pool/detailed-stats", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.GetDetailedPoolStats)
		v1.POST("/projects/:project_id/db/pool/initialize", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.InitializePool)
		v1.POST("/projects/:project_id/db/pool/close", poolProjectAuthMiddleware.RequireProjectAuth, poolHandler.ClosePool)

		// Function Versioning API routes (project-scoped)
		versionManager := functions.NewVersionManager(database.DB)
		versionHandler := handlers.NewVersionHandler(versionManager)
		versionProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.POST("/projects/:project_id/functions/:function_id/versions", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.CreateFunctionVersion)
		v1.GET("/projects/:project_id/functions/:function_id/versions", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetFunctionVersions)
		v1.GET("/projects/:project_id/functions/:function_id/versions/:version", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetFunctionByVersion)
		v1.POST("/projects/:project_id/functions/:function_id/versions/activate/:version_id", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.ActivateVersion)
		v1.POST("/projects/:project_id/functions/:function_id/versions/deploy", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.DeployVersion)
		v1.POST("/projects/:project_id/functions/:function_id/versions/rollback", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.RollbackVersion)
		v1.GET("/projects/:project_id/functions/:function_id/versions/active", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetActiveVersion)
		v1.GET("/projects/:project_id/functions/:function_id/deployments/active", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetActiveDeployment)
		v1.GET("/projects/:project_id/functions/versions/:version_id/deployments", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetDeploymentsByVersion)
		v1.GET("/projects/:project_id/functions/deployments/environment/:environment", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.GetDeploymentsByEnvironment)
		v1.POST("/projects/:project_id/functions/:function_id/versions/from-current", versionProjectAuthMiddleware.RequireProjectAuth, versionHandler.CreateVersionFromCurrent)

		// User Profile Management API routes (project-scoped)
		profileHandler := handlers.NewProfileHandler()
		profileProjectAuthMiddleware := middleware.NewProjectAuthMiddleware()

		v1.GET("/projects/:project_id/profile", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.GetProfile)
		v1.PUT("/projects/:project_id/profile", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.UpdateProfile)
		v1.POST("/projects/:project_id/profile/custom-attributes", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.AddCustomAttribute)
		v1.DELETE("/projects/:project_id/profile/custom-attributes", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.RemoveCustomAttribute)
		v1.GET("/projects/:project_id/profile/custom-attributes/:key", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.GetCustomAttribute)
		v1.GET("/projects/:project_id/profile/custom-attributes", profileProjectAuthMiddleware.RequireProjectAuth, profileHandler.GetAllCustomAttributes)

		// Auto-generated REST API routes for database tables
		restAPIHandler := restapi.NewRestAPIHandler(database.DB)
		restAPIHandler.RegisterRoutes(r)
	}
}

// getEnv retrieves environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}