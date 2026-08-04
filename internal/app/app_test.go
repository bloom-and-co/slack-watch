package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bloom-and-co/slack-watch/internal/profilelock"
	"github.com/bloom-and-co/slack-watch/internal/settings"
	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/socketmode"
)

func TestHelpMentionsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), Config{
		Args:   []string{"--help"},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{
		"SYNOPSIS",
		"COMMANDS",
		"TAIL OPTIONS",
		"UPDATE BEHAVIOR",
		"SLACK APP REQUIREMENTS",
		"CONFIGURATION PRECEDENCE",
		"CONFIGURATION FILES",
		"CREDENTIAL FILE SAFETY",
		"PROJECT CONFIG",
		"CHANNEL PREFLIGHT",
		"OUTPUT CONTRACT",
		"FILTERING AND DELIVERY",
		"PROCESS AND STATE",
		"EXIT CODES",
		"EXAMPLES",
		"NOT IMPLEMENTED",
		"slack-watch tail",
		"slack-watch doctor",
		"slack-watch update",
		"This command accepts no arguments",
		"does not read Slack",
		"https://slack-watch.aboutme.style",
		"HTTPS-only",
		"mode-0600",
		"never piped directly",
		"symlink-resolved directory",
		"SLACK_WATCH_INSTALL_DIR",
		"SLACK_WATCH_VERSION",
		"downloaded bootstrap is removed",
		"Slack tokens and unrelated environment variables are not passed",
		"predates the update command",
		"--no-state",
		"--include-self",
		"--channel ID_OR_NAME",
		"--once",
		"--max-events N",
		"--profile NAME",
		`must not be empty, ".", or ".."`,
		`must not contain "/" or "\\"`,
		"SLACK_APP_TOKEN",
		"SLACK_BOT_TOKEN",
		"app_token: xapp-...",
		"bot_token: xoxb-...",
		"optional export prefixes",
		"connections:write",
		"message.channels",
		"message.groups",
		"channels:history",
		"groups:history",
		"Process environment",
		"slack-watch/config.yaml",
		".env",
		".slack-watch.yaml",
		"tail.no_state",
		"0600",
		"tracked repository .gitignore",
		"conversations.history",
		"conversations.list",
		"does not filter the live stream",
		"slack-watch.event.v1",
		"thread_ts",
		"root_ts",
		"mimetype",
		"private download URLs are not emitted",
		"stdout",
		"stderr",
		"only this Slack App's own messages are excluded by default",
		"Messages from other bots remain eligible",
		"message_changed",
		"message_deleted",
		"Socket read failures cause a reconnect",
		"deduplicated in memory",
		"one tail process per profile",
		"does not select a Slack workspace",
		"SIGINT",
		"0   success",
		"70  internal, update, lock/profile, Socket Mode, or stdout write error",
		"78  missing or unsafe configuration",
		"SQLite catch-up",
		"slack-watch post/reply/thread/reaction",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestAllHelpEntrypointsReturnIdenticalText(t *testing.T) {
	var expected string
	for _, args := range [][]string{
		{}, {"-h"}, {"--help"}, {"help"},
		{"doctor", "-h"}, {"doctor", "--help"}, {"doctor", "help"},
		{"tail", "-h"}, {"tail", "--help"}, {"tail", "help"},
		{"update", "-h"}, {"update", "--help"}, {"update", "help"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), Config{Args: args, Stdout: &stdout, Stderr: &stderr})
		if code != ExitOK || stderr.Len() != 0 {
			t.Fatalf("args=%v exit=%d stderr=%q", args, code, stderr.String())
		}
		if expected == "" {
			expected = stdout.String()
			continue
		}
		if stdout.String() != expected {
			t.Fatalf("args=%v returned different help", args)
		}
	}
}

func TestHelpDoesNotLoadSettings(t *testing.T) {
	for _, args := range [][]string{
		{}, {"-h"}, {"--help"}, {"help"},
		{"doctor", "-h"}, {"doctor", "--help"}, {"doctor", "help"},
		{"tail", "-h"}, {"tail", "--help"}, {"tail", "help"},
		{"update", "-h"}, {"update", "--help"}, {"update", "help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			loaderCalled := false
			client := &fakeClient{}
			code := Run(context.Background(), Config{
				Args: args,
				LoadSettings: func() (settings.Values, error) {
					loaderCalled = true
					return settings.Values{}, errFakeSlack("should not load")
				},
				Stdout: &stdout,
				Stderr: &stderr,
				Client: client,
			})
			if code != ExitOK || loaderCalled || client.authCalls != 0 {
				t.Fatalf("exit=%d loaderCalled=%v authCalls=%d stderr=%q", code, loaderCalled, client.authCalls, stderr.String())
			}
		})
	}
}

