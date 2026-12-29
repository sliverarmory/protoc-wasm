// Command release cross-compiles both tools and packages GitHub release assets.
// Run from the repository root with go run ./tools/release -version v0.1.0.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Keep the published set explicit so upgrading Go cannot silently change it.
var supported = strings.Fields(`
	darwin/amd64 darwin/arm64
	dragonfly/amd64
	freebsd/386 freebsd/amd64 freebsd/arm freebsd/arm64
	illumos/amd64
	linux/386 linux/amd64 linux/arm linux/arm64 linux/loong64
	linux/mips linux/mips64 linux/mips64le linux/mipsle
	linux/ppc64 linux/ppc64le linux/riscv64 linux/s390x
	netbsd/386 netbsd/amd64 netbsd/arm netbsd/arm64
	openbsd/386 openbsd/amd64 openbsd/arm openbsd/arm64 openbsd/ppc64 openbsd/riscv64
	solaris/amd64
	windows/386 windows/amd64 windows/arm64
`)

func main() {
	version := flag.String("version", "", "release tag, e.g. v0.1.0")
	out := flag.String("out", "dist", "empty or new output directory")
	targets := flag.String("targets", "", "comma-separated GOOS/GOARCH pairs (default all)")
	list := flag.Bool("list", false, "print all targets as JSON and exit")
	flag.Parse()
	log.SetFlags(0)
	if flag.NArg() != 0 {
		log.Fatal("unexpected arguments: ", flag.Args())
	}
	if *list {
		if err := json.NewEncoder(os.Stdout).Encode(supported); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := release(*version, *out, *targets); err != nil {
		log.Fatal(err)
	}
}

func release(version, out, requested string) error {
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`).MatchString(version) {
		return errors.New("expected -version vX.Y.Z with optional pre-release suffix")
	}
	targets := supported
	if requested != "" {
		targets = strings.Split(requested, ",")
		slices.Sort(targets)
	}
	for i, target := range targets {
		if !slices.Contains(supported, target) || (i > 0 && target == targets[i-1]) {
			return fmt.Errorf("unsupported or duplicate target %q", target)
		}
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("output directory %q must be empty", out)
	}
	names := []string{"LICENSE", "README.md"}
	err = filepath.WalkDir("licenses", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("expected regular file at %s", path)
		}
		names = append(names, filepath.ToSlash(path))
		return nil
	})
	if err != nil {
		return err
	}
	var docs []file
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		docs = append(docs, file{name, 0644, data})
	}
	var sums strings.Builder
	for _, target := range targets {
		log.Printf("Building %s for %s", version, target)
		goos, arch, _ := strings.Cut(target, "/")
		name := "protoc-wasm_" + version + "_" + goos + "_" + arch
		if goos == "windows" {
			name += ".zip"
		} else {
			name += ".tar.gz"
		}
		if err := build(goos, arch, docs, filepath.Join(out, name), &sums); err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
	}
	return os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums.String()), 0644)
}

type file struct {
	name string
	mode fs.FileMode
	data []byte
}

func build(goos, arch string, docs []file, dest string, sums io.Writer) error {
	dir, err := os.MkdirTemp("", "protoc-wasm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w",
		"-o", dir, "./cmd/protoc", "./cmd/protoc-gen-go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch, "GOARM=7")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	var files []file
	for _, name := range []string{"protoc", "protoc-gen-go"} {
		if goos == "windows" {
			name += ".exe"
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		files = append(files, file{name, 0755, data})
	}
	return pack(dest, append(files, docs...), sums)
}

// Set the mode and timestamp explicitly to keep archives independent of host
// permissions, local account details, and the time of the build.
func pack(dest string, files []file, sums io.Writer) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	hash := sha256.New()
	out := io.MultiWriter(f, hash)
	if strings.HasSuffix(dest, ".zip") {
		err = writeZip(out, files)
	} else {
		err = writeTarGz(out, files)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	_, err = fmt.Fprintf(sums, "%x  %s\n", hash.Sum(nil), filepath.Base(dest))
	return err
}

func writeZip(out io.Writer, files []file) error {
	z := zip.NewWriter(out)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		h.Modified = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
		h.SetMode(f.mode)
		entry, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := entry.Write(f.data); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeTarGz(out io.Writer, files []file) error {
	gz := gzip.NewWriter(out)
	t := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: int64(f.mode), Size: int64(len(f.data))}
		if err := t.WriteHeader(h); err != nil {
			return err
		}
		if _, err := t.Write(f.data); err != nil {
			return err
		}
	}
	return errors.Join(t.Close(), gz.Close())
}
