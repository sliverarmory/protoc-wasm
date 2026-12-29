// Package durationpb converts between static Duration messages and time.Duration.
package durationpb

import (
	"errors"
	"math"
	"time"
)

func New(d time.Duration) *Duration {
	return &Duration{Seconds: int64(d / time.Second), Nanos: int32(d % time.Second)}
}

// AsDuration saturates if the duration cannot fit into a time.Duration.
func (d *Duration) AsDuration() time.Duration {
	const max = time.Duration(math.MaxInt64)
	const min = time.Duration(math.MinInt64)
	sec, ns := time.Duration(d.GetSeconds()), time.Duration(d.GetNanos())
	switch {
	case sec > max/time.Second || sec == max/time.Second && ns > max%time.Second:
		return max
	case sec < min/time.Second || sec == min/time.Second && ns < min%time.Second:
		return min
	}
	return sec*time.Second + ns
}

func (d *Duration) IsValid() bool { return d.CheckValid() == nil }

func (d *Duration) CheckValid() error {
	const limit = 315_576_000_000 // 10,000 Julian years in seconds.
	switch {
	case d == nil:
		return errors.New("durationpb: nil duration")
	case d.Seconds < -limit || d.Seconds > limit:
		return errors.New("durationpb: seconds outside allowed range")
	case d.Nanos <= -1e9 || d.Nanos >= 1e9:
		return errors.New("durationpb: nanoseconds outside allowed range")
	case d.Seconds < 0 && d.Nanos > 0 || d.Seconds > 0 && d.Nanos < 0:
		return errors.New("durationpb: seconds and nanoseconds have opposite signs")
	}
	return nil
}
