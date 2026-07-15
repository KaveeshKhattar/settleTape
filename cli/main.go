package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type OrchestratorPingResponse struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

type ClusterTopologyResponse struct {
	Shards []string `json:"shards"`
}

func main() {
	orchestratorURL := os.Getenv("ORCHESTRATOR_URL")
	if orchestratorURL == "" {
		orchestratorURL = "http://localhost:9000"
	}

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "topology":
			showTopology(orchestratorURL)
		case "ping":
			pingOrchestrator(orchestratorURL)
		default:
			fmt.Println("Usage: cli [topology|ping]")
			os.Exit(1)
		}
	} else {
		showTopology(orchestratorURL)
	}
}

func pingOrchestrator(url string) {
	resp, err := http.Get(url + "/ping")
	if err != nil {
		fmt.Printf("Error pinging orchestrator: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("Error reading response: %v\n", err)
		os.Exit(1)
	}

	var pingResp OrchestratorPingResponse
	if err := json.Unmarshal(body, &pingResp); err != nil {
		fmt.Printf("Error parsing response: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Orchestrator Status: %s\n", pingResp.Status)
	fmt.Printf("Type: %s\n", pingResp.Type)
}

func showTopology(url string) {
	resp, err := http.Get(url + "/topology")
	if err != nil {
		fmt.Printf("Error fetching topology: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("Error reading response: %v\n", err)
		os.Exit(1)
	}

	var topoResp ClusterTopologyResponse
	if err := json.Unmarshal(body, &topoResp); err != nil {
		fmt.Printf("Error parsing response: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Cluster Topology:")
	fmt.Println("===============")
	if len(topoResp.Shards) == 0 {
		fmt.Println("No shards registered")
	} else {
		for _, shard := range topoResp.Shards {
			fmt.Printf("- %s\n", shard)
		}
	}
}
