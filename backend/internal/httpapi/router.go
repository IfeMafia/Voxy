package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/ifemafia/voxy/backend/internal/config"
)

type contextKey string

const requestIDKey contextKey = "request_id"

// NewRouter returns the health/readiness router with no module
// dependencies (module routes answer 503 until wired with a database).
func NewRouter(cfg config.Config) http.Handler {
	return NewRouterWithDeps(cfg, Dependencies{UploadMaxBytes: cfg.UploadMaxBytes})
}

// NewRouterWithDeps wires the Sprint 1 modules (auth, businesses, catalog)
// behind the Sprint 0 middleware: request IDs, recovery, logging, CORS.
func NewRouterWithDeps(cfg config.Config, deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /api/v1/health", health)
	mux.HandleFunc("GET /ready", readiness(cfg))
	mux.HandleFunc("GET /api/v1/ready", readiness(cfg))

	// Auth (IFE-61)
	mux.HandleFunc("POST /api/v1/auth/signup", deps.signup)
	mux.HandleFunc("POST /api/v1/auth/login", deps.login)
	mux.HandleFunc("GET /api/v1/auth/me", deps.requireAuth(deps.me))
	mux.HandleFunc("POST /api/v1/auth/forgot-password", deps.forgotPassword)
	mux.HandleFunc("POST /api/v1/auth/reset-password", deps.resetPassword)
	mux.HandleFunc("POST /api/v1/auth/verify-otp", deps.verifyOTP)
	mux.HandleFunc("POST /api/v1/auth/change-password", deps.requireAuth(deps.changePassword))
	mux.HandleFunc("POST /api/v1/auth/logout", deps.requireAuth(deps.logout))

	// Businesses (IFE-62). GET /businesses/by-slug/{slug} and
	// GET /businesses/{businessId}/products overlap in Go's mux, so one
	// dispatch handler serves both documented paths.
	mux.HandleFunc("GET /api/v1/businesses/{id}/{rest}", deps.businessSubresource)
	mux.HandleFunc("GET /api/v1/businesses/{id}", deps.requireAuth(deps.getBusiness))
	mux.HandleFunc("PATCH /api/v1/businesses/{id}", deps.requireAuth(deps.updateBusiness))
	mux.HandleFunc("POST /api/v1/businesses/{id}/pause-orders", deps.requireAuth(deps.pauseOrders))
	mux.HandleFunc("POST /api/v1/businesses/{id}/resume-orders", deps.requireAuth(deps.resumeOrders))

	// Catalog and inventory (IFE-66, IFE-69 service layer)
	mux.HandleFunc("GET /api/v1/products", deps.listPublicProducts)
	mux.HandleFunc("POST /api/v1/products", deps.requireAuth(deps.createProduct))
	mux.HandleFunc("GET /api/v1/products/{id}", deps.optionalAuth(deps.getProduct))
	mux.HandleFunc("PATCH /api/v1/products/{id}", deps.requireAuth(deps.updateProduct))
	mux.HandleFunc("PATCH /api/v1/products/{id}/availability", deps.requireAuth(deps.setAvailability))
	mux.HandleFunc("DELETE /api/v1/products/{id}", deps.requireAuth(deps.deleteProduct))
	mux.HandleFunc("POST /api/v1/upload", deps.requireAuth(deps.uploadImage))

	mux.HandleFunc("/", notFound)
	return chain(mux, requestID, recoverer, logger, cors(cfg.AllowedOrigins))
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "voxy-backend",
	})
}

func readiness(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		database := "not_configured"
		if cfg.DatabaseURL != "" {
			database = "configured"
		}
		writeJSON(w, r, http.StatusOK, map[string]any{
			"status":      "ready",
			"service":     "voxy-backend",
			"environment": cfg.Environment,
			"checks": map[string]string{
				"config":   "ok",
				"database": database,
			},
		})
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusNotFound, "NOT_FOUND", "route not found")
}

type envelope struct {
	Data      any       `json:"data"`
	Error     *apiError `json:"error"`
	RequestID string    `json:"requestId"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Data: data, RequestID: RequestID(r)})
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{
		Error:     &apiError{Code: code, Message: message},
		RequestID: RequestID(r),
	})
}

// RequestID returns the request ID assigned by middleware, if any.
func RequestID(r *http.Request) string {
	if value, ok := r.Context().Value(requestIDKey).(string); ok {
		return value
	}
	return ""
}

type middleware func(http.Handler) http.Handler

func chain(handler http.Handler, middlewares ...middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req_unknown"
	}
	return "req_" + hex.EncodeToString(b[:])
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("panic recovered", "request_id", RequestID(r), "panic", recovered)
				writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		slog.Info("http request",
			"request_id", RequestID(r),
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func cors(allowedOrigins []string) middleware {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-ID")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
