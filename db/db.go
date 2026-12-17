package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

var (
	dbConn *sql.DB
	once   sync.Once
	initErr error
)

// Init initializes the Turso database connection and creates the solves table.
func Init() error {
	once.Do(func() {
		url := os.Getenv("TURSO_DATABASE_URL")
		token := os.Getenv("TURSO_AUTH_TOKEN")
		if url == "" || token == "" {
			initErr = fmt.Errorf("TURSO_DATABASE_URL and TURSO_AUTH_TOKEN must be set")
			return
		}

		// Build DSN with auth token
		dsn := fmt.Sprintf("%s?authToken=%s", url, token)

		var err error
		dbConn, err = sql.Open("libsql", dsn)
		if err != nil {
			initErr = fmt.Errorf("failed to open database: %w", err)
			return
		}

		dbConn.SetMaxOpenConns(10)
		dbConn.SetMaxIdleConns(5)
		dbConn.SetConnMaxLifetime(30 * time.Minute)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := dbConn.PingContext(ctx); err != nil {
			initErr = fmt.Errorf("failed to ping database: %w", err)
			return
		}

		if err := createTable(ctx); err != nil {
			initErr = fmt.Errorf("failed to create solves table: %w", err)
			return
		}

		if err := migrateSchema(ctx); err != nil {
			initErr = fmt.Errorf("failed to migrate schema: %w", err)
			return
		}
	})
	return initErr
}