func TestUpdateBypassesSettingsAndSlack(t *testing.T) {
	var stdout, stderr bytes.Buffer
	loaderCalled := false
	updateCalled := false
	client := &fakeClient{}
	code := Run(t.Context(), Config{
		Args: []string{"update"},
		LoadSettings: func() (settings.Values, error) {
			loaderCalled = true
			return settings.Values{}, errFakeSlack("should not load")
		},
		RunUpdate: func(_ context.Context, out io.Writer, _ io.Writer) error {
			updateCalled = true
			_, _ = io.WriteString(out, "installed update\n")
			return nil
		},
		Stdout: &stdout,
		Stderr: &stderr,
		Client: client,
	})
	if code != ExitOK || loaderCalled || !updateCalled || client.authCalls != 0 {
		t.Fatalf("exit=%d loader=%v update=%v auth=%d stderr=%q", code, loaderCalled, updateCalled, client.authCalls, stderr.String())
	}
	if stdout.String() != "installed update\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestUpdateFailureReturnsInternalAndPreservesDiagnostics(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), Config{
		Args: []string{"update"},
		RunUpdate: func(_ context.Context, _ io.Writer, errOut io.Writer) error {
			_, _ = io.WriteString(errOut, "curl failed\n")
			return errors.New("download bootstrap: exit 22")
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != ExitInternal {
		t.Fatalf("exit = %d, want %d", code, ExitInternal)
	}
	if got := stderr.String(); !strings.Contains(got, "curl failed") || !strings.Contains(got, "update failed: download bootstrap") {
		t.Fatalf("stderr = %q", got)
	}
}

func TestUpdateRejectsArguments(t *testing.T) {
	var stderr bytes.Buffer
	updateCalled := false
	code := Run(t.Context(), Config{
		Args: []string{"update", "unexpected"},
		RunUpdate: func(context.Context, io.Writer, io.Writer) error {
			updateCalled = true
			return nil
		},
		Stderr: &stderr,
	})
	if code != ExitUsage || updateCalled || !strings.Contains(stderr.String(), "update accepts no arguments") {
		t.Fatalf("exit=%d update=%v stderr=%q", code, updateCalled, stderr.String())
	}
}

func TestConfigFailureStopsBeforeSlackClient(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{}
	code := Run(context.Background(), Config{
		Args: []string{"doctor"},
		LoadSettings: func() (settings.Values, error) {
			return settings.Values{}, errFakeSlack("unsafe credential file")
		},
		Stdout: &stdout,
		Stderr: &stderr,
		Client: client,
	})
	if code != ExitConfig || client.authCalls != 0 {
		t.Fatalf("exit=%d authCalls=%d stderr=%q", code, client.authCalls, stderr.String())
	}
}

func TestTailUsesSettingsDefaultsAndCLIOverrides(t *testing.T) {
	var stdout, stderr bytes.Buffer
	lockDir := t.TempDir()
	yamlLock, err := profilelock.Acquire(lockDir + "/yaml-profile.lock")
	if err != nil {
		t.Fatalf("Acquire YAML profile lock: %v", err)
	}
	defer yamlLock.Close()
	client := &fakeClient{
		identity:           slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		resolvedChannelID:  "C1",
		expectedResolveRaw: "cli-channel",
	}
	code := Run(context.Background(), Config{
		Args: []string{"tail", "--channel", "cli-channel", "--profile", "cli-profile", "--include-self=false"},
		LoadSettings: func() (settings.Values, error) {
			return settings.Values{
				AppToken: "xapp",
				BotToken: "xoxb",
				Tail: settings.Tail{
					Channel:     "yaml-channel",
					Profile:     "yaml-profile",
					NoState:     true,
					IncludeSelf: true,
				},
			}, nil
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: lockDir,
		RunSocketMode: func(_ context.Context, runner socketmode.Runner) error {
			if runner.IncludeSelf {
				t.Fatal("CLI include-self=false did not override YAML")
			}
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if client.nameResolutions != 1 || client.checkedChannel != "C1" {
		t.Fatalf("channel resolution/check = resolutions:%d checked:%q", client.nameResolutions, client.checkedChannel)
	}
}

func TestTailUsesSettingsChannelDefault(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:           slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		resolvedChannelID:  "C1",
		expectedResolveRaw: "yaml-channel",
	}
	code := Run(context.Background(), Config{
		Args: []string{"tail"},
		LoadSettings: func() (settings.Values, error) {
			return settings.Values{
				AppToken: "xapp",
				BotToken: "xoxb",
				Tail: settings.Tail{
					Channel: "yaml-channel",
					NoState: true,
				},
			}, nil
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(context.Context, socketmode.Runner) error {
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if client.nameResolutions != 1 || client.checkedChannel != "C1" {
		t.Fatalf("channel resolution/check = resolutions:%d checked:%q", client.nameResolutions, client.checkedChannel)
	}
}

func TestDoctorPrintsIdentityWithoutToken(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:  slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		socketURL: "ws://example.test",
	}
	code := Run(context.Background(), Config{
		Args:   []string{"doctor"},
		Env:    mapEnv{"SLACK_APP_TOKEN": "xapp-secret", "SLACK_BOT_TOKEN": "xoxb-secret"},
		Stdout: &stdout,
		Stderr: &stderr,
		Client: client,
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	got := stdout.String()
	if !strings.Contains(got, `"team_id":"T1"`) ||
		!strings.Contains(got, `"bot_user_id":"UBOT"`) ||
		!strings.Contains(got, `"bot_id":"BBOT"`) {
		t.Fatalf("doctor output = %s", got)
	}
	if strings.Contains(got, "xapp-secret") || strings.Contains(got, "xoxb-secret") ||
		strings.Contains(stderr.String(), "xapp-secret") || strings.Contains(stderr.String(), "xoxb-secret") {
		t.Fatalf("token leaked stdout=%q stderr=%q", got, stderr.String())
	}
}

func TestTailRequiresNoStateForInitialTicket(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), Config{
		Args:   []string{"tail"},
		Env:    mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout: &stdout,
		Stderr: &stderr,
		Client: &fakeClient{},
	})
	if code != ExitConfig {
		t.Fatalf("exit = %d, want %d", code, ExitConfig)
	}
	if !strings.Contains(stderr.String(), "--no-state") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestTailRejectsProfilePathTraversal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--profile", "../other"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  &fakeClient{},
		LockDir: t.TempDir(),
	})
	if code != ExitInternal {
		t.Fatalf("exit = %d, want %d", code, ExitInternal)
	}
	if !strings.Contains(stderr.String(), "invalid profile") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestTailAlreadyRunningSkipsAuth(t *testing.T) {
	var stdout, stderr bytes.Buffer
	lockDir := t.TempDir()
	lock, err := profilelock.Acquire(lockDir + "/default.lock")
	if err != nil {
		t.Fatalf("Acquire lock: %v", err)
	}
	defer lock.Close()

	client := &fakeClient{}
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: lockDir,
	})
	if code != ExitAlreadyRunning {
		t.Fatalf("exit = %d, want %d; stderr=%s", code, ExitAlreadyRunning, stderr.String())
	}
	if client.authCalls != 0 {
		t.Fatalf("auth calls = %d, want 0", client.authCalls)
	}
}

func TestTailChecksChannelBeforeSocketMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:  slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		socketURL: "ws://example.test",
	}
	runnerCalled := false
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--channel", "C123"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(ctx context.Context, runner socketmode.Runner) error {
			runnerCalled = true
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if client.channelChecks != 1 || client.checkedChannel != "C123" {
		t.Fatalf("channel check count=%d channel=%q", client.channelChecks, client.checkedChannel)
	}
	if client.nameResolutions != 0 {
		t.Fatalf("name resolutions = %d, want 0", client.nameResolutions)
	}
	if !runnerCalled {
		t.Fatal("socket mode runner was not called")
	}
}

func TestTailResolvesChannelNameBeforeSocketMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:           slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		socketURL:          "ws://example.test",
		resolvedChannelID:  "C1",
		expectedResolveRaw: "example-channel",
	}
	runnerCalled := false
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--channel", "example-channel"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(ctx context.Context, runner socketmode.Runner) error {
			runnerCalled = true
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if client.nameResolutions != 1 {
		t.Fatalf("name resolutions = %d, want 1", client.nameResolutions)
	}
	if client.channelChecks != 1 || client.checkedChannel != "C1" {
		t.Fatalf("channel check count=%d channel=%q", client.channelChecks, client.checkedChannel)
	}
	if !runnerCalled {
		t.Fatal("socket mode runner was not called")
	}
}

