package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const full = `
listen_addr: "127.0.0.1:9000"
upstream_url: "https://upstream.example.com/api/v2/series"
auth:
  issuer: dd-lite
  audience: dd-lite-intake
  secret_env: MY_SECRET
forwarder:
  timeout: 3s
  max_body_bytes: 1024
tags: ["env:test", "team:agent-packaging"]
`

func TestParseFull(t *testing.T) {
	c, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		ListenAddr:  "127.0.0.1:9000",
		UpstreamURL: "https://upstream.example.com/api/v2/series",
		Auth:        AuthConfig{Issuer: "dd-lite", Audience: "dd-lite-intake", SecretEnv: "MY_SECRET"},
		Forwarder:   ForwarderConfig{Timeout: 3 * time.Second, MaxBodyBytes: 1024},
		Tags:        []string{"env:test", "team:agent-packaging"},
	}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got %+v\nwant %+v", c, want)
	}
}

func TestParseDefaults(t *testing.T) {
	c, err := Parse([]byte("upstream_url: http://localhost:8080\nauth: {issuer: a, audience: b}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != DefaultListenAddr || c.Auth.SecretEnv != DefaultSecretEnv ||
		c.Forwarder.Timeout != DefaultTimeout || c.Forwarder.MaxBodyBytes != DefaultMaxBodyBytes {
		t.Fatalf("defaults not applied: %+v", c)
	}
}

func TestParseErrors(t *testing.T) {
	for name, in := range map[string]string{
		"missing upstream": "auth: {issuer: a, audience: b}\n",
		"relative url":     "upstream_url: /series\nauth: {issuer: a, audience: b}\n",
		"bad scheme":       "upstream_url: ftp://x\nauth: {issuer: a, audience: b}\n",
		"missing audience": "upstream_url: http://x\nauth: {issuer: a}\n",
		"bad duration":     "upstream_url: http://x\nauth: {issuer: a, audience: b}\nforwarder: {timeout: soon}\n",
		"not yaml map":     "- just\n- a list\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(in)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLoad(t *testing.T) {
	p := filepath.Join(t.TempDir(), "collector.yaml")
	if err := os.WriteFile(p, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil || !strings.Contains(err.Error(), "config:") {
		t.Fatalf("expected wrapped error, got %v", err)
	}
}
