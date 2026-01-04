package functions

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/robfig/cron/v3"
)

// CronJob represents a scheduled function execution
type CronJob struct {
	ID           uuid.UUID  `json:"id"`
	FunctionID   uuid.UUID  `json:"function_id"`
	FunctionName string     `json:"function_name"`
	CronExpr     string     `json:"cron_expr"` // Cron expression (e.g., "0 0 * * *")
	Name         string     `json:"name"`      // Human-readable name for the job
	Enabled      bool       `json:"enabled"`   // Whether the job is active
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Description  string     `json:"description"`
	LastRunAt    *time.Time `json:"last_run_at,omitempty"` // When the job was last executed
	NextRunAt    *time.Time `json:"next_run_at,omitempty"` // When the job is scheduled to run next
	Args         string     `json:"args,omitempty"`        // JSON string of arguments to pass to the function
}

// CronJobExecution represents a single execution of a cron job
type CronJobExecution struct {
	ID         uuid.UUID `json:"id"`
	JobID      uuid.UUID `json:"job_id"`
	FunctionID uuid.UUID `json:"function_id"`
	ExecutedAt time.Time `json:"executed_at"`
	Status     string    `json:"status"` // success, error, timeout
	Error      string    `json:"error,omitempty"`
	DurationMs int64     `json:"duration_ms"`
}

// CronService manages scheduled function execution
type CronService struct {
	dbPool           *pgxpool.Pool
	functionsService *FunctionService
	cronScheduler    *cron.Cron
	jobsMutex        sync.RWMutex
	activeJobs       map[cron.EntryID]uuid.UUID // Maps cron entry ID to job UUID
	jobEntries       map[uuid.UUID]cron.EntryID // Maps job UUID to cron entry ID
}

// NewCronService creates a new cron service
func NewCronService(dbPool *pgxpool.Pool, functionsService *FunctionService) *CronService {
	// Use cron.New with a custom logger to suppress cron library logs
	cronScheduler := cron.New(cron.WithChain(
		cron.Recover(cron.DefaultLogger), // Recover from panics
	))

	service := &CronService{
		dbPool:           dbPool,
		functionsService: functionsService,
		cronScheduler:    cronScheduler,
		activeJobs:       make(map[cron.EntryID]uuid.UUID),
		jobEntries:       make(map[uuid.UUID]cron.EntryID),
	}

	return service
}

// Start starts the cron scheduler
func (cs *CronService) Start() {
	cs.cronScheduler.Start()
	log.Println("Cron scheduler started")
}

// Stop stops the cron scheduler
func (cs *CronService) Stop() {
	if cs.cronScheduler != nil {
		cs.cronScheduler.Stop()
		log.Println("Cron scheduler stopped")
	}
}

// CreateCronJob creates a new scheduled job
func (cs *CronService) CreateCronJob(functionID uuid.UUID, name, cronExpr, description, args string) (*CronJob, error) {
	jobID := uuid.New()

	// Validate that the function exists
	functionExists, err := cs.validateFunctionExists(functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate function: %v", err)
	}
	if !functionExists {
		return nil, fmt.Errorf("function with ID %s does not exist", functionID.String())
	}

	// Validate cron expression
	_, err = cron.ParseStandard(cronExpr)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %v", err)
	}

	// Get function name
	functionName, err := cs.getFunctionName(functionID)
	if err != nil {
		log.Printf("Warning: failed to get function name: %v", err)
		functionName = functionID.String() // Use ID as fallback
	}

	// Create the job record in the database
	query := `
		INSERT INTO cron_jobs (
			id, function_id, function_name, cron_expr, name, 
			enabled, description, args
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, function_id, function_name, cron_expr, name, 
		          enabled, created_at, updated_at, description, last_run_at, next_run_at, args
	`

	var job CronJob
	err = cs.dbPool.QueryRow(context.Background(), query,
		jobID, functionID, functionName, cronExpr, name,
		true, description, args).Scan(
		&job.ID, &job.FunctionID, &job.FunctionName,
		&job.CronExpr, &job.Name, &job.Enabled,
		&job.CreatedAt, &job.UpdatedAt, &job.Description,
		&job.LastRunAt, &job.NextRunAt, &job.Args,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create cron job record: %v", err)
	}

	// Schedule the job if it's enabled
	if job.Enabled {
		err = cs.scheduleJob(&job)
		if err != nil {
			// Rollback the database insertion if scheduling fails
			cs.deleteJobFromDB(jobID)
			return nil, fmt.Errorf("failed to schedule cron job: %v", err)
		}
	}

	return &job, nil
}

