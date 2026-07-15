package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq"
)

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

func NewDBConfig(dbName string) *DBConfig {
	return &DBConfig{
		Host:     getEnv("POSTGRES_HOST", "localhost"),
		Port:     getEnv("POSTGRES_PORT", "5432"),
		User:     getEnv("POSTGRES_USER", "settlemesh"),
		Password: getEnv("POSTGRES_PASSWORD", "settlemesh"),
		DBName:   dbName,
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func (c *DBConfig) ConnectionString() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		c.Host, c.Port, c.User, c.Password, c.DBName)
}

func ConnectDB(config *DBConfig) (*sql.DB, error) {
	db, err := sql.Open("postgres", config.ConnectionString())
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return db, nil
}

type AccountBalance struct {
	AccountID       string
	StoredBalance   float64
	ComputedBalance float64
	Discrepancy     float64
}

func ReconcileShard(dbName string) ([]AccountBalance, error) {
	log.Printf("Reconciling shard: %s", dbName)

	config := NewDBConfig(dbName)
	db, err := ConnectDB(config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database %s: %w", dbName, err)
	}
	defer db.Close()

	// Get all accounts
	rows, err := db.Query(`
		SELECT id, balance 
		FROM ledger.accounts
		ORDER BY id
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query accounts: %w", err)
	}
	defer rows.Close()

	var discrepancies []AccountBalance

	for rows.Next() {
		var accountID string
		var storedBalance float64

		if err := rows.Scan(&accountID, &storedBalance); err != nil {
			log.Printf("Failed to scan account: %v", err)
			continue
		}

		// Compute balance from entry history
		computedBalance, err := computeBalanceFromEntries(db, accountID)
		if err != nil {
			log.Printf("Failed to compute balance for account %s: %v", accountID, err)
			continue
		}

		// Check for discrepancy
		discrepancy := computedBalance - storedBalance
		if discrepancy != 0 {
			discrepancies = append(discrepancies, AccountBalance{
				AccountID:       accountID,
				StoredBalance:   storedBalance,
				ComputedBalance: computedBalance,
				Discrepancy:     discrepancy,
			})
			log.Printf("DISCREPANCY: Account %s - Stored: %.2f, Computed: %.2f, Diff: %.2f",
				accountID, storedBalance, computedBalance, discrepancy)
		}
	}

	log.Printf("Shard %s: %d discrepancies found", dbName, len(discrepancies))
	return discrepancies, nil
}

func computeBalanceFromEntries(db *sql.DB, accountID string) (float64, error) {
	// Sum all debits and credits for the account
	query := `
		SELECT 
			COALESCE(SUM(CASE WHEN entry_type = 'debit' THEN -amount ELSE amount END), 0) as balance
		FROM ledger.entries
		WHERE account_id = $1
	`

	var balance float64
	err := db.QueryRow(query, accountID).Scan(&balance)
	if err != nil {
		return 0, fmt.Errorf("failed to compute balance: %w", err)
	}

	return balance, nil
}

func main() {
	log.Println("SettleMesh Reconciliation Job")
	log.Println("==============================")

	// Reconcile all shards
	shardDBs := []string{"settlemesh_shard_0", "settlemesh_shard_1", "settlemesh_shard_2"}

	allDiscrepancies := make([]AccountBalance, 0)
	totalShards := 0
	totalDiscrepancies := 0

	for _, dbName := range shardDBs {
		discrepancies, err := ReconcileShard(dbName)
		if err != nil {
			log.Printf("Failed to reconcile shard %s: %v", dbName, err)
			continue
		}

		totalShards++
		allDiscrepancies = append(allDiscrepancies, discrepancies...)
		totalDiscrepancies += len(discrepancies)
	}

	// Print summary
	log.Println("")
	log.Println("Reconciliation Summary")
	log.Println("======================")
	log.Printf("Shards reconciled: %d", totalShards)
	log.Printf("Total discrepancies: %d", totalDiscrepancies)

	if totalDiscrepancies > 0 {
		log.Println("")
		log.Println("DISCREPANCIES FOUND:")
		for _, disc := range allDiscrepancies {
			log.Printf("  Account %s: Stored=%.2f, Computed=%.2f, Diff=%.2f",
				disc.AccountID, disc.StoredBalance, disc.ComputedBalance, disc.Discrepancy)
		}
		log.Println("")
		log.Println("RECONCILIATION FAILED")
		os.Exit(1)
	} else {
		log.Println("")
		log.Println("✓ All balances are correct")
		log.Println("RECONCILIATION PASSED")
		os.Exit(0)
	}
}
