package storage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestTarAndUntarRoundTrip(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	files := map[string]string{
		".memory/SOUL.md":   "stay direct",
		".memory/MEMORY.md": "prefers go",
		"project/main.go":   "package main\nfunc main() {}\n",
	}
	for rel, content := range files {
		full := filepath.Join(srcDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	var buf bytes.Buffer
	if err := TarDir(srcDir, &buf); err != nil {
		t.Fatalf("TarDir: %v", err)
	}
	if err := UntarDir(&buf, dstDir); err != nil {
		t.Fatalf("UntarDir: %v", err)
	}

	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dstDir, rel))
		if err != nil {
			t.Fatalf("read restored %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("file %s content mismatch: got %q, want %q", rel, string(got), want)
		}
	}
}

func TestUntarRejectsPathTraversal(t *testing.T) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)

	payload := []byte("pwned")
	err := tw.WriteHeader(&tar.Header{
		Name:     "../evil.txt",
		Mode:     0o644,
		Size:     int64(len(payload)),
		Typeflag: tar.TypeReg,
	})
	if err != nil {
		t.Fatalf("WriteHeader: %v", err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tw.Close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzw.Close: %v", err)
	}

	dstDir := filepath.Join(t.TempDir(), "sandbox")
	if err := UntarDir(&buf, dstDir); err == nil {
		t.Fatal("期望拒绝 ../ 路径穿越条目，但 UntarDir 返回 nil")
	}
}
