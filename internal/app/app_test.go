package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/bloom-and-co/slack-watch/internal/profilelock"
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
	for _, want := range []string{"slack-watch tail", "slack-watch doctor", "--no-state", "--include-self"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help missing %q:\n%s", want, stdout.String())
		}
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