func createTable(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS solves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			hash TEXT NOT NULL UNIQUE,
			ip TEXT,
			status TEXT DEFAULT 'pending',
			flagged INTEGER DEFAULT 0,
			flagged_reason TEXT,
			flagged_at TEXT,
			redeemed_ip TEXT,
			attempts INTEGER DEFAULT 0,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP,
			created_at_ts INTEGER
		)
	`
	_, err := dbConn.ExecContext(ctx, query)
	return err
}

func migrateSchema(ctx context.Context) error {
	// Add new columns if they don't exist
	// Note: SQLite doesn't allow non-constant defaults in ALTER TABLE, so created_at_ts has no default
	columns := []string{
		"ALTER TABLE solves ADD COLUMN ip TEXT",
		"ALTER TABLE solves ADD COLUMN status TEXT DEFAULT 'pending'",
		"ALTER TABLE solves ADD COLUMN flagged INTEGER DEFAULT 0",
		"ALTER TABLE solves ADD COLUMN flagged_reason TEXT",
		"ALTER TABLE solves ADD COLUMN flagged_at TEXT",
		"ALTER TABLE solves ADD COLUMN redeemed_ip TEXT",
		"ALTER TABLE solves ADD COLUMN attempts INTEGER DEFAULT 0",
		"ALTER TABLE solves ADD COLUMN created_at_ts INTEGER",
	}

	for _, col := range columns {
		_, err := dbConn.ExecContext(ctx, col)
		if err != nil {
			// Ignore "duplicate column" errors
			errStr := strings.ToLower(err.Error())
			if !strings.Contains(errStr, "duplicate") && !strings.Contains(errStr, "already exists") {
				log.Printf("Migration warning (may be expected): %v", err)
			}
		}
	}

	// Backfill created_at_ts for existing rows (use created_at timestamp)
	_, _ = dbConn.ExecContext(ctx, `
		UPDATE solves SET created_at_ts = CAST(strftime('%s', created_at) AS INTEGER)
		WHERE created_at_ts IS NULL AND created_at IS NOT NULL
	`)
	// For rows without created_at, use current time
	_, _ = dbConn.ExecContext(ctx, `
		UPDATE solves SET created_at_ts = CAST(strftime('%s', 'now') AS INTEGER)
		WHERE created_at_ts IS NULL
	`)

	// Create indexes
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_solves_hash ON solves(hash)",
		"CREATE INDEX IF NOT EXISTS idx_solves_status ON solves(status)",
		"CREATE INDEX IF NOT EXISTS idx_solves_flagged ON solves(flagged)",
		"CREATE INDEX IF NOT EXISTS idx_solves_ip ON solves(ip)",
		"CREATE INDEX IF NOT EXISTS idx_solves_created_at ON solves(created_at_ts)",
		"CREATE INDEX IF NOT EXISTS idx_solves_redeemed_at ON solves(redeemed_at)",
	}

	for _, idx := range indexes {
		_, err := dbConn.ExecContext(ctx, idx)
		if err != nil {
			log.Printf("Index creation warning: %v", err)
		}
	}

	// Create rate_limits table
	_, err := dbConn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS rate_limits (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ip TEXT NOT NULL,
			action TEXT NOT NULL,
			window_start INTEGER NOT NULL,
			count INTEGER DEFAULT 1,
			UNIQUE(ip, action, window_start)
		)
	`)
	if err != nil {
		log.Printf("rate_limits table creation warning: %v", err)
	}

	_, err = dbConn.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_rate_limits_ip_action ON rate_limits(ip, action)
	`)
	if err != nil {
		log.Printf("rate_limits index warning: %v", err)
	}

	_, err = dbConn.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_rate_limits_window ON rate_limits(window_start)
	`)
	if err != nil {
		log.Printf("rate_limits index warning: %v", err)
	}

	// Create admin_audit table
	_, err = dbConn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS admin_audit (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			admin_ip TEXT NOT NULL,
			action TEXT NOT NULL,
			target_id INTEGER,
			target_hash TEXT,
			details TEXT,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		log.Printf("admin_audit table creation warning: %v", err)
	}

	_, err = dbConn.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit(created_at)
	`)
	if err != nil {
		log.Printf("admin_audit index warning: %v", err)
	}

	return nil
}

// GenerateHash generates a cryptographically random 32-byte hex hash.
func GenerateHash() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// SolveRecord represents a solve record from the database.
type SolveRecord struct {
	ID           int64
	Name         string
	Hash         string
	IP           string
	Status       string
	Flagged      int
	FlaggedReason string
	FlaggedAt    string
	RedeemedIP   string
	Attempts     int
	CreatedAt    string
	CreatedAtTs  int64
}

// InsertSolve inserts a new solve record with name "waiting n" where n is the sequential number.
// Uses a transaction to handle concurrency. Retries on UNIQUE hash conflict.
// Also tracks the IP for rate limiting and security.
func InsertSolve(ctx context.Context, ip string) (string, error) {
	if dbConn == nil {
		return "", fmt.Errorf("database not initialized")
	}

	// Check rate limit first
	if allowed, err := checkRateLimit(ctx, ip, "unlock", 3, 3600); err != nil {
		log.Printf("Rate limit check error: %v", err)
	} else if !allowed {
		return "", fmt.Errorf("rate limited: too many unlock attempts from your IP, try again later")
	}

	for {
		hash, err := GenerateHash()
		if err != nil {
			return "", fmt.Errorf("failed to generate hash: %w", err)
		}

		tx, err := dbConn.BeginTx(ctx, nil)
		if err != nil {
			log.Printf("DB: failed to begin transaction: %v", err)
			return "", fmt.Errorf("database error")
		}

		var nextNum int
		err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) + 1 FROM solves").Scan(&nextNum)
		if err != nil && err != sql.ErrNoRows {
			tx.Rollback()
			log.Printf("DB: failed to get next number: %v", err)
			return "", fmt.Errorf("database error")
		}

		name := fmt.Sprintf("waiting %d", nextNum)
		nowTs := time.Now().Unix()

		_, err = tx.ExecContext(ctx,
			`INSERT INTO solves (name, hash, ip, status, created_at_ts) VALUES (?, ?, ?, 'pending', ?)`,
			name, hash, ip, nowTs,
		)

		if err == nil {
			if err := tx.Commit(); err != nil {
				log.Printf("DB: failed to commit: %v", err)
				return "", fmt.Errorf("database error")
			}
			// Record rate limit hit
			_ = recordRateLimitHit(ctx, ip, "unlock")
			return hash, nil
		}

		tx.Rollback()
		if isUniqueConstraintError(err) {
			log.Printf("DB: hash collision, retrying...")
			continue
		}

		log.Printf("DB: insert failed: %v", err)
		return "", fmt.Errorf("database error")
	}
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "unique") ||
		strings.Contains(errStr, "constraint") ||
		strings.Contains(errStr, "duplicate")
}

// checkRateLimit checks if an IP has exceeded the rate limit for an action.
// maxRequests: maximum requests allowed in the time window
// windowSeconds: time window in seconds
func checkRateLimit(ctx context.Context, ip, action string, maxRequests int, windowSeconds int) (bool, error) {
	if dbConn == nil {
		return true, nil // Allow if DB not available
	}

	now := time.Now().Unix()
	windowStart := now - int64(windowSeconds)

	// Clean old entries
	_, _ = dbConn.ExecContext(ctx,
		"DELETE FROM rate_limits WHERE window_start < ?",
		windowStart,
	)

	var count int
	err := dbConn.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(count), 0) FROM rate_limits WHERE ip = ? AND action = ? AND window_start >= ?`,
		ip, action, windowStart,
	).Scan(&count)

	if err != nil {
		return true, err // Allow on error
	}

	return count < maxRequests, nil
}

