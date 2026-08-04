package updater

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRunDownloadsBootstrapBeforeExecutingIt(t *testing.T) {
	tempDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	var downloadedPath string
	var calls []string

	err := Run(t.Context(), Config{
		Stdout:  &stdout,
		Stderr:  &stderr,
		TempDir: tempDir,
		Environ: func() []string {
			return []string{
				"PATH=/usr/bin",
				"SLACK_WATCH_VERSION=v9.8.7",
				"SLACK_APP_TOKEN=xapp-must-not-pass",
				"SLACK_BOT_TOKEN=xoxb-must-not-pass",
				"UNRELATED_SECRET=must-not-pass",
			}
		},
		Executable: func() (string, error) {
			return "/linked/bin/slack-watch", nil
		},
		EvalSymlinks: func(path string) (string, error) {
			if path != "/linked/bin/slack-watch" {
				t.Fatalf("EvalSymlinks path = %q", path)
			}
			return "/opt/slack-watch/bin/slack-watch", nil
		},
		RunCommand: func(_ context.Context, name string, args []string, env []string, out io.Writer, errOut io.Writer) error {
			calls = append(calls, name)
			for _, key := range []string{"SLACK_APP_TOKEN", "SLACK_BOT_TOKEN", "UNRELATED_SECRET"} {
				if got := envValue(env, key); got != "" {
					t.Fatalf("%s was passed to %s", key, name)
				}
			}
			switch name {
			case "curl":
				if len(args) != 7 || !reflect.DeepEqual(args[:5], []string{"--proto", "=https", "--tlsv1.2", "-fsSL", "-o"}) || args[6] != BootstrapURL {
					t.Fatalf("curl args = %#v", args)
				}
				downloadedPath = args[5]
				return os.WriteFile(downloadedPath, []byte("echo bootstrap\n"), 0o600)
			case "sh":
				if len(args) != 1 || args[0] != downloadedPath {
					t.Fatalf("sh args = %#v, downloaded = %q", args, downloadedPath)
				}
				data, err := os.ReadFile(downloadedPath)
				if err != nil || string(data) != "echo bootstrap\n" {
					t.Fatalf("bootstrap at execution = %q, err = %v", data, err)
				}
				if got := envValue(env, "SLACK_WATCH_INSTALL_DIR"); got != "/opt/slack-watch/bin" {
					t.Fatalf("SLACK_WATCH_INSTALL_DIR = %q", got)
				}
				if got := envValue(env, "SLACK_WATCH_VERSION"); got != "v9.8.7" {
					t.Fatalf("SLACK_WATCH_VERSION = %q", got)
				}
				_, _ = io.WriteString(out, "installed update\n")
				return nil
			default:
				t.Fatalf("unexpected command %q", name)
				return nil
			}
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !reflect.DeepEqual(calls, []string{"curl", "sh"}) {
		t.Fatalf("calls = %#v", calls)
	}
	if stdout.String() != "installed update\n" || stderr.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(downloadedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary bootstrap still exists: %v", err)
	}
}

func TestRunPreservesExplicitInstallDirectory(t *testing.T) {
	executableCalled := false
	err := Run(t.Context(), Config{
		TempDir: t.TempDir(),
		Environ: func() []string {
			return []string{
				"SLACK_WATCH_INSTALL_DIR=/custom/bin",
				"SLACK_WATCH_VERSION=v1.2.3",
				"SLACK_APP_TOKEN=xapp-must-not-pass",
				"SLACK_BOT_TOKEN=xoxb-must-not-pass",
			}
		},
		Executable: func() (string, error) {
			executableCalled = true
			return "", errors.New("should not resolve executable")
		},
		RunCommand: successfulCommands(t, func(env []string) {
			if got := envValue(env, "SLACK_WATCH_INSTALL_DIR"); got != "/custom/bin" {
				t.Fatalf("SLACK_WATCH_INSTALL_DIR = %q", got)
			}
			if got := envValue(env, "SLACK_WATCH_VERSION"); got != "v1.2.3" {
				t.Fatalf("SLACK_WATCH_VERSION = %q", got)
			}
			if envValue(env, "SLACK_APP_TOKEN") != "" || envValue(env, "SLACK_BOT_TOKEN") != "" {
				t.Fatal("Slack tokens were passed to bootstrap")
			}
		}),
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if executableCalled {
		t.Fatal("Executable called with explicit install directory")
	}
}

func TestSafeEnvironmentAllowsOnlyUpdaterRuntimeVariables(t *testing.T) {
	env := safeEnvironment([]string{
		"PATH=/usr/bin",
		"HOME=/home/test",
		"TMPDIR=/tmp/test",
		"HTTPS_PROXY=http://proxy.example",
		"SSL_CERT_FILE=/cert.pem",
		"SLACK_WATCH_INSTALL_DIR=/custom/bin",
		"SLACK_WATCH_VERSION=v1.2.3",
		"SLACK_APP_TOKEN=xapp-secret",
		"SLACK_BOT_TOKEN=xoxb-secret",
		"AWS_SECRET_ACCESS_KEY=unrelated-secret",
	})
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "HTTPS_PROXY", "SSL_CERT_FILE", "SLACK_WATCH_INSTALL_DIR", "SLACK_WATCH_VERSION"} {
		if envValue(env, key) == "" {
			t.Fatalf("allowed variable %s missing from %#v", key, env)
		}
	}
	for _, key := range []string{"SLACK_APP_TOKEN", "SLACK_BOT_TOKEN", "AWS_SECRET_ACCESS_KEY"} {
		if envValue(env, key) != "" {
			t.Fatalf("secret variable %s present in %#v", key, env)
		}
	}
}

func TestRunFailurePathsKeepDiagnosticsAndCleanUp(t *testing.T) {
	tests := []struct {
		name       string
		command    func(context.Context, string, []string, []string, io.Writer, io.Writer) error
		wantError  string
		wantStderr string
		wantCalls  int
	}{
		{
			name: "download",
			command: func(_ context.Context, name string, _ []string, _ []string, _ io.Writer, stderr io.Writer) error {
				_, _ = io.WriteString(stderr, "curl failed\n")
				return errors.New("exit 22")
			},
			wantError:  "download bootstrap",
			wantStderr: "curl failed",
			wantCalls:  1,
		},
		{
			name: "empty bootstrap",
			command: func(_ context.Context, name string, _ []string, _ []string, _ io.Writer, _ io.Writer) error {
				if name != "curl" {
					t.Fatalf("unexpected command %q", name)
				}
				return nil
			},
			wantError: "downloaded bootstrap is empty",
			wantCalls: 1,
		},
		{
			name: "installer",
			command: func(_ context.Context, name string, args []string, _ []string, _ io.Writer, stderr io.Writer) error {
				if name == "curl" {
					return os.WriteFile(args[5], []byte("exit 1\n"), 0o600)
				}
				_, _ = io.WriteString(stderr, "installer failed\n")
				return errors.New("exit 1")
			},
			wantError:  "run bootstrap",
			wantStderr: "installer failed",
			wantCalls:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			var stderr bytes.Buffer
			calls := 0
			err := Run(t.Context(), Config{
				Stderr:  &stderr,
				TempDir: tempDir,
				Environ: func() []string { return []string{"SLACK_WATCH_INSTALL_DIR=/tmp/bin"} },
				RunCommand: func(ctx context.Context, name string, args []string, env []string, stdout, errOut io.Writer) error {
					calls++
					return tt.command(ctx, name, args, env, stdout, errOut)
				},
			})
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("error = %v, want %q", err, tt.wantError)
			}
			if calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tt.wantCalls)
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
			entries, readErr := os.ReadDir(tempDir)
			if readErr != nil || len(entries) != 0 {
				t.Fatalf("temporary files = %v, err = %v", entries, readErr)
			}
		})
	}
}

func TestRunRejectsReplacedBootstrapFile(t *testing.T) {
	tempDir := t.TempDir()
	payload := filepath.Join(tempDir, "payload")
	if err := os.WriteFile(payload, []byte("echo replaced\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commands := 0
	err := Run(t.Context(), Config{
		TempDir: tempDir,
		Environ: func() []string { return []string{"SLACK_WATCH_INSTALL_DIR=/tmp/bin"} },
		RunCommand: func(_ context.Context, name string, args []string, _ []string, _ io.Writer, _ io.Writer) error {
			commands++
			if name != "curl" {
				t.Fatalf("unexpected command %q", name)
			}
			if err := os.Remove(args[5]); err != nil {
				return err
			}
			return os.Symlink(payload, args[5])
		},
	})
	if err == nil || !strings.Contains(err.Error(), "downloaded bootstrap is not an unchanged mode-0600 regular file") {
		t.Fatalf("error = %v", err)
	}
	if commands != 1 {
		t.Fatalf("commands = %d", commands)
	}
	data, readErr := os.ReadFile(payload)
	if readErr != nil || string(data) != "echo replaced\n" {
		t.Fatalf("payload = %q, err = %v", data, readErr)
	}
}

func successfulCommands(t *testing.T, checkEnv func([]string)) func(context.Context, string, []string, []string, io.Writer, io.Writer) error {
	t.Helper()
	return func(_ context.Context, name string, args []string, env []string, _ io.Writer, _ io.Writer) error {
		switch name {
		case "curl":
			return os.WriteFile(args[5], []byte("echo ok\n"), 0o600)
		case "sh":
			checkEnv(env)
			return nil
		default:
			t.Fatalf("unexpected command %q", name)
			return nil
		}
	}
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}

func TestResolvedInstallDirectoryUsesExecutableDirectory(t *testing.T) {
	got, err := resolvedInstallDirectory(
		func() (string, error) { return filepath.Join("linked", "slack-watch"), nil },
		func(path string) (string, error) {
			if path != filepath.Join("linked", "slack-watch") {
				t.Fatalf("path = %q", path)
			}
			return filepath.Join(string(filepath.Separator), "real", "bin", "slack-watch"), nil
		},
	)
	if err != nil {
		t.Fatalf("resolvedInstallDirectory failed: %v", err)
	}
	want := filepath.Join(string(filepath.Separator), "real", "bin")
	if got != want {
		t.Fatalf("directory = %q, want %q", got, want)
	}
}
