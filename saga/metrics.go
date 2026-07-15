package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Saga lifecycle metrics
	sagasCreated = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "saga_sagas_created_total",
			Help: "Total number of sagas created",
		},
	)

	sagasCompleted = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "saga_sagas_completed_total",
			Help: "Total number of sagas completed successfully",
		},
	)

	sagasCompensated = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "saga_sagas_compensated_total",
			Help: "Total number of sagas compensated",
		},
	)

	sagasFailed = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "saga_sagas_failed_total",
			Help: "Total number of sagas failed",
		},
	)

	// Saga duration metrics
	sagaDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "saga_duration_seconds",
			Help:    "Duration of saga execution in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"status"},
	)

	// Step metrics
	stepsExecuted = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "saga_steps_executed_total",
			Help: "Total number of saga steps executed",
		},
		[]string{"step_type", "status"},
	)

	stepDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "saga_step_duration_seconds",
			Help:    "Duration of saga step execution in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"step_type"},
	)

	// Recovery metrics
	sagasRecovered = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "saga_sagas_recovered_total",
			Help: "Total number of sagas recovered after crash",
		},
	)

	pendingSagas = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "saga_pending_sagas",
			Help: "Number of currently pending sagas",
		},
	)

	// Transfer metrics
	transfersTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "saga_transfers_total",
			Help: "Total number of transfers",
		},
		[]string{"status"},
	)

	transferAmount = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "saga_transfer_amount",
			Help:    "Transfer amount distribution",
			Buckets: []float64{10, 50, 100, 500, 1000, 5000, 10000},
		},
	)

	// Error metrics
	errorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "saga_errors_total",
			Help: "Total number of saga errors",
		},
		[]string{"error_type"},
	)
)

// RecordSagaCreated records saga creation
func RecordSagaCreated() {
	sagasCreated.Inc()
}

// RecordSagaCompleted records successful saga completion
func RecordSagaCompleted(duration float64) {
	sagasCompleted.Inc()
	sagaDuration.WithLabelValues("completed").Observe(duration)
}

// RecordSagaCompensated records saga compensation
func RecordSagaCompensated(duration float64) {
	sagasCompensated.Inc()
	sagaDuration.WithLabelValues("compensated").Observe(duration)
}

// RecordSagaFailed records saga failure
func RecordSagaFailed(duration float64) {
	sagasFailed.Inc()
	sagaDuration.WithLabelValues("failed").Observe(duration)
}

// RecordStepExecuted records step execution
func RecordStepExecuted(stepType, status string, duration float64) {
	stepsExecuted.WithLabelValues(stepType, status).Inc()
	stepDuration.WithLabelValues(stepType).Observe(duration)
}

// RecordSagaRecovered records saga recovery
func RecordSagaRecovered() {
	sagasRecovered.Inc()
}

// UpdatePendingSagas updates pending sagas gauge
func UpdatePendingSagas(count int) {
	pendingSagas.Set(float64(count))
}

// RecordTransfer records transfer
func RecordTransfer(status string, amount float64) {
	transfersTotal.WithLabelValues(status).Inc()
	transferAmount.Observe(amount)
}

// RecordError records error
func RecordError(errorType string) {
	errorsTotal.WithLabelValues(errorType).Inc()
}