// recordRateLimitHit records a rate limit hit for an IP and action.
func recordRateLimitHit(ctx context.Context, ip, action string) error {
	if dbConn == nil {
		return nil
	}

	now := time.Now().Unix()
	windowStart := now - (now % 3600) // Hourly windows

	_, err := dbConn.ExecContext(ctx,
		`INSERT INTO rate_limits (ip, action, window_start, count)
		 VALUES (?, ?, ?, 1)
		 ON CONFLICT(ip, action, window_start) DO UPDATE SET count = count + 1`,
		ip, action, windowStart,
	)
	return err
}

// GetSolveByHash retrieves a solve record by hash.
func GetSolveByHash(ctx context.Context, hash string) (*SolveRecord, error) {
	if dbConn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	row := dbConn.QueryRowContext(ctx,
		`SELECT id, name, hash, ip, status, flagged, flagged_reason, flagged_at, redeemed_ip, attempts, created_at, created_at_ts
		 FROM solves WHERE hash = ?`,
		hash,
	)

	var r SolveRecord
	err := row.Scan(&r.ID, &r.Name, &r.Hash, &r.IP, &r.Status, &r.Flagged, &r.FlaggedReason, &r.FlaggedAt, &r.RedeemedIP, &r.Attempts, &r.CreatedAt, &r.CreatedAtTs)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateSolveStatus updates the status of a solve (e.g., when redeemed on CTF site).
func UpdateSolveStatus(ctx context.Context, hash, name, redeemedIP string) error {
	if dbConn == nil {
		return fmt.Errorf("database not initialized")
	}

	_, err := dbConn.ExecContext(ctx,
		`UPDATE solves SET name = ?, status = 'redeemed', redeemed_ip = ?, redeemed_at = CURRENT_TIMESTAMP WHERE hash = ? AND status = 'pending'`,
		name, redeemedIP, hash,
	)
	return err
}

// FlagSolve flags a solve as suspicious/spam.
func FlagSolve(ctx context.Context, hash, reason, adminIP string) error {
	if dbConn == nil {
		return fmt.Errorf("database not initialized")
	}

	now := time.Now().Format(time.RFC3339)

	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	// Flag the solve
	_, err = tx.ExecContext(ctx,
		`UPDATE solves SET flagged = 1, flagged_reason = ?, flagged_at = ? WHERE hash = ?`,
		reason, now, hash,
	)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Audit log
	_, err = tx.ExecContext(ctx,
		`INSERT INTO admin_audit (admin_ip, action, target_hash, details) VALUES (?, 'flag', ?, ?)`,
		adminIP, hash, reason,
	)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

// UnflagSolve removes the flag from a solve.
func UnflagSolve(ctx context.Context, hash, adminIP string) error {
	if dbConn == nil {
		return fmt.Errorf("database not initialized")
	}

	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE solves SET flagged = 0, flagged_reason = NULL, flagged_at = NULL WHERE hash = ?`,
		hash,
	)
	if err != nil {
		tx.Rollback()
		return err
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO admin_audit (admin_ip, action, target_hash, details) VALUES (?, 'unflag', ?, 'Removed flag')`,
		adminIP, hash,
	)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

// DeleteSolve deletes a solve record by hash.
func DeleteSolve(ctx context.Context, hash, adminIP string) error {
	if dbConn == nil {
		return fmt.Errorf("database not initialized")
	}

	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM solves WHERE hash = ?`, hash)
	if err != nil {
		tx.Rollback()
		return err
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO admin_audit (admin_ip, action, target_hash, details) VALUES (?, 'delete', ?, 'Deleted solve')`,
		adminIP, hash,
	)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

// BulkDeleteFlagged deletes all flagged solves.
func BulkDeleteFlagged(ctx context.Context, adminIP string) (int64, error) {
	if dbConn == nil {
		return 0, fmt.Errorf("database not initialized")
	}

	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx, `DELETE FROM solves WHERE flagged = 1`)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	deleted, _ := result.RowsAffected()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO admin_audit (admin_ip, action, details) VALUES (?, 'bulk_delete_flagged', ?)`,
		adminIP, fmt.Sprintf("Deleted %d flagged solves", deleted),
	)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	err = tx.Commit()
	return deleted, err
}

// BulkDeletePendingOlderThan deletes pending solves older than specified hours.
func BulkDeletePendingOlderThan(ctx context.Context, hours int, adminIP string) (int64, error) {
	if dbConn == nil {
		return 0, fmt.Errorf("database not initialized")
	}

	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()

	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx,
		`DELETE FROM solves WHERE status = 'pending' AND created_at_ts < ?`,
		cutoff,
	)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	deleted, _ := result.RowsAffected()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO admin_audit (admin_ip, action, details) VALUES (?, 'bulk_delete_pending_old', ?)`,
		adminIP, fmt.Sprintf("Deleted %d pending solves older than %d hours", deleted, hours),
	)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	err = tx.Commit()
	return deleted, err
}

