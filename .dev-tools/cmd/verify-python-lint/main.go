package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"colab-comfyui-cp-plugin-devtools/common/toolutil"
)

const (
	ruffBinEnvVar     = "RUFF_BIN"
	pythonBinEnvVar   = "PYTHON_BIN"
	pythonLintTimeout = 120 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fsFlag := flag.NewFlagSet("verify-python-lint", flag.ContinueOnError)
	fsFlag.SetOutput(stderr)
	root := fsFlag.String("root", ".", "目标仓库根目录")
	targetRel := fsFlag.String("target", "modules", "待检查的 Python 资产相对目录")
	ruffFlag := fsFlag.String("ruff-bin", "", "ruff 可执行文件路径（优先级：CLI > RUFF_BIN > PATH）")
	pythonFlag := fsFlag.String("python-bin", "", "python 可执行文件路径（优先级：CLI > PYTHON_BIN > PATH）")
	fsFlag.Usage = func() {
		_, _ = fmt.Fprintf(stdout, "用法: verify-python-lint [选项]\n\n对仓内嵌入 Python 脚本执行 ruff 规则检查与零 __pycache__ 污染的 py_compile 语法编译校验。\n")
		fsFlag.SetOutput(stdout)
		fsFlag.PrintDefaults()
	}

	if err := fsFlag.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fsFlag.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] 不支持额外位置参数: %s\n", strings.Join(fsFlag.Args(), " "))
		return 2
	}

	absRoot, err := toolutil.ResolveExistingDir(*root)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] %v\n", err)
		return 2
	}
	targetDir := filepath.Join(absRoot, filepath.FromSlash(strings.TrimSpace(*targetRel)))
	pyFiles, err := collectPythonFiles(targetDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] 扫描 Python 文件失败: %v\n", err)
		return 1
	}
	if len(pyFiles) == 0 {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] 目标目录 %q 下未发现任何 .py 脚本\n", targetDir)
		return 1
	}

	ruffBin, ruffSource, err := toolutil.ResolveBinary(*ruffFlag, ruffBinEnvVar, "ruff")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] %v\n", err)
		return 1
	}
	pythonBin, pySource, err := resolvePythonBinary(*pythonFlag)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] %v\n", err)
		return 1
	}

	if err := runCommand(absRoot, nil, stdout, stderr, ruffBin, "check", "--select", "E,F,B,BLE,SIM", "--ignore", "E501,BLE001", targetDir); err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] FAIL (ruff, source=%s): %v\n", ruffSource, err)
		return 1
	}

	pycacheDir, err := os.MkdirTemp("", "verify-python-lint-pycache-*")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] 创建临时 pycache 目录失败: %v\n", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(pycacheDir) }()

	compileArgs := append([]string{"-m", "py_compile"}, pyFiles...)
	compileEnv := toolutil.MergeEnv(os.Environ(), map[string]string{
		"PYTHONPYCACHEPREFIX": pycacheDir,
	}, nil)
	if err := runCommand(absRoot, compileEnv, stdout, stderr, pythonBin, compileArgs...); err != nil {
		_, _ = fmt.Fprintf(stderr, "[verify-python-lint] FAIL (py_compile, source=%s): %v\n", pySource, err)
		return 1
	}

	_, _ = fmt.Fprintf(stdout, "[verify-python-lint] PASS (files=%d, ruff=%s, python=%s)\n", len(pyFiles), ruffSource, pySource)
	return 0
}

func resolvePythonBinary(cliFlag string) (string, toolutil.BinarySource, error) {
	candidates := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		candidates = []string{"python", "python3"}
	}
	if strings.TrimSpace(cliFlag) != "" || strings.TrimSpace(os.Getenv(pythonBinEnvVar)) != "" {
		return toolutil.ResolveBinary(cliFlag, pythonBinEnvVar, candidates[0])
	}
	var lastErr error
	for _, name := range candidates {
		bin, src, err := toolutil.ResolveBinary("", "", name)
		if err == nil {
			return bin, src, nil
		}
		lastErr = err
	}
	return "", "", lastErr
}

func collectPythonFiles(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("目标路径 %q 不是目录", dir)
	}
	var files []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != dir && (d.Name() == "__pycache__" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".py") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func runCommand(workDir string, env []string, stdout, stderr io.Writer, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), pythonLintTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = workDir
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