func TestTailFallsBackToNameWhenIDLikeChannelFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:             slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		socketURL:            "ws://example.test",
		firstChannelCheckErr: errFakeSlack("channel_not_found"),
		resolvedChannelID:    "C2",
		expectedResolveRaw:   "C0123456789",
	}
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--channel", "C0123456789"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(ctx context.Context, runner socketmode.Runner) error {
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if client.nameResolutions != 1 {
		t.Fatalf("name resolutions = %d, want 1", client.nameResolutions)
	}
	if client.channelChecks != 2 || client.checkedChannel != "C2" {
		t.Fatalf("channel check count=%d channel=%q", client.channelChecks, client.checkedChannel)
	}
}

func TestTailFailsWhenChannelIsNotVisible(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:           slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		channelAccessError: errFakeSlack("channel_not_found"),
		nameResolveError:   errFakeSlack("missing_scope"),
	}
	runnerCalled := false
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--channel", "C123"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb-secret"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(ctx context.Context, runner socketmode.Runner) error {
			runnerCalled = true
			return nil
		},
	})
	if code != ExitAuthPermissions {
		t.Fatalf("exit = %d, want %d", code, ExitAuthPermissions)
	}
	if runnerCalled {
		t.Fatal("socket mode runner was called")
	}
	got := stderr.String()
	if !strings.Contains(got, "channel check failed") || !strings.Contains(got, "channel_not_found") {
		t.Fatalf("stderr = %q", got)
	}
	if strings.Contains(got, "xoxb-secret") {
		t.Fatalf("stderr exposed token: %q", got)
	}
}