// GetStats returns statistics about solves.
func GetStats(ctx context.Context) (map[string]int64, error) {
	if dbConn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	stats := make(map[string]int64)

	queries := map[string]string{
		"total":     "SELECT COUNT(*) FROM solves",
		"redeemed":  "SELECT COUNT(*) FROM solves WHERE status = 'redeemed'",
		"pending":   "SELECT COUNT(*) FROM solves WHERE status = 'pending'",
		"flagged":   "SELECT COUNT(*) FROM solves WHERE flagged = 1",
		"last_24h":  "SELECT COUNT(*) FROM solves WHERE created_at_ts > ?",
	}

	for key, query := range queries {
		var count int64
		var err error
		if key == "last_24h" {
			cutoff := time.Now().Add(-24 * time.Hour).Unix()
			err = dbConn.QueryRowContext(ctx, query, cutoff).Scan(&count)
		} else {
			err = dbConn.QueryRowContext(ctx, query).Scan(&count)
		}
		if err != nil {
			stats[key] = 0
		} else {
			stats[key] = count
		}
	}

	return stats, nil
}

// GetRecentSolves returns recent solves with optional filters.
func GetRecentSolves(ctx context.Context, limit int, status string, flaggedOnly bool) ([]SolveRecord, error) {
	if dbConn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	query := `SELECT id, name, hash, ip, status, flagged, flagged_reason, flagged_at, redeemed_ip, attempts, created_at, created_at_ts FROM solves WHERE 1=1`
	args := []interface{}{}

	if status != "" && status != "all" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if flaggedOnly {
		query += " AND flagged = 1"
	}

	query += " ORDER BY created_at_ts DESC LIMIT ?"
	args = append(args, limit)

	rows, err := dbConn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var solves []SolveRecord
	for rows.Next() {
		var r SolveRecord
		err := rows.Scan(&r.ID, &r.Name, &r.Hash, &r.IP, &r.Status, &r.Flagged, &r.FlaggedReason, &r.FlaggedAt, &r.RedeemedIP, &r.Attempts, &r.CreatedAt, &r.CreatedAtTs)
		if err != nil {
			return nil, err
		}
		solves = append(solves, r)
	}

	return solves, nil
}

// IncrementAttempts increments the attempt counter for a hash (for redeem tracking).
func IncrementAttempts(ctx context.Context, hash string) error {
	if dbConn == nil {
		return fmt.Errorf("database not initialized")
	}

	_, err := dbConn.ExecContext(ctx,
		`UPDATE solves SET attempts = attempts + 1 WHERE hash = ?`,
		hash,
	)
	return err
}

// Close closes the database connection.
func Close() {
	if dbConn != nil {
		dbConn.Close()
		dbConn = nil
	}
}

// GetDB returns the underlying database connection for testing.
func GetDB() *sql.DB {
	return dbConn
}