package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// AppState holds the application state with thread-safe access
type AppState struct {
	mu                  sync.RWMutex
	livenessFailCount   int
	readinessFailCount  int
	cpuLoadActive       bool
	allocatedMemory     []byte
	businessOrdersCount uint64
	businessUsersCount  uint64
}

// Global application state
var appState = &AppState{}

// Prometheus metrics
var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)

	livenessStatus = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "app_liveness_status",
			Help: "Current liveness status (0=down, 1=up)",
		},
	)

	readinessStatus = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "app_readiness_status",
			Help: "Current readiness status (0=not ready, 1=ready)",
		},
	)

	cpuLoadActive = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "app_cpu_load_active",
			Help: "CPU load is active (0=inactive, 1=active)",
		},
	)

	memoryAllocatedBytes = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "app_memory_allocated_bytes",
			Help: "Artificially allocated memory in bytes",
		},
	)

	businessOrdersTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "app_business_orders_total",
			Help: "Total number of orders created",
		},
	)

	businessUsersTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "app_business_users_total",
			Help: "Total number of users created",
		},
	)

	businessOperationDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "app_business_operation_duration_seconds",
			Help:    "Duration of business operations",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		},
		[]string{"operation"},
	)
)

func main() {
	// Initialize structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Initialize metrics
	livenessStatus.Set(1)
	readinessStatus.Set(1)

	// Create HTTP server with routes
	mux := http.NewServeMux()

	// Health check endpoints
	mux.HandleFunc("/healthz/live", handleLiveness)
	mux.HandleFunc("/healthz/ready", handleReadiness)

	// Control endpoints
	mux.HandleFunc("POST /control/liveness/fail", handleControlLivenessFail)
	mux.HandleFunc("POST /control/readiness/fail", handleControlReadinessFail)
	mux.HandleFunc("POST /control/reset", handleControlReset)

	// Load generation endpoints
	mux.HandleFunc("POST /load/cpu", handleLoadCPU)
	mux.HandleFunc("POST /load/memory", handleLoadMemory)

	// Business endpoints for traffic simulation
	mux.HandleFunc("POST /api/orders", handleCreateOrder)
	mux.HandleFunc("POST /api/users", handleCreateUser)
	mux.HandleFunc("GET /api/products", handleListProducts)

	// Metrics and info
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/", handleInfo)

	// Wrap with logging middleware
	handler := loggingMiddleware(mux)

	// Create server
	srv := &http.Server{
		Addr:         ":8080",
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		slog.Info("Starting server", "port", 8080)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Server failed", "error", err)
			os.Exit(1)
		}
	}()

	// Wait for interrupt signal for graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("Server forced to shutdown", "error", err)
		os.Exit(1)
	}

	slog.Info("Server stopped")
}

// Middleware for logging all requests
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap response writer to capture status code
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Process request
		next.ServeHTTP(wrapped, r)

		duration := time.Since(start)
		statusStr := strconv.Itoa(wrapped.statusCode)

		// Log request
		slog.Info("HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", wrapped.statusCode,
			"duration_ms", duration.Milliseconds(),
			"remote_addr", r.RemoteAddr,
		)

		// Record metrics
		httpRequestsTotal.WithLabelValues(r.Method, r.URL.Path, statusStr).Inc()
		httpRequestDuration.WithLabelValues(r.Method, r.URL.Path).Observe(duration.Seconds())
	})
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Health check handlers
func handleLiveness(w http.ResponseWriter, r *http.Request) {
	appState.mu.Lock()
	defer appState.mu.Unlock()

	if appState.livenessFailCount > 0 {
		appState.livenessFailCount--
		livenessStatus.Set(0)
		slog.Warn("Liveness check failed", "remaining_failures", appState.livenessFailCount)
		http.Error(w, "liveness check failed", http.StatusServiceUnavailable)
		return
	}

	livenessStatus.Set(1)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}

func handleReadiness(w http.ResponseWriter, r *http.Request) {
	appState.mu.Lock()
	defer appState.mu.Unlock()

	if appState.readinessFailCount > 0 {
		appState.readinessFailCount--
		readinessStatus.Set(0)
		slog.Warn("Readiness check failed", "remaining_failures", appState.readinessFailCount)
		http.Error(w, "readiness check failed", http.StatusServiceUnavailable)
		return
	}

	readinessStatus.Set(1)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}

// Control handlers
func handleControlLivenessFail(w http.ResponseWriter, r *http.Request) {
	countStr := r.URL.Query().Get("count")
	count, err := strconv.Atoi(countStr)
	if err != nil || count < 0 {
		http.Error(w, "invalid count parameter", http.StatusBadRequest)
		return
	}

	appState.mu.Lock()
	appState.livenessFailCount = count
	appState.mu.Unlock()

	slog.Info("Liveness failures configured", "count", count)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Liveness will fail %d times\n", count)
}

func handleControlReadinessFail(w http.ResponseWriter, r *http.Request) {
	countStr := r.URL.Query().Get("count")
	count, err := strconv.Atoi(countStr)
	if err != nil || count < 0 {
		http.Error(w, "invalid count parameter", http.StatusBadRequest)
		return
	}

	appState.mu.Lock()
	appState.readinessFailCount = count
	appState.mu.Unlock()

	slog.Info("Readiness failures configured", "count", count)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Readiness will fail %d times\n", count)
}

func handleControlReset(w http.ResponseWriter, r *http.Request) {
	appState.mu.Lock()
	appState.livenessFailCount = 0
	appState.readinessFailCount = 0
	appState.cpuLoadActive = false
	appState.allocatedMemory = nil
	appState.mu.Unlock()

	livenessStatus.Set(1)
	readinessStatus.Set(1)
	cpuLoadActive.Set(0)
	memoryAllocatedBytes.Set(0)

	runtime.GC() // Force garbage collection

	slog.Info("Application state reset")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "State reset successfully")
}

