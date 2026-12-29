package internal_static

import (
	"os"
	"os/exec"
	"path/filepath"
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
			field: { name: "count" number: 7 type: TYPE_INT32 oneof_index: 0 }
			field: { name: "child" number: 8 type: TYPE_MESSAGE type_name: ".test.Values" oneof_index: 0 }
			oneof_decl: { name: "choice" }
		}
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
	genMessage(g, f.Messages[0])
	src, err := g.Content()
	if err != nil {
		t.Fatal(err)
	}

	const testSrc = `package values
import ("math"; "testing")

func TestValues(t *testing.T) {
	var nilValue *Values
	if nilValue.GetCode() != Code_FIRST || Code_ALIAS.String() != "FIRST" || Code(42).String() != "42" {
		t.Fatal("enum defaults and aliases")
	}
	v := new(Values)
	if !math.IsNaN(float64(v.GetRate())) || !math.IsInf(v.GetRatio(), -1) {
		t.Fatal("floating point defaults")
	}
	v.GetPayload()[0] = 'X'
	if string(v.GetPayload()) != "abc" || v.HasPayload() { t.Fatal("shared byte default") }
	v.SetPayload(nil)
	if !v.HasPayload() || len(v.GetPayload()) != 0 { t.Fatal("empty byte presence") }
	v.SetSize_(0)
	v.SetUnknown_("string")
	v.SetUnknown([]byte{8, 1})
	if !v.HasSize_() || v.GetUnknown_() != "string" || len(v.GetUnknown()) != 2 { t.Fatal("reserved names") }
	v.SetCount(0)
	if !v.HasCount() || !v.HasChoice() { t.Fatal("oneof zero value") }
	v.SetChild(new(Values))
	v.ClearCount()
	if v.HasCount() || !v.HasChild() { t.Fatal("oneof selection") }
	v.SetChild(nil)
	if v.HasChoice() { t.Fatal("nil child") }
	v.Reset()
	if v.HasSize_() || v.GetUnknown() != nil || v.HasPayload() { t.Fatal("reset") }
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
