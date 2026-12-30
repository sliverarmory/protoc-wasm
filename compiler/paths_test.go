package compiler

import (
	"slices"
	"testing"
)

func TestWindowsPaths(t *testing.T) {
	args := []string{`-ID:\src`, `--go_out=paths=source_relative:D:\dest`, `D:\src\a.proto`, `--plugin=protoc-gen-go=C:\tools\plugin.exe`, `--go_opt=Mfoo.proto=example.org/a`, `--proto_path=C:\inc`}
	_, cwd, got := windowsPaths(`D:\work`, args)
	want := []string{"-I/src", "--go_out=paths=source_relative:/dest", "/src/a.proto", args[3], args[4], "--proto_path=/__drive_C/inc"}
	if cwd != "/work" || !slices.Equal(got, want) {
		t.Fatalf("got %q, %q", cwd, got)
	}
}
