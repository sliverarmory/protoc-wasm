package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStaticRegressions builds a consumer against both generators. Go import
// mappings keep their types distinct while leaving the proto names unchanged.
func TestStaticRegressions(t *testing.T) {
	t.Setenv("GOWORK", "off")
	const schema = "testdata/regressions"
	const module = "example.org/regressions"
	dir := t.TempDir()
	writeConsumerModule(t, dir, module)
	cli := buildCompatCompiler(t)
	files := []string{"x.proto", "child.proto", "api.proto", "ext.proto", "options.proto", "extra.proto"}
	generate := func(mode, compiler string, options ...string) {
		t.Helper()
		flags := []string{"--go_out=" + dir, "--go_opt=module=" + module}
		flags = append(flags, options...)
		for _, file := range files {
			pkg := strings.TrimSuffix(file, ".proto")
			flags = append(flags, "--go_opt=M"+file+"="+module+"/"+mode+"/"+pkg)
		}
		runOK(t, schema, compiler, append(flags, files...)...)
	}
	native, plugin := os.Getenv("NATIVE_PROTOC"), os.Getenv("UPSTREAM_GEN_GO")
	if native != "" && plugin != "" {
		t.Log("using native protoc and upstream protoc-gen-go")
		generate("upstream", native, "--plugin=protoc-gen-go="+plugin)
	} else {
		t.Log("using embedded upstream-compatible generator")
		generate("upstream", cli)
	}
	generate("static", cli, "--go_opt=mode=static")
	checkStaticTree(t, filepath.Join(dir, "static"), false)
	for _, name := range []string{"consumer_test.go", "options_test.go", "extensions_test.go"} {
		writeFile(t, filepath.Join(dir, name), readFile(t, filepath.Join(schema, name)))
	}
	t.Logf("%s", runOK(t, dir, "go", "test", "-mod=readonly", "-count=1", "-v", "."))
}
