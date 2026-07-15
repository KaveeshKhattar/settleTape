package main

import (
	"time"
)

// SagaStatus represents the current state of a saga
type SagaStatus string

const (
	SagaStatusPending    SagaStatus = "pending"
	SagaStatusDebiting   SagaStatus = "debiting"
	SagaStatusCrediting  SagaStatus = "crediting"
	SagaStatusCompensating SagaStatus = "compensating"
	SagaStatusCompleted  SagaStatus = "completed"
	SagaStatusCompensated SagaStatus = "compensated"
	SagaStatusFailed     SagaStatus = "failed"
)

// Saga represents a cross-shard transfer saga
type Saga struct {
	ID           string      `json:"id"`
	Status       SagaStatus  `json:"status"`
	FromAccount  string      `json:"from_account"`
	ToAccount    string      `json:"to_account"`
	Amount       float64     `json:"amount"`
	DebitStep    *SagaStep   `json:"debit_step,omitempty"`
	CreditStep   *SagaStep   `json:"credit_step,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
	CompletedAt  *time.Time  `json:"completed_at,omitempty"`
}

// SagaStep represents a single step in the saga
type SagaStep struct {
	StepID       string    `json:"step_id"`
	ShardID      string    `json:"shard_id"`
	AccountID    string    `json:"account_id"`
	Amount       float64   `json:"amount"`
	EntryType    string    `json:"entry_type"` // "debit" or "credit"
	Status       string    `json:"status"`     // "pending", "completed", "failed"
	IdempotencyKey string  `json:"idempotency_key"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	FailedAt     *time.Time `json:"failed_at,omitempty"`
	FailureReason string   `json:"failure_reason,omitempty"`
}

// CreateSagaRequest represents a request to create a new saga
type CreateSagaRequest struct {
	FromAccount string  `json:"from_account"`
	ToAccount   string  `json:"to_account"`
	Amount      float64 `json:"amount"`
}

// SagaResponse represents the response for saga operations
type SagaResponse struct {
	SagaID string      `json:"saga_id"`
	Status SagaStatus  `json:"status"`
	Error  string      `json:"error,omitempty"`
}

// GetSagaResponse represents the response for getting saga details
type GetSagaResponse struct {
	Saga *Saga `json:"saga"`
}
