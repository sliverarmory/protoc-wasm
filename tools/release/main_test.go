package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTargets(t *testing.T) {
	if !slices.IsSorted(supported) || len(slices.Compact(slices.Clone(supported))) != len(supported) {
		t.Fatal("supported targets must be sorted and unique")
	}
	for _, target := range []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"} {
		if !slices.Contains(supported, target) {
			t.Errorf("missing target %s", target)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	for _, tc := range []struct{ version, targets, want string }{
		{"", "", "-version"},
		{"v0.1.0/../bad", "", "-version"},
		{"v0.1.0-rc.1", "linux/amd64,linux/amd64", "duplicate target"},
		{"v0.1.0", "darwin/386", "unsupported"},
	} {
		err := release(tc.version, t.TempDir(), tc.targets)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: got %v", tc, err)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.zip"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := release("v0.1.0", dir, ""); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected rejection of stale artifacts, got %v", err)
	}
}

func TestArchives(t *testing.T) {
	for _, name := range []string{"release.zip", "release.tar.gz"} {
		t.Run(name, func(t *testing.T) {
			suffix := ""
			if strings.HasSuffix(name, ".zip") {
				suffix = ".exe"
			}
			want := []file{
				{"protoc" + suffix, 0755, []byte("compiler")},
				{"protoc-gen-go" + suffix, 0755, []byte("plugin")},
				{"licenses/dependency/LICENSE", 0644, []byte("license")},
			}
			dest := filepath.Join(t.TempDir(), name)
			var sums strings.Builder
			if err := pack(dest, want, &sums); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(dest)
			if err != nil {
				t.Fatal(err)
			}
			if sums.String() != fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name) {
				t.Fatalf("incorrect checksum line %q", sums.String())
			}
			var got []file
			if suffix != "" {
				z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range z.File {
					b, err := fs.ReadFile(z, entry.Name)
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, file{entry.Name, entry.Mode().Perm(), b})
				}
			} else {
				gz, err := gzip.NewReader(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				defer gz.Close()
				tr := tar.NewReader(gz)
				for {
					h, err := tr.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					b, err := io.ReadAll(tr)
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, file{h.Name, h.FileInfo().Mode().Perm(), b})
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("archive contents %+v, want %+v", got, want)
			}
		})
	}
}
