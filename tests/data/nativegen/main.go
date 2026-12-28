// Prints native histograms as Go's client builds them, for observe's tests:
// one line per case, "name|factor|zero|max_buckets|max_zero|values|want".
// Floats are written as their bits (signed, as a BinX Int holds them), so
// nothing is lost to formatting.
//
// To make testdata/native-vectors.txt again:
//
//	cd testdata/nativegen && go run . > ../native-vectors.txt
package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

type c struct {
	name    string
	factor  float64
	zero    float64 // 0: no zero bucket (Go's NativeHistogramZeroThresholdZero)
	max     uint32
	maxZero float64
	values  []float64
}

func spans(ss []*dto.BucketSpan) string {
	var out []string
	for _, s := range ss {
		out = append(out, fmt.Sprintf("%d:%d", s.GetOffset(), s.GetLength()))
	}
	return strings.Join(out, ",")
}

func ints(ds []int64) string {
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprint(d))
	}
	return strings.Join(out, ",")
}

func main() {
	big := math.MaxFloat64
	cases := []c{
		{"schema3", 1.1, 2.938735877055719e-39, 0, 0, []float64{0, 0.001, 1, 1.5, 2, 3.14, 100, -2, -0.5, 1e-40, 1e300, 1.0905077326652577}},
		{"schema0", 2, 2.938735877055719e-39, 0, 0, []float64{0.5, 1, 2, 3, 4, 1000, 0.75}},
		{"schema_minus1", 4, 2.938735877055719e-39, 0, 0, []float64{0.5, 1, 2, 3, 4, 5, 16, 17, 1000, -3}},
		{"schema_minus2", 16, 2.938735877055719e-39, 0, 0, []float64{1, 2, 15, 16, 17, 300}},
		{"schema_minus4", 70000, 2.938735877055719e-39, 0, 0, []float64{1, 2, 65536, 65537, 1e10}},
		{"schema8", 1.0001, 2.938735877055719e-39, 0, 0, []float64{1, 1.001, 1.5, 1.9999, 2.5, 0.3}},
		{"schema5", 1.03, 2.938735877055719e-39, 0, 0, []float64{0.01, 0.02, 0.5, 0.7, 10, 11, 12}},
		{"gaps", 2, 2.938735877055719e-39, 0, 0, []float64{1, 4, 8, 64, 128, 1024, 2048, 4096}},
		{"halved", 1.1, 2.938735877055719e-39, 4, 0, []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 20, 40, 80, 160}},
		{"halved_to_the_end", 1.1, 2.938735877055719e-39, 2, 0, []float64{1e-30, 1, 1e30, 1e-200, 1e200}},
		{"widened", 2, 2.938735877055719e-39, 3, 2, []float64{0.25, 0.5, 1, 2, 4, 8}},
		{"widen_too_far", 2, 2.938735877055719e-39, 2, 0.6, []float64{1, 2, 4, 8}},
		{"no_zero_bucket_nan", 1.1, 0, 0, 0, []float64{math.NaN()}},
		{"nan", 1.1, 2.938735877055719e-39, 0, 0, []float64{1, math.NaN()}},
		{"no_zero_bucket", 1.1, 0, 0, 0, []float64{0, 5e-324, 1e-310, 2.2250738585072014e-308}},
		{"infinities", 1.1, 2.938735877055719e-39, 0, 0, []float64{math.Inf(1), math.Inf(-1), big, -big}},
	}
	for _, k := range cases {
		zt := k.zero
		if zt == 0 {
			zt = prometheus.NativeHistogramZeroThresholdZero
		}
		h := prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:                            "x",
			Help:                            "x",
			NativeHistogramBucketFactor:     k.factor,
			NativeHistogramZeroThreshold:    zt,
			NativeHistogramMaxBucketNumber:  k.max,
			NativeHistogramMaxZeroThreshold: k.maxZero,
		})
		for _, v := range k.values {
			h.Observe(v)
		}
		var m dto.Metric
		if err := h.Write(&m); err != nil {
			panic(err)
		}
		hi := m.GetHistogram()
		var vs []string
		for _, v := range k.values {
			vs = append(vs, fmt.Sprint(int64bits(v)))
		}
		want := fmt.Sprintf("schema=%d zt=%d zc=%d pos=%s pd=%s neg=%s nd=%s count=%d sum=%d",
			hi.GetSchema(), int64bits(hi.GetZeroThreshold()), hi.GetZeroCount(),
			spans(hi.GetPositiveSpan()), ints(hi.GetPositiveDelta()),
			spans(hi.GetNegativeSpan()), ints(hi.GetNegativeDelta()),
			hi.GetSampleCount(), int64bits(hi.GetSampleSum()))
		fmt.Printf("%s|%d|%d|%d|%d|%s|%s\n", k.name, int64bits(k.factor), int64bits(k.zero),
			k.max, int64bits(k.maxZero), strings.Join(vs, ","), want)
	}
}

// A float's bits as a signed number, as BinX's Int holds them.
func int64bits(x float64) int64 {
	return int64(math.Float64bits(x))
}
