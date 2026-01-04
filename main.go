package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"gospabase/internal/database"
	"gospabase/internal/middleware"
	"gospabase/internal/monitoring"
	"gospabase/internal/ratelimit"
	"gospabase/internal/rls"
	"gospabase/internal/routes"
	"gospabase/internal/security"
	"gospabase/internal/storage"
)

func main() {
	// Initialize database connection
	if err := database.InitDB(); err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer database.CloseDB()

	// Run database migrations
	if err := database.RunMigrations(); err != nil {
		log.Fatal("Failed to run migrations:", err)
	}

	// Initialize storage service
	storageConfig := &storage.StorageConfig{
		Endpoint:        getEnv("STORAGE_ENDPOINT", "localhost:9000"),
		AccessKeyID:     getEnv("STORAGE_ACCESS_KEY", "minioadmin"),
		SecretAccessKey: getEnv("STORAGE_SECRET_KEY", "minioadmin"),
		UseSSL:          false,
		Region:          getEnv("STORAGE_REGION", "us-east-1"),
	}

	storageService, err := storage.NewStorageService(storageConfig)
	if err != nil {
		fmt.Printf("Warning: Failed to initialize storage service: %v\n", err)
		fmt.Println("Storage features will be unavailable.")
	} else {
		// Create storage tables only if service is initialized
		if err := storageService.CreateStorageTables(); err != nil {
			fmt.Printf("Warning: Failed to create storage tables: %v\n", err)
		}
	}

	// Initialize security service
	securityService := security.NewSecurityService(database.DB)

	// Initialize monitoring service
	monitoringService := monitoring.NewMetricsService(database.DB)

	// Initialize RLS (Row Level Security) system
	rlsManager := rls.NewRLSManager(database.DB)
	if err := rlsManager.InitializeDefaultRLSPolicies(); err != nil {
		fmt.Printf("Warning: Failed to initialize RLS policies: %v\n", err)
	}

	// Initialize rate limiter (using memory-based for now, but could use Redis in production)
	rateLimiter := ratelimit.NewMemoryRateLimiter(rate.Limit(100), 200) // 100 req/sec, 200 burst

	// Update monitoring metrics periodically
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			monitoringService.UpdateActiveUsers()
			monitoringService.UpdateActiveProjects()
		}
	}()

	// Use security service for any initialization if needed
	_ = securityService

	r := gin.Default()

	// Add CORS middleware
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowCredentials = true
	config.AllowHeaders = append(config.AllowHeaders, "Authorization")
	r.Use(cors.New(config))

	// Add security middleware
	securityMiddleware := middleware.NewSecurityMiddleware(rateLimiter, database.DB)
	r.Use(securityMiddleware.SecurityHeadersMiddleware())
	r.Use(securityMiddleware.RequestValidationMiddleware())
	r.Use(securityMiddleware.AuditLogMiddleware())

	// Serve static files for the admin interface
	r.Static("/css", "./web/css")
	r.Static("/js", "./web/js")
	r.Static("/images", "./web/images")

	// Serve the admin interface
	r.GET("/admin", func(c *gin.Context) {
		c.File("./web/index.html")
	})

	// Serve the login page
	r.GET("/login", func(c *gin.Context) {
		c.File("./web/login.html")
	})

	// Serve the admin interface at root as well
	r.GET("/", func(c *gin.Context) {
		c.File("./web/index.html")
	})

	// Setup API routes
	routes.SetupRoutes(r, storageService)

	fmt.Println("GoSupabase server starting on :8081")
	fmt.Println("Admin interface available at: http://localhost:8081/admin")
	fmt.Println("Login page available at: http://localhost:8081/login")
	log.Fatal(r.Run(":8081"))
}

// getEnv retrieves environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}