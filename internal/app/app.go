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
	"github.com/bloom-and-co/slack-watch/internal/settings"
	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/socketmode"
	"github.com/bloom-and-co/slack-watch/internal/updater"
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
	RunUpdate     func(context.Context, io.Writer, io.Writer) error
	LoadSettings  func() (settings.Values, error)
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
	if isHelpArg(args[0]) {
		printHelp(stdout)
		return ExitOK
	}
	if len(args) > 1 && (args[0] == "doctor" || args[0] == "tail" || args[0] == "update") && isHelpArg(args[1]) {
		printHelp(stdout)
		return ExitOK
	}

	switch args[0] {
	case "doctor", "tail", "update":
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[0])
		printHelp(stderr)
		return ExitUsage
	}
	if args[0] == "update" {
		if len(args) != 1 {
			fmt.Fprintln(stderr, "update accepts no arguments")
			return ExitUsage
		}
		runUpdate := cfg.RunUpdate
		if runUpdate == nil {
			runUpdate = func(ctx context.Context, stdout io.Writer, stderr io.Writer) error {
				return updater.Run(ctx, updater.Config{Stdout: stdout, Stderr: stderr})
			}
		}
		if err := runUpdate(ctx, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "update failed: %v\n", err)
			return ExitInternal
		}
		return ExitOK
	}

	defaults := settings.Tail{Profile: "default"}
	if cfg.LoadSettings != nil {
		loaded, err := cfg.LoadSettings()
		if err != nil {
			fmt.Fprintf(stderr, "configuration failed: %v\n", err)
			return ExitConfig
		}
		env = loadedEnv{Values: loaded, Fallback: env}
		defaults = loaded.Tail
	}

	client := cfg.Client
	if client == nil {
		client = slackapi.New(slackapi.ClientConfig{})
	}

	switch args[0] {
	case "doctor":
		return runDoctor(ctx, client, env, stdout, stderr)
	case "tail":
		return runTail(ctx, cfg, client, env, stdout, stderr, args[1:], defaults)
	}
	return ExitInternal
}

