// Package wrapperspb provides static protobuf scalar wrappers.
package wrapperspb

func Double(v float64) *DoubleValue { return &DoubleValue{Value: v} }
func Float(v float32) *FloatValue   { return &FloatValue{Value: v} }
func Int64(v int64) *Int64Value     { return &Int64Value{Value: v} }
func UInt64(v uint64) *UInt64Value  { return &UInt64Value{Value: v} }
func Int32(v int32) *Int32Value     { return &Int32Value{Value: v} }
func UInt32(v uint32) *UInt32Value  { return &UInt32Value{Value: v} }
func Bool(v bool) *BoolValue        { return &BoolValue{Value: v} }
func String(v string) *StringValue  { return &StringValue{Value: v} }
func Bytes(v []byte) *BytesValue    { return &BytesValue{Value: v} }
