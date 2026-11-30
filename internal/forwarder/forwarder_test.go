package forwarder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example-org/dd-lite-collector/internal/metrics"
)

func TestSubmit(t *testing.T) {
	var got metrics.Payload
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("DD-API-KEY")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	f := New(srv.URL, "upstream-key", time.Second)
	err := f.Submit(context.Background(), []metrics.Series{{Metric: "a", Points: []metrics.Point{{1, 2}}}})
	if err != nil {
		t.Fatal(err)
	}
	if key != "upstream-key" || len(got.Series) != 1 || got.Series[0].Metric != "a" {
		t.Fatalf("upstream got key=%q payload=%+v", key, got)
	}
}

func TestSubmitUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if err := New(srv.URL, "", time.Second).Submit(context.Background(), nil); err == nil {
		t.Fatal("expected error")
	}
}
