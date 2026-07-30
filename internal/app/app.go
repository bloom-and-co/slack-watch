package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bloom-and-co/slack-watch/internal/profilelock"
	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/socketmode"
)

const (
	ExitOK              = 0
	ExitUsage           = 2
	ExitInternal        = 70
	ExitAlreadyRunning  = 73
	ExitAuthPermissions = 77
	ExitConfig          = 78
)

type Env interface {
	Getenv(string) string
}

type osEnv struct{}

func (osEnv) Getenv(key string) string { return os.Getenv(key) }

type SlackClient interface {
	AuthTest(context.Context, string) (slackapi.Identity, error)
	OpenSocketURL(context.Context, string) (string, error)
	CheckChannelAccess(context.Context, string, string) error
	ResolveChannelName(context.Context, string, string) (string, error)
}

var slackChannelIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{2,}$`)

type Config struct {
	Args          []string
	Env           Env
	Stdout        io.Writer
	Stderr        io.Writer
	Client        SlackClient
	LockDir       string
	RunSocketMode func(context.Context, socketmode.Runner) error
}

func Run(ctx context.Context, cfg Config) int {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	env := cfg.Env
	if env == nil {
		env = osEnv{}
	}
	args := cfg.Args
	if len(args) == 0 {
		printHelp(stdout)
		return ExitOK
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printHelp(stdout)
		return ExitOK
	}

	client := cfg.Client
	if client == nil {
		client = slackapi.New(slackapi.ClientConfig{})
	}

	switch args[0] {
	case "doctor":
		return runDoctor(ctx, client, env, stdout, stderr)
	case "tail":
		return runTail(ctx, cfg, client, env, stdout, stderr, args[1:])
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[0])
		printHelp(stderr)
		return ExitUsage
	}
}

func runDoctor(ctx context.Context, client SlackClient, env Env, stdout io.Writer, stderr io.Writer) int {
	appToken, botToken, ok := requiredTokens(env, stderr)
	if !ok {
		return ExitConfig
	}
	identity, err := client.AuthTest(ctx, botToken)
	if err != nil {
		fmt.Fprintf(stderr, "auth.test failed: %v\n", err)
		return ExitAuthPermissions
	}
	if _, err := client.OpenSocketURL(ctx, appToken); err != nil {
		fmt.Fprintf(stderr, "Socket Mode check failed: %v\n", err)
		return ExitAuthPermissions
	}
	result := map[string]any{
		"ok":             true,
		"team_id":        identity.TeamID,
		"bot_user_id":    identity.UserID,
		"bot_id":         identity.BotID,
		"socket_mode_ok": true,
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		fmt.Fprintf(stderr, "write stdout: %v\n", err)
		return ExitInternal
	}
	return ExitOK
}

func runTail(ctx context.Context, cfg Config, client SlackClient, env Env, stdout io.Writer, stderr io.Writer, args []string) int {
	flags := flag.NewFlagSet("tail", flag.ContinueOnError)
	flags.SetOutput(stderr)
	noState := flags.Bool("no-state", false, "disable SQLite catch-up and stream live events only")
	includeSelf := flags.Bool("include-self", false, "include messages posted by this bot")
	once := flags.Bool("once", false, "exit after one emitted event")
	maxEvents := flags.Int("max-events", 0, "exit after N emitted events")
	profile := flags.String("profile", "default", "profile name for the tail lock")
	channel := flags.String("channel", "", "Slack channel ID to verify before streaming")
	if err := flags.Parse(args); err != nil {
		return ExitUsage
	}
	if !*noState {
		fmt.Fprintln(stderr, "stateful catch-up is not implemented in this ticket; pass --no-state")
		return ExitConfig
	}

	appToken, botToken, ok := requiredTokens(env, stderr)
	if !ok {
		return ExitConfig
	}

	lockPath, err := tailLockPath(cfg.LockDir, *profile)
	if err != nil {
		fmt.Fprintf(stderr, "tail lock path: %v\n", err)
		return ExitInternal
	}
	lock, err := profilelock.Acquire(lockPath)
	if err != nil {
		if profilelock.IsAlreadyRunning(err) {
			fmt.Fprintf(stderr, "tail already running for profile %q\n", *profile)
			return ExitAlreadyRunning
		}
		fmt.Fprintf(stderr, "tail lock failed: %v\n", err)
		return ExitInternal
	}
	defer lock.Close()

	identity, err := client.AuthTest(ctx, botToken)
	if err != nil {
		fmt.Fprintf(stderr, "auth.test failed: %v\n", err)
		return ExitAuthPermissions
	}
	if *channel != "" {
		if err := checkTailChannel(ctx, client, botToken, *channel); err != nil {
			fmt.Fprintf(stderr, "channel check failed for %s: %v\n", *channel, err)
			return ExitAuthPermissions
		}
	}

	limit := *maxEvents
	if *once {
		limit = 1
	}
	runner := socketmode.Runner{
		OpenSocketURL: client.OpenSocketURL,
		AppToken:      appToken,
		BotUserID:     identity.UserID,
		BotID:         identity.BotID,
		IncludeSelf:   *includeSelf,
		Out:           stdout,
		Err:           stderr,
		MaxEvents:     limit,
	}
	runSocketMode := cfg.RunSocketMode
	if runSocketMode == nil {
		runSocketMode = func(ctx context.Context, runner socketmode.Runner) error {
			return runner.Run(ctx)
		}
	}
	if err := runSocketMode(ctx, runner); err != nil {
		fmt.Fprintf(stderr, "tail failed: %v\n", err)
		return ExitInternal
	}
	return ExitOK
}

func checkTailChannel(ctx context.Context, client SlackClient, botToken string, channel string) error {
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return errors.New("channel is empty")
	}
	var directErr error
	if looksLikeSlackChannelID(channel) {
		directErr = client.CheckChannelAccess(ctx, botToken, channel)
		if directErr == nil {
			return nil
		}
	}

	channelID, err := client.ResolveChannelName(ctx, botToken, channel)
	if err != nil {
		if directErr != nil {
			return fmt.Errorf("direct channel check failed: %v; channel name lookup failed: %v", directErr, err)
		}
		return err
	}
	return client.CheckChannelAccess(ctx, botToken, channelID)
}

func looksLikeSlackChannelID(channel string) bool {
	return slackChannelIDPattern.MatchString(strings.TrimSpace(channel))
}

func requiredTokens(env Env, stderr io.Writer) (string, string, bool) {
	appToken := env.Getenv("SLACK_APP_TOKEN")
	botToken := env.Getenv("SLACK_BOT_TOKEN")
	missing := false
	if appToken == "" {
		fmt.Fprintln(stderr, "missing SLACK_APP_TOKEN")
		missing = true
	}
	if botToken == "" {
		fmt.Fprintln(stderr, "missing SLACK_BOT_TOKEN")
		missing = true
	}
	return appToken, botToken, !missing
}

func tailLockPath(lockDir string, profile string) (string, error) {
	if profile == "" || profile == "." || profile == ".." || strings.ContainsAny(profile, `/\`) {
		return "", errors.New("invalid profile")
	}
	if lockDir == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		lockDir = filepath.Join(cacheDir, "slack-watch")
	}
	return filepath.Join(lockDir, profile+".lock"), nil
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `slack-watch reads Slack Socket Mode events as NDJSON.

Usage:
  slack-watch tail --no-state [--include-self] [--channel ID_OR_NAME] [--once|--max-events N]
  slack-watch doctor

Commands:
  slack-watch tail      Stream live Slack message events to stdout as NDJSON.
  slack-watch doctor    Check Slack tokens, bot identity, and Socket Mode.

Tail options:
  --no-state            Required for this initial release; skip SQLite catch-up.
  --include-self        Include messages posted by this bot.
  --channel ID_OR_NAME  Verify the bot can read this Slack channel before streaming.
  --once                Exit after one emitted event.
  --max-events N        Exit after N emitted events.

Environment:
  SLACK_APP_TOKEN       Slack app-level token with connections:write.
  SLACK_BOT_TOKEN       Slack bot token for Web API calls and bot identity.
`)
}
