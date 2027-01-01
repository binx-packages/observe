# observe

Prometheus metrics, and OpenTelemetry traces, metrics and logs, for [BinX](https://github.com/binx-lang/compiler) programs, written in BinX.

```sh
binx add github.com/binx-packages/observe
```

```
import http
import observe

fn main() -> ! {
  observe.serve_metrics(9464)        // Prometheus scrapes :9464/metrics
  observe.from_env()                 // OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318
  http.serve(8080, observe.wrap(app))?
}
```

That's enough for a service to pass an SRE checklist on its first day:

- **Every request is measured:** a server span joined to the caller's trace (W3C `traceparent`), and Prometheus's `http_server_requests_total` and `http_server_request_duration_seconds`, by method, route and status.
- **The program's own health:** processes alive, started, crashed and stopped, processes waiting for a turn, memory and uptime, straight from BinX's scheduler. Most languages can't show these without an agent.
- **A trace follows the work into every process** a request starts, with nothing to pass along: no `context` parameter on every function.
- **Your own metrics:** counters, gauges, histograms (classic and native) and summaries, with labels, exemplars linking them to traces, and a Pushgateway for jobs that end. Prometheus scrapes them, and they can also go to any OTLP backend.
- **Logs tied to traces:** a log line written inside a span carries its trace and span ids, so a trace shows its logs and a log line opens its trace.
- **Never in the way:** if the collector is down, spans, metrics and log records are retried, then dropped and counted. The program never waits on it and never stops because of it.
- **Checked against the real tools:** every line is run by the tests, which also run under 50 process orders and a network that fails. Then spans, metrics and log records go to a real OpenTelemetry Collector in seven ways, and a real Prometheus scrapes the metrics in each of its three formats.

An example: [examples/shop.bx](examples/shop.bx).

## Contents

- [Metrics](#metrics)
- [Summaries](#summaries)
- [Native histograms](#native-histograms)
- [Exemplars](#exemplars)
- [Values read when Prometheus asks](#values-read-when-prometheus-asks)
- [The metrics page](#the-metrics-page)
- [Jobs that end: the Pushgateway](#jobs-that-end-the-pushgateway)
- [The program's own metrics](#the-programs-own-metrics)
- [HTTP servers](#http-servers)
- [Traces](#traces)
- [Attributes, events and links](#attributes-events-and-links)
- [Calling other services](#calling-other-services)
- [Database statements](#database-statements)
- [Baggage](#baggage)
- [Sending traces](#sending-traces)
- [What the collector is told about the program](#what-the-collector-is-told-about-the-program)
- [Limits](#limits)
- [Sampling](#sampling)
- [Metrics over OTLP](#metrics-over-otlp)
- [Logs](#logs)
- [Everything from the environment](#everything-from-the-environment)
- [When the collector fails](#when-the-collector-fails)
- [How it works](#how-it-works)
- [Tests](#tests)

## Metrics

```
observe.count("orders_total")                                          // +1
observe.count_with("orders_total", ["city", "montreal", "plan", "pro"], 1)
observe.add("sales_dollars_total", 19.99)                              // a counter, by a fraction
observe.set("queue_length", 12.0)                                      // a gauge
observe.change("connections_open", 1.0)                                // a gauge, up or down
observe.record("payment_seconds", 0.042)                               // a histogram
observe.summarize("render_seconds", 0.008)                             // a summary
observe.describe("orders_total", "Orders taken, by city and plan.")
```

Every function has a `_with` form that takes labels: `count_with`, `add_with`, `set_with`, `change_with`, `set_to_now_with`, `record_with`, `summarize_with`.

| Function | What it does |
|---|---|
| `observe.count(name)` / `count_with(name, labels, by)` | Adds 1 (or `by`) to a counter. A counter never goes down: a negative `by` is ignored. |
| `observe.add(name, by)` / `add_with(name, labels, by)` | Adds a fraction to a counter: dollars, bytes, seconds of work. |
| `observe.set(name, value)` / `set_with(...)` | Sets a gauge: a number that goes up and down. |
| `observe.change(name, by)` / `change_with(...)` | Adds `by` to a gauge, which can be negative: `+1.0` when a connection opens, `-1.0` when it closes. |
| `observe.set_to_now(name)` / `set_to_now_with(...)` | Sets a gauge to the time now, in seconds since 1970: when the last backup ended. |
| `observe.record(name, value)` / `record_with(...)` | Records a value in a histogram. Prometheus then gives percentiles and averages. Times are in seconds, as Prometheus expects. |
| `observe.summarize(name, value)` / `summarize_with(...)` | Records a value in a summary: percentiles worked out by the program. See [summaries](#summaries). |
| `observe.buckets(name, bounds)` | A histogram's bucket limits, smallest first, instead of the default (5 ms to 10 s, for request times). Limits not in increasing order are refused. |
| `observe.default_buckets()`, `linear_buckets(start, width, count)`, `exponential_buckets(start, factor, count)` | Bucket limits, as Go's client makes them: `linear_buckets(0.1, 0.1, 5)` is 0.1, 0.2, ... 0.5; `exponential_buckets(100.0, 10.0, 4)` is 100 to 100,000. |
| `observe.native(name, factor)` | Makes a histogram a native one: see [native histograms](#native-histograms). |
| `observe.describe(name, help)` | The HELP text Prometheus shows. |
| `observe.most_series(n)` | The most sets of labels that one metric keeps, 2,000 at first. Each new set takes memory until the program ends, and labels may come from visitors (a name, a word they searched for). What comes after the limit is counted together, under `otel_metric_overflow="true"`, so the totals stay right. Raise it when you have more than that on purpose: `observe.most_series(10_000)`. |
| `observe.watch_gauge(name, help, read)` / `watch_counter(...)` | A value read at each scrape: see [values read when Prometheus asks](#values-read-when-prometheus-asks). |
| `observe.forget_series(name, labels)` | Removes one set of labels: a city no longer served, a worker gone. |
| `observe.reset(name)` | Removes every set of labels of a metric, keeping the metric. |
| `observe.unregister(name)` | Removes a metric entirely: it can then be made again, of another kind. |
| `observe.serve_metrics(port)` | Serves the metrics at `:port/metrics`, from a process of its own. Keep that port away from the internet. |
| `observe.metrics(req)` | Answers a request with them, in the format it asks for: `"/metrics" -> observe.metrics(req)` in your own router. |
| `observe.metrics_text()`, `openmetrics_text()`, `metrics_proto()` | Every metric in one format: see [the metrics page](#the-metrics-page). |
| `observe.push(gateway, job, grouping)` | Sends them to a Pushgateway: see [jobs that end](#jobs-that-end-the-pushgateway). |

**Labels** are a list of name and value pairs: `["city", "montreal", "plan", "pro"]`. A name without a value (an odd count) is left out, and a name given twice keeps its first value. Keep their values few: one series is kept per combination, so a label holding an order id or an email address would grow without end. Use it for a city, a plan, a status.

**Names** are made valid for Prometheus: anything but letters, digits, `_` and `:` becomes `_` (`http.requests` gives `http_requests`). A label name starting with `__` (Prometheus keeps those for itself) loses the extra underscores, and a histogram's `le` or a summary's `quantile` given as your own label becomes `_le` or `_quantile`. Label values are escaped.

**A metric's kind** (counter, gauge, histogram, summary) comes from its first use. Using it as another kind later (`set` on a counter) does nothing to it, and is counted in `observe_metric_errors_total{metric, reason}`, so a mistake shows in Prometheus instead of crashing the program or mixing two kinds. Go's client panics there; a BinX service keeps running.

## Summaries

A summary works out percentiles in the program, where a histogram leaves that to Prometheus:

```
observe.objectives("render_seconds", [0.5, 0.9, 0.99], [0.05, 0.01, 0.001])
observe.summarize("render_seconds", 0.008)
```

- `objectives(name, quantiles, errors)` says which percentiles, and how precise each must be: the 0.99 above is within 0.001 of the truth. Call it before the first `summarize`.
- They cover the last 10 minutes, in 5 steps, as Go's: an old value stops counting once its step has passed. `objectives_with(name, quantiles, errors, max_age_ms, age_buckets)` changes that.
- Without `objectives`, a summary has only its count and sum (as Go's, since its v1.0).
- The algorithm is Go's own (Cormode, Korn, Muthukrishnan and Srivastava's, from `beorn7/perks`), so the memory stays small however many values come: hundreds of samples, not every value.

**Which to choose:** a histogram, almost always. Prometheus can add up histograms across all your servers and work out percentiles from the total; summaries can't be added up (the 99th percentile of two servers isn't the average of theirs). A summary is for one program whose exact percentiles matter, with limits you can't guess in advance.

## Native histograms

Prometheus's newer histograms choose their buckets themselves: no limits to guess, and much finer precision for less memory.

```
observe.native("payment_seconds", 1.1)        // each bucket at most 10% wider than the last
observe.record("payment_seconds", 0.042)
```

- **`factor`** says how fine: 1.1 is a good start (Go's advice). It's rounded to the nearest of Prometheus's schemas, as Go does: from 8 (finest) to -4 (coarsest).
- **Values near 0**, within 2^-128, go to a zero bucket; negative values have buckets of their own; NaN is counted, in no bucket; infinity goes above the largest number.
- **`native_with(name, factor, zero_threshold, max_buckets, min_reset_ms, max_zero_threshold)`** keeps a histogram's size in check: past `max_buckets`, it starts again if `min_reset_ms` has passed since it last did, otherwise widens its zero bucket up to `max_zero_threshold`, otherwise halves its precision. That's Go's order, step by step: `tests/native_test.bx` replays 16 histograms built by Go's own client and finds the same schema, zero bucket, spans and deltas, number for number.
- **Classic buckets too:** call `observe.buckets(name, limits)` first and the histogram keeps both, for dashboards that still read the classic ones.
- Native histograms travel only in Prometheus's protobuf format. Turn them on in Prometheus's scrape settings with `scrape_native_histograms: true` (Prometheus 3.8 and later; before, start it with `--enable-feature=native-histograms`), which also makes it ask for protobuf. The text formats show the count, the sum and the classic buckets.

## Exemplars

A metric can point at the trace of one request that made it: click a spike in Grafana, land on the slow request's trace.

Nothing to write: a counter or histogram updated while a sampled span is current keeps the trace and span ids with the value, as Go's `ExemplarAdder` does by hand. A histogram keeps one per bucket (the latest), a native histogram the last 10.

They're sent in OpenMetrics and protobuf, the two formats that carry them (Prometheus needs `--enable-feature=exemplar-storage`).

## Values read when Prometheus asks

Some numbers are already kept somewhere: the entries of a cache, the connections a pool holds. Reading them at each scrape is simpler than updating a gauge every time they change:

```
observe.watch_gauge("cache_entries", "Entries in the cache.", fn() => cache.len().to_float())
observe.watch_counter("bytes_compressed_total", "Bytes compressed.", fn() => compressor.total())
```

`read` runs in the registry's process, at each scrape, so it must be quick and must not record metrics itself (as Go's `GaugeFunc`).

## The metrics page

`observe.metrics(req)` (and `serve_metrics`) answers in the format the scraper asks for in its `Accept` header, as Go's `promhttp` does:

| Format | When | What it carries |
|---|---|---|
| Protobuf (`application/vnd.google.protobuf; proto=io.prometheus.client.MetricFamily; encoding=delimited`) | asked for first | Everything: native histograms, exemplars, creation times |
| OpenMetrics 1.0 (`application/openmetrics-text`) | asked for first | Exemplars, creation times, `# EOF` |
| Prometheus text 0.0.4 (`text/plain`) | otherwise | Counters, gauges, histograms, summaries |

Gzipped when the scraper accepts it, as Prometheus does. `metrics_text()`, `openmetrics_text()` and `metrics_proto()` give each format directly.

Counters, histograms and summaries carry the time they were created, so Prometheus can tell a restart from a counter that went down.

## Jobs that end: the Pushgateway

A job that ends before Prometheus could scrape it (a nightly backup, a batch import) pushes its metrics to a [Pushgateway](https://github.com/prometheus/pushgateway) instead:

```
observe.count("rows_imported_total")
observe.set_to_now("backup_last_success_seconds")
observe.push("http://pushgateway:9091", "nightly_backup", ["instance", "montreal-1"])?
```

| Function | What it does (Go's name) |
|---|---|
| `observe.push(gateway, job, grouping)` | Replaces the group's metrics with these (`Push`, HTTP PUT). |
| `observe.push_add(gateway, job, grouping)` | Replaces only the metrics with these names; the group's others stay (`Add`, POST). |
| `observe.push_delete(gateway, job, grouping)` | Removes the group, when the job is gone for good (`Delete`). |

`grouping` names the group, in pairs. Values with a `/` (a path) are sent in base64, as Go does, so any value works. A push that fails says why (`can't connect`, `HTTP 400: ...`), for the job to retry or report.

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
| `binx_info{version}` | gauge | Always 1: the BinX version the program was built with. |
| `process_cpu_seconds_total` | counter | CPU time used, user and system. |
| `process_resident_memory_bytes` | gauge | Memory in use. |
| `process_virtual_memory_bytes` | gauge | Memory reserved. |
| `process_open_fds` / `process_max_fds` | gauge | Files and connections open, and the most allowed. |
| `process_start_time_seconds` | gauge | When the program started. |

The `process_*` metrics have Prometheus's standard names, so the usual dashboards work unchanged.

Two alerts to start with:

```
rate(binx_processes_crashed_total[5m]) > 0
binx_processes_ready > 100 * binx_workers
```

## HTTP servers

`observe.wrap(app)` wraps an HTTP handler. Each request:

1. joins the caller's trace when it sends a `traceparent` header (and keeps its `tracestate`), or starts a new one;
2. gets a server span named `GET /orders/{id}`, with the attributes `http.request.method`, `url.path`, `http.route` and `http.response.status_code`, and an error status for 5xx answers;
3. is counted in `http_server_requests_total{method, route, code}` and timed in `http_server_request_duration_seconds{method, route}`;
4. is counted in `http_server_active_requests{method}` while it runs, and its body sizes recorded in `http_server_request_body_size_bytes` and `http_server_response_body_size_bytes{method, route}`.

**Routes:** with `http.routes`, use `observe.wrap_routes(app)`: each request is counted under its route as you wrote it, so every `/cities/laval` and `/cities/gatineau` is `/cities/{name}`.

```binx
let app = http.routes().get('/cities/{name}', cities.show)
http.serve(8080, observe.wrap_routes(app))?
```

`observe.wrap(app)` takes any handler and guesses the route from the address: a path part that is a number or a long id (a UUID, a hash) becomes `{id}`, so `/orders/1001` and `/orders/1002` are counted together as `/orders/{id}`. It keeps up to 200 routes.

**What strangers ask for is counted together.** Each route in a metric stays in memory as long as the program runs, and every server on the internet is asked for thousands of addresses that it doesn't have. So an address that no route takes (a 404 or a 405), and what comes after `wrap`'s 200 routes, counts as `{other}`, and a made-up method as `_OTHER`. The span of such a request has the method as its name, and its address in `url.path`.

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
| `observe.server_span(name)` | The same, for handling a request from another service (`observe.wrap` makes these for HTTP). |
| `observe.client_span(name)` | For a call to another service: an HTTP request, a database. |
| `observe.producer_span(name)` | For putting a message in a queue that another service handles later. |
| `observe.consumer_span(name)` | For handling a message from a queue. |
| `s.end()` | Ends it: its parent becomes the current span again. |
| `s.ok()` | Ends it, marked as a success (OpenTelemetry's status `Ok`). |
| `s.fail(message)` | Ends it as failed, with why. The trace shows it in red. |
| `s.fail_with(e)` | Ends it as failed with a BinX `Error`: its message, plus an `exception` event with its kind. |
| `s.rename(name)` | Gives the span another name (once the route is known, say). |
| `observe.trace_id() -> String?` | The current trace's id: put it in log lines, to find them from the trace. |

A span is a value: `attr`, `event`, `link` and the rest give the span back with the addition, so keep it in a `var` when you add to it later (`s = s.event("retry")`).

**Across processes:** the current trace is kept in [process values](https://github.com/binx-lang/compiler/blob/main/docs/concurrency.md#values-that-follow-the-work), which every `spawn` copies. A process a request starts, and every process that one starts, adds its spans to the same trace, with the span that was current at the `spawn` as their parent. Nothing to pass. A process that's already running keeps the trace it had.

## Attributes, events and links

```
var s = observe.span("charge card").attr("order.id", "1001").attr_int("cents", 4250)
s = s.with_attrs([observe.bool("gift", true), observe.texts("tags", ["express", "fragile"])])
s = s.event_with("retry", [observe.int("attempt", 2)])
s = s.link(message_traceparent)
```

| Function | What it does |
|---|---|
| `s.attr(key, text)`, `s.attr_int`, `s.attr_float`, `s.attr_bool` | Adds an attribute. Setting a name again replaces its value. Use [OpenTelemetry's names](https://opentelemetry.io/docs/specs/semconv/) where one exists. |
| `s.with_attr(a)`, `s.with_attrs(list)` | Adds attributes of any type, made with `observe.text`, `int`, `float`, `bool`, or for lists `texts`, `ints`, `floats`, `bools`. |
| `s.event(name)`, `s.event_with(name, attrs)` | Notes something that happened at this moment: a retry, a cache miss. |
| `s.record_error(e)` | Notes a BinX `Error` as OpenTelemetry's `exception` event (`exception.type` is its kind, like `NotFound`; `exception.message` its message), without failing the span: for a failure that was handled. |
| `s.link(traceparent)`, `s.link_with(traceparent, attrs)` | Links the span to a span of another trace: the message that started this work, the requests a batch job handles. An invalid traceparent is ignored. |
| `s.link_span(other)` | Links it to another span of this program. |

Decimals that are infinite or not a number are sent as OTLP writes them (`"Infinity"`, `"NaN"`).

## Calling other services

To continue the trace in the service you call, send `observe.headers()` with the request: by default `traceparent`, `tracestate` if one came in, and `baggage` if there is some.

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
| `observe.headers() -> List[http.Header]` | The headers for the current span and baggage (empty when there's neither). |
| `observe.traceparent() -> String?` | Just the `traceparent` value. |
| `observe.continue_from(headers) -> Bool` | Continues the trace a message's headers carry, in any chosen format, and takes its baggage: for a queue consumer. Header names in any case. `true` if they held a trace. |
| `observe.continue_trace(traceparent) -> Bool` | Continues a trace from just a traceparent. The next span is its child. `false` for an invalid value. |
| `observe.propagators(formats)` | Chooses the header formats: `observe.TraceContext` (W3C), `observe.BaggageHeader`, `observe.B3Single` (one header, as Zipkin and Istio use), `observe.B3Multi` (`X-B3-TraceId`, `X-B3-SpanId`, `X-B3-Sampled`). The default is `[observe.TraceContext, observe.BaggageHeader]`; `[]` is none. `OTEL_PROPAGATORS` chooses them by OpenTelemetry's names. |

`observe.wrap` reads incoming requests with the same formats. When several are chosen and a request has more than one, the last one in the list wins, as in OpenTelemetry's SDKs. B3 trace ids of 16 digits are widened to 32, and a B3 trace that leaves the sampling choice open is decided here, as a new trace would be.

`traceparent` is read exactly as [W3C Trace Context](https://www.w3.org/TR/trace-context/) says: version `00` with its exact length, a later version by its first four fields, and version `ff`, upper-case hex or all-zero ids refused.

## Database statements

`observe.db_start` and `observe.db_end` are the pair of functions a database client calls around each statement. The [postgres package](https://github.com/binx-packages/postgres#tracing) takes them, as Go's pgx takes a tracer (otelpgx):

```
let db = postgres.pool(url, 10)?.traced(observe.db_start, observe.db_end)
```

Each statement then becomes:

- **A client span** in the current trace, named as OpenTelemetry's database conventions say (`SELECT shop`: the operation and the database), with `db.system.name`, `db.namespace`, `db.operation.name`, `db.query.text`, `server.address`, `server.port` and `db.response.returned_rows`. A failed one is an error, with `error.type` and `db.response.status_code` (the SQLSTATE, like `23505`) and an `exception` event.
- **A value of `db_client_operation_duration_seconds`**, a histogram with the same labels (`db_system_name`, `db_namespace`, `db_operation_name`, `server_address`, `server_port`, and `error_type` for failures), in OpenTelemetry's buckets, 1 ms to 10 s. Its exemplars point at the statement's span.

**What's never sent:** the values. `db.query.text` is the SQL with its `$1`, `$2`; the values given for them stay out, and so does PostgreSQL's error detail, which quotes them ("Key (email)=(...) already exists"). `test.sh` checks both against a real PostgreSQL and a real Collector.

**Another client** can use the same pair: `db_start` takes OpenTelemetry's attribute names and values in pairs and gives a token; `db_end` takes the token and what happened, in pairs (`db.response.returned_rows`, or `error.type`, `db.response.status_code` and `error.message`).

## Baggage

Values that go with every call and message, to every service down the line: a tenant, a customer tier, a test flag. They're [W3C Baggage](https://www.w3.org/TR/baggage/), so services in other languages read them too.

```
observe.set_baggage("tenant", "acme")
...
let tenant = observe.baggage("tenant") ?? "none"     // in any service the request reaches
```

| Function | What it does |
|---|---|
| `observe.set_baggage(key, value) -> Bool` | Puts a value in. `false` if the name isn't a valid token (letters, digits and ``!#$%&'*+-.^_`|~``), or past the limits (180 entries, 8192 bytes, 4096 per entry, as Go's SDK). |
| `observe.baggage(key) -> String?` | A value, set here or come with the request. |
| `observe.all_baggage() -> List[Baggage]` | All of them, each with `key` and `value`. |
| `observe.remove_baggage(key)` | Takes one out. |

Like the trace, baggage follows `spawn`. It isn't tied to a span: it stays after spans end. `observe.wrap` starts each request with the baggage its own headers bring, and clears it after. Values are percent-encoded on the way out and decoded on the way in, so any text works. Baggage goes to every service you call: never put secrets in it.

## Sending traces

```
observe.trace_to("http://localhost:4318", "orders")      // or:
observe.trace_from_env()
```

Spans go to an OpenTelemetry Collector, or anything that takes OTLP over HTTP: Jaeger, Grafana Tempo, Honeycomb, Datadog's agent... They go to the address's `/v1/traces`, over HTTP or HTTPS, as protobuf (OTLP's default, the smallest) or JSON, gzipped if you like; or over **gRPC** (port 4317), OTLP's other transport. Call it once in `main`, before starting other processes.

`observe.trace_from_env()` reads OpenTelemetry's standard environment variables, so the same program runs anywhere:

| Variable | What it does |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | The collector: `http://collector:4318` (spans go to its `/v1/traces`). |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | The full address for traces, used as it is; wins over the one above. |
| `OTEL_SERVICE_NAME` | The service's name. Without it, `service.name` from the next variable; without that either, `unknown_service:<program>`. |
| `OTEL_RESOURCE_ATTRIBUTES` | More about it: `deployment.environment=prod,service.version=1.4.0` (values percent-decoded: `%2C` for a comma). |
| `OTEL_EXPORTER_OTLP_HEADERS` (or `..._TRACES_HEADERS`) | Headers for every request: `x-api-key=...` for a hosted backend. |
| `OTEL_EXPORTER_OTLP_CERTIFICATE` (or `..._TRACES_CERTIFICATE`) | A certificate authority file for an HTTPS collector with its own; the system's otherwise. Certificates are always checked. |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | How traces are sampled, and the share to keep: see [sampling](#sampling). |
| `OTEL_PROPAGATORS` | The header formats: `tracecontext,baggage` by default; see [calling other services](#calling-other-services). |
| `OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT`, `OTEL_SPAN_ATTRIBUTE_VALUE_LENGTH_LIMIT`, `OTEL_SPAN_EVENT_COUNT_LIMIT`, `OTEL_SPAN_LINK_COUNT_LIMIT`, `OTEL_EVENT_ATTRIBUTE_COUNT_LIMIT`, `OTEL_LINK_ATTRIBUTE_COUNT_LIMIT`, and the general `OTEL_ATTRIBUTE_COUNT_LIMIT`, `OTEL_ATTRIBUTE_VALUE_LENGTH_LIMIT` | See [limits](#limits). |
| `OTEL_EXPORTER_OTLP_PROTOCOL` (or `..._TRACES_PROTOCOL`) | `http/protobuf` (the default, as in the SDKs), `http/json`, or `grpc`. With `grpc`, the endpoint is the collector's gRPC address (`http://collector:4317`), used without a path. |
| `OTEL_EXPORTER_OTLP_COMPRESSION` (or `..._TRACES_COMPRESSION`) | `gzip` to compress every request (a batch shrinks to about a tenth), or `none` (the default). |
| `OTEL_EXPORTER_OTLP_TIMEOUT` (or `..._TRACES_TIMEOUT`) | The longest one request to the collector may take, in ms (10000). |
| `OTEL_BSP_SCHEDULE_DELAY` | The longest a span waits before its batch goes, in ms (5000). |
| `OTEL_BSP_EXPORT_TIMEOUT` | The longest one batch may take, its retries included, in ms (30000). |
| `OTEL_BSP_MAX_QUEUE_SIZE` | Spans waiting to be sent, at most (2048). Past it, new ones are dropped and counted. |
| `OTEL_BSP_MAX_EXPORT_BATCH_SIZE` | Spans in one request, at most (512). |
| `OTEL_SDK_DISABLED` | `true`: no tracing. |

It gives `false`, and traces aren't sent, when no endpoint is set. A value that isn't a number (or is negative) is ignored, and the default used, as in OpenTelemetry's own SDKs.

The same settings in code, with `observe.options` (the defaults) or `observe.options_from_env()` (the defaults, then the variables):

```
var o = observe.options("orders")      // the defaults above
o.max_queue = 10000
o.delay_ms = 1000
observe.trace_with("http://collector:4318", o)
```

| Field | Default | What it is |
|---|---|---|
| `service`, `headers`, `resource`, `ca_file` | | As the variables above. |
| `timeout_ms` | 10000 | One request, from connecting (TLS too) to the end of the answer: a collector that stops reading can't hold it up. |
| `delay_ms` | 5000 | The longest a span waits for its batch. |
| `export_timeout_ms` | 30000 | One batch, retries included. |
| `max_queue` | 2048 | Spans waiting, at most. |
| `max_batch` | 512 | Spans per request, at most (never more than `max_queue`). |
| `retry_first_ms`, `retry_max_ms` | 5000, 30000 | The first wait before a retry, and the longest. |
| `attr_count`, `attr_length` | 128, -1 | See [limits](#limits) (-1: no limit). |
| `event_count`, `link_count`, `event_attr_count`, `link_attr_count` | 128 each | See [limits](#limits). |
| `detect` | `true` | Tell the collector where the program runs: see below. |
| `protocol` | `observe.HttpProtobuf` | Or `observe.HttpJson` or `observe.Grpc`. |
| `compression` | `observe.NoCompression` | Or `observe.Gzip`. |

**Before the program ends**, call `observe.flush()` (sends what's waiting and waits for the answer, up to a minute; `observe.flush_within(ms)` to choose) or `observe.shutdown()` (the same, then stops sending: spans that end afterwards are dropped). Without one, spans from the program's last seconds are lost.

## What the collector is told about the program

Every batch says which service it comes from, and where it runs, with OpenTelemetry's names: `service.name`, `telemetry.sdk.name`, `.language` and `.version`, then `host.name`, `host.arch`, `os.type`, `process.pid`, `process.executable.name` and `.path`, `process.runtime.name` (`binx`) and `.version`. Your own resource attributes win over what was found. `detect = false` sends only the service and yours.

## Limits

As in OpenTelemetry's SDKs, a span carries at most 128 attributes, 128 events and 128 links, and each event and link at most 128 attributes. A name set again keeps its last value; attributes past the limit are dropped; events and links past it drop the oldest ones. What was dropped is counted in the span (`droppedAttributesCount`, `droppedEventsCount`, `droppedLinksCount`), so the trace shows it. Text can also be cut to a number of characters (never in the middle of one): no limit by default. All are set with the options or the variables above.

## Sampling

`observe.sample(0.1)` keeps one trace in ten. The decision comes from the trace id, so every service that sees a trace decides the same way. A trace that comes with a request keeps the caller's choice. Spans of a trace that isn't kept cost almost nothing: ids are still made and passed on (with the `00` flag), but nothing is sent. Call it in `main`, before starting other processes, which inherit it.

For the other ways OpenTelemetry samples, `observe.sampler(which, ratio)`, or `OTEL_TRACES_SAMPLER` with its names:

| Sampler | `OTEL_TRACES_SAMPLER` | Keeps |
|---|---|---|
| `observe.ParentBasedAlwaysOn` (the default) | `parentbased_always_on` | What the caller chose; every new trace. |
| `observe.ParentBasedAlwaysOff` | `parentbased_always_off` | What the caller chose; no new trace. |
| `observe.ParentBasedTraceIdRatio` | `parentbased_traceidratio` | What the caller chose; `ratio` of new traces (`observe.sample` sets this one). |
| `observe.AlwaysOn`, `observe.AlwaysOff` | `always_on`, `always_off` | Every trace, or none, whatever the caller chose. |
| `observe.TraceIdRatio` | `traceidratio` | `ratio` of traces, whatever the caller chose. |

An unknown name in the variable changes nothing. Remote samplers (`jaeger_remote`) aren't supported.

## Metrics over OTLP

Prometheus scrapes the metrics page. A backend that takes OTLP and doesn't scrape (Grafana Cloud, Honeycomb, Datadog, New Relic, the Collector's own pipelines) gets the same metrics pushed to it:

```
observe.metrics_to("http://collector:4318", "orders")    // every minute, or:
observe.metrics_from_env()
```

They go to the address's `/v1/metrics`, the same ways spans do (protobuf, JSON, gzip, gRPC, HTTPS), every minute, as OpenTelemetry's periodic reader sends them. The Prometheus page keeps working: it's the same registry. `observe.flush()` sends them at once too (and `observe.flush_metrics()` only them).

What each becomes, by OpenTelemetry's rules for Prometheus metrics:

| Prometheus | OTLP |
|---|---|
| A counter `orders_total` | A monotonic sum `orders` (the `_total` goes, as in OpenMetrics), with its exemplar |
| A gauge | A gauge |
| A histogram | A histogram: each bucket's own count, `+Inf` last, and each bucket's exemplar |
| A native histogram | An exponential histogram, at the same scale (Prometheus's bucket key `k` is OpenTelemetry's index `k - 1`) |
| A summary | A summary, with its quantiles |
| `watch_gauge`, `watch_counter`, the program's own | Read when sent: a gauge, or a monotonic sum |

A name ending in `_seconds` gets the unit `s`, in `_bytes` the unit `By`. Labels become attributes; the start time is when the series was made.

`observe.metrics_with(endpoint, options, interval_ms, temporality)` chooses how often, and the temporality:

| Temporality | Counters and histograms are sent as |
|---|---|
| `observe.Cumulative` (the default) | Their totals since they were made. What Prometheus, Grafana and most backends want. |
| `observe.Delta` | What changed since the last send: Datadog and New Relic prefer it. Gauges stay as they are. |
| `observe.LowMemory` | Delta for the ones you update, cumulative for those read when sent (OpenTelemetry's own choice of the name). |

A native histogram that changed its scale since the last send (it had too many buckets) is sent whole, from when it was made, since the two can't be subtracted. A counter read when sent that went down (its source started again) sends its new value.

| Variable | What it does |
|---|---|
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | The full address for metrics; otherwise `OTEL_EXPORTER_OTLP_ENDPOINT` + `/v1/metrics`. |
| `OTEL_METRIC_EXPORT_INTERVAL` | How often, in ms (60000). |
| `OTEL_METRIC_EXPORT_TIMEOUT` | The longest one send may take, retries included, in ms (30000). |
| `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` | `cumulative`, `delta` or `lowmemory`. |
| `OTEL_EXPORTER_OTLP_METRICS_HEADERS`, `_CERTIFICATE`, `_TIMEOUT`, `_PROTOCOL`, `_COMPRESSION` | As for traces; the general `OTEL_EXPORTER_OTLP_*` ones otherwise. |
| `OTEL_METRICS_EXPORTER` | `none`: metrics aren't pushed (the Prometheus page still works). |

Points that arrived are counted as `observe_metric_points_exported_total`, the others as `observe_metric_points_dropped_total`, by why.

## Logs

```
observe.info("order shipped")
observe.warn("payment retried")
observe.log_with(observe.LogError, "card declined", [observe.text("city", "montreal"), observe.int("cents", 4599)])
observe.log_failure(e)       // a failure, with exception.type and exception.message
```

Levels are OpenTelemetry's (and Go's `slog`): `observe.LogTrace`, `LogDebug`, `LogInfo`, `LogWarn`, `LogError` and `LogFatal`, with severity numbers 1, 5, 9, 13, 17 and 21. `observe.log_level(observe.LogWarn)` skips anything less severe; the default is `LogInfo`. A level that comes as text, from a setting say, is read with `observe.Level.from("warn")`. Like `trace_to`, call it in `main`: processes started afterwards inherit it. A level of your own (`observe.OtherLevel("notice")`) is always written, with its name upper-cased and no number. (There's no `observe.error`: `error` is BinX's own.)

**Secrets stay out.** To log a value of your own type, write it as JSON: `observe.info("login: {json.encode(login)}")`. Fields marked [`#[Sensitive]`](https://binx-lang.org/docs/language#hiding-secrets-sensitive) (a password, a key) come out as `"[hidden]"`, so a secret can't reach the collector by accident. An attribute holds what you give it: `observe.text("user", login.user)`, never the whole value.

A record written inside a span carries the span's trace and span ids, so the collector links it to its trace, in every process the request started.

**Where records go.** Without an exporter, each is printed as a line, in the form of Go's `slog` text handler:

```
time=2026-12-19T14:07:05.123Z level=WARN msg="card retried" city=montreal tries=2 trace_id=4bf92f3577b34da6a3ce929d0e0e4736 span_id=00f067aa0ba902b7
```

With one, they go to the collector instead, in batches, the way spans do:

```
observe.logs_to("http://collector:4318", "orders")    // or:
observe.logs_from_env()
```

They go to `/v1/logs`, the same ways spans do. OpenTelemetry's batch log processor's defaults: a batch every second, at most 512 records in one, 2048 waiting (past that, new ones are dropped and counted). `observe.flush()` sends them too (and `observe.flush_logs()` only them).

| Variable | What it does |
|---|---|
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | The full address for logs; otherwise `OTEL_EXPORTER_OTLP_ENDPOINT` + `/v1/logs`. |
| `OTEL_BLRP_SCHEDULE_DELAY`, `OTEL_BLRP_EXPORT_TIMEOUT`, `OTEL_BLRP_MAX_QUEUE_SIZE`, `OTEL_BLRP_MAX_EXPORT_BATCH_SIZE` | The batches (1000, 30000, 2048, 512). |
| `OTEL_LOGRECORD_ATTRIBUTE_COUNT_LIMIT`, `OTEL_LOGRECORD_ATTRIBUTE_VALUE_LENGTH_LIMIT` | A record's attributes, at most, and their length (the general `OTEL_ATTRIBUTE_*` ones otherwise). The message is cut to the same length. |
| `OTEL_EXPORTER_OTLP_LOGS_HEADERS`, `_CERTIFICATE`, `_TIMEOUT`, `_PROTOCOL`, `_COMPRESSION` | As for traces. |
| `OTEL_LOGS_EXPORTER` | `none`: records are printed, not sent. |

Records that arrived are counted as `observe_log_records_exported_total`, the others as `observe_log_records_dropped_total`, by why.

## Everything from the environment

```
observe.from_env()
```

starts traces, metrics and logs, each if the environment asks for it, as Go's `autoexport` does: `OTEL_EXPORTER_OTLP_ENDPOINT` sends all three, `OTEL_TRACES_EXPORTER=none`, `OTEL_METRICS_EXPORTER=none` or `OTEL_LOGS_EXPORTER=none` turns one off, and `OTEL_SDK_DISABLED=true` all of them. It gives `true` if any started. `observe.flush()` and `observe.shutdown()` cover all three.

## When the collector fails

The program never waits for the collector and never stops because of it. What follows is said of spans; metrics and log records are sent and retried the same way, and counted under their own names.

- **Memory stays bounded.** A separate process sends the batches, so spans keep being taken while one is on its way. At most `max_queue` (2048) wait; past that, new spans are dropped and counted as `observe_spans_dropped_total{reason="queue full"}`. A slow or absent collector costs a fixed amount of memory, never a growing one.
- **Retries follow OTLP's rules.** A connection that fails or breaks, an answer cut short, and HTTP 429, 502, 503 and 504 are tried again. The wait is `Retry-After` when the collector gives one; otherwise 5 s, growing by half each time up to 30 s, each wait 50% shorter or longer at random, so many programs don't retry at the same moment. All tries together take at most 30 s (`OTEL_BSP_EXPORT_TIMEOUT`).
- **Other errors aren't retried**: 400, 401, 403, 413, 500... would fail the same way again. The batch is dropped at once.
- **Every drop is counted**, by why: `observe_spans_dropped_total{reason="can't connect"}` (or `can't connect with TLS`, `no answer`, `HTTP 503`, `queue full`, `rejected by the collector`). What arrived is counted in `observe_spans_exported_total`. Alert on the first.
- **A partial success** (the collector took some spans and refused others, saying how many in its answer) counts the refused ones as `rejected by the collector`, and makes `flush()` give `false`.
- A batch whose answer was lost is sent again, so a collector may see it twice (**at least once**, as OpenTelemetry's own exporters do).

## How it works

- **Metrics** are kept by one process, the registry, started the first time a metric is used. Every other process sends its counts there through a named channel. BinX processes share no memory, so there's no lock to wait on, and a count costs about the same as sending one message.
- **Spans** go to another process, the exporter, which keeps them in a bounded queue and hands batches to a third, the sender, which does the network work. Your request never waits for either. **Log records** have an exporter and a sender of their own, so a flood of logs never delays spans. **Metrics over OTLP** come from a third exporter, which asks the registry for every metric at each interval.
- **Ids** come from `math.random`, as OpenTelemetry's SDKs use a fast generator (ids must be unique, not secret). Under `binx test --seed`, they're the same in every run, so a replayed test samples the same traces.
- **The current trace** is a set of process values (`observe.trace`, `observe.span`, `observe.sampled`, `observe.tracestate`), visible in `process.values()`.
- **gRPC** is a small HTTP/2 client in the package, for the calls OTLP makes (`TraceService`, `MetricsService` and `LogsService/Export`): flow control, settings, pings and goaway, HPACK (with Huffman and its tables) to read the answer, gzip in gRPC's framing, and gRPC's retry rules (`UNAVAILABLE` and the other temporary codes; `RESOURCE_EXHAUSTED` only when the server says when, with RetryInfo, as Go's exporter does).
- **Protobuf** is written by the package itself, field by field from OTLP's `.proto` files: no code generator, no library. It writes the very bytes OpenTelemetry's official Go types write for the same spans, log records and metrics: fields in number order, a oneof after the others, zeros left out by proto3's rules. The tests compare them byte for byte. Compression is BinX's `gzip` module.
- No C code: everything is BinX over `net`, `tls`, `json` and `gzip`. The package needs the `network` permission, and `env` for the `*_from_env` functions.

Not yet: spans for outgoing HTTP calls made for you (BinX's standard library has no HTTP client yet: use `client_span` and `headers`).

## Tests

```sh
./test.sh
```

1. The tests, with every line of the package run (`binx test --coverage --min 100`): metrics in their three formats (protobuf read back field by field), summaries' error bounds over 10,000 values, native histograms against 16 built by Go's own client, a pretend Pushgateway, spans and W3C trace context, protobuf byte by byte (and a batch read back field by field), whole OTLP requests (spans, log records, every kind of metric, and one full of zeros) byte for byte against OpenTelemetry's official Go types, HPACK against header blocks from Go's own encoder, whole HTTP/2 conversations scripted frame by frame, sending spans to pretend collectors over HTTP and HTTPS that answer, fail, stay silent or aren't HTTP, and log records and metrics over OTLP (every kind of metric, read back from protobuf; the three temporalities; the environment).
2. The same tests under 50 orders of their processes, then 50 more with a network that delays, splits, breaks and refuses (`binx test --seeds 50 --faults all`). Each failure replays with its seed.
3. A small shop sends its spans, metrics and log records to a **real OpenTelemetry Collector** (Docker) seven times: as protobuf, gzipped protobuf, gzipped JSON, gRPC, gzipped gRPC, HTTPS and gRPC over TLS. The script checks every span (trace and parent ids, kinds, attributes, the error status), every kind of metric (sum, gauge, histogram, exponential histogram, summary) and the log record with its severity and attributes.
4. Its `/metrics` page goes through **Prometheus's `promtool check metrics`**, which must find no problem.
5. The **postgres package's statements**, traced by `db_start` and `db_end`, against a **real PostgreSQL**: a transaction, a query, a prepared statement, a COPY and a refused insert must each reach the Collector as a span in the program's trace, with no value in any of them, and be measured.
6. A **real Prometheus** scrapes another program three times over, in protobuf, OpenMetrics and plain text, and the script checks what it stored from each: counters, histograms, the native histogram and its median, summaries' percentiles, gauges, exemplars linked to their traces. The program also pushes to a **real Pushgateway**, which must show its group.

CI runs it on every change, with the pinned versions and the latest ones of the Collector and Prometheus, and once a week.

## License

[Apache License 2.0](LICENSE).
