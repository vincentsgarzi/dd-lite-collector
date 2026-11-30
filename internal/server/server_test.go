package server

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"github.com/example-org/dd-lite-collector/internal/auth"
	"github.com/example-org/dd-lite-collector/internal/intake"
	"github.com/example-org/dd-lite-collector/internal/metrics"
)

type nopSink struct{}

func (nopSink) Submit(context.Context, []metrics.Series) error { return nil }

func h2cClient() *http.Client {
	return &http.Client{Transport: &http2.Transport{
		AllowHTTP: true,
		DialTLS: func(network, addr string, _ *tls.Config) (net.Conn, error) {
			return net.Dial(network, addr)
		},
	}}
}

func TestH2CEndToEnd(t *testing.T) {
	v, err := auth.NewVerifier([]byte("0123456789abcdef0123456789abcdef"), "dd-lite", "dd-lite-intake")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(v, &intake.Handler{Sink: nopSink{}, MaxBodyBytes: 1 << 20}))
	defer srv.Close()

	c := h2cClient()
	resp, err := c.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ProtoMajor != 2 {
		t.Fatalf("healthz: status=%d proto=%s", resp.StatusCode, resp.Proto)
	}

	tok, _ := v.Issue("key-1", "", time.Minute)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v2/series",
		strings.NewReader(`{"series":[{"metric":"m","points":[[1,1]]}]}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err = c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || resp.ProtoMajor != 2 {
		t.Fatalf("series: status=%d proto=%s", resp.StatusCode, resp.Proto)
	}

	// HTTP/1.1 clients still work.
	resp, err = http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.ProtoMajor != 1 {
		t.Fatalf("expected HTTP/1.1, got %s", resp.Proto)
	}
}
