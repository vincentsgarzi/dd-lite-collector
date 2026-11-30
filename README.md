# dd-lite-collector

A small metrics intake and forwarder service, written as a stand-in for a
Datadog Agent component in a Factory demo. It is not Datadog code.

- `POST /api/v2/series` accepts a JSON series payload, authenticated with an
  HS256 JWT bearer token, adds global tags, and forwards it upstream.
- `GET /healthz` returns `{"status":"ok"}`.
- The server speaks HTTP/1.1 and cleartext HTTP/2 (h2c) on the same port.

## Remediation status (`demo/after` branch)

This branch is the rehearsed "after" state. Each fix is its own commit, the way
each would be its own pull request:

| Finding on `main` | Fix on this branch |
| --- | --- |
| `github.com/dgrijalva/jwt-go v3.2.0+incompatible`, CVE-2020-26160 / GO-2020-0017, no fixed version | Migrated to `github.com/golang-jwt/jwt/v5 v5.4.0` |
| `golang.org/x/net v0.10.0`, CVE-2023-44487 / GO-2023-2102 (CISA KEV) and later HTTP/2 advisories | `golang.org/x/net v0.63.0` |
| `gopkg.in/yaml.v3` 2021 pseudo-version, CVE-2022-28948 / GO-2022-0603 | `gopkg.in/yaml.v3 v3.0.1` |
| `alpine:3.14` runtime (EOL 2023-05-01), `golang:1.19` builder | `alpine:3.24`, `golang:1.27-alpine3.24` |

The `go` directive moved from 1.19 to 1.26.0 because x/net v0.63.0 requires it.

Follow-up, not done here: x/net now marks `http2/h2c` as deprecated in favor of
`http.Server.Protocols` (Go 1.24+). Replacing it changes server wiring, so it
belongs in its own pull request.

## Build and test

Requires Go (any toolchain that supports the `go` directive in `go.mod`).

```bash
make test        # go test ./...
make vet         # go vet ./...
make vuln        # govulncheck ./...  (install: go install golang.org/x/vuln/cmd/govulncheck@latest)
make run         # builds and runs with collector.example.yaml and a dev-only secret
```

Mint a token and send a point while `make run` is running:

```bash
export DD_LITE_JWT_SECRET=dev-only-secret-0123456789abcdef
TOKEN=$(go run ./cmd/collector -config collector.example.yaml -mint-token key-123)
curl -s -H "Authorization: Bearer $TOKEN" -d '{"series":[{"metric":"demo.ping","points":[[1700000000,1]]}]}' localhost:8126/api/v2/series
```

The upstream URL in the example config points at a port with nothing
listening, so the request returns `502 upstream unavailable` unless you start
something there.

## Container image

`Dockerfile` is a two-stage build (Go builder, Alpine runtime). It was not
built in the demo environment, which has no Docker; CI does not build it either.

## Working with Droid

See `AGENTS.md` for the conventions Droid follows in this repository, and
`.factory/` for the permission rules and hook that enforce them.
