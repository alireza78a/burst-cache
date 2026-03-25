# Burst Cache v0.1

A lightweight reverse proxy that sits in front of a single origin. When an object becomes "hot" (receives many requests), the proxy mirrors it to Shelby with a TTL. Subsequent requests are served from Shelby. If Shelby fails, the proxy falls back to origin.

This is a temporary offload layer, not a new source of truth.

## What problem it solves

Your origin serves the same popular objects over and over. Burst Cache detects which objects are hot and offloads them to Shelby, reducing origin bandwidth and load during traffic spikes.

## What it does NOT do

- Replace your origin
- Act as a CDN
- Cache writes or mutations
- Handle range requests via Shelby
- Persist cache state across restarts
- Support multiple origins or tenants
- Provide auth, admin, dashboards, or billing

## Architecture

```
Client → Burst Cache → Origin
              ↕
     Shelby S3 Gateway
```

Burst Cache talks to a **local Shelby S3 Gateway**, not the raw Shelby RPC endpoint. The S3 Gateway provides an S3-compatible HTTP interface. Burst Cache uses plain PUT/GET against it.

**Stateless by design.** All state is in-memory:
- Hotness tracker (request counts per object, fixed sliding window)
- Upload-in-progress tracker (prevents duplicate uploads)
- Shelby pointer map (cache key → Shelby key + expiry)

On restart, all state is lost. The proxy starts cold. This is intentional — Shelby objects expire on their own, and re-warming is cheap.

## Request flow

### A. Cold request
1. Request arrives
2. Cache map miss
3. Increment hotness counter
4. Fetch from origin
5. Stream to client

### B. Threshold reached
1. Object crosses hot threshold
2. Enqueue background upload (once)
3. Current request still served from origin

### C. Hot request
1. Cache map hit (live Shelby pointer)
2. Fetch from Shelby S3 Gateway
3. Stream to client

### D. Shelby failure
1. S3 Gateway returns error/timeout/miss
2. Invalidate cached pointer
3. Fetch from origin
4. Stream to client

### E. Origin failure
1. Return 502/504 to client

## Shelby integration

### What Burst Cache expects

Burst Cache expects a **local Shelby S3 Gateway** running as an S3-compatible HTTP server:

- **Endpoint**: The gateway's HTTP address (e.g. `http://localhost:9001`)
- **Bucket**: The Aptos address bucket used by the gateway's configured signer. This is NOT an arbitrary bucket name — it must match the signer's Aptos address (e.g. `0xabc123...`)
- **Region**: `shelbyland` (default)
- **Operations**: PUT (upload) and GET (download) via S3 path-style URLs: `{endpoint}/{bucket}/{key}`

### TTL expiration

