package settings

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPrecedenceAndProjectDefaults(t *testing.T) {
	workDir := t.TempDir()
	configDir := t.TempDir()
	writeSecretFile(t, filepath.Join(workDir, ".env"), "SLACK_APP_TOKEN=env-app\nSLACK_BOT_TOKEN=env-bot\nIGNORED=value\n")
	writeSecretFile(t, filepath.Join(configDir, "slack-watch", "config.yaml"), `credentials:
  app_token: config-app
  bot_token: config-bot
`)
	writeFile(t, filepath.Join(workDir, ".slack-watch.yaml"), 0o644, `tail:
  channel: local-channel
  profile: local-profile
  no_state: true
  include_self: true
`)

	values, err := Load(Options{
		WorkDir:       workDir,
		UserConfigDir: configDir,
		LookupEnv: func(key string) string {
			if key == "SLACK_APP_TOKEN" {
				return "process-app"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if values.AppToken != "process-app" || values.BotToken != "config-bot" {
		t.Fatalf("credentials = app:%q bot:%q", values.AppToken, values.BotToken)
	}
	if values.Tail.Channel != "local-channel" || values.Tail.Profile != "local-profile" ||
		!values.Tail.NoState || !values.Tail.IncludeSelf {
		t.Fatalf("tail defaults = %+v", values.Tail)
	}
}

func TestLoadDotenvDoesNotExportValues(t *testing.T) {
	workDir := t.TempDir()
	writeSecretFile(t, filepath.Join(workDir, ".env"), "SLACK_APP_TOKEN='file-app'\nSLACK_BOT_TOKEN=\"file-bot\"\n")
	t.Setenv("SLACK_APP_TOKEN", "")
	t.Setenv("SLACK_BOT_TOKEN", "")

	values, err := Load(Options{WorkDir: workDir, UserConfigDir: t.TempDir()})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if values.AppToken != "file-app" || values.BotToken != "file-bot" {
		t.Fatalf("credentials = app:%q bot:%q", values.AppToken, values.BotToken)
	}
	if os.Getenv("SLACK_APP_TOKEN") != "" || os.Getenv("SLACK_BOT_TOKEN") != "" {
		t.Fatal("dotenv values were exported to the process environment")
	}
}

func TestLoadRejectsUnsafeSecretFileModeWithoutLeakingToken(t *testing.T) {
	workDir := t.TempDir()
	path := filepath.Join(workDir, ".env")
	writeFile(t, path, 0o644, "SLACK_APP_TOKEN=xapp-do-not-print\n")

	_, err := Load(Options{WorkDir: workDir, UserConfigDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "xapp-do-not-print") {
		t.Fatalf("error leaked token: %v", err)
	}
}

func TestLoadRejectsSecretSymlink(t *testing.T) {
	workDir := t.TempDir()
	target := filepath.Join(t.TempDir(), "tokens")
	writeSecretFile(t, target, "SLACK_APP_TOKEN=xapp\n")
	if err := os.Symlink(target, filepath.Join(workDir, ".env")); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	_, err := Load(Options{WorkDir: workDir, UserConfigDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadRejectsProjectCredentialsAndUnknownFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "credentials", body: "credentials:\n  app_token: xapp-do-not-print\n"},
		{name: "unknown", body: "tail:\n  unexpected: true\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeFile(t, filepath.Join(workDir, ".slack-watch.yaml"), 0o644, tc.body)
			_, err := Load(Options{WorkDir: workDir, UserConfigDir: t.TempDir()})
			if err == nil {
				t.Fatal("Load succeeded")
			}
			if strings.Contains(err.Error(), "xapp-do-not-print") {
				t.Fatalf("error leaked token: %v", err)
			}
		})
	}
}

func TestLoadRejectsTailDefaultsInUserConfig(t *testing.T) {
	configDir := t.TempDir()
	writeSecretFile(t, filepath.Join(configDir, "slack-watch", "config.yaml"), "tail:\n  channel: should-not-load\n")
	_, err := Load(Options{WorkDir: t.TempDir(), UserConfigDir: configDir})
	if err == nil {
		t.Fatal("Load succeeded")
	}
}

func TestLoadRejectsUnsafeUserConfigMode(t *testing.T) {
	configDir := t.TempDir()
	writeFile(t, filepath.Join(configDir, "slack-watch", "config.yaml"), 0o644, "credentials:\n  app_token: xapp-do-not-print\n")
	_, err := Load(Options{WorkDir: t.TempDir(), UserConfigDir: configDir})
	if err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "xapp-do-not-print") {
		t.Fatalf("error leaked token: %v", err)
	}
}

func TestLoadDetectsGitThroughSymlinkedAncestor(t *testing.T) {
	repo := newGitRepo(t, false, true)
	nested := filepath.Join(repo, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	writeSecretFile(t, filepath.Join(nested, ".env"), "SLACK_APP_TOKEN=xapp\n")
	link := filepath.Join(t.TempDir(), "linked-workdir")
	if err := os.Symlink(nested, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	_, err := Load(Options{WorkDir: link, UserConfigDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), ".gitignore") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadTreatsGitignoreSourceAsLiteralPath(t *testing.T) {
	repo := newGitRepo(t, false, true)
	trackedDir := filepath.Join(repo, "starXdir")
	writeFile(t, filepath.Join(trackedDir, ".gitignore"), 0o644, "# tracked decoy\n")
	runGit(t, repo, "add", "--", ":(literal)starXdir/.gitignore")
	runGit(t, repo, "commit", "-qm", "track decoy ignore")

	workDir := filepath.Join(repo, "star*dir")
	writeFile(t, filepath.Join(workDir, ".gitignore"), 0o644, ".env\n")
	writeSecretFile(t, filepath.Join(workDir, ".env"), "SLACK_APP_TOKEN=xapp\n")
	_, err := Load(Options{WorkDir: workDir, UserConfigDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), ".gitignore") {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateOpenedSecretRejectsReplacement(t *testing.T) {
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")
	writeSecretFile(t, first, "first")
	writeSecretFile(t, second, "second")
	before, err := os.Lstat(first)
	if err != nil {
		t.Fatalf("Lstat: %v", err)
	}
	opened, err := os.Open(second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.Close()
	after, err := opened.Stat()
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if err := validateOpenedSecret(before, after); err == nil {
		t.Fatal("replacement was accepted")
	}
}

func TestValidatePreOpenSecretRejectsSymlinkBeforeOpen(t *testing.T) {
	target := filepath.Join(t.TempDir(), "target")
	link := filepath.Join(t.TempDir(), "link")
	writeSecretFile(t, target, "secret")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat: %v", err)
	}
	if err := validatePreOpenSecret(info); err == nil {
		t.Fatal("symlink was accepted before open")
	}
}

func TestLoadRequiresTrackedGitignoreRule(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ignoreFile  bool
		trackIgnore bool
		trackEnv    bool
		missingGit  bool
		wantError   string
	}{
		{name: "ignored", ignoreFile: true, trackIgnore: true},
		{name: "unignored", trackIgnore: true, wantError: ".gitignore"},
		{name: "untracked ignore file", ignoreFile: true, wantError: ".gitignore"},
		{name: "tracked secret", ignoreFile: true, trackIgnore: true, trackEnv: true, wantError: "tracked"},
		{name: "git unavailable", ignoreFile: true, trackIgnore: true, missingGit: true, wantError: "cannot verify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newGitRepo(t, tc.ignoreFile, tc.trackIgnore)
			writeSecretFile(t, filepath.Join(repo, ".env"), "SLACK_APP_TOKEN=xapp\nSLACK_BOT_TOKEN=xoxb\n")
			if tc.trackEnv {
				runGit(t, repo, "add", "-f", ".env")
			}

			gitBinary := ""
			if tc.missingGit {
				gitBinary = filepath.Join(t.TempDir(), "missing-git")
			}
			values, err := Load(Options{WorkDir: repo, UserConfigDir: t.TempDir(), GitBinary: gitBinary})
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if values.AppToken != "xapp" || values.BotToken != "xoxb" {
					t.Fatalf("credentials = app:%q bot:%q", values.AppToken, values.BotToken)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %v, want containing %q", err, tc.wantError)
			}
		})
	}
}

func newGitRepo(t *testing.T, ignoreEnv bool, trackIgnore bool) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required for this test: %v", err)
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.name", "slack-watch test")
	runGit(t, repo, "config", "user.email", "slack-watch-test@users.noreply.github.com")
	body := "# project ignores\n"
	if ignoreEnv {
		body += ".env\n"
	}
	writeFile(t, filepath.Join(repo, ".gitignore"), 0o644, body)
	if trackIgnore {
		runGit(t, repo, "add", ".gitignore")
		runGit(t, repo, "commit", "-qm", "test fixture")
	}
	return repo
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func writeSecretFile(t *testing.T, path string, body string) {
	t.Helper()
	writeFile(t, path, 0o600, body)
}

func writeFile(t *testing.T, path string, mode os.FileMode, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}
