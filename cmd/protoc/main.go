// Command protoc runs upstream protoc as a WASI command with native plugins.
package main

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

//go:embed protoc.wasm
var compiler []byte

//go:embed include
var includes embed.FS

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
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	std, err := fs.Sub(includes, "include")
	if err != nil {
		return err
	}
	// Like native protoc, resolve both relative paths and absolute host paths.
	mounts := wazero.NewFSConfig().WithDirMount("/", "/")
	if runtime.GOOS == "windows" {
		mounts, cwd, args = windowsPaths(cwd, args)
	}
	mounts = mounts.WithFSMount(std, "/__protoc")

	config := wazero.NewRuntimeConfig()
	// A read-only home directory must not prevent compilation.
	if dir, err := os.UserCacheDir(); err == nil {
		if cache, err := wazero.NewCompilationCacheWithDir(filepath.Join(dir, "protoc-wasm")); err == nil {
			defer cache.Close(ctx)
			config = config.WithCompilationCache(cache)
		}
	}
	r := wazero.NewRuntimeWithConfig(ctx, config)
	defer r.Close(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		return err
	}
	p := new(plugins)
	if _, err := r.NewHostModuleBuilder("protoc").
		NewFunctionBuilder().WithFunc(p.run).Export("run").
		NewFunctionBuilder().WithFunc(p.read).Export("read").
		Instantiate(ctx); err != nil {
		return err
	}
	_, err = r.InstantiateWithConfig(ctx, compiler, wazero.NewModuleConfig().
		WithName("protoc.wasm").
		WithArgs(append([]string{"protoc"}, args...)...).
		WithEnv("PWD", cwd).WithFSConfig(mounts).
		WithStdin(os.Stdin).WithStdout(os.Stdout).WithStderr(os.Stderr).
		WithRandSource(rand.Reader).WithSysWalltime().WithSysNanotime())
	return err
}
