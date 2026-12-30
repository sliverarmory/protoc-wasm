// Command protoc runs upstream protoc as a WASI command with native plugins.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sliverarmory/protoc-wasm/compiler"
	"github.com/tetratelabs/wazero/sys"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		var exit *sys.ExitError
		if errors.As(err, &exit) {
			os.Exit(int(exit.ExitCode()))
		}
		fmt.Fprintln(os.Stderr, "protoc:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	opts := compiler.Options{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	if dir, err := os.UserCacheDir(); err == nil {
		opts.CacheDir = filepath.Join(dir, "protoc-wasm")
	}
	return compiler.Run(ctx, args, opts)
}