// Load generation handlers
func handleLoadCPU(w http.ResponseWriter, r *http.Request) {
	durationStr := r.URL.Query().Get("duration")
	if durationStr == "" {
		durationStr = "30s"
	}

	duration, err := time.ParseDuration(durationStr)
	if err != nil {
		http.Error(w, "invalid duration parameter", http.StatusBadRequest)
		return
	}

	appState.mu.Lock()
	appState.cpuLoadActive = true
	appState.mu.Unlock()
	cpuLoadActive.Set(1)

	slog.Info("Starting CPU load", "duration", duration)

	// Start CPU load in background
	go func() {
		end := time.Now().Add(duration)
		cores := runtime.NumCPU()

		// Spawn goroutines for each CPU core
		var wg sync.WaitGroup
		for i := 0; i < cores; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for time.Now().Before(end) {
					// Perform intensive computation
					_ = math.Sqrt(math.Pi)
				}
			}()
		}

		wg.Wait()

		appState.mu.Lock()
		appState.cpuLoadActive = false
		appState.mu.Unlock()
		cpuLoadActive.Set(0)

		slog.Info("CPU load completed")
	}()

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "CPU load started for %s\n", duration)
}

func handleLoadMemory(w http.ResponseWriter, r *http.Request) {
	mbStr := r.URL.Query().Get("mb")
	if mbStr == "" {
		http.Error(w, "mb parameter required", http.StatusBadRequest)
		return
	}

	mb, err := strconv.Atoi(mbStr)
	if err != nil || mb <= 0 {
		http.Error(w, "invalid mb parameter", http.StatusBadRequest)
		return
	}

	durationStr := r.URL.Query().Get("duration")
	if durationStr == "" {
		durationStr = "30s"
	}

	duration, err := time.ParseDuration(durationStr)
	if err != nil {
		http.Error(w, "invalid duration parameter", http.StatusBadRequest)
		return
	}

	bytes := mb * 1024 * 1024

	appState.mu.Lock()
	appState.allocatedMemory = make([]byte, bytes)
	// Fill memory to prevent optimization
	for i := range appState.allocatedMemory {
		appState.allocatedMemory[i] = byte(i % 256)
	}
	appState.mu.Unlock()

	memoryAllocatedBytes.Set(float64(bytes))

	slog.Info("Memory allocated", "mb", mb, "duration", duration)

	// Release memory after duration
	go func() {
		time.Sleep(duration)

		appState.mu.Lock()
		appState.allocatedMemory = nil
		appState.mu.Unlock()

		memoryAllocatedBytes.Set(0)
		runtime.GC() // Force garbage collection

		slog.Info("Memory released")
	}()

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Allocated %d MB for %s\n", mb, duration)
}

// Business endpoint handlers
func handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	timer := prometheus.NewTimer(businessOperationDuration.WithLabelValues("create_order"))
	defer timer.ObserveDuration()

	// Simulate some processing time
	time.Sleep(time.Duration(10+time.Now().UnixNano()%20) * time.Millisecond)

	count := atomic.AddUint64(&appState.businessOrdersCount, 1)
	businessOrdersTotal.Inc()

	slog.Info("Order created", "order_id", count)

	response := map[string]interface{}{
		"order_id": count,
		"status":   "created",
		"message":  "Order created successfully",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func handleCreateUser(w http.ResponseWriter, r *http.Request) {
	timer := prometheus.NewTimer(businessOperationDuration.WithLabelValues("create_user"))
	defer timer.ObserveDuration()

	// Simulate some processing time
	time.Sleep(time.Duration(15+time.Now().UnixNano()%25) * time.Millisecond)

	count := atomic.AddUint64(&appState.businessUsersCount, 1)
	businessUsersTotal.Inc()

	slog.Info("User created", "user_id", count)

	response := map[string]interface{}{
		"user_id": count,
		"status":  "created",
		"message": "User created successfully",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func handleListProducts(w http.ResponseWriter, r *http.Request) {
	timer := prometheus.NewTimer(businessOperationDuration.WithLabelValues("list_products"))
	defer timer.ObserveDuration()

	// Simulate some processing time
	time.Sleep(time.Duration(5+time.Now().UnixNano()%10) * time.Millisecond)

	products := []map[string]interface{}{
		{"id": 1, "name": "Product A", "price": 29.99},
		{"id": 2, "name": "Product B", "price": 49.99},
		{"id": 3, "name": "Product C", "price": 19.99},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"products": products,
		"count":    len(products),
	})
}

// Info handler
func handleInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]interface{}{
		"app":         "k8s-demo-app",
		"version":     "1.0.0",
		"description": "Kubernetes integration demonstration application",
		"endpoints": map[string]string{
			"GET /":                            "This info page",
			"GET /healthz/live":                "Liveness probe",
			"GET /healthz/ready":               "Readiness probe",
			"POST /control/liveness/fail":      "Fail liveness N times (param: count)",
			"POST /control/readiness/fail":     "Fail readiness N times (param: count)",
			"POST /control/reset":              "Reset all state",
			"POST /load/cpu":                   "Generate CPU load (param: duration)",
			"POST /load/memory":                "Allocate memory (params: mb, duration)",
			"POST /api/orders":                 "Create order (business endpoint)",
			"POST /api/users":                  "Create user (business endpoint)",
			"GET /api/products":                "List products (business endpoint)",
			"GET /metrics":                     "Prometheus metrics",
		},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(info)
}
