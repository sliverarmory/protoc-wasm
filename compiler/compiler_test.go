package compiler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func schemaFS() fstest.MapFS {
	return fstest.MapFS{
		"address.proto": &fstest.MapFile{Data: []byte(`syntax = "proto3"; package address; option go_package = "example.org/address"; message Address { string street = 1; }`)},
		"book.proto":    &fstest.MapFile{Data: []byte(`syntax = "proto3"; package book; option go_package = "example.org/book"; import "address.proto"; message Book { address.Address address = 1; }`)},
	}
}

func TestGenerate(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, mode := range []string{"upstream", "static"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			var diag bytes.Buffer
			err := Generate(context.Background(), GenerateOptions{Sources: schemaFS(), Files: []string{"address.proto", "book.proto"}, OutputDir: dir, Mode: mode, CacheDir: t.TempDir(), Stderr: &diag})
			if err != nil {
				t.Fatalf("generate: %v: %s", err, &diag)
			}
			for _, name := range []string{"address.pb.go", "book.pb.go"} {
				source, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				static := bytes.Contains(source, []byte("mode=static"))
				if static != (mode == "static") {
					t.Fatalf("wrong mode for %s: %s", name, source[:100])
				}
			}
		})
	}
}

func TestGenerateIsolation(t *testing.T) {
	cache := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		dir := t.TempDir()
		wg.Add(1)
		go func(i int, dir string) {
			defer wg.Done()
			name := fmt.Sprintf("book%d", i)
			sources := fstest.MapFS{"book.proto": &fstest.MapFile{Data: []byte(`syntax = "proto3"; package book; option go_package = "example.org/` + name + `"; message Book { uint64 id = 1; }`)}}
			var diag bytes.Buffer
			err := Generate(context.Background(), GenerateOptions{Sources: sources, Files: []string{"book.proto"}, OutputDir: dir, CacheDir: cache, Stderr: &diag})
			if err != nil {
				t.Errorf("generate %d: %v: %s", i, err, &diag)
				return
			}
			source, err := os.ReadFile(filepath.Join(dir, "book.pb.go"))
			if err != nil {
				t.Error(err)
				return
			}
			if !bytes.Contains(source, []byte("package "+name)) {
				t.Errorf("generation %d leaked invocation state", i)
			}
		}(i, dir)
	}
	wg.Wait()
}

func TestGenerateCancellationAndDiagnostics(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Generate(ctx, GenerateOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context: %v", err)
	}
	var diag bytes.Buffer
	err := Generate(context.Background(), GenerateOptions{Sources: schemaFS(), Files: []string{"missing.proto"}, OutputDir: t.TempDir(), Stderr: &diag})
	if err == nil || !strings.Contains(diag.String(), "missing.proto") {
		t.Fatalf("expected schema diagnostics: %v: %s", err, &diag)
	}
	for _, name := range []string{"../escape.proto", "--plugin=unexpected", "@response"} {
		err = Generate(context.Background(), GenerateOptions{Sources: schemaFS(), Files: []string{name}, OutputDir: t.TempDir()})
		if err == nil {
			t.Fatalf("invalid schema path %q accepted", name)
		}
	}
}

func TestRunWorkingDirectory(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range schemaFS() {
		if err := os.WriteFile(filepath.Join(dir, name), data.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var diag bytes.Buffer
	if err := Run(context.Background(), []string{"--go_out=paths=source_relative:.", "address.proto"}, Options{WorkingDir: dir, Stderr: &diag}); err != nil {
		t.Fatalf("run: %v: %s", err, &diag)
	}
	if _, err := os.Stat(filepath.Join(dir, "address.pb.go")); err != nil {
		t.Fatal(err)
	}
	if after, err := os.Getwd(); err != nil || cwd != after {
		t.Fatalf("working directory changed to %q: %v", after, err)
	}
}

func TestGenerateDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	err := Generate(ctx, GenerateOptions{Sources: schemaFS(), Files: []string{"address.proto"}, OutputDir: t.TempDir()})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline not propagated: %v", err)
	}
}

type cancelFS struct {
	fs.FS
	cancel context.CancelFunc
}

func (f cancelFS) Open(name string) (fs.File, error) {
	f.cancel()
	return f.FS.Open(name)
}

func TestGenerateCancelsRunningCompiler(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := Generate(ctx, GenerateOptions{Sources: cancelFS{schemaFS(), cancel}, Files: []string{"address.proto"}, OutputDir: t.TempDir()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("running cancellation not propagated: %v", err)
	}
}

func TestGenerateBundledImports(t *testing.T) {
	sources := fstest.MapFS{"event.proto": &fstest.MapFile{Data: []byte(`syntax = "proto3"; package event; option go_package = "example.org/event"; import "google/protobuf/timestamp.proto"; message Event { google.protobuf.Timestamp when = 1; }`)}}
	var diag bytes.Buffer
	err := Generate(context.Background(), GenerateOptions{Sources: sources, Files: []string{"event.proto"}, OutputDir: t.TempDir(), Stderr: &diag})
	if err != nil {
		t.Fatalf("bundled import: %v: %s", err, &diag)
	}
}
