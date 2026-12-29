package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"testing"
)

// Compile a downstream module with imports crossing Go package boundaries.
// Both the in-process generator and the standalone plugin must agree.
func TestStaticModule(t *testing.T) {
	t.Setenv("GOWORK", "off")
	const schema = "testdata/static/schema"
	bin := t.TempDir()
	runOK(t, "..", "go", "build", "-o", bin, "./protoc", "./protoc-gen-go")
	cli := compatExecutable(bin, "protoc")
	plugin := compatExecutable(bin, "protoc-gen-go")
	generate := func(flags ...string) string {
		dir := t.TempDir()
		runOK(t, schema, cli, append(flags, "--go_out="+dir, "--go_opt=mode=static", "--go_opt=module=example.org/static", "base.proto", "packet.proto")...)
		return dir
	}
	dir := generate()
	other := generate("--plugin=protoc-gen-go=" + plugin)
	for _, file := range []string{"base/base.pb.go", "packet/packet.pb.go"} {
		if !bytes.Equal(readFile(t, filepath.Join(dir, file)), readFile(t, filepath.Join(other, file))) {
			t.Fatalf("different generated output for %s", file)
		}
	}
	writeConsumerModule(t, dir, "example.org/static")
	writeFile(t, filepath.Join(dir, "packet", "packet_test.go"), readFile(t, filepath.Join(schema, "packet_test.go")))
	t.Logf("%s", runOK(t, dir, "go", "test", "-mod=readonly", "-count=1", "-v", "./..."))

	t.Run("unsupported_descriptor_import", func(t *testing.T) {
		work := t.TempDir()
		writeFile(t, filepath.Join(work, "depends.proto"), []byte(`syntax = "proto2";
package sample;
option go_package = "example.org/static/sample";
import "google/protobuf/descriptor.proto";
message Depends { optional google.protobuf.FileDescriptorProto file = 1; }
`))
		cmd := exec.Command(cli, "--go_out=.", "--go_opt=mode=static", "depends.proto")
		cmd.Dir = work
		out, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(out, []byte("sample.Depends.file needs a static type")) {
			t.Fatalf("expected unsupported dependency diagnostic, got %v: %s", err, out)
		}
	})
}
