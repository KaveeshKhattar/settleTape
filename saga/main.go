package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type OrchestratorServer struct {
	port         string
	orchestrator *Orchestrator
}

type PingResponse struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

type ClusterTopologyResponse struct {
	Shards []Shard `json:"shards"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9000"
	}

	// Initialize database connection
	dbConfig := NewDBConfig()
	db, err := ConnectDB(dbConfig)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize shards from environment
	shards := loadShardsFromEnv()
	if len(shards) == 0 {
		log.Fatal("No shards configured. Set SHARDS environment variable.")
	}

	// Initialize orchestrator
	store := NewSagaStore(db)
	orch := NewOrchestrator(store, shards)

	server := &OrchestratorServer{
		port:         port,
		orchestrator: orch,
	}

	http.HandleFunc("/ping", server.handlePing)
	http.HandleFunc("/health", server.handleHealth)
	http.HandleFunc("/metrics", promhttp.Handler().ServeHTTP)
	http.HandleFunc("/topology", server.handleTopology)
	http.HandleFunc("/api/transfers", server.handleCreateTransfer)
	http.HandleFunc("/api/transfers/", server.handleGetTransfer)

	// Recover pending sagas on startup
	orch.RecoverPendingSagas()

	log.Printf("Saga orchestrator starting on port %s with %d shards", port, len(shards))
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start orchestrator: %v", err)
	}
}

func (s *OrchestratorServer) handleTopology(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := ClusterTopologyResponse{
		Shards: s.orchestrator.shards,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (s *OrchestratorServer) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CreateSagaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" || req.Amount <= 0 {
		http.Error(w, "Invalid request parameters", http.StatusBadRequest)
		return
	}

	saga, err := s.orchestrator.CreateTransfer(req.FromAccount, req.ToAccount, req.Amount)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(saga)
}

func (s *OrchestratorServer) handleGetTransfer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sagaID := r.URL.Path[len("/api/transfers/"):]
	if sagaID == "" {
		http.Error(w, "Saga ID is required", http.StatusBadRequest)
		return
	}

	saga, err := s.orchestrator.store.GetSaga(sagaID)
	if err != nil {
		if err.Error() == fmt.Sprintf("saga not found: %s", sagaID) {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(saga)
}

func (s *OrchestratorServer) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := PingResponse{
		Type:   "orchestrator",
		Status: "ok",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (s *OrchestratorServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "healthy")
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
