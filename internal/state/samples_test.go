package state

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// samplesAt returns samples at the given offsets from testTime, with the given values.
func samplesAt(offsets []time.Duration, values []float64) Samples {
	var samples Samples
	for i, offset := range offsets {
		samples = samples.append(testTime.Add(offset), values[i], Retention)
	}
	return samples
}

func ms(values ...int) []time.Duration {
	result := make([]time.Duration, len(values))
	for i, value := range values {
		result[i] = time.Duration(value) * time.Millisecond
	}
	return result
}

// format formats buckets with NaN as "_", for comparisons.
func format(buckets []float64) string {
	result := ""
	for i, bucket := range buckets {
		if i > 0 {
			result += " "
		}
		if math.IsNaN(bucket) {
			result += "_"
		} else {
			result += fmt.Sprint(bucket)
		}
	}
	return result
}

func TestSamples_Buckets(t *testing.T) {
	// testTime is a multiple of every zoom, so the buckets start at testTime + k * width
	tests := []struct {
		name     string
		offsets  []time.Duration
		values   []float64
		width    time.Duration
		n        int
		expected string
	}{
		{"one sample per bucket", ms(0, 200, 400), []float64{1, 2, 3}, 200 * time.Millisecond, 3, "1 2 3"},
		{"means", ms(0, 100, 200, 300, 400), []float64{1, 3, 5, 7, 9}, 200 * time.Millisecond, 3, "2 6 9"},
		{"the newest sample is in the last bucket", ms(0, 499), []float64{1, 3}, 500 * time.Millisecond, 2, "_ 2"},
		{"buckets before the first sample are gaps", ms(1000), []float64{4}, time.Second, 3, "_ _ 4"},
		{"a long pause is a gap", ms(0, 5000), []float64{1, 2}, time.Second, 6, "1 _ _ _ _ 2"},
		{"a short pause holds the line", ms(0, 1000), []float64{1, 2}, 200 * time.Millisecond, 6, "1 1 1 1 1 2"},
		// jitter around a bucket boundary: one bucket gets two samples, the next none
		{"jitter holds the line", ms(0, 199, 401, 600), []float64{1, 2, 3, 4}, 200 * time.Millisecond, 4, "1.5 2 3 4"},
		{"the gap threshold grows with the width", ms(0, 3000), []float64{1, 2}, 2 * time.Second, 3, "_ 1 2"},
		{"no samples", nil, nil, time.Second, 2, "_ _"},
		{"older samples than the window are ignored", ms(0, 1000, 2000), []float64{100, 1, 2}, time.Second, 2, "1 2"},
		// a missing value (null in the API) is a gap, not 0
		{"a missing value is a gap", ms(0, 200, 400), []float64{1, math.NaN(), 3}, 200 * time.Millisecond, 3, "1 _ 3"},
		{"missing values don't count for the mean", ms(0, 100, 200), []float64{1, math.NaN(), 5}, 200 * time.Millisecond, 2, "1 5"},
		{"the line isn't held over a missing value", ms(0, 200, 1000), []float64{1, math.NaN(), 2}, 200 * time.Millisecond, 6, "1 _ _ _ _ 2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			samples := samplesAt(test.offsets, test.values)
			if actual := format(samples.Buckets(test.width, test.n)); actual != test.expected {
				t.Errorf("expected %q, got %q", test.expected, actual)
			}
		})
	}

	if buckets := samplesAt(ms(0), []float64{1}).Buckets(time.Second, 0); len(buckets) != 0 {
		t.Errorf("expected no buckets for n = 0, got %v", buckets)
	}
}

// The bucket boundaries are multiples of the width: new samples in the newest bucket don't move the buckets, and a
// sample in a new bucket moves them by exactly one, so the graph doesn't jitter between redraws.
func TestSamples_BucketsAreAligned(t *testing.T) {
	width := time.Second
	var samples Samples
	cycle := 200 * time.Millisecond
	// start in the middle of a bucket
	at := testTime.Add(300 * time.Millisecond)
	for i := range 50 {
		samples = samples.append(at.Add(time.Duration(i)*cycle), float64(i), Retention)
	}
	before := samples.Buckets(width, 5)

	// 50 samples from 0.3s to 10.1s: the newest bucket [10s, 11s) has one sample (10.1s), the others five
	if format(before) != "31 36 41 46 49" {
		t.Fatalf("unexpected buckets %q", format(before))
	}

	samples = samples.append(at.Add(50*cycle), 50, Retention) // 10.3s, the same bucket
	if after := samples.Buckets(width, 5); format(after[:4]) != format(before[:4]) || after[4] != 49.5 {
		t.Errorf("expected only the newest bucket to change, got %q after %q", format(after), format(before))
	}

	for i := 51; i < 55; i++ { // up to 11.1s, the next bucket
		samples = samples.append(at.Add(time.Duration(i)*cycle), float64(i), Retention)
	}
	if after := samples.Buckets(width, 5); format(after[:4]) != format(before[1:4])+" 51" || after[4] != 54 {
		t.Errorf("expected the buckets to move by one, got %q after %q", format(after), format(before))
	}
}

