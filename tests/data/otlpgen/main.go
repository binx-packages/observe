// Prints OTLP requests as OpenTelemetry's official Go types encode them,
// for observe's tests: one line per case, "name|hex". The same requests are
// built in otlp_bytes_test.bx, which must write exactly these bytes.
//
// To make testdata/otlp-vectors.txt again:
//
//	cd testdata/otlpgen && go run . > ../otlp-vectors.txt
package main

import (
	"encoding/hex"
	"fmt"
	"math"

	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func id(h string) []byte {
	b, err := hex.DecodeString(h)
	if err != nil {
		panic(err)
	}
	return b
}

func str(k, v string) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: v}}}
}

func i64(k string, v int64) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_IntValue{IntValue: v}}}
}

func f64(k string, v float64) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_DoubleValue{DoubleValue: v}}}
}

func boolean(k string, v bool) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_BoolValue{BoolValue: v}}}
}

func strs(k string, vs ...string) *common.KeyValue {
	var items []*common.AnyValue
	for _, v := range vs {
		items = append(items, &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: v}})
	}
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_ArrayValue{ArrayValue: &common.ArrayValue{Values: items}}}}
}

// The resource observe sends with detection off, for the service "orders"
// and one attribute of the user's.
func res() *resource.Resource {
	return &resource.Resource{Attributes: []*common.KeyValue{
		str("service.name", "orders"),
		str("telemetry.sdk.name", "observe"),
		str("telemetry.sdk.language", "binx"),
		str("telemetry.sdk.version", "0.1.0"),
		str("deployment.environment", "test"),
	}}
}

func scope() *common.InstrumentationScope {
	return &common.InstrumentationScope{Name: "observe", Version: "0.1.0"}
}

func show(name string, m proto.Message) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%s|%s\n", name, hex.EncodeToString(b))
}

