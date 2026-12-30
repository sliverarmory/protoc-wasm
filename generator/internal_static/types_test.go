package internal_static

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Compile and run the declarations in isolation. Even the special default
// values, enum strings and oneof accessors should work without any runtime.
func TestStaticDeclarations(t *testing.T) {
	file := new(descriptorpb.FileDescriptorProto)
	err := prototext.Unmarshal([]byte(`
		name: "values.proto"
		package: "test"
		syntax: "proto2"
		options: { go_package: "example.org/values" }
		enum_type: {
			name: "Code"
			options: { allow_alias: true }
			value: { name: "FIRST" number: 7 }
			value: { name: "ALIAS" number: 7 }
			value: { name: "OTHER" number: -1 }
		}
		message_type: {
			name: "Values"
			field: { name: "size" number: 1 type: TYPE_UINT64 }
			field: { name: "unknown" number: 2 type: TYPE_STRING }
			field: { name: "code" number: 3 type: TYPE_ENUM type_name: ".test.Code" }
			field: { name: "payload" number: 4 type: TYPE_BYTES default_value: "abc" }
			field: { name: "rate" number: 5 type: TYPE_FLOAT default_value: "nan" }
			field: { name: "ratio" number: 6 type: TYPE_DOUBLE default_value: "-inf" }
			field: { name: "marshal_append" number: 9 type: TYPE_STRING }
			field: { name: "set_code" number: 12 type: TYPE_UINT32 }
			field: { name: "count" number: 7 type: TYPE_INT32 oneof_index: 0 }
			field: { name: "child" number: 8 type: TYPE_MESSAGE type_name: ".test.Values" oneof_index: 0 }
			oneof_decl: { name: "choice" }
		}
		message_type: {
			name: "Raw"
			field: { name: "unknown" number: 1 type: TYPE_BYTES }
			field: { name: "counter" number: 2 type: TYPE_UINT32 oneof_index: 0 }
			oneof_decl: { name: "size" }
		}
		message_type: { name: "Plain" }
	`), file)
	if err != nil {
		t.Fatal(err)
	}
	plugin, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := plugin.Files[0]
	g := plugin.NewGeneratedFile("values.go", f.GoImportPath)
	g.P("package values")
	genEnum(g, f.Enums[0])
	for _, m := range f.Messages {
		genMessage(g, m)
	}
	src, err := g.Content()
	if err != nil {
		t.Fatal(err)
	}

	const testSrc = `package values
import ("math"; "testing")

func TestValues(t *testing.T) {
	var nilValue *Values
	if nilValue.GetCode() != Code_FIRST || Code_ALIAS.String() != "7" || Code(42).String() != "42" {
		t.Fatal("enum defaults and aliases")
	}
	Default_Values_Payload = []byte("abc")
	size, code, setCode := uint64(13), Code_OTHER, uint32(4)
	v := &Values{Size: &size, Code: &code, SetCode: &setCode, MarshalAppend: new(string)}
	if v.GetSize() != 13 || v.GetCode() != Code_OTHER || v.GetSetCode() != 4 {
		t.Fatal("upstream struct literal names")
	}
	if !math.IsNaN(float64(v.GetRate())) || !math.IsInf(v.GetRatio(), -1) {
		t.Fatal("floating point defaults")
	}
	v.GetPayload()[0] = 'X'
	if string(v.GetPayload()) != "abc" || v.HasPayload() { t.Fatal("shared byte default") }
	v.SetPayload(nil)
	if !v.HasPayload() || len(v.GetPayload()) != 0 { t.Fatal("empty byte presence") }
	v.SetSize(0)
	v.SetMarshalAppend("append")
	v.SetUnknown("string")
	v.ProtoSetUnknown([]byte{8, 1})
	if !v.HasSize() || v.GetSize() != 0 || v.GetMarshalAppend() != "append" ||
	   v.GetUnknown() != "string" || len(v.ProtoUnknown()) != 2 { t.Fatal("reserved names") }
	code = Code_FIRST
	v.Code = &code
	v.SetSetCode(5)
	if v.GetCode() != Code_FIRST || v.GetSetCode() != 5 || *v.SetCode != 5 { t.Fatal("setter collision") }
	raw := Raw{Size: &Raw_Counter{Counter: 3}}
	if raw.GetCounter() != 3 || raw.GetSize() == nil { t.Fatal("upstream oneof storage") }
	raw.SetUnknown([]byte("schema"))
	raw.ProtoSetUnknown([]byte{8, 1})
	raw.SetCounter(1)
	if string(raw.GetUnknown()) != "schema" || len(raw.ProtoUnknown()) != 2 || !raw.HasSize() {
		t.Fatal("bytes unknown and oneof accessors")
	}
	raw.ClearSize()
	if raw.HasCounter() { t.Fatal("oneof storage collision") }
	var plain Plain
	plain.SetUnknown([]byte{8, 1})
	if len(plain.GetUnknown()) != 2 || len(plain.ProtoUnknown()) != 2 { t.Fatal("compatibility aliases") }
	v.SetCount(0)
	if !v.HasCount() || !v.HasChoice() { t.Fatal("oneof zero value") }
	v.SetChild(new(Values))
	v.ClearCount()
	if v.HasCount() || !v.HasChild() { t.Fatal("oneof selection") }
	v.SetChild(nil)
	if v.HasChoice() { t.Fatal("nil child") }
	v.Reset()
	if v.HasSize() || v.ProtoUnknown() != nil || v.HasPayload() { t.Fatal("reset") }
}
`
	dir := t.TempDir()
	for name, data := range map[string][]byte{"values.go": src, "values_test.go": []byte(testSrc)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", filepath.Join(dir, "values.go"), filepath.Join(dir, "values_test.go"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("testing generated declarations: %v\n%s", err, out)
	}
}

