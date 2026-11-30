// Package intake serves the metrics intake HTTP API.
package intake

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/example-org/dd-lite-collector/internal/auth"
	"github.com/example-org/dd-lite-collector/internal/metrics"
)

// Sink receives accepted series, for example a Forwarder.
type Sink interface {
	Submit(ctx context.Context, series []metrics.Series) error
}

type Handler struct {
	Sink         Sink
	GlobalTags   []string
	MaxBodyBytes int64
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{"errors": []string{"method not allowed"}})
		return
	}
	body := http.MaxBytesReader(w, r.Body, h.MaxBodyBytes)
	var p metrics.Payload
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"errors": []string{"invalid JSON payload"}})
		return
	}
	if err := p.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"errors": []string{err.Error()}})
		return
	}
	extra := append([]string{}, h.GlobalTags...)
	if c, ok := auth.ClaimsFromContext(r.Context()); ok {
		extra = append(extra, "api_key_id:"+c.APIKeyID)
	}
	for i := range p.Series {
		p.Series[i].Tags = append(p.Series[i].Tags, extra...)
	}
	if err := h.Sink.Submit(r.Context(), p.Series); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"errors": []string{"upstream unavailable"}})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]interface{}{"status": "ok", "accepted": len(p.Series)})
}

// Health always reports ok; it exists for load balancer checks.
func Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
