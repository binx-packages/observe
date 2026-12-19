# observe

Prometheus metrics and OpenTelemetry traces for [BinX](https://github.com/binx-lang/compiler) programs, written in BinX.

```sh
binx add github.com/binx-packages/observe
```

```
import http
import observe

fn main() {
  observe.serve_metrics(9464)        // Prometheus scrapes :9464/metrics
  observe.trace_from_env()           // OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318
  http.serve(8080, observe.wrap(app))
}
```

That's enough for a service to pass an SRE checklist on its first day:

- **Every request is measured:** a server span joined to the caller's trace (W3C `traceparent`), and Prometheus's `http_server_requests_total` and `http_server_request_duration_seconds`, by method, route and status.
- **The program's own health:** processes alive, started, crashed and stopped, processes waiting for a turn, memory and uptime, straight from BinX's scheduler. Most languages can't show these without an agent.
- **A trace follows the work into every process** a request starts, with nothing to pass along: no `context` parameter on every function.
- **Your own metrics:** `observe.count("orders_total")`, gauges and histograms, with labels.
- **Never in the way:** if the collector is down, spans are retried, then dropped and counted. The program never waits on it and never stops because of it.
- **Checked against the real tools:** every line is run by the tests, which also run under 50 process orders and a network that fails. Then the spans go to a real OpenTelemetry Collector, and the metrics page passes Prometheus's own `promtool`.

An example: [examples/shop.bx](examples/shop.bx).

## Contents

- [Metrics](#metrics)
- [The program's own metrics](#the-programs-own-metrics)
- [HTTP servers](#http-servers)
- [Traces](#traces)
- [Calling other services](#calling-other-services)
- [Sending traces](#sending-traces)
- [Sampling](#sampling)
- [When the collector fails](#when-the-collector-fails)
- [How it works](#how-it-works)
- [Tests](#tests)

## Metrics

```
observe.count("orders_total")                                          // +1
observe.count_with("orders_total", ["city", "montreal", "plan", "pro"], 1)
observe.set("queue_length", 12.0)                                      // a gauge
observe.record("payment_seconds", 0.042)                               // a histogram
observe.describe("orders_total", "Orders taken, by city and plan.")
```

| Function | What it does |
|---|---|
| `observe.count(name)` | Adds 1 to a counter. |
| `observe.count_with(name, labels, by)` | Adds `by` to a counter, for these labels. A counter never goes down: a negative `by` is ignored. |
| `observe.set(name, value)` / `observe.set_with(name, labels, value)` | Sets a gauge: a number that goes up and down. |
| `observe.record(name, value)` / `observe.record_with(name, labels, value)` | Records a value in a histogram. Prometheus then gives percentiles and averages. Times are in seconds, as Prometheus expects. |
| `observe.buckets(name, bounds)` | A histogram's bucket limits, smallest first, instead of the default (5 ms to 10 s, for request times). Call it before the first `record`. |
| `observe.describe(name, help)` | The HELP text Prometheus shows. |
| `observe.metrics_text()` | Every metric in Prometheus's text format. |
| `observe.serve_metrics(port)` | Serves them at `:port/metrics`, from a process of its own. Keep that port away from the internet. |
| `observe.metrics(req)` | Answers a request with them: `"/metrics" -> observe.metrics(req)` in your own router. |

**Labels** are a list of name and value pairs: `["city", "montreal", "plan", "pro"]`. A name without a value (an odd count) is left out. Keep their values few: one series is kept per combination, so a label holding an order id or an email address would grow without end. Use it for a city, a plan, a status.

**Names** are made valid for Prometheus: anything but letters, digits, `_` and `:` becomes `_` (`http.requests` gives `http_requests`). Label values are escaped. Each metric's kind (counter, gauge, histogram) comes from its first use.

## The program's own metrics

Every scrape starts with these, from [`process.stats()`](https://github.com/binx-lang/compiler/blob/main/docs/concurrency.md#how-the-whole-program-is-doing):

| Metric | Kind | What it counts |
|---|---|---|
| `binx_processes` | gauge | Processes alive now, `main` included. |
| `binx_processes_started_total` | counter | Processes started since the program began. |
| `binx_processes_crashed_total` | counter | Processes that ended on a panic or a failure nothing handled. Alert on its rate. |
| `binx_processes_stopped_total` | counter | Processes stopped: `stop`, a link, a memory limit. |
| `binx_processes_ready` | gauge | Processes waiting for a turn. High for long means more work than CPU. |
| `binx_waits` | gauge | Waits on the network, files or the clock. |
| `binx_workers` | gauge | Worker threads. |
| `process_resident_memory_bytes` | gauge | Memory, Prometheus's standard name. |
| `process_start_time_seconds` | gauge | When the program started, Prometheus's standard name. |

Two alerts to start with:

```
rate(binx_processes_crashed_total[5m]) > 0
binx_processes_ready > 100 * binx_workers
```

## HTTP servers

`observe.wrap(app)` wraps an HTTP handler. Each request:

1. joins the caller's trace when it sends a `traceparent` header (and keeps its `tracestate`), or starts a new one;
2. gets a server span named `GET /orders/{id}`, with the attributes `http.request.method`, `url.path`, `http.route` and `http.response.status_code`, and an error status for 5xx answers;
3. is counted in `http_server_requests_total{method, route, code}` and timed in `http_server_request_duration_seconds{method, route}`.

**Routes:** a path part that is a number or a long id (a UUID, a hash) becomes `{id}`, so `/orders/1001` and `/orders/1002` are counted together as `/orders/{id}`. A metric per order would make Prometheus run out of memory.

A handler that crashes ends its connection's process, so its request has no span or count. The crash shows in `binx_processes_crashed_total`.

## Traces

```
let s = observe.span("charge card").attr("order.id", order.id).attr_int("cents", order.cents)
match charge(order) {
  ok(_) -> s.end()
  err(e) -> s.fail(e.message)
}
```

| Function | What it does |
|---|---|
| `observe.span(name) -> Span` | Starts a span inside the current one, or a new trace when there's none. It becomes the current span until it ends. |
| `observe.client_span(name) -> Span` | The same, for a call to another service (OpenTelemetry's client kind). |
| `s.attr(key, value)`, `s.attr_int(key, n)` | Adds an attribute; gives the span back. Use OpenTelemetry's names where one exists. |
| `s.end()` | Ends it: its parent becomes the current span again. |
| `s.fail(message)` | Ends it as failed, with why. The trace shows it in red. |
| `observe.trace_id() -> String?` | The current trace's id: put it in log lines, to find them from the trace. |

**Across processes:** the current trace is kept in [process values](https://github.com/binx-lang/compiler/blob/main/docs/concurrency.md#values-that-follow-the-work), which every `spawn` copies. A process a request starts, and every process that one starts, adds its spans to the same trace, with the span that was current at the `spawn` as their parent. Nothing to pass. A process that's already running keeps the trace it had.

## Calling other services

To continue the trace in the service you call, send `observe.headers()` with the request: `traceparent`, and `tracestate` if one came in.

```
let s = observe.client_span("GET payments/charge")
for h in observe.headers() {
  request = request + "{h.name}: {h.value}\r\n"
}
...
s.end()
```

| Function | Gives |
|---|---|
| `observe.headers() -> List[http.Header]` | The headers for the current span (empty when there's none). |
| `observe.traceparent() -> String?` | Just the `traceparent` value. |
| `observe.continue_trace(traceparent) -> Bool` | Continues a trace from elsewhere: a message from a queue, a job. The next span is its child. `false` for an invalid value. |

`traceparent` is read exactly as [W3C Trace Context](https://www.w3.org/TR/trace-context/) says: version `00` with its exact length, a later version by its first four fields, and version `ff`, upper-case hex or all-zero ids refused.

## Sending traces

```
observe.trace_to("http://localhost:4318", "orders")      // or:
observe.trace_from_env()
```

Spans go to an OpenTelemetry Collector, or anything that takes OTLP over HTTP with JSON: Jaeger, Grafana Tempo, Honeycomb, Datadog's agent... They go to the address's `/v1/traces`, over HTTP or HTTPS. Call it once in `main`, before starting other processes.

`observe.trace_from_env()` reads OpenTelemetry's standard environment variables, so the same program runs anywhere:

| Variable | What it does |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | The collector: `http://collector:4318` (spans go to its `/v1/traces`). |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | The full address for traces, used as it is; wins over the one above. |
| `OTEL_SERVICE_NAME` | The service's name (`unknown_service` without it). |
| `OTEL_RESOURCE_ATTRIBUTES` | More about it: `deployment.environment=prod,service.version=1.4.0`. |
| `OTEL_EXPORTER_OTLP_HEADERS` (or `..._TRACES_HEADERS`) | Headers for every request: `x-api-key=...` for a hosted backend. |
| `OTEL_EXPORTER_OTLP_CERTIFICATE` (or `..._TRACES_CERTIFICATE`) | A certificate authority file for an HTTPS collector with its own; the system's otherwise. Certificates are always checked. |
| `OTEL_TRACES_SAMPLER_ARG` | The share of traces to keep: see [sampling](#sampling). |
| `OTEL_EXPORTER_OTLP_TIMEOUT` (or `..._TRACES_TIMEOUT`) | The longest one request to the collector may take, in ms (10000). |
| `OTEL_BSP_SCHEDULE_DELAY` | The longest a span waits before its batch goes, in ms (5000). |
| `OTEL_BSP_EXPORT_TIMEOUT` | The longest one batch may take, its retries included, in ms (30000). |
| `OTEL_BSP_MAX_QUEUE_SIZE` | Spans waiting to be sent, at most (2048). Past it, new ones are dropped and counted. |
| `OTEL_BSP_MAX_EXPORT_BATCH_SIZE` | Spans in one request, at most (512). |
| `OTEL_SDK_DISABLED` | `true`: no tracing. |

It gives `false`, and traces aren't sent, when no endpoint is set. A value that isn't a number (or is negative) is ignored, and the default used, as in OpenTelemetry's own SDKs.

The same settings in code, with `observe.options`:

```
var o = observe.options("orders")      // the defaults above
o.max_queue = 10000
o.delay_ms = 1000
observe.trace_with("http://collector:4318", o)
```

| Field | Default | What it is |
|---|---|---|
| `service`, `headers`, `resource`, `ca_file` | | As the variables above. |
| `timeout_ms` | 10000 | One request. |
| `delay_ms` | 5000 | The longest a span waits for its batch. |
| `export_timeout_ms` | 30000 | One batch, retries included. |
| `max_queue` | 2048 | Spans waiting, at most. |
| `max_batch` | 512 | Spans per request, at most (never more than `max_queue`). |
| `retry_first_ms`, `retry_max_ms` | 5000, 30000 | The first wait before a retry, and the longest. |

**Before the program ends**, call `observe.flush()` (sends what's waiting and waits for the answer, up to a minute; `observe.flush_within(ms)` to choose) or `observe.shutdown()` (the same, then stops sending: spans that end afterwards are dropped). Without one, spans from the program's last seconds are lost.

## Sampling

`observe.sample(0.1)` keeps one trace in ten. The decision comes from the trace id, so every service that sees a trace decides the same way. A trace that comes with a request keeps the caller's choice. Spans of a trace that isn't kept cost almost nothing: ids are still made and passed on (with the `00` flag), but nothing is sent. Call it in `main`, before starting other processes, which inherit it.

## When the collector fails

The program never waits for the collector and never stops because of it:

- **Memory stays bounded.** A separate process sends the batches, so spans keep being taken while one is on its way. At most `max_queue` (2048) wait; past that, new spans are dropped and counted as `observe_spans_dropped_total{reason="queue full"}`. A slow or absent collector costs a fixed amount of memory, never a growing one.
- **Retries follow OTLP's rules.** A connection that fails or breaks, an answer cut short, and HTTP 429, 502, 503 and 504 are tried again. The wait is `Retry-After` when the collector gives one; otherwise 5 s, growing by half each time up to 30 s, each wait 50% shorter or longer at random, so many programs don't retry at the same moment. All tries together take at most 30 s (`OTEL_BSP_EXPORT_TIMEOUT`).
- **Other errors aren't retried**: 400, 401, 403, 413, 500... would fail the same way again. The batch is dropped at once.
- **Every drop is counted**, by why: `observe_spans_dropped_total{reason="can't connect"}` (or `can't connect with TLS`, `no answer`, `HTTP 503`, `queue full`, `rejected by the collector`). What arrived is counted in `observe_spans_exported_total`. Alert on the first.
- **A partial success** (the collector took some spans and refused others, saying how many in its answer) counts the refused ones as `rejected by the collector`, and makes `flush()` give `false`.
- A batch whose answer was lost is sent again, so a collector may see it twice (**at least once**, as OpenTelemetry's own exporters do).

## How it works

- **Metrics** are kept by one process, the registry, started the first time a metric is used. Every other process sends its counts there through a named channel. BinX processes share no memory, so there's no lock to wait on, and a count costs about the same as sending one message.
- **Spans** go to another process, the exporter, which keeps them in a bounded queue and hands batches to a third, the sender, which does the network work. Your request never waits for either.
- **Ids** come from `math.random`, as OpenTelemetry's SDKs use a fast generator (ids must be unique, not secret). Under `binx test --seed`, they're the same in every run, so a replayed test samples the same traces.
- **The current trace** is a set of process values (`observe.trace`, `observe.span`, `observe.sampled`, `observe.tracestate`), visible in `process.values()`.
- No C code: everything is BinX over `net`, `tls` and `json`. The package needs the `network` permission, and `env` for `trace_from_env`.

Not yet: sending metrics over OTLP (use Prometheus's scrape, or the Collector's Prometheus receiver), logs over OTLP, and spans for outgoing HTTP calls made for you (BinX's standard library has no HTTP client yet: use `client_span` and `headers`).

## Tests

```sh
./test.sh
```

1. The tests, with every line of the package run (`binx test --coverage --min 100`): metrics and their text format, spans and W3C trace context, and sending spans to pretend collectors over HTTP and HTTPS that answer, fail, stay silent or aren't HTTP.
2. The same tests under 50 orders of their processes, then 50 more with a network that delays, splits, breaks and refuses (`binx test --seeds 50 --faults all`). Each failure replays with its seed.
3. A small shop sends its spans to a **real OpenTelemetry Collector** (Docker). The script checks every span: trace and parent ids, kinds, attributes, the error status.
4. Its `/metrics` page goes through **Prometheus's `promtool check metrics`**, which must find no problem.

CI runs it on every change, with the pinned versions and the latest ones of the Collector and Prometheus, and once a week.

## License

[Apache License 2.0](LICENSE).
