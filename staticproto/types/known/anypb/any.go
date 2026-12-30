// Package anypb packs static messages using caller-supplied type URLs.
package anypb

import (
	"errors"
	"strings"

	"github.com/sliverarmory/protoc-wasm/staticproto"
)

// New packs m with the application-provided type URL. The caller owns
// the mapping between a concrete Go type and its URL.
func New(typeURL string, m staticproto.Message) (*Any, error) {
	a := new(Any)
	if err := a.MarshalFrom(typeURL, m); err != nil {
		return nil, err
	}
	return a, nil
}

// MarshalFrom replaces the URL and payload after successfully encoding m.
func (a *Any) MarshalFrom(typeURL string, m staticproto.Message) error {
	if a == nil || m == nil {
		return staticproto.ErrNil
	}
	if name(typeURL) == "" || !strings.Contains(typeURL, "/") {
		return errors.New("anypb: invalid type URL")
	}
	b, err := staticproto.Marshal(m)
	if err != nil {
		return err
	}
	a.TypeUrl, a.Value = typeURL, b
	return nil
}

func name(url string) string { return url[strings.LastIndexByte(url, '/')+1:] }

// MessageName reads the type name from the wire, without a registry.
func (a *Any) MessageName() string { return name(a.GetTypeUrl()) }

// MessageIs compares the last segment of a URL or an explicit full name.
func (a *Any) MessageIs(expected string) bool {
	return a.MessageName() != "" && a.MessageName() == name(expected)
}

// UnmarshalTo checks the wire type against the caller's expectation.
// Static messages carry no names, so the caller must select the matching dst.
func (a *Any) UnmarshalTo(expected string, dst staticproto.Message) error {
	if !a.MessageIs(expected) {
		return errors.New("anypb: mismatched message type")
	}
	return staticproto.Unmarshal(a.Value, dst)
}