// GetCronJob retrieves a specific cron job
func (cs *CronService) GetCronJob(jobID uuid.UUID) (*CronJob, error) {
	query := `
		SELECT id, function_id, function_name, cron_expr, name, 
		       enabled, created_at, updated_at, description, last_run_at, next_run_at, args
		FROM cron_jobs
		WHERE id = $1
	`

	var job CronJob
	err := cs.dbPool.QueryRow(context.Background(), query, jobID).Scan(
		&job.ID, &job.FunctionID, &job.FunctionName,
		&job.CronExpr, &job.Name, &job.Enabled,
		&job.CreatedAt, &job.UpdatedAt, &job.Description,
		&job.LastRunAt, &job.NextRunAt, &job.Args,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("cron job not found")
		}
		return nil, fmt.Errorf("failed to get cron job: %v", err)
	}

	return &job, nil
}

// GetCronJobs retrieves all cron jobs for a function
func (cs *CronService) GetCronJobs(functionID uuid.UUID) ([]*CronJob, error) {
	query := `
		SELECT id, function_id, function_name, cron_expr, name, 
		       enabled, created_at, updated_at, description, last_run_at, next_run_at, args
		FROM cron_jobs
		WHERE function_id = $1
		ORDER BY created_at DESC
	`

	rows, err := cs.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query cron jobs: %v", err)
	}
	defer rows.Close()

	var jobs []*CronJob
	for rows.Next() {
		var job CronJob
		err := rows.Scan(
			&job.ID, &job.FunctionID, &job.FunctionName,
			&job.CronExpr, &job.Name, &job.Enabled,
			&job.CreatedAt, &job.UpdatedAt, &job.Description,
			&job.LastRunAt, &job.NextRunAt, &job.Args,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan cron job: %v", err)
		}
		jobs = append(jobs, &job)
	}

	return jobs, nil
}

// GetAllCronJobs retrieves all cron jobs
func (cs *CronService) GetAllCronJobs() ([]*CronJob, error) {
	query := `
		SELECT id, function_id, function_name, cron_expr, name, 
		       enabled, created_at, updated_at, description, last_run_at, next_run_at, args
		FROM cron_jobs
		ORDER BY created_at DESC
	`

	rows, err := cs.dbPool.Query(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("failed to query cron jobs: %v", err)
	}
	defer rows.Close()

	var jobs []*CronJob
	for rows.Next() {
		var job CronJob
		err := rows.Scan(
			&job.ID, &job.FunctionID, &job.FunctionName,
			&job.CronExpr, &job.Name, &job.Enabled,
			&job.CreatedAt, &job.UpdatedAt, &job.Description,
			&job.LastRunAt, &job.NextRunAt, &job.Args,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan cron job: %v", err)
		}
		jobs = append(jobs, &job)
	}

	return jobs, nil
}

// UpdateCronJob updates a cron job
func (cs *CronService) UpdateCronJob(jobID uuid.UUID, name, cronExpr, description, args string) error {
	// Validate cron expression if provided
	if cronExpr != "" {
		_, err := cron.ParseStandard(cronExpr)
		if err != nil {
			return fmt.Errorf("invalid cron expression: %v", err)
		}
	}

	// Get current job to check if it's enabled and needs rescheduling
	currentJob, err := cs.GetCronJob(jobID)
	if err != nil {
		return fmt.Errorf("failed to get current job: %v", err)
	}

	query := `
		UPDATE cron_jobs
		SET name = $1, cron_expr = $2, description = $3, args = $4, updated_at = CURRENT_TIMESTAMP
		WHERE id = $5
	`

	_, err = cs.dbPool.Exec(context.Background(), query, name, cronExpr, description, args, jobID)
	if err != nil {
		return fmt.Errorf("failed to update cron job: %v", err)
	}

	// If the job was scheduled and the cron expression changed, reschedule it
	if currentJob.Enabled && cronExpr != "" && cronExpr != currentJob.CronExpr {
		cs.UnscheduleJob(jobID)
		updatedJob, err := cs.GetCronJob(jobID)
		if err == nil {
			cs.scheduleJob(updatedJob)
		}
	}

	return nil
}

