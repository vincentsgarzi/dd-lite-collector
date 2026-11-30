package intake

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/example-org/dd-lite-collector/internal/auth"
	"github.com/example-org/dd-lite-collector/internal/metrics"
)

type fakeSink struct {
	mu     sync.Mutex
	got    []metrics.Series
	failed bool
}

func (f *fakeSink) Submit(_ context.Context, s []metrics.Series) error {
	if f.failed {
		return errors.New("boom")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, s...)
	return nil
}

const goodPayload = `{"series":[{"metric":"system.cpu.user","type":"gauge","host":"web-1","tags":["role:web"],"points":[[1700000000,12.5]]}]}`

func newAuthedHandler(t *testing.T, sink Sink) (http.Handler, string) {
	t.Helper()
	v, err := auth.NewVerifier([]byte("0123456789abcdef0123456789abcdef"), "dd-lite", "dd-lite-intake")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := v.Issue("key-123", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Sink: sink, GlobalTags: []string{"env:test"}, MaxBodyBytes: 1 << 10}
	return v.Middleware(h), tok
}

func do(h http.Handler, method, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v2/series", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAcceptsValidPayload(t *testing.T) {
	sink := &fakeSink{}
	h, tok := newAuthedHandler(t, sink)
	rec := do(h, http.MethodPost, tok, goodPayload)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp["accepted"] != float64(1) {
		t.Fatalf("unexpected response %s", rec.Body)
	}
	if len(sink.got) != 1 {
		t.Fatalf("sink got %d series", len(sink.got))
	}
	tags := strings.Join(sink.got[0].Tags, ",")
	if tags != "role:web,env:test,api_key_id:key-123" {
		t.Fatalf("tags = %s", tags)
	}
}

func TestRejects(t *testing.T) {
	h, tok := newAuthedHandler(t, &fakeSink{})
	for _, tc := range []struct {
		name, method, token, body string
		want                      int
	}{
		{"no token", http.MethodPost, "", goodPayload, http.StatusUnauthorized},
		{"bad token", http.MethodPost, "abc", goodPayload, http.StatusUnauthorized},
		{"GET", http.MethodGet, tok, "", http.StatusMethodNotAllowed},
		{"bad json", http.MethodPost, tok, "{", http.StatusBadRequest},
		{"unknown field", http.MethodPost, tok, `{"series":[],"x":1}`, http.StatusBadRequest},
		{"empty series", http.MethodPost, tok, `{"series":[]}`, http.StatusBadRequest},
		{"no metric", http.MethodPost, tok, `{"series":[{"points":[[1,1]]}]}`, http.StatusBadRequest},
		{"no points", http.MethodPost, tok, `{"series":[{"metric":"a"}]}`, http.StatusBadRequest},
		{"bad type", http.MethodPost, tok, `{"series":[{"metric":"a","type":"histo","points":[[1,1]]}]}`, http.StatusBadRequest},
		{"too large", http.MethodPost, tok, `{"series":[{"metric":"` + strings.Repeat("a", 2048) + `","points":[[1,1]]}]}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(h, tc.method, tc.token, tc.body); rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestUpstreamFailure(t *testing.T) {
	h, tok := newAuthedHandler(t, &fakeSink{failed: true})
	if rec := do(h, http.MethodPost, tok, goodPayload); rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}
