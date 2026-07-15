package main

import (
	"time"
)

type Account struct {
	ID        string    `json:"id"`
	Balance   float64   `json:"balance"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Entry struct {
	ID          int64     `json:"id"`
	AccountID   string    `json:"account_id"`
	Amount      float64   `json:"amount"`
	EntryType   string    `json:"entry_type"`
	ReferenceID string    `json:"reference_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type CreateAccountRequest struct {
	ID      string  `json:"id"`
	Balance float64 `json:"balance"`
}

type PostEntryRequest struct {
	IdempotencyKey string            `json:"idempotency_key"`
	Debits         []EntryRequest    `json:"debits"`
	Credits        []EntryRequest    `json:"credits"`
}

type EntryRequest struct {
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
}

type PostEntryResponse struct {
	Success bool     `json:"success"`
	Entries []Entry  `json:"entries"`
	Message string   `json:"message,omitempty"`
}

type IdempotencyRecord struct {
	IdempotencyKey string    `json:"idempotency_key"`
	Result         string    `json:"result"`
	CreatedAt      time.Time `json:"created_at"`
}
