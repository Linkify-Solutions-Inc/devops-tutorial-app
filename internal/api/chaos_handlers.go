package api

import (
	"net/http"
	"strconv"
	"time"
)

// handleChaosLeak starts a memory-leak goroutine. Repeat calls start more.
func (s *Server) handleChaosLeak(w http.ResponseWriter, r *http.Request) {
	s.chaos.StartLeak()
	writeJSON(w, http.StatusOK, map[string]string{"status": "leaking"})
}

// handleChaosLatency injects a fixed latency into subsequent requests.
// Query: ?ms=500
func (s *Server) handleChaosLatency(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms < 0 {
		writeError(w, http.StatusBadRequest, "ms query parameter must be a non-negative integer")
		return
	}
	s.chaos.SetLatency(time.Duration(ms) * time.Millisecond)
	writeJSON(w, http.StatusOK, map[string]any{"status": "latency injected", "ms": ms})
}

// handleChaos500 makes a percentage of subsequent requests fail with 500.
// Query: ?rate=0.25
func (s *Server) handleChaos500(w http.ResponseWriter, r *http.Request) {
	rate, err := strconv.ParseFloat(r.URL.Query().Get("rate"), 64)
	if err != nil || rate < 0 || rate > 1 {
		writeError(w, http.StatusBadRequest, "rate query parameter must be a float in [0,1]")
		return
	}
	s.chaos.SetFailRate(rate)
	writeJSON(w, http.StatusOK, map[string]any{"status": "failure rate set", "rate": rate})
}

// handleChaosSlowStart makes the NEXT startup take 90s, by writing a marker
// file that boot reads before opening the listener.
func (s *Server) handleChaosSlowStart(w http.ResponseWriter, r *http.Request) {
	if err := s.chaos.ArmSlowStart(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not arm slow start: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "slow start armed for next boot"})
}

// handleChaosReset clears effects. No query param resets everything; ?target=
// resets one of latency, 500, leak or slow-start.
func (s *Server) handleChaosReset(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	if target == "" {
		s.chaos.Reset()
	} else {
		s.chaos.ResetTarget(target)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// handleChaosStatus reports the current chaos state, so a drill is observable.
func (s *Server) handleChaosStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"latency_ms":       s.chaos.Latency().Milliseconds(),
		"fail_rate":        s.chaos.FailRate(),
		"leaking":          s.chaos.Leaking(),
		"slow_start_armed": s.chaos.SlowStartArmed(),
	})
}
