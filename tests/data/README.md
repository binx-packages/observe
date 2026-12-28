# Test data

## Certificates

Made for BinX's TLS tests only, and copied from the [postgres package's](https://github.com/binx-packages/postgres/tree/main/tests/data). **They protect nothing**: the private key here is public on purpose, and the certificate is trusted only by `ca.pem`, a test certificate authority whose own private key was deleted after signing, so nothing else can ever be signed with it. Never trust `ca.pem` outside these tests.

| File | What it is |
|---|---|
| `ca.pem` | "BinX Test CA" (valid until 2126) |
| `server.pem`, `server.key` | ECDSA P-256 certificate for `localhost` and `127.0.0.1`: the pretend collector in `tests/export_test.bx` serves HTTPS with it |

## HPACK vectors

`hpack-vectors.txt` holds header blocks made by **Go's own HPACK encoder** (`golang.org/x/net/http2/hpack`, the one Go's HTTP/2 and gRPC use), so `tests/grpc_test.bx` checks this package's decoder against an independent implementation, not against itself. One vector a line, `name hex`:

| Name | What it is |
|---|---|
| `answer`, `trailers` | A gRPC answer's headers, then its trailers, on one table: Huffman, indexing, and entries reused from the first block |
| `small` | A 100-byte table: a size update, then entries evicted |
| `random`, `random-want` | 300 random headers (some never-indexed, some repeated) and what they must decode to, one per line |
| `allbytes` | Every byte value, 0 to 255, Huffman-coded |

`hpackgen/main.go` made them: copy Go's `src/vendor/golang.org/x/net/http2/hpack` next to it as `hpack/`, add a `go.mod` (`module gen`), and `go run . > ../hpack-vectors.txt`.

## Native histogram vectors

`native-vectors.txt` holds native histograms built by **Go's own Prometheus client** (`client_golang` v1.25.0), so `tests/native_test.bx` checks this package against the reference implementation, number for number: schema, zero bucket, spans, deltas, count and sum. One case a line:

```
name|factor|zero_threshold|max_buckets|max_zero_threshold|values|what Go built
```

Floats are written as their bits (as a signed 64-bit number), so nothing is lost to formatting. The 16 cases cover every schema from 8 down to -4, negative values, a zero bucket and none at all, values below the smallest normal number, both infinities, NaN, and the three ways a histogram keeps under `max_buckets`: widening the zero bucket, halving the precision, and halving again on later values.

`nativegen/` made them. It has its own `go.mod` pinning the client:

```sh
cd tests/data/nativegen && go run . > ../native-vectors.txt
```

## Prometheus

`prometheus.yml` is the configuration of the Prometheus server `../test.sh` starts: it scrapes `integration/scrape.bx` three times, once in each format (protobuf, OpenMetrics and plain text), so Prometheus itself reads every page this package can serve.

## OTLP vectors

`otlp-vectors.txt` holds whole OTLP requests as **OpenTelemetry's official Go types** (`go.opentelemetry.io/proto/otlp` v1.12.0, marshalled by `google.golang.org/protobuf`) write them. `tests/otlp_bytes_test.bx` builds the same requests with observe and requires the very same bytes. One request a line, `name|hex`:

| Name | What it is |
|---|---|
| `traces` | Three spans: a server span with a remote parent, every attribute type, an event, a link and an error status; an internal span with nothing set; a client span past its attribute limit, with an Ok status |
| `logs` | A record in a span with attributes, one outside any span, and one of an unknown level with an empty message |
| `metrics` | A sum with an exemplar, a gauge at 0, a histogram, an exponential histogram and a summary |
| `metrics_zeros` | The same kinds holding nothing, -0.0 and empty buckets: every field proto3 leaves out at 0, and the ones it still writes |

`otlpgen/main.go` made them: `cd tests/data/otlpgen && go run . > ../otlp-vectors.txt`.
