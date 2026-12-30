package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sliverarmory/protoc-wasm/cmd/protoc/testdata/compat"
	"google.golang.org/protobuf/proto"
)

const fixtures = "testdata/compat"

func TestTCPCompatibility(t *testing.T) {
	// This process links the pinned upstream fixtures. Compile the same exchange
	// against freshly generated types in a separate process: the two sets of
	// identical protobuf names cannot share a global descriptor registry.
	cli := buildCompatCompiler(t)
	testPeers := func(t *testing.T, backend string) {
		dir := generateCompat(t, cli, backend)
		adapter := filepath.Join(fixtures, "codec.go")
		if backend == "static" {
			adapter = "testdata/static/codec.go"
			ref := compat.Fixture(t, backend)
			t.Setenv("COMPAT_STOP_URL", ref.GetAttachment().GetTypeUrl())
			t.Setenv("COMPAT_DEFAULT_LABEL", ref.GetSource().GetLabel())
		}
		for _, src := range []string{adapter, filepath.Join(fixtures, "exchange.go"), filepath.Join(fixtures, "client_test.go")} {
			writeFile(t, filepath.Join(dir, filepath.Base(src)), readFile(t, src))
		}
		client := compatExecutable(dir, "client")
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		args := []string{"test", "-c", "-mod=readonly", "-o", client}
		runOK(t, ".", "go", append(args, files...)...)
		for _, sender := range []string{"upstream", backend} {
			t.Run("from_"+sender, func(t *testing.T) {
				runExchange(t, client, sender)
			})
		}
		if backend == "static" {
			t.Run("self", func(t *testing.T) {
				runOK(t, dir, client, "-test.parallel=2", "-test.timeout=30s")
			})
		}
	}
	testPeers(t, "embedded")
	t.Run("static", func(t *testing.T) { testPeers(t, "static") })
}

func compatExecutable(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

func buildCompatCompiler(t *testing.T) string {
	t.Helper()
	cli := compatExecutable(t.TempDir(), "protoc")
	runOK(t, ".", "go", "build", "-o", cli, ".")
	return cli
}

func generateCompat(t *testing.T, cli, backend string) string {
	t.Helper()
	dir := t.TempDir()
	// Use the same set of schemas as tools/update-compat.sh.
	schemas, err := filepath.Glob(filepath.Join(fixtures, "*.proto"))
	if err != nil {
		t.Fatal(err)
	}
	flags := []string{"--go_out=" + dir, "--go_opt=paths=source_relative"}
	if backend == "static" {
		flags = append(flags, "--go_opt=mode=static")
	}
	for _, schema := range schemas {
		flags = append(flags, filepath.Base(schema))
	}
	runOK(t, fixtures, cli, flags...)
	if backend == "static" {
		for _, schema := range schemas {
			name := strings.TrimSuffix(filepath.Base(schema), ".proto") + ".pb.go"
			src := readFile(t, filepath.Join(dir, name))
			for _, marker := range []string{"_rawDesc", "protoreflect.", "protoimpl.", "ProtoReflect()"} {
				if bytes.Contains(src, []byte(marker)) {
					t.Errorf("%s contains %q in static mode", name, marker)
				}
			}
		}
	}
	return dir
}

func runExchange(t *testing.T, client, sender string) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, client, "-test.v", "-addr", listener.Addr().String(), "-sender", sender)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cmd.Wait(); err != nil {
			t.Errorf("generated client: %v\n%s", err, log.String())
		}
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	compat.Exchange(t, conn, "upstream", sender)
}

// TestStaticBinarySize compares normal executables, excluding testing and
// comparison helpers. Each program must process the same complete fixture.
func TestStaticBinarySize(t *testing.T) {
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOWORK", "off")
	snapshot := t.TempDir()
	files, err := filepath.Glob(filepath.Join(fixtures, "*.pb.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		writeFile(t, filepath.Join(snapshot, filepath.Base(f)), readFile(t, f))
	}
	want := compat.Fixture(t, "binary-size")
	input, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	want.SetSequence(1)
	dir := generateCompat(t, buildCompatCompiler(t), "static")
	for _, tc := range []struct{ workload, src string }{
		{"wire", "testdata/size/main.go"},
		{"operations", "testdata/size/operations/main.go"},
	} {
		t.Run(tc.workload, func(t *testing.T) {
			upstream := measureProgram(t, snapshot, "google.golang.org/protobuf/proto", tc.src, input, want)
			static := measureProgram(t, dir, "github.com/sliverarmory/protoc-wasm/staticproto", tc.src, input, want)
			t.Logf("%s %s/%s %s, stripped bytes: upstream %d, static %d, saved %d (%.1f%%)",
				runtime.Version(), runtime.GOOS, runtime.GOARCH, tc.workload, upstream, static, upstream-static, 100*float64(upstream-static)/float64(upstream))
			if static >= upstream {
				t.Fatal("static fixture executable is no smaller than upstream")
			}
		})
	}
}

func writeConsumerModule(t *testing.T, dir, modulePath string) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(runOK(t, ".", "go", "list", "-m", "-f", "{{.Version}}", "google.golang.org/protobuf")))
	module := fmt.Sprintf(`module %s

go 1.25.0

require (
	github.com/sliverarmory/protoc-wasm v0.0.0
	google.golang.org/protobuf %s
)

replace github.com/sliverarmory/protoc-wasm => %q
`, modulePath, version, filepath.ToSlash(root))
	writeFile(t, filepath.Join(dir, "go.mod"), []byte(module))
	writeFile(t, filepath.Join(dir, "go.sum"), readFile(t, "../../go.sum"))
}

func measureProgram(t *testing.T, dir, runtimePath, source string, input []byte, want *compat.Batch) int64 {
	t.Helper()
	writeConsumerModule(t, dir, "example.org/compat")
	program := readFile(t, source)
	program = bytes.Replace(program, []byte("google.golang.org/protobuf/proto"), []byte(runtimePath), 1)
	// Place the consumer in its own directory so its import path is identical.
	if err := os.MkdirAll(filepath.Join(dir, "consumer"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "consumer", "main.go"), program)
	deps := strings.Fields(string(runOK(t, dir, "go", "list", "-mod=readonly", "-deps", "./consumer")))
	if !slices.Contains(deps, runtimePath) || slices.Contains(deps, "testing") {
		t.Fatalf("unexpected workload dependencies for %s: %v", runtimePath, deps)
	}
	if strings.HasSuffix(runtimePath, "/staticproto") {
		for _, dep := range deps {
			if dep == "reflect" || strings.HasPrefix(dep, "google.golang.org/protobuf/") {
				t.Fatalf("static executable depends on %s", dep)
			}
		}
	}
	exe := compatExecutable(dir, "program")
	runOK(t, dir, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", exe, "./consumer")
	cmd := exec.Command(exe)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run %s: %v\n%s", runtimePath, err, output)
	}
	got := new(compat.Batch)
	if err := proto.Unmarshal(output, got); err != nil || !proto.Equal(got, want) {
		t.Fatalf("%s returned an invalid batch: %v, got %v", runtimePath, err, got)
	}
	if source == "testdata/size/operations/main.go" {
		expected, err := proto.MarshalOptions{Deterministic: true}.Marshal(want)
		if err != nil || !bytes.Equal(output, expected) {
			t.Fatalf("%s deterministic output differs from upstream: %v", runtimePath, err)
		}
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}