func TestPublicDeclarations(t *testing.T) {
	// This file is imported but not generated in the same invocation.
	src := new(descriptorpb.FileDescriptorProto)
	if err := prototext.Unmarshal([]byte(`
		name: "src.proto"
		package: "src"
		syntax: "proto2"
		options: { go_package: "example.org/src" }
		message_type: {
			name: "Root"
			extension_range: { start: 100 end: 201 }
			nested_type: {
				name: "Child"
				enum_type: { name: "State" value: { name: "OK" number: 1 } }
				oneof_decl: { name: "kind" }
				field: { name: "name" number: 1 type: TYPE_STRING default_value: "fallback" }
				field: { name: "data" number: 2 type: TYPE_BYTES default_value: "hello" }
				field: { name: "count" number: 3 type: TYPE_UINT32 oneof_index: 0 }
			}
			extension: { name: "inner" extendee: ".src.Root" number: 100 type: TYPE_BOOL }
		}
		extension: { name: "outer" extendee: ".src.Root" number: 101 type: TYPE_UINT64 }
	`), src); err != nil {
		t.Fatal(err)
	}
	api := new(descriptorpb.FileDescriptorProto)
	if err := prototext.Unmarshal([]byte(`
		name: "api.proto"
		package: "api"
		syntax: "proto2"
		options: { go_package: "example.org/api" }
		dependency: "src.proto"
		public_dependency: 0
	`), api); err != nil {
		t.Fatal(err)
	}
	plugin, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{api.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{src, api},
	})
	if err != nil {
		t.Fatal(err)
	}
	file := plugin.FilesByPath[api.GetName()]
	g := plugin.NewGeneratedFile("api.go", file.GoImportPath)
	g.P("package api")
	if err := genPublicImports(plugin, g, file); err != nil {
		t.Fatal(err)
	}
	b, err := g.Content()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"type Root = src.Root", "type Root_Child = src.Root_Child",
		"type Root_Child_State = src.Root_Child_State",
		"const Root_Child_OK = src.Root_Child_OK", "type Root_Child_Count = src.Root_Child_Count",
		"var Default_Root_Child_Name = src.Default_Root_Child_Name",
		"var Default_Root_Child_Data = src.Default_Root_Child_Data",
		"var E_Root_Inner = src.E_Root_Inner", "var E_Outer = src.E_Outer",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in public aliases:\n%s", want, b)
		}
	}
}
