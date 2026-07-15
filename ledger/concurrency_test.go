package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

const testServerURL = "http://localhost:8001"

func setupTestAccounts(t *testing.T) (string, string) {
	// Create account A with initial balance
	accountA := "account-a"
	createAccount(t, accountA, 1000.00)

	// Create account B with initial balance
	accountB := "account-b"
	createAccount(t, accountB, 500.00)

	return accountA, accountB
}

func createAccount(t *testing.T, accountID string, balance float64) {
	req := CreateAccountRequest{
		ID:      accountID,
		Balance: balance,
	}

	body, _ := json.Marshal(req)
	resp, err := http.Post(testServerURL+"/api/accounts", "application/json", bytes.NewBuffer(body))
	if err != nil {
		t.Fatalf("Failed to create account %s: %v", accountID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Fatalf("Failed to create account %s: %s", accountID, string(bodyBytes))
	}
}

func postTransfer(t *testing.T, fromAccount, toAccount string, amount float64, idempotencyKey string) {
	req := PostEntryRequest{
		IdempotencyKey: idempotencyKey,
		Debits: []EntryRequest{
			{AccountID: fromAccount, Amount: amount},
		},
		Credits: []EntryRequest{
			{AccountID: toAccount, Amount: amount},
		},
	}

	body, _ := json.Marshal(req)
	resp, err := http.Post(testServerURL+"/api/entries", "application/json", bytes.NewBuffer(body))
	if err != nil {
		t.Logf("Failed to post transfer: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Logf("Transfer failed: %s", string(bodyBytes))
	}
}

func getAccount(t *testing.T, accountID string) *Account {
	resp, err := http.Get(testServerURL + "/api/accounts/" + accountID)
	if err != nil {
		t.Fatalf("Failed to get account %s: %v", accountID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Fatalf("Failed to get account %s: %s", accountID, string(bodyBytes))
	}

	var account Account
	if err := json.NewDecoder(resp.Body).Decode(&account); err != nil {
		t.Fatalf("Failed to decode account: %v", err)
	}

	return &account
}

func TestConcurrentTransfers(t *testing.T) {
	// Setup: ensure server is running
	// This test requires the ledger server to be running on localhost:8001
	// Start it with: POSTGRES_DB=settlemesh SHARD_ID=ledger-0 PORT=8001 ./ledger

	accountA, accountB := setupTestAccounts(t)

	// Initial balances
	initialA := 1000.00
	initialB := 500.00
	transferAmount := 10.00
	numTransfers := 50

	// Execute concurrent transfers
	var wg sync.WaitGroup
	for i := 0; i < numTransfers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			idempotencyKey := fmt.Sprintf("transfer-%d", i)
			postTransfer(t, accountA, accountB, transferAmount, idempotencyKey)
		}(i)
	}

	wg.Wait()

	// Verify final balances
	finalA := getAccount(t, accountA)
	finalB := getAccount(t, accountB)

	expectedA := initialA - (transferAmount * float64(numTransfers))
	expectedB := initialB + (transferAmount * float64(numTransfers))

	t.Logf("Account A - Initial: %.2f, Final: %.2f, Expected: %.2f", initialA, finalA.Balance, expectedA)
	t.Logf("Account B - Initial: %.2f, Final: %.2f, Expected: %.2f", initialB, finalB.Balance, expectedB)

	if finalA.Balance != expectedA {
		t.Errorf("Account A balance mismatch: got %.2f, want %.2f", finalA.Balance, expectedA)
	}

	if finalB.Balance != expectedB {
		t.Errorf("Account B balance mismatch: got %.2f, want %.2f", finalB.Balance, expectedB)
	}
}

func TestIdempotency(t *testing.T) {
	accountA, accountB := setupTestAccounts(t)

	// Same transfer with same idempotency key multiple times
	idempotencyKey := "idempotent-transfer-123"
	transferAmount := 25.00

	for i := 0; i < 5; i++ {
		postTransfer(t, accountA, accountB, transferAmount, idempotencyKey)
		time.Sleep(100 * time.Millisecond)
	}

	// Verify the transfer was only applied once
	finalA := getAccount(t, accountA)
	finalB := getAccount(t, accountB)

	expectedA := 1000.00 - transferAmount
	expectedB := 500.00 + transferAmount

	t.Logf("Account A - Final: %.2f, Expected: %.2f", finalA.Balance, expectedA)
	t.Logf("Account B - Final: %.2f, Expected: %.2f", finalB.Balance, expectedB)

	if finalA.Balance != expectedA {
		t.Errorf("Account A balance mismatch after idempotent requests: got %.2f, want %.2f", finalA.Balance, expectedA)
	}

	if finalB.Balance != expectedB {
		t.Errorf("Account B balance mismatch after idempotent requests: got %.2f, want %.2f", finalB.Balance, expectedB)
	}

	// Verify ledger entries
	resp, err := http.Get(testServerURL + "/api/ledger/" + accountA)
	if err != nil {
		t.Fatalf("Failed to get ledger: %v", err)
	}
	defer resp.Body.Close()

	var entries []Entry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		t.Fatalf("Failed to decode ledger: %v", err)
	}

	// Count entries with the reference idempotency key
	count := 0
	for _, entry := range entries {
		if entry.ReferenceID == idempotencyKey {
			count++
		}
	}

	if count != 1 {
		t.Errorf("Expected 1 entry with idempotency key %s, got %d", idempotencyKey, count)
	}
}

func TestDoubleEntryInvariant(t *testing.T) {
	accountA, accountB := setupTestAccounts(t)

	// Try to post an unbalanced entry (debit != credit)
	req := PostEntryRequest{
		IdempotencyKey: "unbalanced-transfer",
		Debits: []EntryRequest{
			{AccountID: accountA, Amount: 100.00},
		},
		Credits: []EntryRequest{
			{AccountID: accountB, Amount: 50.00}, // Different amount
		},
	}

	body, _ := json.Marshal(req)
	resp, err := http.Post(testServerURL+"/api/entries", "application/json", bytes.NewBuffer(body))
	if err != nil {
		t.Fatalf("Failed to post unbalanced entry: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected bad request for unbalanced entry, got %d", resp.StatusCode)
	}

	var postResp PostEntryResponse
	if err := json.NewDecoder(resp.Body).Decode(&postResp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if postResp.Success {
		t.Error("Expected failure for unbalanced entry")
	}

	if postResp.Message == "" {
		t.Error("Expected error message for unbalanced entry")
	}

	// Verify balances didn't change
	finalA := getAccount(t, accountA)
	finalB := getAccount(t, accountB)

	if finalA.Balance != 1000.00 {
		t.Errorf("Account A balance should not have changed: got %.2f", finalA.Balance)
	}

	if finalB.Balance != 500.00 {
		t.Errorf("Account B balance should not have changed: got %.2f", finalB.Balance)
	}
}
