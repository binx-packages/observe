#!/bin/sh
# Runs the package's tests, with every line required (100% coverage), then
# checks it against the real tools, in Docker: spans sent to a real
# OpenTelemetry Collector, a real Prometheus server scraping a BinX
# program (OpenMetrics, gzip, exemplars), a real Pushgateway, and the
# /metrics pages checked by Prometheus's own promtool.
# ./test.sh [binx test arguments]
#
# Versions: OTEL_COLLECTOR=0.142.0, PROMETHEUS=v3.8.1 and
# PUSHGATEWAY=v1.11.2 by default.
set -eu
cd "$(dirname "$0")"

collector_version=${OTEL_COLLECTOR:-0.142.0}
prometheus_version=${PROMETHEUS:-v3.8.1}
pushgateway_version=${PUSHGATEWAY:-v1.11.2}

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
docker run -d --name "$name" -p 127.0.0.1:54318:4318 -p 127.0.0.1:54317:4317 \
  -p 127.0.0.1:54319:4319 -p 127.0.0.1:54320:4320 \
  -v "$PWD/testdata/collector.yaml:/etc/otelcol/config.yaml:ro" \
  -v "$PWD/testdata:/etc/otelcol/testdata:ro" \
  "otel/opentelemetry-collector:$collector_version" >/dev/null
prom=binx-observe-prometheus
gateway=binx-observe-pushgateway
shop=""
cleanup() {
  if [ -n "$shop" ]; then
    kill "$shop" 2>/dev/null
    wait "$shop" 2>/dev/null || true
  fi
  docker rm -f "$name" "$prom" "$gateway" >/dev/null 2>&1
  rm -f integration/metrics.txt integration/metrics-prometheus.txt integration/shop.log
}
trap cleanup EXIT
i=0
until curl -s -o /dev/null -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:54318/v1/traces; do
  i=$((i + 1)); [ "$i" -gt 120 ] && { docker logs "$name"; exit 1; }
  sleep 0.5
done

# Seven runs, one per way of sending: protobuf (the default), gzipped
# protobuf, gzipped JSON, gRPC, gzipped gRPC, and over TLS (HTTPS, and
# gRPC with ALPN). Each names its service after it. The TLS runs connect
# to "localhost", trusting the test authority.
echo "integration/check.bx (OpenTelemetry Collector $collector_version)"
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54318 OTEL_SERVICE_NAME=shop \
  OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54318 OTEL_SERVICE_NAME=shop-gzip \
  OTEL_EXPORTER_OTLP_COMPRESSION=gzip binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54318 OTEL_SERVICE_NAME=shop-json \
  OTEL_EXPORTER_OTLP_PROTOCOL=http/json OTEL_EXPORTER_OTLP_COMPRESSION=gzip binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54317 OTEL_SERVICE_NAME=shop-grpc \
  OTEL_EXPORTER_OTLP_PROTOCOL=grpc binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:54317 OTEL_SERVICE_NAME=shop-grpc-gzip \
  OTEL_EXPORTER_OTLP_PROTOCOL=grpc OTEL_EXPORTER_OTLP_COMPRESSION=gzip binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=https://localhost:54320 OTEL_SERVICE_NAME=shop-https \
  OTEL_EXPORTER_OTLP_CERTIFICATE=../testdata/ca.pem binx run check.bx) | sed 's/^/  /'
(cd integration && OTEL_EXPORTER_OTLP_ENDPOINT=https://localhost:54319 OTEL_SERVICE_NAME=shop-grpc-tls \
  OTEL_EXPORTER_OTLP_PROTOCOL=grpc OTEL_EXPORTER_OTLP_CERTIFICATE=../testdata/ca.pem binx run check.bx) | sed 's/^/  /'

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
expect 'service.name: Str(shop-gzip)'
expect 'service.name: Str(shop-json)'
expect 'service.name: Str(shop-grpc)'
expect 'service.name: Str(shop-grpc-gzip)'
expect 'service.name: Str(shop-https)'
expect 'service.name: Str(shop-grpc-tls)'
loads=$(printf '%s\n' "$logs" | grep -c 'Name           : load order' || true)
[ "$loads" -eq 7 ] || { echo "  expected the load order span from all 7 runs, the collector got $loads"; exit 1; }
echo "  ok: protobuf, gzipped protobuf, gzipped JSON, gRPC, gzipped gRPC, HTTPS and gRPC over TLS all arrived"
spans=$(printf '%s\n' "$logs" | grep -c '^Span #' || true)
[ "$spans" -ge 28 ] || { echo "  expected 28 spans, the collector got $spans"; exit 1; }
echo "  ok: $spans spans"

# ---------------------------------------------------------------- promtool

echo "promtool check metrics (Prometheus $prometheus_version)"
docker run --rm -i --entrypoint promtool "prom/prometheus:$prometheus_version" check metrics < integration/metrics.txt
echo "  ok: the metrics page is valid, with no lint problem"

# ---------------------------------------------------------------- a real Prometheus and Pushgateway

# integration/scrape.bx pushes to the Pushgateway, then serves /metrics on
# :54390, which Prometheus (in Docker) scrapes every second.
docker rm -f "$prom" "$gateway" >/dev/null 2>&1 || true
docker run -d --name "$gateway" -p 127.0.0.1:54391:9091 "prom/pushgateway:$pushgateway_version" >/dev/null
docker run -d --name "$prom" -p 127.0.0.1:54392:9090 --add-host=host.docker.internal:host-gateway \
  -v "$PWD/testdata/prometheus.yml:/etc/prometheus/prometheus.yml:ro" \
  "prom/prometheus:$prometheus_version" --config.file=/etc/prometheus/prometheus.yml \
  --enable-feature=exemplar-storage,native-histograms >/dev/null
