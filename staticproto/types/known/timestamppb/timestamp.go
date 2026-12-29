// Package timestamppb converts between static Timestamp messages and time.Time.
package timestamppb

import (
	"errors"
	"time"
)

func Now() *Timestamp { return New(time.Now()) }

func New(t time.Time) *Timestamp {
	return &Timestamp{Seconds: t.Unix(), Nanos: int32(t.Nanosecond())}
}

func (t *Timestamp) AsTime() time.Time {
	return time.Unix(t.GetSeconds(), int64(t.GetNanos())).UTC()
}

func (t *Timestamp) IsValid() bool { return t.CheckValid() == nil }

func (t *Timestamp) CheckValid() error {
	switch {
	case t == nil:
		return errors.New("timestamppb: nil timestamp")
	case t.Seconds < -62_135_596_800 || t.Seconds > 253_402_300_799:
		return errors.New("timestamppb: timestamp outside years 1 through 9999")
	case t.Nanos < 0 || t.Nanos >= 1e9:
		return errors.New("timestamppb: nanoseconds outside allowed range")
	}
	return nil
}
