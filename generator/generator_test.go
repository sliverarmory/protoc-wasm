package generator

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func request(t *testing.T, params string) []byte {
	t.Helper()
	const path = "schema/example.proto"
	b, err := proto.Marshal(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{path},
		Parameter:      proto.String(params),
		ProtoFile: []*descriptorpb.FileDescriptorProto{{
			Name:        proto.String(path),
			Syntax:      proto.String("proto3"),
			Package:     proto.String("example"),
			Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.org/api")},
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Greeting")}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func generate(t *testing.T, params string) *pluginpb.CodeGeneratorResponse {
	t.Helper()
	b, err := Generate(request(t, params))
	if err != nil {
		t.Fatal(err)
	}
	resp := new(pluginpb.CodeGeneratorResponse)
	if err := proto.Unmarshal(b, resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestGenerate(t *testing.T) {
	for _, tc := range []struct{ params, filename string }{
		{"paths=source_relative", "schema/example.pb.go"},
		{"module=example.org", "api/example.pb.go"},
		{"", "example.org/api/example.pb.go"},
	} {
		resp := generate(t, tc.params)
		if resp.GetError() != "" || len(resp.File) != 1 {
			t.Fatalf("params %q: generated %d files, error %q", tc.params, len(resp.File), resp.GetError())
		}
		if got := resp.File[0].GetName(); got != tc.filename {
			t.Errorf("params %q: generated %q, want %q", tc.params, got, tc.filename)
		}
		for _, want := range []string{"package api", "type Greeting struct"} {
			if !strings.Contains(resp.File[0].GetContent(), want) {
				t.Errorf("missing %q in generated file", want)
			}
		}
		features := uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL | pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS)
		if resp.GetSupportedFeatures()&features != features || resp.MinimumEdition == nil || resp.MaximumEdition == nil {
			t.Error("missing optional field or edition support in response")
		}
	}
}

func TestGenerateErrors(t *testing.T) {
	if _, err := Generate([]byte{0xff}); err == nil {
		t.Error("expected decoding error")
	}
	if _, err := Generate(request(t, "paths=invalid")); err == nil {
		t.Error("expected parameter error")
	}
	resp := generate(t, "plugins=grpc")
	if !strings.Contains(resp.GetError(), "plugins are not supported") || len(resp.File) != 0 {
		t.Errorf("wanted an error response without files, got %v", resp)
	}
	if err := generate(t, "").GetError(); err != "" {
		t.Errorf("plugin option leaked into subsequent request: %s", err)
	}
}

func TestGenerationModes(t *testing.T) {
	upstream := generate(t, "paths=source_relative")
	for _, mode := range []string{"static", "upstream", "static", ""} {
		params := "paths=source_relative"
		if mode != "" {
			params += ",mode=" + mode
		}
		resp := generate(t, params)
		if resp.GetError() != "" || len(resp.File) != 1 {
			t.Fatalf("%q failed: %v", params, resp)
		}
		if mode != "static" {
			if !proto.Equal(resp, upstream) {
				t.Fatalf("%q differs from the default generator", params)
			}
			continue
		}
		src := resp.File[0].GetContent()
		for _, method := range []string{"Marshal()", "MarshalAppend(", "Unmarshal(", "Size()", "GetUnknown()"} {
			if !strings.Contains(src, method) {
				t.Errorf("missing %s", method)
			}
		}
		for _, marker := range []string{"rawDesc", "protoimpl", "protoreflect", "ProtoReflect", "func init("} {
			if strings.Contains(src, marker) {
				t.Errorf("static output contains %q", marker)
			}
		}
	}
	for _, bad := range []string{"mode=other", "mode=static,experimental_strip_nonfunctional_codegen=true"} {
		if resp := generate(t, bad); resp.GetError() == "" || len(resp.File) != 0 {
			t.Fatalf("expected an error for %s", bad)
		}
	}
}
