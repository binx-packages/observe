#!/bin/sh
# Runs the package's tests, with every line required (100% coverage), then
# checks it against the real tools: spans sent to a real OpenTelemetry
# Collector (in Docker), and the /metrics page checked by Prometheus's own
# promtool. ./test.sh [binx test arguments]
#
# Versions: OTEL_COLLECTOR=0.142.0 and PROMETHEUS=v3.8.1 by default.
set -eu
cd "$(dirname "$0")"

collector_version=${OTEL_COLLECTOR:-0.142.0}
prometheus_version=${PROMETHEUS:-v3.8.1}

# The tests: pretend collectors in the tests themselves, every line run.
binx test --coverage --min 100 "$@"
[ "$#" -eq 0 ] || exit 0

# The same tests, in 50 different orders of their processes, and with a
# network that delays, splits, breaks and refuses (replayable by seed).
binx test --seeds 50
binx test --seeds 50 --faults all

# The example compiles (it's a server: it runs until stopped).
(cd examples && binx check shop.bx)

# ---------------------------------------------------------------- a real collector

name=binx-observe-collector
docker rm -f "$name" >/dev/null 2>&1 || true
docker run -d --name "$name" -p 127.0.0.1:54318:4318 \
  -v "$PWD/testdata/collector.yaml:/etc/otelcol/config.yaml:ro" \
  "otel/opentelemetry-collector:$collector_version" >/dev/null
trap 'docker rm -f "$name" >/dev/null 2>&1; rm -f integration/metrics.txt' EXIT
i=0
until curl -s -o /dev/null -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:54318/v1/traces; do
  i=$((i + 1)); [ "$i" -gt 120 ] && { docker logs "$name"; exit 1; }
  sleep 0.5
done

echo "integration/check.bx (OpenTelemetry Collector $collector_version)"
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54318 OTEL_SERVICE_NAME=shop \
  OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test binx run check.bx) | sed 's/^/  /'

# What the collector received, span by span.
sleep 1
logs=$(docker logs "$name" 2>&1)
expect() {
  if ! printf '%s\n' "$logs" | grep -q -- "$1"; then
    echo "  the collector didn't receive: $1"
    printf '%s\n' "$logs" | tail -80
    exit 1
  fi
  echo "  ok: $1"
}
expect 'service.name: Str(shop)'
expect 'deployment.environment: Str(test)'
expect 'InstrumentationScope observe 0.1.0'
expect 'Trace ID       : 4bf92f3577b34da6a3ce929d0e0e4736'
expect 'Parent ID      : 00f067aa0ba902b7'
expect 'Name           : GET /orders/{id}'
expect 'Kind           : Server'
expect 'Name           : load order'
expect 'Name           : POST mail.example.com/receipts'
expect 'Kind           : Client'
expect 'Name           : GET /broken'
expect 'Status code    : Error'
expect 'Status message : HTTP 503'
expect 'http.response.status_code: Int(200)'
expect 'city: Str(montreal)'
expect 'weight: Double(12.5)'
expect 'gift: Bool(true)'
expect 'tags: Slice(\["fragile","express"\])'
expect 'Name: cache miss'
expect 'cache: Str(orders)'
expect 'SpanLink #0'
expect 'Trace ID: 11111111111111111111111111111111'
expect 'Kind           : Producer'
expect 'Status code    : Ok'
expect 'process.runtime.name: Str(binx)'
expect 'host.name: Str('
expect 'process.pid: Int('
spans=$(printf '%s\n' "$logs" | grep -c '^Span #' || true)
[ "$spans" -ge 4 ] || { echo "  expected 4 spans, the collector got $spans"; exit 1; }
echo "  ok: $spans spans"

# ---------------------------------------------------------------- promtool

echo "promtool check metrics (Prometheus $prometheus_version)"
docker run --rm -i --entrypoint promtool "prom/prometheus:$prometheus_version" check metrics < integration/metrics.txt
echo "  ok: the metrics page is valid, with no lint problem"
