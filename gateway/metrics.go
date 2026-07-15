package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Request metrics
	requestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_request_duration_seconds",
			Help:    "Duration of gateway requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route", "status"},
	)

	requestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_requests_total",
			Help: "Total number of gateway requests",
		},
		[]string{"method", "route", "status"},
	)

	// Routing metrics
	requestsRoutedToShard = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_requests_routed_to_shard_total",
			Help: "Total number of requests routed to shards",
		},
		[]string{"shard_id"},
	)

	requestsRoutedToOrchestrator = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "gateway_requests_routed_to_orchestrator_total",
			Help: "Total number of requests routed to orchestrator",
		},
	)

	crossShardRequests = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "gateway_cross_shard_requests_total",
			Help: "Total number of cross-shard requests",
		},
	)

	singleShardRequests = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "gateway_single_shard_requests_total",
			Help: "Total number of single-shard requests",
		},
	)

	// Shard latency metrics
	shardLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_shard_latency_seconds",
			Help:    "Latency to shard in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"shard_id"},
	)

	orchestratorLatency = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gateway_orchestrator_latency_seconds",
			Help:    "Latency to orchestrator in seconds",
			Buckets: prometheus.DefBuckets,
		},
	)

	// Error metrics
	errorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_errors_total",
			Help: "Total number of gateway errors",
		},
		[]string{"error_type"},
	)

	shardErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_shard_errors_total",
			Help: "Total number of shard errors",
		},
		[]string{"shard_id", "error_type"},
	)
)

// RecordRequest records a request metric
func RecordRequest(method, route, status string, duration float64) {
	requestDuration.WithLabelValues(method, route, status).Observe(duration)
	requestsTotal.WithLabelValues(method, route, status).Inc()
}

// RecordRoutedToShard records routing to shard
func RecordRoutedToShard(shardID string) {
	requestsRoutedToShard.WithLabelValues(shardID).Inc()
}

// RecordRoutedToOrchestrator records routing to orchestrator
func RecordRoutedToOrchestrator() {
	requestsRoutedToOrchestrator.Inc()
}

// RecordCrossShardRequest records cross-shard request
func RecordCrossShardRequest() {
	crossShardRequests.Inc()
}

// RecordSingleShardRequest records single-shard request
func RecordSingleShardRequest() {
	singleShardRequests.Inc()
}

// RecordShardLatency records shard latency
func RecordShardLatency(shardID string, duration float64) {
	shardLatency.WithLabelValues(shardID).Observe(duration)
}

// RecordOrchestratorLatency records orchestrator latency
func RecordOrchestratorLatency(duration float64) {
	orchestratorLatency.Observe(duration)
}

// RecordError records error
func RecordError(errorType string) {
	errorsTotal.WithLabelValues(errorType).Inc()
}

// RecordShardError records shard error
func RecordShardError(shardID, errorType string) {
	shardErrors.WithLabelValues(shardID, errorType).Inc()
}