func TestTailRunsSocketModeWithLock(t *testing.T) {
	var stdout, stderr bytes.Buffer
	client := &fakeClient{
		identity:  slackapi.Identity{TeamID: "T1", UserID: "UBOT", BotID: "BBOT"},
		socketURL: "ws://example.test",
	}
	runnerCalled := false
	code := Run(context.Background(), Config{
		Args:    []string{"tail", "--no-state", "--once"},
		Env:     mapEnv{"SLACK_APP_TOKEN": "xapp", "SLACK_BOT_TOKEN": "xoxb"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Client:  client,
		LockDir: t.TempDir(),
		RunSocketMode: func(ctx context.Context, runner socketmode.Runner) error {
			runnerCalled = true
			if runner.AppToken != "xapp" || runner.BotUserID != "UBOT" ||
				runner.BotID != "BBOT" || runner.MaxEvents != 1 {
				t.Fatalf("runner = %+v", runner)
			}
			return nil
		},
	})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !runnerCalled {
		t.Fatal("socket mode runner was not called")
	}
}

type fakeClient struct {
	identity             slackapi.Identity
	socketURL            string
	authCalls            int
	channelChecks        int
	checkedChannel       string
	channelAccessError   error
	firstChannelCheckErr error
	nameResolutions      int
	expectedResolveRaw   string
	resolvedChannelID    string
	nameResolveError     error
}

func (c *fakeClient) AuthTest(context.Context, string) (slackapi.Identity, error) {
	c.authCalls++
	return c.identity, nil
}

func (c *fakeClient) OpenSocketURL(context.Context, string) (string, error) {
	return c.socketURL, nil
}

func (c *fakeClient) CheckChannelAccess(_ context.Context, _ string, channelID string) error {
	c.channelChecks++
	c.checkedChannel = channelID
	if c.firstChannelCheckErr != nil && c.channelChecks == 1 {
		return c.firstChannelCheckErr
	}
	return c.channelAccessError
}

func (c *fakeClient) ResolveChannelName(_ context.Context, _ string, channel string) (string, error) {
	c.nameResolutions++
	if c.expectedResolveRaw != "" && channel != c.expectedResolveRaw {
		return "", errFakeSlack("unexpected resolve input: " + channel)
	}
	if c.nameResolveError != nil {
		return "", c.nameResolveError
	}
	return c.resolvedChannelID, nil
}

type errFakeSlack string

func (e errFakeSlack) Error() string { return string(e) }

type mapEnv map[string]string

func (m mapEnv) Getenv(key string) string { return m[key] }
