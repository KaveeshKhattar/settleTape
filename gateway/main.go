package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Gateway struct {
	port         string
	router       *ShardRouter
	orchestratorURL string
}

type PingResponse struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type TopologyResponse struct {
	Shards []Shard `json:"shards"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Initialize shards from environment
	shards := loadShardsFromEnv()
	if len(shards) == 0 {
		log.Fatal("No shards configured. Set SHARDS environment variable.")
	}

	// Get orchestrator URL
	orchestratorURL := os.Getenv("ORCHESTRATOR_URL")
	if orchestratorURL == "" {
		orchestratorURL = "http://localhost:9000"
	}

	gw := &Gateway{
		port:           port,
		router:         NewShardRouter(shards),
		orchestratorURL: orchestratorURL,
	}

	http.HandleFunc("/ping", gw.handlePing)
	http.HandleFunc("/health", gw.handleHealth)
	http.HandleFunc("/metrics", promhttp.Handler().ServeHTTP)
	http.HandleFunc("/topology", gw.handleTopology)
	http.HandleFunc("/api/accounts", gw.handleCreateAccount)
	http.HandleFunc("/api/accounts/", gw.handleGetAccount)
	http.HandleFunc("/api/entries", gw.handlePostEntry)
	http.HandleFunc("/api/ledger/", gw.handleGetLedger)

	log.Printf("Gateway starting on port %s with %d shards", port, len(shards))
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start gateway: %v", err)
	}
}

func (g *Gateway) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := PingResponse{
		Type:   "gateway",
		Status: "ok",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "healthy")
}

func (g *Gateway) handleTopology(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := TopologyResponse{
		Shards: g.router.GetAllShards(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (g *Gateway) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	// Parse to get account ID
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	accountID, ok := req["id"].(string)
	if !ok || accountID == "" {
		http.Error(w, "Account ID is required", http.StatusBadRequest)
		return
	}

	// Route to appropriate shard
	shard, err := g.router.GetShardForAccount(accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Proxy request to shard
	g.proxyRequest(w, r, shard, "/api/accounts", body)
}

func (g *Gateway) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	accountID := r.URL.Path[len("/api/accounts/"):]
	if accountID == "" {
		http.Error(w, "Account ID is required", http.StatusBadRequest)
		return
	}

	// Route to appropriate shard
	shard, err := g.router.GetShardForAccount(accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Proxy request to shard
	g.proxyRequest(w, r, shard, r.URL.Path, nil)
}

func (g *Gateway) handlePostEntry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	// Parse request
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Extract account IDs from debits and credits
	var accountIDs []string
	
	if debits, ok := req["debits"].([]interface{}); ok {
		for _, debit := range debits {
			if debitMap, ok := debit.(map[string]interface{}); ok {
				if accountID, ok := debitMap["account_id"].(string); ok {
					accountIDs = append(accountIDs, accountID)
				}
			}
		}
	}
	
	if credits, ok := req["credits"].([]interface{}); ok {
		for _, credit := range credits {
			if creditMap, ok := credit.(map[string]interface{}); ok {
				if accountID, ok := creditMap["account_id"].(string); ok {
					accountIDs = append(accountIDs, accountID)
				}
			}
		}
	}

	if len(accountIDs) == 0 {
		http.Error(w, "No accounts specified in debits or credits", http.StatusBadRequest)
		return
	}

	// Check if all accounts are on the same shard
	sameShard, err := g.router.AreAccountsOnSameShard(accountIDs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !sameShard {
		// Cross-shard operation - route to orchestrator
		g.routeToOrchestrator(w, r, body)
		return
	}

	// All accounts on same shard - route to that shard
	shard, err := g.router.GetShardForAccount(accountIDs[0])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Proxy request to shard
	g.proxyRequest(w, r, shard, "/api/entries", body)
}

func (g *Gateway) handleGetLedger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	accountID := r.URL.Path[len("/api/ledger/"):]
	if accountID == "" {
		http.Error(w, "Account ID is required", http.StatusBadRequest)
		return
	}

	// Route to appropriate shard
	shard, err := g.router.GetShardForAccount(accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Proxy request to shard
	g.proxyRequest(w, r, shard, r.URL.Path, nil)
}

func (g *Gateway) proxyRequest(w http.ResponseWriter, r *http.Request, shard *Shard, path string, body []byte) {
	// Build target URL
	targetURL := shard.URL() + path

	// Create new request
	var proxyReq *http.Request
	var err error

	if body != nil {
		proxyReq, err = http.NewRequest(r.Method, targetURL, bytes.NewBuffer(body))
	} else {
		proxyReq, err = http.NewRequest(r.Method, targetURL, nil)
	}

	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create proxy request: %v", err), http.StatusInternalServerError)
		return
	}

	// Copy headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Execute request
	client := &http.Client{}
	resp, err := client.Do(proxyReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to reach shard: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Copy status code
	w.WriteHeader(resp.StatusCode)

	// Copy response body
	io.Copy(w, resp.Body)
}

func loadShardsFromEnv() []Shard {
	shardsEnv := os.Getenv("SHARDS")
	if shardsEnv == "" {
		return nil
	}

	shardStrings := strings.Split(shardsEnv, ",")
	shards := make([]Shard, 0, len(shardStrings))

	for _, shardStr := range shardStrings {
		parts := strings.Split(strings.TrimSpace(shardStr), ":")
		if len(parts) != 3 {
			log.Printf("Invalid shard format: %s (expected id:host:port)", shardStr)
			continue
		}

		shards = append(shards, Shard{
			ID:   parts[0],
			Host: parts[1],
			Port: parts[2],
		})
	}

	return shards
}

func (g *Gateway) routeToOrchestrator(w http.ResponseWriter, r *http.Request, body []byte) {
	// Parse the request to extract transfer details
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Extract account IDs from debits and credits
	var fromAccount, toAccount string
	var amount float64

	if debits, ok := req["debits"].([]interface{}); ok && len(debits) > 0 {
		if debitMap, ok := debits[0].(map[string]interface{}); ok {
			if accountID, ok := debitMap["account_id"].(string); ok {
				fromAccount = accountID
			}
			if amt, ok := debitMap["amount"].(float64); ok {
				amount = amt
			}
		}
	}

	if credits, ok := req["credits"].([]interface{}); ok && len(credits) > 0 {
		if creditMap, ok := credits[0].(map[string]interface{}); ok {
			if accountID, ok := creditMap["account_id"].(string); ok {
				toAccount = accountID
			}
		}
	}

	if fromAccount == "" || toAccount == "" || amount <= 0 {
		http.Error(w, "Invalid transfer request", http.StatusBadRequest)
		return
	}

	// Create transfer request for orchestrator
	transferReq := map[string]interface{}{
		"from_account": fromAccount,
		"to_account":   toAccount,
		"amount":       amount,
	}

	transferBody, err := json.Marshal(transferReq)
	if err != nil {
		http.Error(w, "Failed to create transfer request", http.StatusInternalServerError)
		return
	}

	// Proxy to orchestrator
	targetURL := g.orchestratorURL + "/api/transfers"
	proxyReq, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(transferBody))
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create proxy request: %v", err), http.StatusInternalServerError)
		return
	}

	// Copy headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Execute request
	client := &http.Client{}
	resp, err := client.Do(proxyReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to reach orchestrator: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Copy status code
	w.WriteHeader(resp.StatusCode)

	// Copy response body
	io.Copy(w, resp.Body)
}