func main() {
	traceID := id("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID := id("00f067aa0ba902b7")
	parentID := id("b7ad6b7169203331")
	linkTrace := id("11111111111111111111111111111111")
	linkSpan := id("2222222222222222")

	// A server span with a remote parent: every field there is.
	server := &trace.Span{
		TraceId:           traceID,
		SpanId:            spanID,
		TraceState:        "congo=t61rcWkgMzE",
		ParentSpanId:      parentID,
		Name:              "GET /orders/{id}",
		Kind:              trace.Span_SPAN_KIND_SERVER,
		StartTimeUnixNano: 1797689225000000000,
		EndTimeUnixNano:   1797689225042000000,
		Attributes: []*common.KeyValue{
			str("city", "Montréal"), i64("items", -4), f64("weight", 12.5), boolean("gift", true), strs("tags", "fragile", "express"),
		},
		Events: []*trace.Span_Event{{
			TimeUnixNano: 1797689225010000000,
			Name:         "cache miss",
			Attributes:   []*common.KeyValue{str("cache", "orders")},
		}},
		Links: []*trace.Span_Link{{
			TraceId:    linkTrace,
			SpanId:     linkSpan,
			Attributes: []*common.KeyValue{boolean("retry", false)},
			Flags:      0x100,
		}},
		Status: &trace.Status{Message: "card declined", Code: trace.Status_STATUS_CODE_ERROR},
		Flags:  0x301,
	}
	// A plain internal span: no parent, no attributes, status unset.
	plain := &trace.Span{
		TraceId:           traceID,
		SpanId:            id("1111111111111111"),
		Name:              "load order",
		Kind:              trace.Span_SPAN_KIND_INTERNAL,
		StartTimeUnixNano: 1797689225001000000,
		EndTimeUnixNano:   1797689225002000000,
		Flags:             0x101,
	}
	// Ok, past the limit of 5 attributes: the sixth is dropped and counted.
	ok := &trace.Span{
		TraceId:                traceID,
		SpanId:                 id("3333333333333333"),
		ParentSpanId:           spanID,
		Name:                   "charge card",
		Kind:                   trace.Span_SPAN_KIND_CLIENT,
		StartTimeUnixNano:      1797689225003000000,
		EndTimeUnixNano:        1797689225004000000,
		Attributes:             []*common.KeyValue{i64("cents", 4599), i64("a", 1), i64("b", 2), i64("c", 3), i64("d", 0)},
		DroppedAttributesCount: 1,
		Status:                 &trace.Status{Code: trace.Status_STATUS_CODE_OK},
		Flags:                  0x101,
	}
	show("traces", &coltrace.ExportTraceServiceRequest{ResourceSpans: []*trace.ResourceSpans{{
		Resource:   res(),
		ScopeSpans: []*trace.ScopeSpans{{Scope: scope(), Spans: []*trace.Span{server, plain, ok}}},
	}}})

	// Log records: one in a span, one outside, one of an unknown level.
	show("logs", &collogs.ExportLogsServiceRequest{ResourceLogs: []*logs.ResourceLogs{{
		Resource: res(),
		ScopeLogs: []*logs.ScopeLogs{{Scope: scope(), LogRecords: []*logs.LogRecord{
			{
				TimeUnixNano:         1797689225123000000,
				ObservedTimeUnixNano: 1797689225123000000,
				SeverityNumber:       logs.SeverityNumber_SEVERITY_NUMBER_WARN,
				SeverityText:         "WARN",
				Body:                 &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: "card retried"}},
				Attributes:           []*common.KeyValue{str("city", "montreal"), i64("tries", 2)},
				Flags:                1,
				TraceId:              traceID,
				SpanId:               spanID,
			},
			{
				TimeUnixNano:         1797689225124000000,
				ObservedTimeUnixNano: 1797689225124000000,
				SeverityNumber:       logs.SeverityNumber_SEVERITY_NUMBER_INFO,
				SeverityText:         "INFO",
				Body:                 &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: "order shipped"}},
			},
			{
				TimeUnixNano:         1797689225125000000,
				ObservedTimeUnixNano: 1797689225125000000,
				SeverityText:         "NOTICE",
				Body:                 &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: ""}},
			},
		}}},
	}}})

	// Metrics: a sum with an exemplar, a gauge, a histogram, an
	// exponential histogram and a summary.
	start := uint64(1797689225000000000)
	now := uint64(1797689285000000000)
	montreal := []*common.KeyValue{str("city", "montreal")}
	sum := &metrics.Metric{Name: "orders", Description: "Orders taken, by city.", Data: &metrics.Metric_Sum{Sum: &metrics.Sum{
		DataPoints: []*metrics.NumberDataPoint{{
			Attributes: montreal, StartTimeUnixNano: start, TimeUnixNano: now,
			Value: &metrics.NumberDataPoint_AsDouble{AsDouble: 3},
			Exemplars: []*metrics.Exemplar{{
				TimeUnixNano: 1797689226000000000,
				Value:        &metrics.Exemplar_AsDouble{AsDouble: 1},
				SpanId:       spanID, TraceId: traceID,
			}},
		}},
		AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		IsMonotonic:            true,
	}}}
	gauge := &metrics.Metric{Name: "queue_depth", Data: &metrics.Metric_Gauge{Gauge: &metrics.Gauge{
		DataPoints: []*metrics.NumberDataPoint{{
			StartTimeUnixNano: start, TimeUnixNano: now,
			Value: &metrics.NumberDataPoint_AsDouble{AsDouble: 0},
		}},
	}}}
	s1 := 2.05
	hist := &metrics.Metric{Name: "payment_seconds", Unit: "s", Data: &metrics.Metric_Histogram{Histogram: &metrics.Histogram{
		DataPoints: []*metrics.HistogramDataPoint{{
			StartTimeUnixNano: start, TimeUnixNano: now,
			Count: 2, Sum: &s1,
			BucketCounts:   []uint64{1, 0, 1},
			ExplicitBounds: []float64{0.1, 1},
		}},
		AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
	}}}
	s2 := 3.0
	expo := &metrics.Metric{Name: "upload_bytes", Unit: "By", Data: &metrics.Metric_ExponentialHistogram{ExponentialHistogram: &metrics.ExponentialHistogram{
		DataPoints: []*metrics.ExponentialHistogramDataPoint{{
			StartTimeUnixNano: start, TimeUnixNano: now,
			Count: 2, Sum: &s2, Scale: -1, ZeroCount: 1,
			Positive:      &metrics.ExponentialHistogramDataPoint_Buckets{Offset: -2, BucketCounts: []uint64{1, 0, 1}},
			Negative:      &metrics.ExponentialHistogramDataPoint_Buckets{},
			ZeroThreshold: 0.001,
		}},
		AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
	}}}
	summary := &metrics.Metric{Name: "lookup_seconds", Unit: "s", Data: &metrics.Metric_Summary{Summary: &metrics.Summary{
		DataPoints: []*metrics.SummaryDataPoint{{
			StartTimeUnixNano: start, TimeUnixNano: now,
			Count: 1, Sum: 0.25,
			QuantileValues: []*metrics.SummaryDataPoint_ValueAtQuantile{{Quantile: 0.5, Value: 0.25}},
		}},
	}}}
	show("metrics", &colmetrics.ExportMetricsServiceRequest{ResourceMetrics: []*metrics.ResourceMetrics{{
		Resource:     res(),
		ScopeMetrics: []*metrics.ScopeMetrics{{Scope: scope(), Metrics: []*metrics.Metric{sum, gauge, hist, expo, summary}}},
	}}})
	// The same kinds, holding nothing: every field proto3 leaves out at 0
	// (an exemplar at time 0, -0.0, bounds without counts...).
	zero := 0.0
	negZero := math.Copysign(0, -1)
	empty := []*metrics.Metric{
		{Name: "hits", Data: &metrics.Metric_Sum{Sum: &metrics.Sum{
			DataPoints: []*metrics.NumberDataPoint{{
				Value:     &metrics.NumberDataPoint_AsDouble{AsDouble: negZero},
				Exemplars: []*metrics.Exemplar{{Value: &metrics.Exemplar_AsDouble{AsDouble: 0}, SpanId: spanID, TraceId: traceID}},
			}},
			AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
		}}},
		{Name: "waits", Data: &metrics.Metric_Histogram{Histogram: &metrics.Histogram{
			DataPoints:             []*metrics.HistogramDataPoint{{Sum: &zero, BucketCounts: []uint64{0}}},
			AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		}}},
		{Name: "sizes", Data: &metrics.Metric_ExponentialHistogram{ExponentialHistogram: &metrics.ExponentialHistogram{
			DataPoints: []*metrics.ExponentialHistogramDataPoint{{
				Sum:      &zero,
				Positive: &metrics.ExponentialHistogramDataPoint_Buckets{},
				Negative: &metrics.ExponentialHistogramDataPoint_Buckets{Offset: 3, BucketCounts: []uint64{0, 2}},
			}},
			AggregationTemporality: metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		}}},
		{Name: "lookups", Data: &metrics.Metric_Summary{Summary: &metrics.Summary{
			DataPoints: []*metrics.SummaryDataPoint{{
				QuantileValues: []*metrics.SummaryDataPoint_ValueAtQuantile{{Quantile: 0, Value: 0}, {Quantile: 1, Value: negZero}},
			}},
		}}},
	}
	show("metrics_zeros", &colmetrics.ExportMetricsServiceRequest{ResourceMetrics: []*metrics.ResourceMetrics{{
		Resource:     res(),
		ScopeMetrics: []*metrics.ScopeMetrics{{Scope: scope(), Metrics: empty}},
	}}})
}
