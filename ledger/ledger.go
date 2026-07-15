package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

type Ledger struct {
	db *sql.DB
}

func NewLedger(db *sql.DB) *Ledger {
	return &Ledger{db: db}
}

func (l *Ledger) CreateAccount(accountID string, initialBalance float64) (*Account, error) {
	query := `
		INSERT INTO ledger.accounts (id, balance, version, created_at, updated_at)
		VALUES ($1, $2, 0, NOW(), NOW())
		RETURNING id, balance, version, created_at, updated_at
	`

	var account Account
	err := l.db.QueryRow(query, accountID, initialBalance).Scan(
		&account.ID,
		&account.Balance,
		&account.Version,
		&account.CreatedAt,
		&account.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create account: %w", err)
	}

	return &account, nil
}

func (l *Ledger) PostEntry(idempotencyKey string, debits, credits []EntryRequest) (*PostEntryResponse, error) {
	// Start a serializable transaction
	tx, err := l.db.BeginTx(context.Background(), &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Check idempotency
	var existingResult string
	err = tx.QueryRow(
		"SELECT result FROM ledger.idempotency WHERE idempotency_key = $1",
		idempotencyKey,
	).Scan(&existingResult)

	if err == nil {
		// Idempotency key exists - return the cached result
		var response PostEntryResponse
		if err := json.Unmarshal([]byte(existingResult), &response); err != nil {
			return nil, fmt.Errorf("failed to unmarshal cached result: %w", err)
		}
		tx.Commit()
		return &response, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("failed to check idempotency: %w", err)
	}

	// Validate double-entry invariant: total debits must equal total credits
	totalDebits := 0.0
	totalCredits := 0.0

	for _, d := range debits {
		totalDebits += d.Amount
	}
	for _, c := range credits {
		totalCredits += c.Amount
	}

	if totalDebits != totalCredits {
		return &PostEntryResponse{
			Success: false,
			Message: fmt.Sprintf("double-entry invariant violated: debits (%.2f) != credits (%.2f)", totalDebits, totalCredits),
		}, nil
	}

	// Process entries
	var entries []Entry
	referenceID := idempotencyKey

	// Process debits
	for _, debit := range debits {
		entry, err := l.processEntry(tx, debit.AccountID, debit.Amount, "debit", referenceID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}

	// Process credits
	for _, credit := range credits {
		entry, err := l.processEntry(tx, credit.AccountID, credit.Amount, "credit", referenceID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}

	// Store idempotency result
	response := &PostEntryResponse{
		Success: true,
		Entries: entries,
	}

	resultJSON, err := json.Marshal(response)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal response: %w", err)
	}

	_, err = tx.Exec(
		"INSERT INTO ledger.idempotency (idempotency_key, result, created_at) VALUES ($1, $2, NOW())",
		idempotencyKey,
		resultJSON,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to store idempotency: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return response, nil
}

func (l *Ledger) processEntry(tx *sql.Tx, accountID string, amount float64, entryType, referenceID string) (*Entry, error) {
	// Update account balance with optimistic locking
	var newBalance float64
	var newVersion int64

	updateQuery := `
		UPDATE ledger.accounts
		SET balance = balance + $1,
		    version = version + 1,
		    updated_at = NOW()
		WHERE id = $2
		RETURNING balance, version
	`

	err := tx.QueryRow(updateQuery, amount, accountID).Scan(&newBalance, &newVersion)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("account not found: %s", accountID)
		}
		return nil, fmt.Errorf("failed to update account: %w", err)
	}

	// Create ledger entry
	insertQuery := `
		INSERT INTO ledger.entries (account_id, amount, entry_type, reference_id, created_at)
		VALUES ($1, $2, $3, $4, NOW())
		RETURNING id, account_id, amount, entry_type, reference_id, created_at
	`

	var entry Entry
	err = tx.QueryRow(insertQuery, accountID, amount, entryType, referenceID).Scan(
		&entry.ID,
		&entry.AccountID,
		&entry.Amount,
		&entry.EntryType,
		&entry.ReferenceID,
		&entry.CreatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create entry: %w", err)
	}

	return &entry, nil
}

func (l *Ledger) GetBalance(accountID string) (*Account, error) {
	query := `
		SELECT id, balance, version, created_at, updated_at
		FROM ledger.accounts
		WHERE id = $1
	`

	var account Account
	err := l.db.QueryRow(query, accountID).Scan(
		&account.ID,
		&account.Balance,
		&account.Version,
		&account.CreatedAt,
		&account.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("account not found: %s", accountID)
		}
		return nil, fmt.Errorf("failed to get account: %w", err)
	}

	return &account, nil
}

func (l *Ledger) GetLedger(accountID string) ([]Entry, error) {
	query := `
		SELECT id, account_id, amount, entry_type, reference_id, created_at
		FROM ledger.entries
		WHERE account_id = $1
		ORDER BY created_at ASC
	`

	rows, err := l.db.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get ledger entries: %w", err)
	}
	defer rows.Close()

	var entries []Entry
	for rows.Next() {
		var entry Entry
		err := rows.Scan(
			&entry.ID,
			&entry.AccountID,
			&entry.Amount,
			&entry.EntryType,
			&entry.ReferenceID,
			&entry.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan entry: %w", err)
		}
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating entries: %w", err)
	}

	return entries, nil
}
