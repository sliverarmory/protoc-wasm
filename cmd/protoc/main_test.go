package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
}

func runOK(t *testing.T, dir string, command string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(command, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s", command, args, err, out)
	}
	return out
}

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	runOK(t, "..", "go", "build", "-o", bin, "./protoc", "./protoc-gen-go")
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	cli := filepath.Join(bin, "protoc"+ext)
	plugin := filepath.Join(bin, "protoc-gen-go"+ext)
	if got := strings.TrimSpace(string(runOK(t, dir, cli, "--version"))); got != "libprotoc 37.1" {
		t.Fatalf("unexpected compiler %q", got)
	}
	if got := string(runOK(t, dir, plugin, "--version")); !strings.Contains(got, "v1.36.12") {
		t.Fatalf("unexpected generator %q", got)
	}
	files := []string{"address.proto", "book.proto", "legacy.proto"}
	for _, name := range files {
		writeFile(t, filepath.Join(dir, name), readFile(t, filepath.Join("testdata", name)))
	}
	generate := func(t *testing.T, compiler, dest string, flags ...string) string {
		t.Helper()
		out := filepath.Join(dir, dest)
		if err := os.Mkdir(out, 0755); err != nil {
			t.Fatal(err)
		}
		args := append(flags, "--go_out="+out, "--go_opt=paths=source_relative", "--descriptor_set_out="+filepath.Join(out, "files.pb"), "--include_imports")
		runOK(t, dir, compiler, append(args, files...)...)
		return out
	}
	var embedded string
	t.Run("no external tools", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		embedded = generate(t, cli, "embedded output")
		var set descriptorpb.FileDescriptorSet
		if err := proto.Unmarshal(readFile(t, filepath.Join(embedded, "files.pb")), &set); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range set.File {
			names = append(names, f.GetName())
		}
		for _, name := range append(files, "google/protobuf/timestamp.proto") {
			if !slices.Contains(names, name) {
				t.Fatalf("missing descriptor %s in %v", name, names)
			}
		}
	})
	if embedded == "" {
		t.Fatal("embedded generation failed")
	}
	compare := func(t *testing.T, dir string) {
		t.Helper()
		for _, name := range []string{"address.pb.go", "book.pb.go", "legacy.pb.go", "files.pb"} {
			if !bytes.Equal(readFile(t, filepath.Join(embedded, name)), readFile(t, filepath.Join(dir, name))) {
				t.Errorf("output differs for %s", name)
			}
		}
	}
	t.Run("explicit plugin", func(t *testing.T) {
		compare(t, generate(t, cli, "external", "--plugin=protoc-gen-go="+plugin))
	})
	t.Run("native parity", func(t *testing.T) {
		native, upstream := os.Getenv("NATIVE_PROTOC"), os.Getenv("UPSTREAM_GEN_GO")
		if native == "" || upstream == "" {
			t.Skip("set NATIVE_PROTOC and UPSTREAM_GEN_GO for reference comparison")
		}
		compare(t, generate(t, native, "native", "--plugin=protoc-gen-go="+upstream))
	})
	t.Run("generated package", func(t *testing.T) {
		writeFile(t, filepath.Join(embedded, "go.mod"), []byte("module example.org/contact\n\ngo 1.25.0\n\nrequire google.golang.org/protobuf v1.36.12\n"))
		writeFile(t, filepath.Join(embedded, "go.sum"), readFile(t, "../../go.sum"))
		writeFile(t, filepath.Join(embedded, "roundtrip_test.go"), readFile(t, "testdata/roundtrip_test.go"))
		runOK(t, embedded, "go", "test", "-mod=readonly", ".")
	})
	t.Run("absolute include and input", func(t *testing.T) {
		runOK(t, dir, cli, "-I"+dir, "--python_out=.", filepath.Join(dir, "address.proto"))
		readFile(t, filepath.Join(dir, "address_pb2.py"))
	})
	t.Run("diagnostics", func(t *testing.T) {
		writeFile(t, filepath.Join(dir, "bad.proto"), []byte("syntax = \"proto3\"; message {"))
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"--go_out=.", "bad.proto"}, "bad.proto:1:"},
			{[]string{"--go_out=.", "--go_opt=paths=bad", "address.proto"}, "unknown path type"},
			{[]string{"--plugin=protoc-gen-go=missing-plugin", "--go_out=.", "address.proto"}, "missing-plugin"},
		} {
			cmd := exec.Command(cli, tc.args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte(tc.want)) {
				t.Errorf("%v: wanted failure containing %q, got %v %s", tc.args, tc.want, err, out)
			}
		}
	})
}

func TestWindowsPaths(t *testing.T) {
	args := []string{`-ID:\src`, `--go_out=paths=source_relative:D:\dest`, `D:\src\a.proto`, `--plugin=protoc-gen-go=C:\tools\plugin.exe`, `--go_opt=Mfoo.proto=example.org/a`, `--proto_path=C:\inc`}
	_, cwd, got := windowsPaths(`D:\work`, args)
	want := []string{"-I/src", "--go_out=paths=source_relative:/dest", "/src/a.proto", args[3], args[4], "--proto_path=/__drive_C/inc"}
	if cwd != "/work" || !slices.Equal(got, want) {
		t.Fatalf("got %q, %q", cwd, got)
	}
}
