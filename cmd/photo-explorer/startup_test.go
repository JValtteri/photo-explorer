package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBinaryStartsWithoutFyneError(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}

	tmp := t.TempDir()
	bin := filepath.Join(tmp, "photo-explorer")
	folder := filepath.Join(tmp, "photos")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatalf("create start Folder: %v", err)
	}

	build := exec.Command("go", "build", "-o", bin, "./cmd/photo-explorer")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build binary: %v\n%s", err, output)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	run := exec.CommandContext(ctx, bin, "-folder", folder)
	run.Env = append(os.Environ(),
		"HOME="+tmp,
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
		"XDG_CACHE_HOME="+filepath.Join(tmp, "cache"),
		"XDG_DATA_HOME="+filepath.Join(tmp, "data"),
	)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("start binary: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "Photo Explorer headless smoke test:") {
		t.Fatalf("binary did not complete startup:\n%s", output)
	}
	if strings.Contains(string(output), "Fyne error") || strings.Contains(string(output), "panic:") {
		t.Fatalf("startup reported a Fyne error or panic:\n%s", output)
	}
}