i=0
until curl -sf -o /dev/null http://127.0.0.1:54391/-/ready && curl -sf -o /dev/null http://127.0.0.1:54392/-/ready; do
  i=$((i + 1)); [ "$i" -gt 120 ] && { docker logs "$gateway"; docker logs "$prom"; exit 1; }
  sleep 0.5
done

echo "integration/scrape.bx (Prometheus $prometheus_version, Pushgateway $pushgateway_version)"
# Another program on the port would be scraped instead, and every check
# would read its numbers.
if curl -s -o /dev/null --max-time 2 http://127.0.0.1:54390/; then
  echo "  port 54390 is already in use: stop what listens there first"
  exit 1
fi
# exec: $! is binx itself, which passes the TERM of cleanup on to the program.
(cd integration && PUSHGATEWAY=http://127.0.0.1:54391 exec binx run scrape.bx > shop.log 2>&1) &
shop=$!
i=0
until grep -q pushed integration/shop.log 2>/dev/null && curl -sf -o /dev/null http://127.0.0.1:54390/metrics; do
  i=$((i + 1)); [ "$i" -gt 240 ] && { cat integration/shop.log; exit 1; }
  sleep 0.5
done

check() {
  printf '%s\n' "$2" | grep -qF -- "$3" || { echo "  $1: expected $3 in:"; printf '%s\n' "$2" | head -40; exit 1; }
  echo "  ok: $1"
}

# The page, gzipped when asked.
head=$(curl -s -o /dev/null -D - -H 'Accept-Encoding: gzip' http://127.0.0.1:54390/metrics)
check "gzip when accepted" "$head" "Content-Encoding: gzip"
page=$(curl -s -H 'Accept-Encoding: gzip' http://127.0.0.1:54390/metrics | gunzip)
check "the gzipped page reads back" "$page" "shop_orders_total{city=\"montreal\"} 100"

# The Pushgateway kept the group, its path read back from base64.
pushed=$(curl -s http://127.0.0.1:54391/metrics)
check "pushed to the Pushgateway" "$pushed" 'shop_orders_total{city="montreal",instance="montreal-1",job="nightly_backup",path="/var/backups"} 100'

# Prometheus scraped it in each format: protobuf (with the native
# histogram), OpenMetrics and plain text. Exemplars come with the first two.
query() {
  curl -s --get http://127.0.0.1:54392/api/v1/query --data-urlencode "query=$1"
}
exemplars() {
  now=$(date +%s)
  curl -s --get http://127.0.0.1:54392/api/v1/query_exemplars --data-urlencode "query=$1" \
    --data-urlencode "start=$((now - 600))" --data-urlencode "end=$((now + 60))"
}
i=0
until [ "$(query 'count(shop_orders_total{city="quebec"})' | grep -o '"3"]')" = '"3"]' ]; do
  i=$((i + 1)); [ "$i" -gt 60 ] && { curl -s http://127.0.0.1:54392/api/v1/targets; exit 1; }
  sleep 1
done
targets=$(curl -s http://127.0.0.1:54392/api/v1/targets)
check "Prometheus scrapes it" "$targets" '"health":"up"'
[ "$(printf '%s' "$targets" | grep -o '"health":"up"' | wc -l | tr -d ' ')" -eq 3 ] || { echo "  not every format scraped: $targets"; exit 1; }
echo "  ok: in all three formats"
check "with no scrape error" "$targets" '"lastError":""'
# (Each query is put in a variable first: some shells would otherwise
# expand the braces of {job="...",city="..."}.)
for job in proto openmetrics text; do
  q="shop_orders_total{job=\"$job\",city=\"quebec\"}"
  check "$job: counters" "$(query "$q")" '"100"]'
  q="round(shop_sales_dollars_total{job=\"$job\"})"
  check "$job: counters with fractions" "$(query "$q")" '"3998"]'
  q="shop_checkout_seconds_count{job=\"$job\"}"
  check "$job: histograms" "$(query "$q")" '"200"]'
  q="shop_payment_seconds{job=\"$job\",quantile=\"0.99\"} > 0.19 < 0.2"
  check "$job: summaries" "$(query "$q")" 'shop_payment_seconds'
  q="shop_jobs_running{job=\"$job\"}"
  check "$job: gauges" "$(query "$q")" '"3"]'
  q="shop_cache_entries{job=\"$job\"}"
  check "$job: watched gauges" "$(query "$q")" '"128"]'
  q="process_cpu_seconds_total{job=\"$job\"}"
  check "$job: the process" "$(query "$q")" 'process_cpu_seconds_total'
done
check "proto: a native histogram" "$(query 'histogram_count(shop_delivery_seconds{job="proto"})')" '"200"]'
check "proto: its median" "$(query 'histogram_quantile(0.5, shop_delivery_seconds{job="proto"}) > 0.9 < 1.1')" '"job":"proto"'
check "text: no native histogram there" "$(query 'shop_delivery_seconds_count{job="text"}')" '"200"]'
for job in proto openmetrics; do
  q="shop_orders_total{job=\"$job\"}"
  check "$job: exemplars, linked to their trace" "$(exemplars "$q")" '"trace_id":"'
  q="shop_checkout_seconds_bucket{job=\"$job\"}"
  check "$job: histogram exemplars" "$(exemplars "$q")" '"span_id":"'
done
check "proto: native histogram exemplars" "$(exemplars 'shop_delivery_seconds{job="proto"}')" '"trace_id":"'

docker run --rm -i --entrypoint promtool "prom/prometheus:$prometheus_version" check metrics < integration/metrics-prometheus.txt
echo "  ok: promtool finds no problem with summaries, fractions and watched metrics"
