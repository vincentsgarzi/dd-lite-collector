// Command collector runs the dd-lite metrics intake and forwarder.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example-org/dd-lite-collector/internal/auth"
	"github.com/example-org/dd-lite-collector/internal/config"
	"github.com/example-org/dd-lite-collector/internal/forwarder"
	"github.com/example-org/dd-lite-collector/internal/intake"
	"github.com/example-org/dd-lite-collector/internal/server"
)

func main() {
	cfgPath := flag.String("config", "collector.yaml", "path to the YAML config file")
	mint := flag.String("mint-token", "", "print an intake token for this API key ID and exit (local testing)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	v, err := auth.NewVerifier([]byte(os.Getenv(cfg.Auth.SecretEnv)), cfg.Auth.Issuer, cfg.Auth.Audience)
	if err != nil {
		log.Fatalf("%v (set %s)", err, cfg.Auth.SecretEnv)
	}
	if *mint != "" {
		tok, err := v.Issue(*mint, "", time.Hour)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(tok)
		return
	}

	fwd := forwarder.New(cfg.UpstreamURL, os.Getenv("DD_LITE_UPSTREAM_API_KEY"), cfg.Forwarder.Timeout)
	in := &intake.Handler{Sink: fwd, GlobalTags: cfg.Tags, MaxBodyBytes: cfg.Forwarder.MaxBodyBytes}
	srv := server.New(cfg.ListenAddr, server.Handler(v, in))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("dd-lite-collector listening on %s (HTTP/1.1 and h2c)", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
