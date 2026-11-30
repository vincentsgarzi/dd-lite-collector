// Package config loads the collector's YAML configuration.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	ListenAddr  string          `yaml:"listen_addr"`
	UpstreamURL string          `yaml:"upstream_url"`
	Auth        AuthConfig      `yaml:"auth"`
	Forwarder   ForwarderConfig `yaml:"forwarder"`
	Tags        []string        `yaml:"tags"`
}

type AuthConfig struct {
	Issuer   string `yaml:"issuer"`
	Audience string `yaml:"audience"`
	// SecretEnv names the environment variable that holds the HMAC secret,
	// so the secret itself never lives in the config file.
	SecretEnv string `yaml:"secret_env"`
}

type ForwarderConfig struct {
	Timeout      time.Duration `yaml:"timeout"`
	MaxBodyBytes int64         `yaml:"max_body_bytes"`
}

const (
	DefaultListenAddr   = ":8126"
	DefaultSecretEnv    = "DD_LITE_JWT_SECRET"
	DefaultTimeout      = 10 * time.Second
	DefaultMaxBodyBytes = 5 << 20
)

// Load reads and parses the config file at path.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return Parse(b)
}

// Parse decodes YAML, applies defaults, and validates the result.
func Parse(b []byte) (*Config, error) {
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	if c.ListenAddr == "" {
		c.ListenAddr = DefaultListenAddr
	}
	if c.Auth.SecretEnv == "" {
		c.Auth.SecretEnv = DefaultSecretEnv
	}
	if c.Forwarder.Timeout == 0 {
		c.Forwarder.Timeout = DefaultTimeout
	}
	if c.Forwarder.MaxBodyBytes == 0 {
		c.Forwarder.MaxBodyBytes = DefaultMaxBodyBytes
	}
}

func (c *Config) validate() error {
	if c.UpstreamURL == "" {
		return errors.New("config: upstream_url is required")
	}
	u, err := url.Parse(c.UpstreamURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("config: upstream_url %q must be an absolute http(s) URL", c.UpstreamURL)
	}
	if c.Auth.Issuer == "" || c.Auth.Audience == "" {
		return errors.New("config: auth.issuer and auth.audience are required")
	}
	if c.Forwarder.Timeout < 0 || c.Forwarder.MaxBodyBytes < 0 {
		return errors.New("config: forwarder values must be positive")
	}
	return nil
}
