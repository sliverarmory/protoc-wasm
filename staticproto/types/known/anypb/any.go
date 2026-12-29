// Package anypb packs static messages into Any and unpacks them into an
// explicitly supplied type. No global type registry is required.
package anypb

import (
	"errors"
	"strings"

	"github.com/sliverarmory/protoc-wasm/staticproto"
)

// New wraps a message with its standard type URL.
func New(m staticproto.Message) (*Any, error) {
	a := new(Any)
	if err := a.MarshalFrom(m); err != nil {
		return nil, err
	}
	return a, nil
}

// MarshalFrom replaces the type URL and payload on success.
func (a *Any) MarshalFrom(m staticproto.Message) error {
	if a == nil || m == nil {
		return errors.New("anypb: nil message")
	}
	b, err := staticproto.Marshal(m)
	if err != nil {
		return err
	}
	a.TypeUrl = "type.googleapis.com/" + m.StaticName()
	a.Value = b
	return nil
}

// MessageIs compares the final type URL segment with the full protobuf name.
func (a *Any) MessageIs(m staticproto.Message) bool {
	url := a.GetTypeUrl()
	return m != nil && url[strings.LastIndexByte(url, '/')+1:] == m.StaticName()
}

// UnmarshalTo checks the embedded type before decoding into dst.
func (a *Any) UnmarshalTo(dst staticproto.Message) error {
	if !a.MessageIs(dst) {
		return errors.New("anypb: mismatched message type")
	}
	return staticproto.Unmarshal(a.Value, dst)
}
