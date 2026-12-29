// Package structpb converts JSON-like Go values into static protobuf messages.
package structpb

import (
	"encoding/base64"
	"errors"
	"math"
	"unicode/utf8"
)

func NewStruct(fields map[string]any) (*Struct, error) {
	s := &Struct{Fields: make(map[string]*Value, len(fields))}
	for key, item := range fields {
		if !utf8.ValidString(key) {
			return nil, errors.New("structpb: invalid UTF-8 field name")
		}
		v, err := NewValue(item)
		if err != nil {
			return nil, err
		}
		s.Fields[key] = v
	}
	return s, nil
}

func NewList(items []any) (*ListValue, error) {
	l := &ListValue{Values: make([]*Value, len(items))}
	for i, item := range items {
		v, err := NewValue(item)
		if err != nil {
			return nil, err
		}
		l.Values[i] = v
	}
	return l, nil
}

// NewValue accepts nil, booleans, numbers, strings, byte slices, map[string]any
// and []any. Numbers use float64 precision and bytes become base64 strings.
func NewValue(v any) (*Value, error) {
	switch x := v.(type) {
	case nil:
		return NewNullValue(), nil
	case bool:
		return NewBoolValue(x), nil
	case int:
		return NewNumberValue(float64(x)), nil
	case int8:
		return NewNumberValue(float64(x)), nil
	case int16:
		return NewNumberValue(float64(x)), nil
	case int32:
		return NewNumberValue(float64(x)), nil
	case int64:
		return NewNumberValue(float64(x)), nil
	case uint:
		return NewNumberValue(float64(x)), nil
	case uint8:
		return NewNumberValue(float64(x)), nil
	case uint16:
		return NewNumberValue(float64(x)), nil
	case uint32:
		return NewNumberValue(float64(x)), nil
	case uint64:
		return NewNumberValue(float64(x)), nil
	case float32:
		return NewNumberValue(float64(x)), nil
	case float64:
		return NewNumberValue(x), nil
	case string:
		if !utf8.ValidString(x) {
			return nil, errors.New("structpb: invalid UTF-8 string")
		}
		return NewStringValue(x), nil
	case []byte:
		return NewStringValue(base64.StdEncoding.EncodeToString(x)), nil
	case map[string]any:
		s, err := NewStruct(x)
		if err != nil {
			return nil, err
		}
		return NewStructValue(s), nil
	case []any:
		l, err := NewList(x)
		if err != nil {
			return nil, err
		}
		return NewListValue(l), nil
	default:
		return nil, errors.New("structpb: unsupported Go value")
	}
}

func NewNullValue() *Value {
	return &Value{Kind: &Value_NullValue{NullValue: NullValue_NULL_VALUE}}
}

func NewBoolValue(v bool) *Value {
	return &Value{Kind: &Value_BoolValue{BoolValue: v}}
}

func NewNumberValue(v float64) *Value {
	return &Value{Kind: &Value_NumberValue{NumberValue: v}}
}

func NewStringValue(v string) *Value {
	return &Value{Kind: &Value_StringValue{StringValue: v}}
}

func NewStructValue(v *Struct) *Value {
	return &Value{Kind: &Value_StructValue{StructValue: v}}
}

func NewListValue(v *ListValue) *Value {
	return &Value{Kind: &Value_ListValue{ListValue: v}}
}

func (s *Struct) AsMap() map[string]any {
	fields := s.GetFields()
	values := make(map[string]any, len(fields))
	for k, v := range fields {
		values[k] = v.AsInterface()
	}
	return values
}

func (l *ListValue) AsSlice() []any {
	items := l.GetValues()
	values := make([]any, len(items))
	for i, v := range items {
		values[i] = v.AsInterface()
	}
	return values
}

// AsInterface returns JSON-compatible values, including strings for non-finite numbers.
func (v *Value) AsInterface() any {
	switch {
	case v.HasBoolValue():
		return v.GetBoolValue()
	case v.HasNumberValue():
		switch n := v.GetNumberValue(); {
		case math.IsNaN(n):
			return "NaN"
		case math.IsInf(n, 1):
			return "Infinity"
		case math.IsInf(n, -1):
			return "-Infinity"
		default:
			return n
		}
	case v.HasStringValue():
		return v.GetStringValue()
	case v.HasStructValue():
		return v.GetStructValue().AsMap()
	case v.HasListValue():
		return v.GetListValue().AsSlice()
	default:
		return nil
	}
}