// EnableCronJob enables a cron job
func (cs *CronService) EnableCronJob(jobID uuid.UUID) error {
	job, err := cs.GetCronJob(jobID)
	if err != nil {
		return fmt.Errorf("failed to get cron job: %v", err)
	}

	// Update the database
	query := `UPDATE cron_jobs SET enabled = true, updated_at = CURRENT_TIMESTAMP WHERE id = $1`
	_, err = cs.dbPool.Exec(context.Background(), query, jobID)
	if err != nil {
		return fmt.Errorf("failed to enable cron job: %v", err)
	}

	// Schedule the job if it's not already scheduled
	cs.jobsMutex.RLock()
	_, alreadyScheduled := cs.jobEntries[jobID]
	cs.jobsMutex.RUnlock()

	if !alreadyScheduled {
		err = cs.scheduleJob(job)
		if err != nil {
			return fmt.Errorf("failed to schedule enabled cron job: %v", err)
		}
	}

	return nil
}

// DisableCronJob disables a cron job
func (cs *CronService) DisableCronJob(jobID uuid.UUID) error {
	// Update the database
	query := `UPDATE cron_jobs SET enabled = false, updated_at = CURRENT_TIMESTAMP WHERE id = $1`
	_, err := cs.dbPool.Exec(context.Background(), query, jobID)
	if err != nil {
		return fmt.Errorf("failed to disable cron job: %v", err)
	}

	// Unschedule the job
	cs.UnscheduleJob(jobID)

	return nil
}

// DeleteCronJob deletes a cron job
func (cs *CronService) DeleteCronJob(jobID uuid.UUID) error {
	// Unschedule the job first
	cs.UnscheduleJob(jobID)

	// Delete from database
	query := `DELETE FROM cron_jobs WHERE id = $1`
	_, err := cs.dbPool.Exec(context.Background(), query, jobID)
	if err != nil {
		return fmt.Errorf("failed to delete cron job: %v", err)
	}

	return nil
}

// scheduleJob schedules a cron job for execution
func (cs *CronService) scheduleJob(job *CronJob) error {
	cs.jobsMutex.Lock()
	defer cs.jobsMutex.Unlock()

	// Create a function that will execute the job
	jobFunc := cs.createJobFunction(job)

	// Add the job to the scheduler
	entryID, err := cs.cronScheduler.AddFunc(job.CronExpr, jobFunc)
	if err != nil {
		return fmt.Errorf("failed to add cron job to scheduler: %v", err)
	}

	// Store the mapping between job ID and entry ID
	cs.activeJobs[entryID] = job.ID
	cs.jobEntries[job.ID] = entryID

	// Update the next run time in the database
	nextRun := cs.cronScheduler.Entry(entryID).Next
	if !nextRun.IsZero() {
		updateQuery := `UPDATE cron_jobs SET next_run_at = $1 WHERE id = $2`
		_, err := cs.dbPool.Exec(context.Background(), updateQuery, nextRun, job.ID)
		if err != nil {
			log.Printf("Warning: failed to update next run time for job %s: %v", job.ID, err)
		}
	}

	log.Printf("Scheduled cron job %s with expression %s", job.ID, job.CronExpr)
	return nil
}

// UnscheduleJob removes a job from the scheduler
func (cs *CronService) UnscheduleJob(jobID uuid.UUID) {
	cs.jobsMutex.Lock()
	defer cs.jobsMutex.Unlock()

	if entryID, exists := cs.jobEntries[jobID]; exists {
		cs.cronScheduler.Remove(entryID)
		delete(cs.activeJobs, entryID)
		delete(cs.jobEntries, jobID)
		log.Printf("Unscheduled cron job %s", jobID)
	}
}

