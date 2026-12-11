package state

import (
	"math"
	"sort"
	"time"
)

// Retention is how long the store keeps the samples of a series. It matches the history the fan2go daemon keeps
// (see apiv1.History), so a new client can fill its graphs completely: 4500 samples at the default control cycle of
// 200ms.
const Retention = 15 * time.Minute

// MinHoldGap is the time between two samples up to which Buckets draws an empty bucket between them with the value of
// the sample before it (holds the line) instead of a gap. With the push API, samples are one control cycle apart; a
// bucket can still be empty when the cycles jitter around a bucket boundary. Longer pauses (the daemon records only
// while a client is connected, the connection was lost) are shown as gaps. When polling, the store holds the line
// over two poll intervals as well (see Store.SetPollInterval).
const MinHoldGap = 2 * time.Second

// Samples is a time series: the values of one series of an item (e.g. the RPM of a fan) with the times they were
// recorded at, oldest first, the times strictly increasing. A value the item didn't have at that time (null in the
// push API, e.g. the RPM of a fan without RPM sensor, or a gap in the history) is NaN.
//
// A Samples returned by the store is never changed afterwards: the store only appends beyond its length (which the
// returned slices don't see) or replaces the slices, so the UI can keep and read it without a lock and without
// copying. Never append to a Samples you got from the store.
type Samples struct {
	Times  []time.Time
	Values []float64

	// holdGap is the longest time between two samples that Buckets holds the line over, if longer than MinHoldGap
	// (set by the store from its poll interval).
	holdGap time.Duration
}

// Len returns the number of samples.
func (s Samples) Len() int {
	return len(s.Times)
}

// Last returns the newest value (NaN if it is missing), ok is false if there is none.
func (s Samples) Last() (value float64, ok bool) {
	if len(s.Values) == 0 {
		return math.NaN(), false
	}
	return s.Values[len(s.Values)-1], true
}

// Tail returns the newest n samples (all if there are fewer).
func (s Samples) Tail(n int) Samples {
	if n < 0 {
		n = 0
	}
	if n >= len(s.Times) {
		return s
	}
	s.Times, s.Values = s.Times[len(s.Times)-n:], s.Values[len(s.Values)-n:]
	return s
}

// append returns the samples with one sample appended, and without the samples that are older than retention before
// it. A sample that is not newer than the newest one is dropped, so the times stay strictly increasing.
func (s Samples) append(t time.Time, value float64, retention time.Duration) Samples {
	if n := len(s.Times); n > 0 && !t.After(s.Times[n-1]) {
		return s
	}
	// append writes beyond the length of every Samples handed out before, or copies to a new array.
	s.Times = append(s.Times, t)
	s.Values = append(s.Values, value)
	return s.trim(t.Add(-retention))
}

// trim drops the samples before cutoff. The slices are resliced, not changed.
func (s Samples) trim(cutoff time.Time) Samples {
	first := sort.Search(len(s.Times), func(i int) bool { return !s.Times[i].Before(cutoff) })
	if first == 0 {
		return s
	}
	s.Times, s.Values = s.Times[first:], s.Values[first:]
	return s
}

// merge returns the samples merged with older ones, e.g. from the history of the daemon: the samples of older at or
// after before are dropped (the store already has them live), and those at the time of a sample the store already
// has (the same control cycle seen in an earlier connection). older must be sorted by time. The result is in new
// slices, so samples handed out before stay unchanged.
func (s Samples) merge(older Samples, before time.Time, retention time.Duration) Samples {
	end := sort.Search(len(older.Times), func(i int) bool { return !older.Times[i].Before(before) })
	if end == 0 {
		return s
	}
	result := Samples{
		Times:  make([]time.Time, 0, len(s.Times)+end),
		Values: make([]float64, 0, len(s.Times)+end),
	}
	i, j := 0, 0
	for i < len(s.Times) || j < end {
		switch {
		case j == end || (i < len(s.Times) && s.Times[i].Before(older.Times[j])):
			result = result.appendUnchecked(s.Times[i], s.Values[i])
			i++
		case i < len(s.Times) && s.Times[i].Equal(older.Times[j]):
			// the same cycle: keep the sample the store has
			result = result.appendUnchecked(s.Times[i], s.Values[i])
			i++
			j++
		default:
			// older samples that aren't sorted or repeat a time are dropped
			if n := len(result.Times); n == 0 || older.Times[j].After(result.Times[n-1]) {
				result = result.appendUnchecked(older.Times[j], older.Values[j])
			}
			j++
		}
	}
	if len(result.Times) == 0 {
		return result
	}
	return result.trim(result.Times[len(result.Times)-1].Add(-retention))
}

func (s Samples) appendUnchecked(t time.Time, value float64) Samples {
	s.Times = append(s.Times, t)
	s.Values = append(s.Values, value)
	return s
}

// Buckets returns the mean of the samples in each of n buckets of the given width, oldest first. The last bucket is
// the one with the newest sample, so the buckets cover the last n * width up to the newest sample.
//
// The bucket boundaries are multiples of width (since the Unix epoch): a sample stays in the same bucket while new
// samples arrive, so a graph of the buckets doesn't jitter between redraws, it moves by whole buckets.
//
// A bucket without samples is NaN (a gap) if the samples before and after it are more than max(2 * width,
// MinHoldGap, two poll intervals of the store) apart, else it holds the value of the sample before it. Buckets before
// the first sample are NaN. Missing values (NaN samples) don't count for the mean: a bucket with only missing values
// is a gap, and so are the empty buckets after one.
//
// It finds the first bucket with a binary search and reads each sample in the buckets once.
func (s Samples) Buckets(width time.Duration, n int) []float64 {
	if n <= 0 {
		return nil
	}
	result := make([]float64, n)
	if width <= 0 || len(s.Times) == 0 {
		for b := range result {
			result[b] = math.NaN()
		}
		return result
	}

	w := int64(width)
	newest := s.Times[len(s.Times)-1].UnixNano()
	end := floorDiv(newest, w)*w + w
	start := end - int64(n)*w
	maxGap := max(2*width, MinHoldGap, s.holdGap)

	i := sort.Search(len(s.Times), func(i int) bool { return s.Times[i].UnixNano() >= start })
	bucketEnd := start
	for b := range result {
		bucketEnd += w
		sum := 0.0
		count := 0
		missing := false
		for ; i < len(s.Times) && s.Times[i].UnixNano() < bucketEnd; i++ {
			if math.IsNaN(s.Values[i]) {
				missing = true
				continue
			}
			sum += s.Values[i]
			count++
		}
		switch {
		case count > 0:
			result[b] = sum / float64(count)
		case missing:
			result[b] = math.NaN()
		case i > 0 && i < len(s.Times) && s.Times[i].Sub(s.Times[i-1]) <= maxGap:
			result[b] = s.Values[i-1]
		default:
			result[b] = math.NaN()
		}
	}
	return result
}

// floorDiv divides, rounding towards negative infinity.
func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}
