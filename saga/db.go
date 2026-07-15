package main

import (
	"database/sql"
	"encoding/json"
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

func NewDBConfig() *DBConfig {
	return &DBConfig{
		Host:     getEnv("POSTGRES_HOST", "localhost"),
		Port:     getEnv("POSTGRES_PORT", "5432"),
		User:     getEnv("POSTGRES_USER", "settlemesh"),
		Password: getEnv("POSTGRES_PASSWORD", "settlemesh"),
		DBName:   getEnv("POSTGRES_DB", "settlemesh"),
	}
}

func (c *DBConfig) ConnectionString() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		c.Host, c.Port, c.User, c.Password, c.DBName)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func ConnectDB(config *DBConfig) (*sql.DB, error) {
	db, err := sql.Open("postgres", config.ConnectionString())
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)

	log.Printf("Connected to database: %s", config.DBName)
	return db, nil
}

type SagaStore struct {
	db *sql.DB
}

func NewSagaStore(db *sql.DB) *SagaStore {
	return &SagaStore{db: db}
}

func (s *SagaStore) CreateSaga(saga *Saga) error {
	query := `
		INSERT INTO saga.sagas (id, status, from_account, to_account, amount, debit_step, credit_step, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
		RETURNING id, status, from_account, to_account, amount, created_at, updated_at
	`

	debitStepJSON, _ := json.Marshal(saga.DebitStep)
	creditStepJSON, _ := json.Marshal(saga.CreditStep)

	err := s.db.QueryRow(query,
		saga.ID,
		saga.Status,
		saga.FromAccount,
		saga.ToAccount,
		saga.Amount,
		debitStepJSON,
		creditStepJSON,
	).Scan(
		&saga.ID,
		&saga.Status,
		&saga.FromAccount,
		&saga.ToAccount,
		&saga.Amount,
		&saga.CreatedAt,
		&saga.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to create saga: %w", err)
	}

	return nil
}

func (s *SagaStore) GetSaga(id string) (*Saga, error) {
	query := `
		SELECT id, status, from_account, to_account, amount, debit_step, credit_step, 
		       created_at, updated_at, completed_at
		FROM saga.sagas
		WHERE id = $1
	`

	var saga Saga
	var debitStepJSON, creditStepJSON []byte

	err := s.db.QueryRow(query, id).Scan(
		&saga.ID,
		&saga.Status,
		&saga.FromAccount,
		&saga.ToAccount,
		&saga.Amount,
		&debitStepJSON,
		&creditStepJSON,
		&saga.CreatedAt,
		&saga.UpdatedAt,
		&saga.CompletedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("saga not found: %s", id)
		}
		return nil, fmt.Errorf("failed to get saga: %w", err)
	}

	if len(debitStepJSON) > 0 {
		json.Unmarshal(debitStepJSON, &saga.DebitStep)
	}
	if len(creditStepJSON) > 0 {
		json.Unmarshal(creditStepJSON, &saga.CreditStep)
	}

	return &saga, nil
}

func (s *SagaStore) UpdateSaga(saga *Saga) error {
	query := `
		UPDATE saga.sagas
		SET status = $2, debit_step = $3, credit_step = $4, updated_at = NOW(), completed_at = $5
		WHERE id = $1
	`

	debitStepJSON, _ := json.Marshal(saga.DebitStep)
	creditStepJSON, _ := json.Marshal(saga.CreditStep)

	result, err := s.db.Exec(query,
		saga.ID,
		saga.Status,
		debitStepJSON,
		creditStepJSON,
		saga.CompletedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to update saga: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("saga not found: %s", saga.ID)
	}

	return nil
}

func (s *SagaStore) GetPendingSagas() ([]*Saga, error) {
	query := `
		SELECT id, status, from_account, to_account, amount, debit_step, credit_step,
		       created_at, updated_at, completed_at
		FROM saga.sagas
		WHERE status IN ('pending', 'debiting', 'crediting', 'compensating')
		ORDER BY created_at ASC
	`

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to get pending sagas: %w", err)
	}
	defer rows.Close()

	var sagas []*Saga
	for rows.Next() {
		var saga Saga
		var debitStepJSON, creditStepJSON []byte

		err := rows.Scan(
			&saga.ID,
			&saga.Status,
			&saga.FromAccount,
			&saga.ToAccount,
			&saga.Amount,
			&debitStepJSON,
			&creditStepJSON,
			&saga.CreatedAt,
			&saga.UpdatedAt,
			&saga.CompletedAt,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan saga: %w", err)
		}

		if len(debitStepJSON) > 0 {
			json.Unmarshal(debitStepJSON, &saga.DebitStep)
		}
		if len(creditStepJSON) > 0 {
			json.Unmarshal(creditStepJSON, &saga.CreditStep)
		}

		sagas = append(sagas, &saga)
	}

	return sagas, nil
}
