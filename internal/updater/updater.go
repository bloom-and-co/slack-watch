package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const BootstrapURL = "https://slack-watch.aboutme.style"

type RunCommand func(context.Context, string, []string, []string, io.Writer, io.Writer) error

type Config struct {
	Stdout       io.Writer
	Stderr       io.Writer
	TempDir      string
	Environ      func() []string
	Executable   func() (string, error)
	EvalSymlinks func(string) (string, error)
	RunCommand   RunCommand
}

func Run(ctx context.Context, cfg Config) error {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	environ := cfg.Environ
	if environ == nil {
		environ = os.Environ
	}
	env := safeEnvironment(environ())
	if environmentValue(env, "SLACK_WATCH_INSTALL_DIR") == "" {
		executable := cfg.Executable
		if executable == nil {
			executable = os.Executable
		}
		evalSymlinks := cfg.EvalSymlinks
		if evalSymlinks == nil {
			evalSymlinks = filepath.EvalSymlinks
		}
		installDir, err := resolvedInstallDirectory(executable, evalSymlinks)
		if err != nil {
			return err
		}
		env = setEnvironmentValue(env, "SLACK_WATCH_INSTALL_DIR", installDir)
	}

	bootstrap, err := os.CreateTemp(cfg.TempDir, "slack-watch-update.*")
	if err != nil {
		return fmt.Errorf("create bootstrap file: %w", err)
	}
	bootstrapPath := bootstrap.Name()
	bootstrapInfo, err := bootstrap.Stat()
	if err != nil {
		_ = bootstrap.Close()
		_ = os.Remove(bootstrapPath)
		return fmt.Errorf("inspect bootstrap file: %w", err)
	}
	if err := bootstrap.Close(); err != nil {
		_ = os.Remove(bootstrapPath)
		return fmt.Errorf("close bootstrap file: %w", err)
	}
	defer os.Remove(bootstrapPath)

	runCommand := cfg.RunCommand
	if runCommand == nil {
		runCommand = runProcess
	}
	curlArgs := []string{
		"--proto", "=https",
		"--tlsv1.2",
		"-fsSL",
		"-o", bootstrapPath,
		BootstrapURL,
	}
	if err := runCommand(ctx, "curl", curlArgs, env, stdout, stderr); err != nil {
		return fmt.Errorf("download bootstrap: %w", err)
	}
	info, err := os.Lstat(bootstrapPath)
	if err != nil {
		return fmt.Errorf("inspect downloaded bootstrap: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || !os.SameFile(bootstrapInfo, info) {
		return errors.New("downloaded bootstrap is not an unchanged mode-0600 regular file")
	}
	if info.Size() == 0 {
		return errors.New("downloaded bootstrap is empty")
	}
	if err := runCommand(ctx, "sh", []string{bootstrapPath}, env, stdout, stderr); err != nil {
		return fmt.Errorf("run bootstrap: %w", err)
	}
	return nil
}

func runProcess(ctx context.Context, name string, args []string, env []string, stdout io.Writer, stderr io.Writer) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = env
	command.Stdout = stdout
	command.Stderr = stderr
	return command.Run()
}

func resolvedInstallDirectory(executable func() (string, error), evalSymlinks func(string) (string, error)) (string, error) {
	path, err := executable()
	if err != nil {
		return "", fmt.Errorf("determine current executable: %w", err)
	}
	realPath, err := evalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve current executable: %w", err)
	}
	return filepath.Dir(realPath), nil
}

func environmentValue(env []string, key string) string {
	prefix := key + "="
	value := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			value = strings.TrimPrefix(entry, prefix)
		}
	}
	return value
}

func setEnvironmentValue(env []string, key string, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			result = append(result, entry)
		}
	}
	return append(result, prefix+value)
}

var allowedEnvironmentKeys = map[string]struct{}{
	"PATH": {}, "HOME": {}, "TMPDIR": {}, "TMP": {}, "TEMP": {}, "TZ": {},
	"LANG": {}, "LANGUAGE": {}, "LC_ALL": {}, "LC_COLLATE": {}, "LC_CTYPE": {},
	"LC_MESSAGES": {}, "LC_MONETARY": {}, "LC_NUMERIC": {}, "LC_TIME": {},
	"HTTP_PROXY": {}, "HTTPS_PROXY": {}, "NO_PROXY": {}, "ALL_PROXY": {},
	"http_proxy": {}, "https_proxy": {}, "no_proxy": {}, "all_proxy": {},
	"SSL_CERT_FILE": {}, "SSL_CERT_DIR": {}, "CURL_CA_BUNDLE": {},
	"SLACK_WATCH_INSTALL_DIR": {}, "SLACK_WATCH_VERSION": {},
}

func safeEnvironment(env []string) []string {
	result := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, allowed := allowedEnvironmentKeys[key]; allowed {
			result = append(result, entry)
		}
	}
	return result
}
