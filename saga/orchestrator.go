package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

type Orchestrator struct {
	store   *SagaStore
	shards  []Shard
	router  *ShardRouter
	client  *http.Client
}

func NewOrchestrator(store *SagaStore, shards []Shard) *Orchestrator {
	router := NewShardRouter(shards)
	return &Orchestrator{
		store:  store,
		shards: shards,
		router: router,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (o *Orchestrator) CreateTransfer(fromAccount, toAccount string, amount float64) (*Saga, error) {
	sagaID := fmt.Sprintf("saga-%d", time.Now().UnixNano())
	
	now := time.Now()
	saga := &Saga{
		ID:          sagaID,
		Status:      SagaStatusPending,
		FromAccount: fromAccount,
		ToAccount:   toAccount,
		Amount:      amount,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := o.store.CreateSaga(saga); err != nil {
		return nil, fmt.Errorf("failed to create saga: %w", err)
	}

	// Start processing the saga
	go o.processSaga(sagaID)

	return saga, nil
}

func (o *Orchestrator) processSaga(sagaID string) {
	for {
		saga, err := o.store.GetSaga(sagaID)
		if err != nil {
			log.Printf("Error getting saga %s: %v", sagaID, err)
			return
		}

		// Check if saga is in a terminal state
		if saga.Status == SagaStatusCompleted || saga.Status == SagaStatusCompensated || saga.Status == SagaStatusFailed {
			return
		}

		// Process based on current state
		switch saga.Status {
		case SagaStatusPending:
			o.executeDebitStep(saga)
		case SagaStatusDebiting:
			o.executeCreditStep(saga)
		case SagaStatusCrediting:
			o.markCompleted(saga)
		case SagaStatusCompensating:
			o.executeCompensation(saga)
		}

		// Small delay before next iteration
		time.Sleep(100 * time.Millisecond)
	}
}

func (o *Orchestrator) executeDebitStep(saga *Saga) {
	log.Printf("Executing debit step for saga %s", saga.ID)

	// Update status to debiting
	saga.Status = SagaStatusDebiting
	saga.UpdatedAt = time.Now()
	
	// Create debit step
	shard, err := o.router.GetShardForAccount(saga.FromAccount)
	if err != nil {
		o.failSaga(saga, fmt.Sprintf("failed to get shard for account %s: %v", saga.FromAccount, err))
		return
	}

	saga.DebitStep = &SagaStep{
		StepID:        fmt.Sprintf("%s-debit", saga.ID),
		ShardID:       shard.ID,
		AccountID:     saga.FromAccount,
		Amount:        saga.Amount,
		EntryType:     "debit",
		Status:        "pending",
		IdempotencyKey: fmt.Sprintf("%s-debit", saga.ID),
	}

	if err := o.store.UpdateSaga(saga); err != nil {
		log.Printf("Failed to update saga status: %v", err)
		return
	}

	// Execute the debit
	if err := o.executeLedgerEntry(shard, saga.DebitStep); err != nil {
		log.Printf("Debit step failed for saga %s: %v", saga.ID, err)
		saga.DebitStep.Status = "failed"
		saga.DebitStep.FailureReason = err.Error()
		now := time.Now()
		saga.DebitStep.FailedAt = &now
		saga.Status = SagaStatusCompensating
		saga.UpdatedAt = now
		o.store.UpdateSaga(saga)
		return
	}

	// Mark debit as completed
	now := time.Now()
	saga.DebitStep.Status = "completed"
	saga.DebitStep.CompletedAt = &now
	saga.UpdatedAt = now
	o.store.UpdateSaga(saga)

	log.Printf("Debit step completed for saga %s", saga.ID)
}

func (o *Orchestrator) executeCreditStep(saga *Saga) {
	log.Printf("Executing credit step for saga %s", saga.ID)

	// Update status to crediting
	saga.Status = SagaStatusCrediting
	saga.UpdatedAt = time.Now()

	// Create credit step
	shard, err := o.router.GetShardForAccount(saga.ToAccount)
	if err != nil {
		o.failSaga(saga, fmt.Sprintf("failed to get shard for account %s: %v", saga.ToAccount, err))
		return
	}

	saga.CreditStep = &SagaStep{
		StepID:        fmt.Sprintf("%s-credit", saga.ID),
		ShardID:       shard.ID,
		AccountID:     saga.ToAccount,
		Amount:        saga.Amount,
		EntryType:     "credit",
		Status:        "pending",
		IdempotencyKey: fmt.Sprintf("%s-credit", saga.ID),
	}

	if err := o.store.UpdateSaga(saga); err != nil {
		log.Printf("Failed to update saga status: %v", err)
		return
	}

	// Execute the credit
	if err := o.executeLedgerEntry(shard, saga.CreditStep); err != nil {
		log.Printf("Credit step failed for saga %s: %v", saga.ID, err)
		saga.CreditStep.Status = "failed"
		saga.CreditStep.FailureReason = err.Error()
		now := time.Now()
		saga.CreditStep.FailedAt = &now
		saga.Status = SagaStatusCompensating
		saga.UpdatedAt = now
		o.store.UpdateSaga(saga)
		return
	}

	// Mark credit as completed
	now := time.Now()
	saga.CreditStep.Status = "completed"
	saga.CreditStep.CompletedAt = &now
	saga.UpdatedAt = now
	o.store.UpdateSaga(saga)

	log.Printf("Credit step completed for saga %s", saga.ID)
}

func (o *Orchestrator) markCompleted(saga *Saga) {
	log.Printf("Marking saga %s as completed", saga.ID)

	now := time.Now()
	saga.Status = SagaStatusCompleted
	saga.UpdatedAt = now
	saga.CompletedAt = &now

	if err := o.store.UpdateSaga(saga); err != nil {
		log.Printf("Failed to mark saga as completed: %v", err)
	}
}

func (o *Orchestrator) executeCompensation(saga *Saga) {
	log.Printf("Executing compensation for saga %s", saga.ID)

	// If debit was completed, compensate it
	if saga.DebitStep != nil && saga.DebitStep.Status == "completed" {
		shard, err := o.router.GetShardByID(saga.DebitStep.ShardID)
		if err != nil {
			log.Printf("Failed to get shard for compensation: %v", err)
			o.failSaga(saga, err.Error())
			return
		}

		// Create compensating credit (debit compensation)
		compStep := &SagaStep{
			StepID:        fmt.Sprintf("%s-comp-debit", saga.ID),
			ShardID:       shard.ID,
			AccountID:     saga.FromAccount,
			Amount:        saga.Amount,
			EntryType:     "credit", // Credit to compensate debit
			Status:        "pending",
			IdempotencyKey: fmt.Sprintf("%s-comp-debit", saga.ID),
		}

		if err := o.executeLedgerEntry(shard, compStep); err != nil {
			log.Printf("Compensation failed for saga %s: %v", saga.ID, err)
			o.failSaga(saga, err.Error())
			return
		}
	}

	// Mark saga as compensated
	now := time.Now()
	saga.Status = SagaStatusCompensated
	saga.UpdatedAt = now
	saga.CompletedAt = &now

	if err := o.store.UpdateSaga(saga); err != nil {
		log.Printf("Failed to mark saga as compensated: %v", err)
	}

	log.Printf("Saga %s compensated successfully", saga.ID)
}

func (o *Orchestrator) failSaga(saga *Saga, reason string) {
	log.Printf("Failing saga %s: %s", saga.ID, reason)

	saga.Status = SagaStatusFailed
	saga.UpdatedAt = time.Now()

	if err := o.store.UpdateSaga(saga); err != nil {
		log.Printf("Failed to mark saga as failed: %v", err)
	}
}

func (o *Orchestrator) executeLedgerEntry(shard *Shard, step *SagaStep) error {
	// Build request
	reqBody := map[string]interface{}{
		"idempotency_key": step.IdempotencyKey,
		"debits": []map[string]string{
			{"account_id": step.AccountID, "amount": fmt.Sprintf("%.2f", step.Amount)},
		},
		"credits": []map[string]string{
			{"account_id": step.AccountID, "amount": fmt.Sprintf("%.2f", step.Amount)},
		},
	}

	// For debit, we want to debit the account
	if step.EntryType == "debit" {
		reqBody = map[string]interface{}{
			"idempotency_key": step.IdempotencyKey,
			"debits": []map[string]string{
				{"account_id": step.AccountID, "amount": fmt.Sprintf("%.2f", step.Amount)},
			},
			"credits": []map[string]string{
				{"account_id": "system", "amount": fmt.Sprintf("%.2f", step.Amount)},
			},
		}
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	// Send request to shard
	url := fmt.Sprintf("%s/api/entries", shard.URL())
	resp, err := o.client.Post(url, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("failed to send request to shard: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("shard returned error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return nil
}

func (o *Orchestrator) RecoverPendingSagas() {
	log.Printf("Recovering pending sagas...")

	sagas, err := o.store.GetPendingSagas()
	if err != nil {
		log.Printf("Failed to get pending sagas: %v", err)
		return
	}

	log.Printf("Found %d pending sagas to recover", len(sagas))

	for _, saga := range sagas {
		log.Printf("Recovering saga %s (status: %s)", saga.ID, saga.Status)
		go o.processSaga(saga.ID)
	}
}
