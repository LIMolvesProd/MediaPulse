package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGenerateAndVerifyRoundTrip(t *testing.T) {
	root := repoRoot(t)
	seedDir := filepath.Join(root, "tools", "scripts", "seed")
	out := t.TempDir()

	generate := exec.Command("go", "run", "./cmd/generate",
		"-preset", "control",
		"-out", out,
		"-workspace", "1",
	)
	generate.Dir = seedDir
	generate.Env = os.Environ()
	if outBytes, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("generate: %v\n%s", err, outBytes)
	}

	verify := exec.Command("go", "run", "./cmd/verify",
		"-expected", filepath.Join(out, "expected.json"),
		"-dataset", filepath.Join(out, "dataset.json"),
	)
	verify.Dir = seedDir
	verify.Env = os.Environ()
	if outBytes, err := verify.CombinedOutput(); err != nil {
		t.Fatalf("verify: %v\n%s", err, outBytes)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// tests/e2e -> repo root
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