func TestSamples_AppendAndTail(t *testing.T) {
	samples := samplesAt(ms(0, 100, 100, 50, 200), []float64{1, 2, 3, 4, 5})
	if format(samples.Values) != "1 2 5" {
		t.Errorf("expected samples that are not newer to be dropped, got %v", samples.Values)
	}
	if tail := samples.Tail(2); format(tail.Values) != "2 5" || !tail.Times[0].Equal(testTime.Add(100*time.Millisecond)) {
		t.Errorf("unexpected tail %v", tail)
	}
	if tail := samples.Tail(10); tail.Len() != 3 {
		t.Errorf("expected all samples, got %v", tail)
	}
	if value, ok := samples.Last(); !ok || value != 5 {
		t.Errorf("expected the last value 5, got %v", value)
	}
	if _, ok := (Samples{}).Last(); ok {
		t.Errorf("expected no last value of empty samples")
	}
}

func TestSamples_AppendKeepsTheRetention(t *testing.T) {
	var samples Samples
	for i := range 10 {
		samples = samples.append(testTime.Add(time.Duration(i)*time.Second), float64(i), 3*time.Second)
	}
	if format(samples.Values) != "6 7 8 9" {
		t.Errorf("expected the samples of the last 3s, got %v", samples.Values)
	}
}

// Samples handed out stay unchanged when the store appends to its own (it may write into the same array, beyond
// their length) or merges.
func TestSamples_HandedOutSamplesStayUnchanged(t *testing.T) {
	store := samplesAt(ms(0, 100, 200), []float64{1, 2, 3})
	handedOut := store
	store = store.append(testTime.Add(300*time.Millisecond), 4, Retention)
	store = store.merge(samplesAt(ms(-100), []float64{0}), testTime, Retention)
	store = store.append(testTime.Add(400*time.Millisecond), 5, Retention)
	if format(handedOut.Values) != "1 2 3" || format(store.Values) != "0 1 2 3 4 5" {
		t.Errorf("unexpected samples %v, %v", handedOut.Values, store.Values)
	}
}

func TestSamples_Merge(t *testing.T) {
	tests := []struct {
		name     string
		existing []time.Duration
		older    []time.Duration
		before   time.Duration
		expected string
	}{
		{"prepends", ms(1000), ms(0, 500), 1000 * time.Millisecond, "0 500 1000"},
		{"skips the samples at or after the first live one", ms(1000, 1500), ms(0, 1000, 1200, 2000), 1000 * time.Millisecond, "0 1000 1500"},
		{"fills a gap without duplicating", ms(0, 100, 900, 1000), ms(0, 100, 200, 300, 900), 900 * time.Millisecond, "0 100 200 300 900 1000"},
		{"into empty samples", nil, ms(0, 100), time.Second, "0 100"},
		{"nothing to merge", ms(0), nil, time.Second, "0"},
		{"drops unsorted and repeated older samples", ms(1000), ms(0, 300, 200, 300, 400), time.Second, "0 300 400 1000"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// the values tell where a sample is from: 1 the store, 2 older
			existing := samplesAt(test.existing, constant(len(test.existing), 1))
			older := Samples{Values: constant(len(test.older), 2)}
			for _, offset := range test.older {
				older.Times = append(older.Times, testTime.Add(offset))
			}
			merged := existing.merge(older, testTime.Add(test.before), Retention)

			actual := ""
			for i, sampleTime := range merged.Times {
				if i > 0 {
					actual += " "
				}
				actual += fmt.Sprint(sampleTime.Sub(testTime).Milliseconds())
			}
			if actual != test.expected {
				t.Errorf("expected the times %q, got %q", test.expected, actual)
			}
			// the samples the store had are kept
			for i, sampleTime := range existing.Times {
				for j := range merged.Times {
					if merged.Times[j].Equal(sampleTime) && merged.Values[j] != existing.Values[i] {
						t.Errorf("expected the sample at %v of the store to be kept", sampleTime)
					}
				}
			}
		})
	}
}

func constant(n int, value float64) []float64 {
	result := make([]float64, n)
	for i := range result {
		result[i] = value
	}
	return result
}

// Buckets reads only the samples in the window, found with a binary search; a full store of 4500 samples is cheap.
func BenchmarkSamples_Buckets(b *testing.B) {
	var samples Samples
	for i := range 4500 {
		samples = samples.append(testTime.Add(time.Duration(i)*200*time.Millisecond), float64(i), Retention)
	}
	for b.Loop() {
		_ = samples.Buckets(time.Second, 200)
	}
}
