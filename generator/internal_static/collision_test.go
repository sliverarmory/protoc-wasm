package internal_static

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func collisionPlugin(t *testing.T, declarations string) *protogen.Plugin {
	t.Helper()
	file := new(descriptorpb.FileDescriptorProto)
	err := prototext.Unmarshal([]byte(`
		name: "collisions.proto"
		package: "collisions"
		syntax: "proto2"
		options: { go_package: "example.org/collisions" }
	`+declarations), file)
	if err != nil {
		t.Fatal(err)
	}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	})
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

func TestRequiredHookCollisions(t *testing.T) {
	hooks := []struct{ proto, goName string }{
		{"proto_new", "ProtoNew"},
		{"proto_valid", "ProtoValid"},
		{"proto_equal", "ProtoEqual"},
		{"proto_merge", "ProtoMerge"},
		{"proto_size", "ProtoSize"},
		{"proto_marshal", "ProtoMarshal"},
		{"proto_unmarshal", "ProtoUnmarshal"},
		{"proto_check", "ProtoCheck"},
		{"proto_unknown", "ProtoUnknown"},
		{"proto_set_unknown", "ProtoSetUnknown"},
	}
	for _, hook := range hooks {
		for _, oneof := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/oneof=%t", hook.goName, oneof), func(t *testing.T) {
				field := fmt.Sprintf(`field: { name: %q number: 1 type: TYPE_INT32 }`, hook.proto)
				if oneof {
					field = fmt.Sprintf(`oneof_decl: { name: %q }
						field: { name: "value" number: 1 type: TYPE_INT32 oneof_index: 0 }`, hook.proto)
				}
				// A valid declaration before the collision exercises discarding partial output.
				gen := collisionPlugin(t, `message_type: { name: "Plain" }
					message_type: { name: "Conflict" `+field+` }`)
				err := Generate(gen)
				if err == nil {
					t.Fatal("accepted required codec hook collision")
				}
				for _, want := range []string{"collisions.Conflict", "upstream Go member " + hook.goName,
					"required codec hook " + hook.goName, "schema names are preserved"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q omits %q", err, want)
					}
				}
				gen.Error(err)
				response := gen.Response()
				if response.GetError() != err.Error() || len(response.File) != 0 {
					t.Fatalf("collision emitted partial output: %v", response)
				}
			})
		}
	}
}

func TestExtensionHookCollisionScope(t *testing.T) {
	for _, extendable := range []bool{false, true} {
		for _, oneof := range []bool{false, true} {
			t.Run(fmt.Sprintf("extendable=%t/oneof=%t", extendable, oneof), func(t *testing.T) {
				members := `field: { name: "proto_extensions" number: 1 type: TYPE_INT32 }`
				if oneof {
					members = `oneof_decl: { name: "proto_extensions" }
						field: { name: "value" number: 1 type: TYPE_INT32 oneof_index: 0 }`
				}
				if extendable {
					members += ` extension_range: { start: 100 end: 200 }`
				}
				gen := collisionPlugin(t, `message_type: { name: "Scoped" `+members+` }`)
				err := Generate(gen)
				if extendable {
					if err == nil || !strings.Contains(err.Error(), "required codec hook ProtoExtensions") {
						t.Fatalf("extension hook collision error = %v", err)
					}
				} else if err != nil {
					t.Fatalf("non-extendable member rejected: %v", err)
				} else if response := gen.Response(); response.GetError() != "" || len(response.File) != 1 {
					t.Fatalf("generating non-extendable member: %v", response)
				}
			})
		}
	}
}

func TestOneofWrapperHookNames(t *testing.T) {
	gen := collisionPlugin(t, `message_type: {
		name: "Wrapper"
		oneof_decl: { name: "choice" }
		field: { name: "proto_size" number: 1 type: TYPE_INT32 oneof_index: 0 }
		field: { name: "proto_unknown" number: 2 type: TYPE_BYTES oneof_index: 0 }
	}`)
	if err := Generate(gen); err != nil {
		t.Fatal(err)
	}
	response := gen.Response()
	if response.GetError() != "" || len(response.File) != 1 {
		t.Fatalf("generating oneof wrappers: %v", response)
	}
	for _, want := range []string{"ProtoSize int32", "ProtoUnknown []byte", "func (x *Wrapper) GetProtoSize() int32", "func (x *Wrapper) ProtoSize("} {
		if !strings.Contains(response.File[0].GetContent(), want) {
			t.Errorf("oneof wrapper output omits %q", want)
		}
	}
}

func TestUpstreamReservedNames(t *testing.T) {
	gen := collisionPlugin(t, `message_type: {
		name: "Reserved"
		field: { name: "reset" number: 1 type: TYPE_INT32 }
		field: { name: "marshal" number: 2 type: TYPE_INT32 }
		field: { name: "unmarshal" number: 3 type: TYPE_INT32 }
		field: { name: "string" number: 4 type: TYPE_INT32 }
		field: { name: "proto_message" number: 5 type: TYPE_INT32 }
		field: { name: "descriptor" number: 6 type: TYPE_INT32 }
		field: { name: "extension_range_array" number: 7 type: TYPE_INT32 }
		field: { name: "extension_map" number: 8 type: TYPE_INT32 }
	}`)
	if err := Generate(gen); err != nil {
		t.Fatal(err)
	}
	response := gen.Response()
	if response.GetError() != "" || len(response.File) != 1 {
		t.Fatalf("generating reserved names: %v", response)
	}
	content := response.File[0].GetContent()
	for _, field := range gen.Files[0].Messages[0].Fields {
		if !strings.HasSuffix(field.GoName, "_") {
			t.Errorf("upstream protogen no longer reserves %s", field.GoName)
		}
		if storage(field) != field.GoName || accessor(field) != field.GoName {
			t.Errorf("changed upstream field/getter %s", field.GoName)
		}
		if !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(field.GoName) + `\s+\*int32$`).MatchString(content) {
			t.Errorf("generated output omits upstream field %q", field.GoName)
		}
		if want := "Get" + field.GoName + "() int32"; !strings.Contains(content, want) {
			t.Errorf("generated output omits upstream getter %q", want)
		}
	}
}
