package consumer

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"example.org/regressions/static/ext"
	"example.org/regressions/static/options"
	upext "example.org/regressions/upstream/ext"
	up "example.org/regressions/upstream/options"
	"github.com/sliverarmory/protoc-wasm/staticproto"
	"google.golang.org/protobuf/proto"
)

// Construct inputs once on the upstream side. Mixed key types and tag order
// exercise the wire format independently of how Go iterates over each map.
func fixtureNode(t *testing.T) *up.Node {
	t.Helper()
	n := &up.Node{
		Revision: proto.Int32(0),
		Samples:  []int64{0, -1, 42, math.MinInt64},
		Flags:    map[bool]string{true: "yes", false: "no"},
		Unsigned: map[uint64]string{math.MaxUint64: "last", 2: "two", 0: "zero"},
		Signed:   map[int32][]byte{8: []byte("eight"), -10: []byte("negative"), 0: nil},
		Children: map[string]*up.Node{
			"z": {Label: "last"},
			"a": {Signed: map[int32][]byte{99: []byte("high"), -7: []byte("low")}},
			"":  {},
		},
		Body: &up.Node_Detail{Detail: &up.Node{
			Flags: map[bool]string{true: "nested", false: "first"},
			Label: "keep",
		}},
		Next:    &up.Node{Label: "child"},
		History: []*up.Node{{Label: "old"}},
		Pieces:  [][]byte{[]byte("fragment")},
		Score:   math.NaN(),
	}
	extra := upstreamBytes(t, &up.Future{Tail: []byte("future")})
	for _, m := range []*up.Node{n, n.Next, n.Children["a"], n.GetDetail()} {
		m.ProtoReflect().SetUnknown(bytes.Clone(extra))
	}
	return n
}

func staticNode(t *testing.T, n *up.Node) *options.Node {
	t.Helper()
	got := new(options.Node)
	if err := staticproto.Unmarshal(upstreamBytes(t, n), got); err != nil {
		t.Fatal(err)
	}
	return got
}

func compareDeterministic(t *testing.T, ref proto.Message, got staticproto.Message) {
	t.Helper()
	want, err := proto.MarshalOptions{Deterministic: true}.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	opts := staticproto.MarshalOptions{Deterministic: true}
	b, err := opts.Marshal(got)
	if err != nil || !bytes.Equal(b, want) {
		t.Fatalf("deterministic marshal: %v\nupstream %x\nstatic   %x", err, want, b)
	}
	if n := opts.Size(got); n != len(want) {
		t.Fatalf("deterministic size %d, want %d", n, len(want))
	}
}

func TestDeterministic(t *testing.T) {
	n := fixtureNode(t)
	got := staticNode(t, n)
	// A plain map iteration may accidentally produce sorted keys once.
	for range 10 {
		compareDeterministic(t, n, got)
	}
}

func TestCloneEqualAndReset(t *testing.T) {
	ref := fixtureNode(t)
	got := staticNode(t, ref)
	a, b := proto.CloneOf(ref), staticproto.CloneOf(got)
	original, cloned := proto.Clone(ref), staticproto.Clone(got)
	if !proto.Equal(a, original) || !staticproto.Equal(b, cloned) {
		t.Fatal("clone differs from original")
	}
	// Explicit zero and absent must compare unequal even with equal getters.
	a.Revision, b.Revision = nil, nil
	if proto.Equal(a, ref) != staticproto.Equal(b, got) {
		t.Fatal("Equal ignored optional presence")
	}
	// Mutating the source must leave both forms of the clone independent.
	got.Children["a"].Signed[-7][0]++
	got.Pieces[0][0]++
	got.Samples[0]++
	got.History[0].Label = "edited"
	got.Next.Label = "edited"
	got.GetDetail().Flags[true] = "edited"
	*got.Revision = 7
	raw := got.ProtoUnknown()
	raw[len(raw)-1]++
	compareDeterministic(t, a, b)
	compareDeterministic(t, original, cloned)
	proto.Reset(ref)
	staticproto.Reset(got)
	compareDeterministic(t, ref, got)
}

