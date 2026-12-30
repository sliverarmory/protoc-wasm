package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestStaticOutput(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		checkStaticTree(t, "testdata/static", false)
	})
	t.Run("runtime_and_known_types", func(t *testing.T) {
		checkStaticTree(t, "../../staticproto", true)
		deps := runOK(t, "../..", "go", "list", "-deps", "./staticproto/...")
		for _, dep := range strings.Fields(string(deps)) {
			if dep == "reflect" || strings.HasPrefix(dep, "google.golang.org/protobuf/") {
				t.Errorf("static runtime depends on %s", dep)
			}
		}
	})
	t.Run("fresh", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"base.proto", "packet.proto"} {
			writeFile(t, filepath.Join(dir, name), readFile(t, filepath.Join("testdata/static/schema", name)))
		}
		// Exercise defaults and enum names even if the checked-in fixtures change.
		writeFile(t, filepath.Join(dir, "defaults.proto"), []byte(`syntax = "proto2";
package sample;
option go_package = "example.org/static/packet";
enum State { UNKNOWN = 0; READY = 1; }
message Defaults {
  optional bytes payload = 1 [default = "\000\377abc"];
  optional string text = 2 [default = "nonempty"];
  optional State state = 3 [default = READY];
}
`))
		runOK(t, dir, buildCompatCompiler(t), "--go_out=.", "--go_opt=mode=static",
			"--go_opt=paths=source_relative", "base.proto", "packet.proto", "defaults.proto")
		for _, name := range []string{"base.pb.go", "packet.pb.go", "defaults.pb.go"} {
			checkStaticSource(t, filepath.Join(dir, name), true)
		}
	})
}

func checkStaticTree(t *testing.T, root string, includeRuntime bool) {
	t.Helper()
	generated := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		isGenerated := strings.HasSuffix(path, ".pb.go")
		if isGenerated {
			generated++
		}
		if isGenerated || includeRuntime {
			checkStaticSource(t, path, isGenerated)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if generated == 0 {
		t.Fatalf("no generated files under %s", root)
	}
}

var rawDescriptorSymbol = regexp.MustCompile(`^(file_.*_)?rawDesc(Once|Data|GZIP)?$`)

func checkStaticSource(t *testing.T, path string, generated bool) {
	t.Helper()
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	checkName := func(id *ast.Ident) {
		if rawDescriptorSymbol.MatchString(id.Name) {
			t.Errorf("%s: raw descriptor declaration %s", positions.Position(id.Pos()), id.Name)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.ImportSpec:
			pkg, err := strconv.Unquote(n.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			// Generated codecs use the local wire package and ordinary Go helpers.
			if pkg == "reflect" || pkg == "unsafe" || strings.HasPrefix(pkg, "github.com/golang/protobuf/") ||
				strings.HasPrefix(pkg, "google.golang.org/protobuf/") {
				t.Errorf("%s: unexpected static dependency %q", positions.Position(n.Pos()), pkg)
			}
			return false // Import paths are the only permitted nonempty generated strings.
		case *ast.FuncDecl:
			if n.Recv == nil {
				checkName(n.Name)
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				checkName(id)
			}
		case *ast.BasicLit:
			// Handwritten runtime code can contain diagnostics and formatting strings.
			if generated && n.Kind == token.STRING && n.Value != `""` && n.Value != "``" {
				t.Errorf("%s: nonempty generated string literal", positions.Position(n.Pos()))
			}
		case *ast.CompositeLit:
			if typ, ok := n.Type.(*ast.ArrayType); ok && len(n.Elts) > 0 {
				if elem, ok := typ.Elt.(*ast.Ident); ok && (elem.Name == "byte" || elem.Name == "uint8") {
					t.Errorf("%s: nonempty byte slice or array literal", positions.Position(n.Pos()))
				}
			}
		}
		return true
	})
}