Shelby requires expiration for uploaded blobs. Per the [Shelby S3 Gateway docs](https://docs.shelby.xyz/tools/s3-gateway/uploads), the recommended header is:
- `x-amz-meta-expiration-seconds: {seconds}` (recommended)
- `x-expiration-seconds: {seconds}` (fallback)

Burst Cache sets `x-amz-meta-expiration-seconds` (the documented recommended method). Omitting expiration triggers an `InvalidArgument` error from the gateway.

### Auth / signing

The S3 client signs all requests using **AWS Signature V4**, which the Shelby S3 Gateway requires. Credentials (`SHELBY_KEY_ID` / `SHELBY_SECRET`) must match the gateway config. If not provided, the Shelby default credentials are used:
- `accessKeyId: AKIAIOSFODNN7EXAMPLE`
- `secretAccessKey: wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY`

### What can go wrong

- If the S3 Gateway is misconfigured or unreachable, **origin proxying still works**. Shelby uploads may fail while requests continue to fall back to origin. Failures are logged, and all traffic stays on origin.
- If the bucket is wrong (not the signer's Aptos address), uploads will likely be rejected by the gateway.
- If the TTL headers are not recognized by the gateway, objects may not expire correctly. Monitor Shelby storage.

## Cache key design

Cache key = `{origin_host}{url_path}`

Query parameters are **excluded** from the cache key. This keeps keys stable and avoids query-based cache busting noise. This is a deliberate v0.1 simplification.

## Range request policy

Range requests (requests with a `Range` header) bypass Shelby entirely and go straight to origin. This is an intentional v0.1 exclusion to avoid partial-content correctness complexity. It does not mean Shelby lacks range support.

## TTL policy

All cached objects get a fixed TTL (default: 1 hour). No adaptive logic. No parsing of origin `Cache-Control` headers.

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | Proxy listen address |
| `ORIGIN_URL` | **(required)** | Origin server URL |
| `SHELBY_ENDPOINT` | **(required)** | Local Shelby S3 Gateway URL (e.g. `http://localhost:9001`) |
| `SHELBY_BUCKET` | **(required)** | Aptos address bucket for the gateway signer (e.g. `0xabc123...`) |
| `SHELBY_REGION` | `shelbyland` | Shelby region for S3 client compatibility |
| `SHELBY_KEY_ID` | `AKIAIOSFODNN7EXAMPLE` | S3 access key for SigV4 signing (must match gateway config) |
| `SHELBY_SECRET` | `wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY` | S3 secret key for SigV4 signing (must match gateway config) |
| `HOT_THRESHOLD` | `10` | Requests within window to mark hot |
| `HOT_WINDOW_SECONDS` | `60` | Hotness window duration (seconds) |
| `SHELBY_TTL_SECONDS` | `3600` | TTL for cached objects in Shelby (seconds) |
| `ORIGIN_TIMEOUT_SECONDS` | `30` | Origin request timeout (seconds) |
| `SHELBY_TIMEOUT_SECONDS` | `10` | Shelby request timeout (seconds) |
| `UPLOAD_WORKERS` | `4` | Background upload goroutine count |

## Running locally

### Minimal wiring example

```
Port 9000: fake origin (any HTTP server)
Port 9001: local Shelby S3 Gateway
Port 8080: Burst Cache
```

```bash
# 1. Start a fake origin
python3 -m http.server 9000 &

# 2. Start the Shelby S3 Gateway (requires your local config)
npx @shelby-protocol/s3-gateway --config shelby-gateway.config.local.yaml &

# 3. Run Burst Cache
ORIGIN_URL=http://localhost:9000 \
SHELBY_ENDPOINT=http://localhost:9001 \
SHELBY_BUCKET=<YOUR_APTOS_ADDRESS> \
SHELBY_REGION=shelbyland \
HOT_THRESHOLD=5 \
go run ./cmd/burstcache
```

### Shelby S3 Gateway config

Copy the example config and fill in your real credentials:

```bash
cp shelby-gateway.config.example.yaml shelby-gateway.config.local.yaml
```

**Never commit `shelby-gateway.config.local.yaml` — it contains your private key.** It is gitignored. Only the `.example.yaml` template is tracked.

```yaml
network:
  name: shelbynet
  rpcEndpoint: https://api.shelbynet.shelby.xyz/shelby
  aptosFullnode: https://api.shelbynet.shelby.xyz/v1
  aptosIndexer: https://api.shelbynet.shelby.xyz/v1/graphql

server:
  port: 9001

credentials:
  - accessKeyId: AKIAIOSFODNN7EXAMPLE
    secretAccessKey: wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY
    aptosPrivateKey: "<YOUR_APTOS_PRIVATE_KEY>"

buckets:
  - "<YOUR_APTOS_ADDRESS>"
```

**Important**: The gateway only supports `shelbynet` or `local` as network names (not `testnet`).

### For testing without a real Shelby gateway

The tests use a mock Shelby client and do not require a real gateway. Run:

```bash
go test ./...
```

If you want to demo the proxy without Shelby, you can start any HTTP server on the Shelby port. Uploads will fail (logged), and all traffic will fall back to origin — this is correct behavior.

## Simulating hot objects

```bash
# Hit the same path repeatedly to cross the threshold
for i in $(seq 1 15); do
  curl -s http://localhost:8080/some/object > /dev/null
done

# Check metrics
curl http://localhost:8080/metrics | jq .
```

You should see:
- `origin_served` climbing as cold requests are served
- `shelby_upload_attempts` = 1 after threshold is crossed
- `shelby_served` incrementing for subsequent requests (if Shelby is working)
- `shelby_fallbacks` incrementing if Shelby is down
- `X-Burst-Cache: hit` header on cached responses

## Endpoints

- `GET /metrics` — JSON metrics
- `GET /healthz` — health check
- `GET /*` — proxied to origin (or Shelby if cached)
- Other methods → 405

## Limitations and known risks

- **Restart loses all cache state.** Intentional for v0.1. Shelby objects persist until TTL expiry but the proxy won't know about them after restart. This is correct — orphaned Shelby objects expire naturally.
- **Upload buffers objects in memory.** Hot objects are fully read into memory before uploading to Shelby. Large objects will use proportional memory.
- **No cache invalidation API.** You cannot manually purge a cached object. Wait for TTL expiry.
- **No smart TTL.** Everything gets the same TTL regardless of size, popularity, or origin headers.
- **Query params ignored.** `/obj?v=1` and `/obj?v=2` share a cache key. This is intentional for v0.1.
- **Hot churn is possible.** Objects can repeatedly cross the threshold across windows, causing re-uploads. Acceptable for v0.1 but logged.
- **Shelbynet RPC availability.** During integration testing, the shelbynet RPC returned `"Failed to register blob on blockchain"`. The gateway accepted Burst Cache's signed PUT correctly but could not complete the upload. This is an infrastructure issue, not a Burst Cache bug.

## Real integration findings

Validated against the real Shelby S3 Gateway (`@shelby-protocol/s3-gateway@0.1.17`):

1. **SigV4 auth**: Gateway requires AWS Signature V4 signing. Unsigned requests get 403. ✅ Implemented.
2. **TTL header**: `x-amz-meta-expiration-seconds` is the documented recommended header. ✅ Used.
3. **Bucket**: Must be the signer's Aptos address. ✅ Enforced in config validation.
4. **Region**: `shelbyland`. ✅ Default.
5. **Network**: Gateway only supports `shelbynet` or `local` (not `testnet`). ✅ Documented.
6. **Path-style URLs**: `{endpoint}/{bucket}/{key}`. ✅ Used.

## What is still unverified on real Shelby infrastructure

These remain unresolved because shelbynet RPC was returning `"Failed to register blob on blockchain"` during integration testing (infrastructure issue, not a Burst Cache issue):

1. **End-to-end upload**: The gateway accepted the SigV4-signed PUT but failed at the blockchain registration step. This is a shelbynet RPC availability issue.
2. **Error codes on expiration**: What status code does the gateway return for expired vs. never-existed objects? We treat all non-200 as miss.
3. **Content-Length enforcement**: Does the gateway reject uploads without Content-Length? We always send it.
4. **Key length/character limits**: Are there restrictions on object key format? We use `burst/{sanitized_cache_key}/{timestamp}`.

All of these are isolated behind the `shelby.Client` interface. Tests use the mock. Only `internal/shelby/s3client.go` needs to change when real behavior is confirmed.

## Kill pass

- This is **not** a CDN.
- This is **not** a permanent storage layer.
- This is **not** guaranteed to save money unless deployed on cheap bandwidth infrastructure.
- This is **not** a full cache platform.
- This MVP proves offload behavior, not production readiness.
- Real Shelby integration depends on correct S3 Gateway setup. If the gateway is misconfigured, origin proxying still works while Shelby uploads fail silently. This is an integration-layer concern, not a core proxy logic failure.
