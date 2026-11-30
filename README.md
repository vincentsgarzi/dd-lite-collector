# dd-lite-collector

A small metrics intake and forwarder service, written as a stand-in for a
Datadog Agent component in a Factory demo. It is not Datadog code.

- `POST /api/v2/series` accepts a JSON series payload, authenticated with an
  HS256 JWT bearer token, adds global tags, and forwards it upstream.
- `GET /healthz` returns `{"status":"ok"}`.
- The server speaks HTTP/1.1 and cleartext HTTP/2 (h2c) on the same port.

## Known vulnerable dependencies (intentional)

The `main` branch is deliberately out of date so it can be remediated live.

| Module | Version on `main` | Finding | Fix |
| --- | --- | --- | --- |
| `github.com/dgrijalva/jwt-go` | `v3.2.0+incompatible` | CVE-2020-26160 / GO-2020-0017. Unmaintained, no fixed version. | Migrate to `github.com/golang-jwt/jwt/v5` (breaking API change). |
| `golang.org/x/net` | `v0.10.0` | CVE-2023-44487 / GO-2023-2102 (HTTP/2 rapid reset, in CISA KEV), plus later HTTP/2 advisories. Reachable through `http2/h2c`. | Upgrade to a current release. |
| `gopkg.in/yaml.v3` | `v3.0.0-20210107192922-496545a6307b` | CVE-2022-28948 / GO-2022-0603. Reachable through `config.Parse`. | Upgrade to `v3.0.1`. |
| Container base | `alpine:3.14`, builder `golang:1.19-alpine3.16` | Alpine 3.14 reached end of life on 2023-05-01; Go 1.19 is unsupported. | Current Alpine and Go images. |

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