// createJobFunction creates a function that executes the cron job
func (cs *CronService) createJobFunction(job *CronJob) func() {
	return func() {
		startTime := time.Now()

		// Record execution start
		executionID := uuid.New()
		execution := &CronJobExecution{
			ID:         executionID,
			JobID:      job.ID,
			FunctionID: job.FunctionID,
			ExecutedAt: startTime,
			Status:     "running",
		}

		// Prepare function arguments
		var args map[string]interface{}
		if job.Args != "" {
			err := json.Unmarshal([]byte(job.Args), &args)
			if err != nil {
				log.Printf("Warning: failed to parse cron job arguments for job %s: %v", job.ID, err)
				args = make(map[string]interface{})
			}
		} else {
			args = make(map[string]interface{})
		}

		// Add metadata about the cron execution
		args["cron_execution"] = map[string]interface{}{
			"job_id":      job.ID,
			"job_name":    job.Name,
			"executed_at": startTime.Format(time.RFC3339),
		}

		// Execute the function
		_, err := cs.functionsService.ExecuteFunction(job.FunctionID, args)

		// Record execution result
		execution.DurationMs = time.Since(startTime).Milliseconds()

		if err != nil {
			execution.Status = "error"
			execution.Error = err.Error()
			log.Printf("Cron job %s failed: %v", job.ID, err)
		} else {
			execution.Status = "success"
			log.Printf("Cron job %s completed successfully", job.ID)
		}

		// Save execution record to database
		cs.recordJobExecution(execution)

		// Update job's last run time
		cs.updateJobLastRun(job.ID, startTime)

		// Update job's next run time
		cs.updateJobNextRun(job.ID)
	}
}

