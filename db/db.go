package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"os"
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
	})
	return initErr
}

func createTable(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS solves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			hash TEXT NOT NULL UNIQUE,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP
		)
	`
	_, err := dbConn.ExecContext(ctx, query)
	return err
}

// GenerateHash generates a cryptographically random 32-byte hex hash.
func GenerateHash() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// InsertSolve inserts a new solve record with name "waiting n" where n is the sequential number.
// Uses a transaction to handle concurrency. Retries on UNIQUE hash conflict.
func InsertSolve(ctx context.Context) (string, error) {
	if dbConn == nil {
		return "", fmt.Errorf("database not initialized")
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

		_, err = tx.ExecContext(ctx,
			"INSERT INTO solves (name, hash) VALUES (?, ?)",
			name, hash,
		)

		if err == nil {
			if err := tx.Commit(); err != nil {
				log.Printf("DB: failed to commit: %v", err)
				return "", fmt.Errorf("database error")
			}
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
	errStr := err.Error()
	return contains(errStr, "UNIQUE") || contains(errStr, "unique") ||
		contains(errStr, "constraint") || contains(errStr, "duplicate")
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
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