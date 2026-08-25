package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/storage"
)

// handleVersion returns the build metadata injected at link time. The "flavour"
// field is the visible difference between v1 and v2 that makes a blue-green or
// canary rollout observable without kubectl.
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"version":  s.version.Version,
		"commit":   s.version.Commit,
		"built_at": s.version.BuildTime,
		"flavour":  s.version.Flavour,
	})
}

// handleHealthz is the liveness probe: is this process alive and able to
// respond? If we got here, yes. It deliberately does NOT check dependencies —
// that is /readyz's job, and conflating the two is a classic outage cause.
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReadyz is the readiness probe: can this process serve traffic right
// now? It checks the actual dependencies and reports the first failure.
func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if s.Draining() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unready", "reason": "shutting down",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unready", "reason": "postgres unreachable: " + err.Error(),
		})
		return
	}
	if err := s.rdb.Ping(ctx).Err(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unready", "reason": "redis unreachable: " + err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// handleCreateContact stores a contact and enqueues an async "greet" job for
// the worker. The job carries the current trace context so the worker's span
// becomes a child of this request's span.
func (s *Server) handleCreateContact(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	ctx := r.Context()
	contact, err := s.store.Create(ctx, name)
	if err != nil {
		slog.ErrorContext(ctx, "create contact failed", "error", err)
		writeError(w, http.StatusInternalServerError, "could not create contact")
		return
	}

	// The contact is created; a failure to enqueue the job is logged but does
	// not fail the request — the write succeeded.
	if err := s.enqueueGreet(ctx, contact.ID); err != nil {
		slog.ErrorContext(ctx, "enqueue greet job failed", "contact_id", contact.ID, "error", err)
	}

	slog.InfoContext(ctx, "contact created", "contact_id", contact.ID)
	writeJSON(w, http.StatusCreated, contact)
}

func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.List(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "list contacts failed", "error", err)
		writeError(w, http.StatusInternalServerError, "could not list contacts")
		return
	}
	writeJSON(w, http.StatusOK, all)
}

func (s *Server) handleGetContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	contact, err := s.store.Get(r.Context(), id)
	if errors.Is(err, contacts.ErrNotFound) {
		writeError(w, http.StatusNotFound, "contact not found")
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "get contact failed", "error", err)
		writeError(w, http.StatusInternalServerError, "could not fetch contact")
		return
	}
	writeJSON(w, http.StatusOK, contact)
}

func (s *Server) handleDeleteContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	if err := s.store.Delete(r.Context(), id); err != nil {
		if errors.Is(err, contacts.ErrNotFound) {
			writeError(w, http.StatusNotFound, "contact not found")
			return
		}
		slog.ErrorContext(r.Context(), "delete contact failed", "error", err)
		writeError(w, http.StatusInternalServerError, "could not delete contact")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- helpers ---------------------------------------------------------

type job struct {
	Type         string            `json:"type"`
	ContactID    int64             `json:"contact_id"`
	TraceContext map[string]string `json:"trace_context,omitempty"`
}

// enqueueGreet serialises a job and injects the current span's trace context so
// the worker can continue the same trace.
func (s *Server) enqueueGreet(ctx context.Context, contactID int64) error {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	payload, err := json.Marshal(job{
		Type:         "greet",
		ContactID:    contactID,
		TraceContext: map[string]string(carrier),
	})
	if err != nil {
		return err
	}
	return storage.EnqueueJob(ctx, s.rdb, payload)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