// recordJobExecution records a job execution in the database
func (cs *CronService) recordJobExecution(execution *CronJobExecution) {
	query := `
		INSERT INTO cron_job_executions (
			id, job_id, function_id, executed_at, status, error_message, duration_ms
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := cs.dbPool.Exec(context.Background(), query,
		execution.ID, execution.JobID, execution.FunctionID,
		execution.ExecutedAt, execution.Status, execution.Error, execution.DurationMs)
	if err != nil {
		log.Printf("Warning: failed to record cron job execution: %v", err)
	}
}

// updateJobLastRun updates the last run time for a job
func (cs *CronService) updateJobLastRun(jobID uuid.UUID, lastRun time.Time) {
	query := `UPDATE cron_jobs SET last_run_at = $1 WHERE id = $2`
	_, err := cs.dbPool.Exec(context.Background(), query, lastRun, jobID)
	if err != nil {
		log.Printf("Warning: failed to update last run time for job %s: %v", jobID, err)
	}
}

// updateJobNextRun updates the next run time for a job
func (cs *CronService) updateJobNextRun(jobID uuid.UUID) {
	_, err := cs.GetCronJob(jobID)
	if err != nil {
		log.Printf("Warning: failed to get job to update next run time: %v", err)
		return
	}

	cs.jobsMutex.RLock()
	entryID, exists := cs.jobEntries[jobID]
	cs.jobsMutex.RUnlock()

	if !exists {
		return
	}

	entry := cs.cronScheduler.Entry(entryID)
	if !entry.Next.IsZero() {
		query := `UPDATE cron_jobs SET next_run_at = $1 WHERE id = $2`
		_, err := cs.dbPool.Exec(context.Background(), query, entry.Next, jobID)
		if err != nil {
			log.Printf("Warning: failed to update next run time for job %s: %v", jobID, err)
		}
	}
}

// validateFunctionExists checks if a function exists
func (cs *CronService) validateFunctionExists(functionID uuid.UUID) (bool, error) {
	query := `SELECT COUNT(*) FROM edge_functions WHERE id = $1`

	var count int
	err := cs.dbPool.QueryRow(context.Background(), query, functionID).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// getFunctionName gets the name of a function by ID
func (cs *CronService) getFunctionName(functionID uuid.UUID) (string, error) {
	query := `SELECT name FROM edge_functions WHERE id = $1`

	var name string
	err := cs.dbPool.QueryRow(context.Background(), query, functionID).Scan(&name)
	if err != nil {
		return "", err
	}

	return name, nil
}

// deleteJobFromDB removes a job from the database
func (cs *CronService) deleteJobFromDB(jobID uuid.UUID) {
	query := `DELETE FROM cron_jobs WHERE id = $1`
	_, err := cs.dbPool.Exec(context.Background(), query, jobID)
	if err != nil {
		log.Printf("Warning: failed to delete job from database during rollback: %v", err)
	}
}

// GetJobExecutions retrieves execution history for a job
func (cs *CronService) GetJobExecutions(jobID uuid.UUID, limit int) ([]*CronJobExecution, error) {
	query := `
		SELECT id, job_id, function_id, executed_at, status, error_message, duration_ms
		FROM cron_job_executions
		WHERE job_id = $1
		ORDER BY executed_at DESC
		LIMIT $2
	`

	rows, err := cs.dbPool.Query(context.Background(), query, jobID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query job executions: %v", err)
	}
	defer rows.Close()

	var executions []*CronJobExecution
	for rows.Next() {
		var execution CronJobExecution
		var errorMessage *string

		err := rows.Scan(
			&execution.ID,
			&execution.JobID,
			&execution.FunctionID,
			&execution.ExecutedAt,
			&execution.Status,
			&errorMessage,
			&execution.DurationMs,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job execution: %v", err)
		}

		if errorMessage != nil {
			execution.Error = *errorMessage
		}

		executions = append(executions, &execution)
	}

	return executions, nil
}

// GetJobStats retrieves statistics for a job
func (cs *CronService) GetJobStats(jobID uuid.UUID) (map[string]interface{}, error) {
	query := `
		SELECT 
			COUNT(*) as total_executions,
			COUNT(CASE WHEN status = 'success' THEN 1 END) as successful_executions,
			COUNT(CASE WHEN status = 'error' THEN 1 END) as failed_executions,
			AVG(duration_ms) as avg_duration_ms,
			MAX(duration_ms) as max_duration_ms,
			MIN(duration_ms) as min_duration_ms
		FROM cron_job_executions
		WHERE job_id = $1
	`

	var totalExecutions, successfulExecutions, failedExecutions int64
	var avgDuration, maxDuration, minDuration *float64

	err := cs.dbPool.QueryRow(context.Background(), query, jobID).Scan(
		&totalExecutions,
		&successfulExecutions,
		&failedExecutions,
		&avgDuration,
		&maxDuration,
		&minDuration,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query job stats: %v", err)
	}

	stats := map[string]interface{}{
		"total_executions":      totalExecutions,
		"successful_executions": successfulExecutions,
		"failed_executions":     failedExecutions,
		"success_rate":          0.0,
		"avg_duration_ms":       0.0,
		"max_duration_ms":       0.0,
		"min_duration_ms":       0.0,
	}

	if totalExecutions > 0 {
		stats["success_rate"] = float64(successfulExecutions) / float64(totalExecutions) * 100
	}

	if avgDuration != nil {
		stats["avg_duration_ms"] = *avgDuration
	}
	if maxDuration != nil {
		stats["max_duration_ms"] = *maxDuration
	}
	if minDuration != nil {
		stats["min_duration_ms"] = *minDuration
	}

	return stats, nil
}

// RunJobNow executes a cron job immediately
func (cs *CronService) RunJobNow(jobID uuid.UUID) error {
	job, err := cs.GetCronJob(jobID)
	if err != nil {
		return fmt.Errorf("failed to get cron job: %v", err)
	}

	if !job.Enabled {
		return fmt.Errorf("job is not enabled")
	}

	// Execute the job function directly
	jobFunc := cs.createJobFunction(job)
	jobFunc()

	return nil
}

// RefreshSchedules refreshes all scheduled jobs (useful after restart)
func (cs *CronService) RefreshSchedules() error {
	jobs, err := cs.GetAllCronJobs()
	if err != nil {
		return fmt.Errorf("failed to get all cron jobs: %v", err)
	}

	for _, job := range jobs {
		if job.Enabled {
			// Unschedule first if already scheduled
			cs.UnscheduleJob(job.ID)
			// Then schedule again
			err := cs.scheduleJob(job)
			if err != nil {
				log.Printf("Warning: failed to reschedule job %s: %v", job.ID, err)
			}
		}
	}

	return nil
}
