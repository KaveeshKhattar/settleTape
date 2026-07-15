package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Request metrics
	requestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ledger_request_duration_seconds",
			Help:    "Duration of ledger requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "status"},
	)

	requestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ledger_requests_total",
			Help: "Total number of ledger requests",
		},
		[]string{"method", "status"},
	)

	// Account metrics
	accountsCreated = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ledger_accounts_created_total",
			Help: "Total number of accounts created",
		},
	)

	// Entry metrics
	entriesPosted = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ledger_entries_posted_total",
			Help: "Total number of entries posted",
		},
		[]string{"entry_type"},
	)

	// Idempotency metrics
	idempotencyHits = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ledger_idempotency_hits_total",
			Help: "Total number of idempotency cache hits (retries prevented)",
		},
	)

	idempotencyMisses = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ledger_idempotency_misses_total",
			Help: "Total number of idempotency cache misses (new requests)",
		},
	)

	// Balance metrics
	totalBalance = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "ledger_total_balance",
			Help: "Total balance across all accounts",
		},
	)

	// Error metrics
	errorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ledger_errors_total",
			Help: "Total number of ledger errors",
		},
		[]string{"error_type"},
	)
)

// RecordRequest records a request metric
func RecordRequest(method, status string, duration float64) {
	requestDuration.WithLabelValues(method, status).Observe(duration)
	requestsTotal.WithLabelValues(method, status).Inc()
}

// RecordAccountCreated records an account creation
func RecordAccountCreated() {
	accountsCreated.Inc()
}

// RecordEntryPosted records an entry posting
func RecordEntryPosted(entryType string) {
	entriesPosted.WithLabelValues(entryType).Inc()
}

// RecordIdempotencyHit records an idempotency cache hit
func RecordIdempotencyHit() {
	idempotencyHits.Inc()
}

// RecordIdempotencyMiss records an idempotency cache miss
func RecordIdempotencyMiss() {
	idempotencyMisses.Inc()
}

// RecordError records an error
func RecordError(errorType string) {
	errorsTotal.WithLabelValues(errorType).Inc()
}

// UpdateTotalBalance updates the total balance gauge
func UpdateTotalBalance(balance float64) {
	totalBalance.Set(balance)
}
