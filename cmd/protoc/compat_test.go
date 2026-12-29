package main

import (
	"bytes"
	"context"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sliverarmory/protoc-wasm/cmd/protoc/testdata/compat"
)

func TestTCPCompatibility(t *testing.T) {
	// This process links the pinned upstream fixtures. Compile the same exchange
	// against freshly generated types in a separate process: the two sets of
	// identical protobuf names cannot share a global descriptor registry.
	const fixtures = "testdata/compat"
	dir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	cli := filepath.Join(dir, "protoc"+ext)
	runOK(t, ".", "go", "build", "-o", cli, ".")
	// Use the same set of schemas as tools/update-compat.sh.
	schemas, err := filepath.Glob(filepath.Join(fixtures, "*.proto"))
	if err != nil {
		t.Fatal(err)
	}
	flags := []string{"--go_out=" + dir, "--go_opt=paths=source_relative"}
	for _, schema := range schemas {
		flags = append(flags, filepath.Base(schema))
	}
	runOK(t, fixtures, cli, flags...)

	client := filepath.Join(dir, "client"+ext)
	args := []string{"test", "-c", "-mod=readonly", "-o", client}
	for _, name := range []string{"exchange.go", "client_test.go"} {
		writeFile(t, filepath.Join(dir, name), readFile(t, filepath.Join(fixtures, name)))
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	runOK(t, ".", "go", append(args, files...)...)

	for _, sender := range []string{"upstream", "embedded"} {
		t.Run("from_"+sender, func(t *testing.T) {
			runExchange(t, client, sender)
		})
	}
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
			t.Errorf("embedded client: %v\n%s", err, log.String())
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
