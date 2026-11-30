// Package server builds the collector's HTTP server.
package server

import (
	"net/http"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"github.com/example-org/dd-lite-collector/internal/auth"
	"github.com/example-org/dd-lite-collector/internal/intake"
)

// Handler returns the routed handler. Agents inside the cluster speak
// cleartext HTTP/2 (h2c) to the collector, so the mux is wrapped with h2c.
func Handler(v *auth.Verifier, in *intake.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/v2/series", v.Middleware(in))
	mux.HandleFunc("/healthz", intake.Health)
	return h2c.NewHandler(mux, &http2.Server{
		MaxConcurrentStreams: 250,
		IdleTimeout:          2 * time.Minute,
	})
}

func New(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}
