// Package api assembles the HTTP route table and handlers for the API process.
package api

import (
	"log/slog"
	"net/http"
	"sync/atomic"

	"github.com/redis/go-redis/v9"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/chaos"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/telemetry"
)

// VersionInfo is the build metadata surfaced by GET /version and the home page.
type VersionInfo struct {
	Version   string
	Commit    string
	BuildTime string
	Flavour   string
}

// Server holds the shared dependencies for every HTTP handler.
type Server struct {
	store   *contacts.Store
	rdb     *redis.Client
	chaos   *chaos.Chaos // nil when CHAOS_ENABLED is false
	version VersionInfo

	serviceName string
	draining    atomic.Bool
}

func NewServer(store *contacts.Store, rdb *redis.Client, c *chaos.Chaos, vi VersionInfo, serviceName string) *Server {
	return &Server{
		store:       store,
		rdb:         rdb,
		chaos:       c,
		version:     vi,
		serviceName: serviceName,
	}
}

// SetDraining flips the readiness flag. The API calls it at the start of
// graceful shutdown so the load balancer stops routing new traffic here while
// in-flight requests drain.
func (s *Server) SetDraining(v bool) { s.draining.Store(v) }
func (s *Server) Draining() bool     { return s.draining.Load() }

// Handler builds the full route table with middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Observability and metadata.
	mux.HandleFunc("GET /", s.handleHome)
	mux.HandleFunc("GET /version", s.handleVersion)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.Handle("GET /metrics", telemetry.MetricsHandler())

	// The contact API.
	mux.HandleFunc("POST /contacts", s.handleCreateContact)
	mux.HandleFunc("GET /contacts", s.handleListContacts)
	mux.HandleFunc("GET /contacts/{id}", s.handleGetContact)
	mux.HandleFunc("DELETE /contacts/{id}", s.handleDeleteContact)

	// Chaos endpoints exist only when CHAOS_ENABLED is true; otherwise the
	// paths simply 404.
	if s.chaos != nil {
		mux.HandleFunc("POST /chaos/leak", s.handleChaosLeak)
		mux.HandleFunc("POST /chaos/latency", s.handleChaosLatency)
		mux.HandleFunc("POST /chaos/500", s.handleChaos500)
		mux.HandleFunc("POST /chaos/slow-start", s.handleChaosSlowStart)
		mux.HandleFunc("POST /chaos/reset", s.handleChaosReset)
		mux.HandleFunc("GET /chaos/status", s.handleChaosStatus)
	}

	// Middleware order, outermost last:
	//   recoverer -> RED+trace -> chaos(latency/500) -> mux
	// Chaos sits inside RED so injected latency and 500s show up in the RED
	// metrics and error budget — that is how the drills are detected.
	var h http.Handler = mux
	if s.chaos != nil {
		h = s.chaos.Middleware(h)
	}
	h = telemetry.RedAndTrace(s.serviceName)(h)
	h = recoverer(h)

	return h
}

// recoverer converts a panic in any handler into a logged 500 rather than
// letting the whole process crash.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.ErrorContext(r.Context(), "panic recovered", "panic", rec, "path", r.URL.Path)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
