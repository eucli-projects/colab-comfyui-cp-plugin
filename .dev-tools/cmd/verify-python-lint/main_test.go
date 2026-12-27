package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"colab-comfyui-cp-plugin-devtools/common/toolutil"
)

func TestVerifyPythonLintHelpAndBadArgs(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected --help exit 0, got %d (stderr=%q)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "verify-python-lint") {
		t.Fatalf("unexpected help output: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"extra-pos"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on positional arg, got %d", code)
	}
}

func TestVerifyPythonLintSelfRepoAndNegativeProof(t *testing.T) {
	if _, _, err := toolutil.ResolveBinary("", ruffBinEnvVar, "ruff"); err != nil {
		if strings.EqualFold(os.Getenv("CI"), "true") {
			t.Fatalf("ruff MUST be installed in CI: %v", err)
		}
		t.Skip("ruff not found via RUFF_BIN or PATH")
	}
	if _, _, err := resolvePythonBinary(""); err != nil {
		if strings.EqualFold(os.Getenv("CI"), "true") {
			t.Fatalf("python MUST be installed in CI: %v", err)
		}
		t.Skip("python not found via PYTHON_BIN or PATH")
	}

	t.Run("self-repo-pass", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", "../../.."}, &out, &errBuf); code != 0 {
			t.Fatalf("expected self repo python lint pass, got %d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "[verify-python-lint] PASS") {
			t.Fatalf("expected PASS banner, got: %s", out.String())
		}
	})

	t.Run("negative-proof-unused-import-and-zero-pycache", func(t *testing.T) {
		tmp := t.TempDir()
		modDir := filepath.Join(tmp, "modules")
		if err := os.MkdirAll(modDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modDir, "bad.py"), []byte("import os\n\nx = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", tmp}, &out, &errBuf); code == 0 {
			t.Fatal("expected ruff to reject unused import F401")
		}
		if !strings.Contains(out.String()+errBuf.String(), "F401") {
			t.Fatalf("expected F401 diagnostic, got:\nstdout=%s\nstderr=%s", out.String(), errBuf.String())
		}
	})

	t.Run("clean-script-leaves-no-pycache", func(t *testing.T) {
		tmp := t.TempDir()
		modDir := filepath.Join(tmp, "modules")
		if err := os.MkdirAll(modDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modDir, "ok.py"), []byte("def greet(name: str) -> str:\n    return f'hi {name}'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", tmp}, &out, &errBuf); code != 0 {
			t.Fatalf("expected clean script to pass, got %d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
		if _, err := os.Stat(filepath.Join(modDir, "__pycache__")); !os.IsNotExist(err) {
			t.Fatal("expected zero __pycache__ pollution inside target directory")
		}
	})
}