func TestMergeAndDiscardUnknown(t *testing.T) {
	patch := &up.Node{
		Children: map[string]*up.Node{"a": {Label: "replacement"}},
		Samples:  []int64{-3, 2},
		Next:     &up.Node{Revision: proto.Int32(4)},
		Body:     &up.Node_Detail{Detail: &up.Node{Samples: []int64{7}}},
	}
	extra := upstreamBytes(t, &up.Future{Version: 23})
	for _, m := range []*up.Node{patch, patch.Next, patch.GetDetail(), patch.Children["a"]} {
		m.ProtoReflect().SetUnknown(extra)
	}
	wire := upstreamBytes(t, patch)
	for _, merge := range []bool{false, true} {
		for _, discard := range []bool{false, true} {
			t.Run(fmt.Sprintf("merge=%t/discard=%t", merge, discard), func(t *testing.T) {
				ref := fixtureNode(t)
				got := staticNode(t, ref)
				u := proto.UnmarshalOptions{Merge: merge, DiscardUnknown: discard}
				s := staticproto.UnmarshalOptions{Merge: merge, DiscardUnknown: discard}
				if err := u.Unmarshal(wire, ref); err != nil {
					t.Fatal(err)
				}
				if err := s.Unmarshal(wire, got); err != nil {
					t.Fatal(err)
				}
				compareDeterministic(t, ref, got)
			})
		}
	}
	ref := fixtureNode(t)
	got, src := staticNode(t, ref), staticNode(t, patch)
	proto.Merge(ref, patch)
	staticproto.Merge(got, src)
	src.Children["a"].Label = "changed"
	src.GetDetail().Samples[0]++
	*src.Next.Revision = 0
	compareDeterministic(t, ref, got)
}

func TestRecursionLimit(t *testing.T) {
	chain := &up.Node{Next: &up.Node{Next: &up.Node{Label: "leaf"}}}
	wire := upstreamBytes(t, chain)
	for _, depth := range []int{0, 1, 2, 3, 4} {
		ref, got := new(up.Node), new(options.Node)
		u := proto.UnmarshalOptions{RecursionLimit: depth}.Unmarshal(wire, ref)
		s := staticproto.UnmarshalOptions{RecursionLimit: depth}.Unmarshal(wire, got)
		if (u == nil) != (s == nil) {
			t.Errorf("recursion limit %d: upstream %v, static %v", depth, u, s)
		} else if u == nil {
			compareDeterministic(t, ref, got)
		}
	}
}

func TestPartialRequired(t *testing.T) {
	partial := &upext.Pair{Id: proto.Uint32(7)}
	container := new(upext.Container)
	proto.SetExtension(container, upext.E_Detail, partial)
	for _, tc := range []struct {
		name string
		ref  proto.Message
		got  staticproto.Message
	}{
		{"direct", partial, new(ext.Pair)},
		{"extension", container, new(ext.Container)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allow := proto.MarshalOptions{AllowPartial: true, Deterministic: true}
			wire, err := allow.Marshal(tc.ref)
			if err != nil {
				t.Fatal(err)
			}
			decoded := proto.Clone(tc.ref)
			for _, permit := range []bool{false, true} {
				u := proto.UnmarshalOptions{AllowPartial: permit}.Unmarshal(wire, decoded)
				s := staticproto.UnmarshalOptions{AllowPartial: permit}.Unmarshal(wire, tc.got)
				if (u == nil) != permit || (s == nil) != permit {
					t.Fatalf("unmarshal AllowPartial=%t: upstream %v, static %v", permit, u, s)
				}
			}
			if proto.CheckInitialized(decoded) == nil || staticproto.CheckInitialized(tc.got) == nil {
				t.Fatal("expected missing required field")
			}
			_, upErr := proto.Marshal(decoded)
			_, staticErr := staticproto.Marshal(tc.got)
			if upErr == nil || staticErr == nil {
				t.Fatalf("marshal missing required field: upstream %v, static %v", upErr, staticErr)
			}
			opts := staticproto.MarshalOptions{AllowPartial: true, Deterministic: true}
			b, err := opts.Marshal(staticproto.Clone(tc.got))
			if err != nil || !bytes.Equal(b, wire) {
				t.Fatalf("partial clone: upstream %x, static %x: %v", wire, b, err)
			}
		})
	}
}

func TestDiscardUnknownPreservesExtension(t *testing.T) {
	src := new(upext.Container)
	proto.SetExtension(src, upext.E_Detail, &upext.Pair{Id: proto.Uint32(9), Name: proto.String("kept")})
	src.ProtoReflect().SetUnknown(upstreamBytes(t, &up.Future{Version: 4}))
	wire := upstreamBytes(t, src)
	ref, got := new(upext.Container), new(ext.Container)
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(wire, ref); err != nil {
		t.Fatal(err)
	}
	if err := (staticproto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(wire, got); err != nil {
		t.Fatal(err)
	}
	if err := staticproto.CheckInitialized(got); err != nil {
		t.Fatal(err)
	}
	compareDeterministic(t, ref, got)
}