func isHelpArg(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

type loadedEnv struct {
	Values   settings.Values
	Fallback Env
}

func (e loadedEnv) Getenv(key string) string {
	switch key {
	case "SLACK_APP_TOKEN":
		if e.Values.AppToken != "" {
			return e.Values.AppToken
		}
	case "SLACK_BOT_TOKEN":
		if e.Values.BotToken != "" {
			return e.Values.BotToken
		}
	}
	return e.Fallback.Getenv(key)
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

func runTail(ctx context.Context, cfg Config, client SlackClient, env Env, stdout io.Writer, stderr io.Writer, args []string, defaults settings.Tail) int {
	flags := flag.NewFlagSet("tail", flag.ContinueOnError)
	flags.SetOutput(stderr)
	noState := flags.Bool("no-state", defaults.NoState, "disable SQLite catch-up and stream live events only")
	includeSelf := flags.Bool("include-self", defaults.IncludeSelf, "include messages posted by this bot")
	once := flags.Bool("once", false, "exit after one emitted event")
	maxEvents := flags.Int("max-events", 0, "exit after N emitted events")
	profileDefault := defaults.Profile
	if profileDefault == "" {
		profileDefault = "default"
	}
	profile := flags.String("profile", profileDefault, "profile name for the tail lock")
	channel := flags.String("channel", defaults.Channel, "Slack channel ID to verify before streaming")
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
	fmt.Fprint(w, `slack-watch - stream Slack Socket Mode message events as NDJSON.

SYNOPSIS
  slack-watch
  slack-watch doctor
  slack-watch update
  slack-watch tail [--no-state] [--include-self] [--channel ID_OR_NAME]
                   [--once | --max-events N] [--profile NAME]
  slack-watch {-h|--help|help}
  slack-watch {doctor|tail|update} {-h|--help|help}

  Running with no arguments also prints this reference. Every help form exits
  0 without reading local configuration or calling Slack.

COMMANDS
  doctor
    Validate both Slack credentials, call auth.test, and verify that Socket Mode
    can open a connection URL. On success, write one JSON object containing ok,
    team_id, bot_user_id, bot_id, and socket_mode_ok. Tokens are never printed.

  tail
    Connect to Slack Socket Mode and write live message events to stdout as
    UTF-8 NDJSON. The command runs in the foreground for the process lifetime.

  update
    Install the latest stable slack-watch release over the currently running
    binary. This command accepts no arguments and does not read Slack
    configuration or call the Slack API.

TAIL OPTIONS
  --no-state
    Stream live events without SQLite catch-up. Required in this release unless
    tail.no_state is true in .slack-watch.yaml.

  --include-self
    Include messages sent by this bot. Bot-authored messages are otherwise
    allowed; only this Slack App's own messages are excluded by default to
    prevent feedback loops.

  --channel ID_OR_NAME
    Verify before Socket Mode startup that the bot can read a channel. This is
    a preflight check only and does not filter the live stream.

  --once
    Exit after one emitted event. If combined with --max-events, --once wins.

  --max-events N
    Exit after N emitted events. A non-positive value means no event-count limit.

  --profile NAME
    Use NAME for the local process lock. Default: default. A profile separates
    locks only; it does not select a Slack workspace or credential set. NAME
    must not be empty, ".", or ".." and must not contain "/" or "\\".

UPDATE BEHAVIOR
  update downloads https://slack-watch.aboutme.style with curl using HTTPS-only
  protocol and TLS 1.2 or later. It writes the complete bootstrap to a mode-0600
  temporary file and invokes sh only after curl succeeds and the file is nonempty.
  The bootstrap is never piped directly from the network into a shell.

  By default, the symlink-resolved directory of the current executable becomes
  SLACK_WATCH_INSTALL_DIR, so the running installation is replaced atomically by
  install.sh. An existing SLACK_WATCH_INSTALL_DIR overrides that default. Set
  SLACK_WATCH_VERSION to install a specific release instead of latest.

  curl, sh, tar, and a SHA-256 tool are required. Child stdout and stderr remain
  visible. Download, executable-path, or installer failures exit 70, and the
  downloaded bootstrap is removed. A binary that predates the update command
  must be upgraded once with the external installer before it can self-update.

  Slack tokens and unrelated environment variables are not passed to curl or
  the bootstrap. Only runtime/network variables and the two installer overrides
  are inherited by child processes.

SLACK APP REQUIREMENTS
  - A workspace-installed Slack Custom App with Socket Mode enabled.
  - App-level token scope: connections:write.
  - Bot events: message.channels for public channels and message.groups for
    private channels.
  - Bot scopes: channels:history and channels:read for public channels;
    groups:history and groups:read for private channels.
  - The bot must be a member of every channel it needs to observe. Private
    channels require an explicit invitation.

CONFIGURATION PRECEDENCE
  Credentials, highest priority first:
    1. Process environment: SLACK_APP_TOKEN and SLACK_BOT_TOKEN.
    2. OS user config: slack-watch/config.yaml.
       macOS: $HOME/Library/Application Support/slack-watch/config.yaml
       Linux: ${XDG_CONFIG_HOME:-$HOME/.config}/slack-watch/config.yaml
    3. Current-directory .env. Parent directories are not searched.

  Credential values loaded from files remain internal to slack-watch and are
  not exported to the process environment.

  Tail defaults, highest priority first:
    1. CLI flags.
    2. Current-directory .slack-watch.yaml.
    3. Built-in defaults.

  Unknown YAML fields, malformed YAML, or credentials in .slack-watch.yaml are
  configuration errors. User config.yaml accepts credentials only.

CONFIGURATION FILES
  User credential file, which must not be committed:

    credentials:
      app_token: xapp-...
      bot_token: xoxb-...

  Current-directory .env, which must not be committed:

    SLACK_APP_TOKEN=xapp-...
    SLACK_BOT_TOKEN=xoxb-...

  .env accepts optional export prefixes, comments, and quoted values. Only the
  two variables above are read.

CREDENTIAL FILE SAFETY
  .env and user config.yaml must be unchanged regular files with exact mode
  0600. Symlinks and other file types are rejected before reading.

  If a credential file is inside a Git worktree, it must be untracked and
  ignored by an effective rule from a tracked repository .gitignore. A global
  exclude or .git/info/exclude is insufficient. If safety cannot be verified,
  slack-watch exits 78 before making a Slack API call.

  These files are not encrypted secret stores. Another process running as the
  same OS user may be able to read them.

PROJECT CONFIG (.slack-watch.yaml)
  The project file is safe to commit because credential fields are forbidden.

    tail:
      channel: example-channel
      profile: default
      no_state: true
      include_self: false

  Supported keys are tail.channel, tail.profile, tail.no_state, and
  tail.include_self.

CHANNEL PREFLIGHT
  An ID-like --channel value is checked first with conversations.history. If
  that fails, or the value is a name, conversations.list searches conversation
  types public_channel,private_channel, then conversations.history verifies the
  resolved ID. Failure exits 77 before waiting on Socket Mode.

  --channel verifies visibility only. Socket Mode still emits every supported
  message event visible to the bot; downstream tools must filter channel_id if
  they need a single-channel stream.

OUTPUT CONTRACT
  tail writes exactly one compact JSON object per stdout line using schema
  slack-watch.event.v1. Diagnostics and errors go to stderr, never stdout.

  Important fields:
    schema       Always slack-watch.event.v1.
    event        Currently message.
    source       Currently live.
    event_id     Slack event envelope identifier when available.
    team_id      Slack workspace ID.
    channel_id   Slack conversation ID.
    channel_type Slack conversation type when available.
    ts           Message timestamp, preserved as a string.
    thread_ts    Root timestamp on a thread reply; omitted on top-level posts.
    root_ts      thread_ts for replies, otherwise ts.
    user_id      Message author when available.
    text         Message text.
    files        Optional metadata array with id, name, mimetype, and size.
                 File bodies and Slack private download URLs are not emitted.

  Example top-level event:
    {"schema":"slack-watch.event.v1","event":"message","source":"live","channel_id":"C123","ts":"1700000000.000001","root_ts":"1700000000.000001","text":"hello"}

FILTERING AND DELIVERY
  - Top-level messages and thread replies are emitted.
  - This app's own messages are excluded by default; use --include-self to opt
    in. Messages from other bots remain eligible for output.
  - message_changed and message_deleted events are not emitted as messages.
  - Slack timestamps remain strings and token values are never emitted.
  - Socket read failures cause a reconnect. Non-empty event_id values are
    deduplicated in memory for the lifetime of the tail process.
  - There is no consumer acknowledgment or end-to-end exactly-once guarantee.
  - Events received while slack-watch is stopped are not recovered in this
    release because persistent catch-up is not implemented.

PROCESS AND STATE
  Only one tail process per profile can run at once because tail holds a local
  non-blocking lock. Use a single stream plus tee for multiple local
  consumers. The lock is released when the process exits.

  SIGINT stops the foreground process. slack-watch does not install or run an
  OS daemon, background service, LLM, or MCP server.

EXIT CODES
  0   success
  2   command or flag usage error
  70  internal, update, lock/profile, Socket Mode, or stdout write error
  73  another tail process already holds the profile lock
  77  Slack authentication, permission, or channel-access error
  78  missing or unsafe configuration

EXAMPLES
  Check credentials and Socket Mode:
    slack-watch doctor

  Update the current installation to the latest stable release:
    slack-watch update

  Install a specific release or a different destination:
    SLACK_WATCH_VERSION=v1.2.3 slack-watch update
    SLACK_WATCH_INSTALL_DIR="$HOME/bin" slack-watch update

  Stream all visible live messages without persistent state:
    slack-watch tail --no-state

  Verify channel visibility before streaming:
    slack-watch tail --no-state --channel example-channel

  Emit one event for a shell pipeline:
    slack-watch tail --no-state --once | jq .

  With tail.no_state and tail.channel in .slack-watch.yaml:
    slack-watch tail

NOT IMPLEMENTED
  - SQLite catch-up or recovery of events received while the CLI was stopped.
  - slack-watch post/reply/thread/reaction commands.
  - Message editing/deletion commands, file downloads, or image handling.
  - OS service installation, daemon mode, GUI, LLM orchestration, or MCP.

PROJECT
  Source and full setup documentation:
  https://github.com/bloom-and-co/slack-watch
`)
}
