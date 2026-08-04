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
	"sort"
	"strings"

	"github.com/bloom-and-co/slack-watch/internal/catchup"
	"github.com/bloom-and-co/slack-watch/internal/eventbuffer"
	"github.com/bloom-and-co/slack-watch/internal/profilelock"
	"github.com/bloom-and-co/slack-watch/internal/settings"
	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/slackevents"
	"github.com/bloom-and-co/slack-watch/internal/socketmode"
	"github.com/bloom-and-co/slack-watch/internal/updater"
	"github.com/bloom-and-co/slack-watch/internal/watchstate"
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
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	Client        SlackClient
	LockDir       string
	StateDir      string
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
	if commandHelpRequested(args) {
		printHelp(stdout)
		return ExitOK
	}

	switch args[0] {
	case "doctor", "tail", "thread", "update", "post", "reply", "reaction":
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
			if isWriteCommand(args[0]) {
				return writeFailure(stderr, ExitConfig, "config_error", "Configuration could not be loaded", false, "")
			}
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
	case "thread":
		return runThread(ctx, client, env, stdout, stderr, args[1:])
	case "post", "reply":
		return runMessageWrite(ctx, cfg, client, env, stdout, stderr, args[0], args[1:])
	case "reaction":
		return runReaction(ctx, client, env, stdout, stderr, args[1:])
	}
	return ExitInternal
}

func isWriteCommand(command string) bool {
	return command == "post" || command == "reply" || command == "reaction"
}

func commandHelpRequested(args []string) bool {
	if len(args) > 1 && isHelpArg(args[1]) {
		return true
	}
	return len(args) > 2 && args[0] == "reaction" && isHelpArg(args[2])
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
		if _, err := resolveAccessibleChannel(ctx, client, botToken, *channel); err != nil {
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
	if !*noState {
		return runStatefulTail(ctx, cfg, client, runner, botToken, *profile, limit, stdout, stderr, runSocketMode)
	}
	if err := runSocketMode(ctx, runner); err != nil {
		fmt.Fprintf(stderr, "tail failed: %v\n", err)
		return ExitInternal
	}
	return ExitOK
}

func checkTailChannel(ctx context.Context, client SlackClient, botToken string, channel string) error {
	_, err := resolveAccessibleChannel(ctx, client, botToken, channel)
	return err
}

func resolveAccessibleChannel(ctx context.Context, client SlackClient, botToken string, channel string) (string, error) {
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return "", errors.New("channel is empty")
	}
	var directErr error
	if looksLikeSlackChannelID(channel) {
		directErr = client.CheckChannelAccess(ctx, botToken, channel)
		if directErr == nil {
			return channel, nil
		}
	}

	channelID, err := client.ResolveChannelName(ctx, botToken, channel)
	if err != nil {
		if directErr != nil {
			return "", fmt.Errorf("direct channel check failed: %v; channel name lookup failed: %v", directErr, err)
		}
		return "", err
	}
	if err := client.CheckChannelAccess(ctx, botToken, channelID); err != nil {
		return "", err
	}
	return channelID, nil
}

func runStatefulTail(
	ctx context.Context,
	cfg Config,
	client SlackClient,
	runner socketmode.Runner,
	botToken string,
	profile string,
	limit int,
	stdout io.Writer,
	stderr io.Writer,
	runSocketMode func(context.Context, socketmode.Runner) error,
) int {
	reader, ok := client.(catchup.SlackReader)
	if !ok {
		fmt.Fprintln(stderr, "tail failed: Slack client does not support history recovery")
		return ExitInternal
	}
	statePath, err := tailStatePath(cfg.StateDir, profile)
	if err != nil {
		fmt.Fprintf(stderr, "tail state path: %v\n", err)
		return ExitInternal
	}
	state, err := watchstate.Open(statePath)
	if err != nil {
		fmt.Fprintf(stderr, "tail state failed: %v\n", err)
		return ExitInternal
	}
	defer state.Close()

	service := &catchup.Service{
		Slack: reader, State: state, BotToken: botToken,
		BotUserID: runner.BotUserID, BotID: runner.BotID, IncludeSelf: runner.IncludeSelf,
		Out: stdout, MaxEvents: limit,
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	gate := eventbuffer.New(statefulDelivery(runCtx, service, limit))
	ready := make(chan struct{})
	runner.Ready = ready
	runner.Emit = func(_ context.Context, event slackevents.Event) error { return gate.Add(event) }
	runner.MaxEvents = 0
	runnerDone := make(chan error, 1)
	go func() { runnerDone <- runSocketMode(runCtx, runner) }()

	select {
	case <-ready:
	case err := <-runnerDone:
		if err != nil {
			fmt.Fprintf(stderr, "tail failed before catch-up: %v\n", err)
			return ExitInternal
		}
		fmt.Fprintln(stderr, "tail failed before catch-up: Socket Mode exited before connecting")
		return ExitInternal
	case <-ctx.Done():
		return ExitOK
	}

	if err := service.Sync(runCtx); err != nil {
		cancel()
		<-runnerDone
		if errors.Is(err, catchup.ErrLimitReached) {
			return ExitOK
		}
		fmt.Fprintf(stderr, "tail catch-up failed: %v\n", err)
		return ExitInternal
	}
	if err := gate.Open(); err != nil {
		cancel()
		<-runnerDone
		if errors.Is(err, catchup.ErrLimitReached) {
			return ExitOK
		}
		fmt.Fprintf(stderr, "tail buffered event failed: %v\n", err)
		return ExitInternal
	}
	if limit > 0 && service.Emitted() >= limit {
		cancel()
		<-runnerDone
		return ExitOK
	}
	if err := <-runnerDone; err != nil {
		if errors.Is(err, catchup.ErrLimitReached) {
			return ExitOK
		}
		fmt.Fprintf(stderr, "tail failed: %v\n", err)
		return ExitInternal
	}
	return ExitOK
}

func statefulDelivery(ctx context.Context, service *catchup.Service, limit int) func(slackevents.Event) error {
	return func(event slackevents.Event) error {
		delivered, err := service.Deliver(ctx, event)
		if err != nil {
			return err
		}
		if delivered && limit > 0 && service.Emitted() >= limit {
			return catchup.ErrLimitReached
		}
		return nil
	}
}

func runThread(ctx context.Context, client SlackClient, env Env, stdout io.Writer, stderr io.Writer, args []string) int {
	flags := flag.NewFlagSet("thread", flag.ContinueOnError)
	flags.SetOutput(stderr)
	channel := flags.String("channel", "", "Slack channel ID or name")
	threadTS := flags.String("thread-ts", "", "Slack thread root timestamp")
	if err := flags.Parse(args); err != nil {
		return ExitUsage
	}
	if flags.NArg() != 0 || strings.TrimSpace(*channel) == "" || strings.TrimSpace(*threadTS) == "" {
		fmt.Fprintln(stderr, "thread requires --channel and --thread-ts")
		return ExitUsage
	}
	botToken, ok := requiredBotToken(env, stderr)
	if !ok {
		return ExitConfig
	}
	channelID, err := resolveAccessibleChannel(ctx, client, botToken, *channel)
	if err != nil {
		fmt.Fprintf(stderr, "channel check failed for %s: %v\n", *channel, err)
		return ExitAuthPermissions
	}
	reader, ok := client.(catchup.SlackReader)
	if !ok {
		fmt.Fprintln(stderr, "thread failed: Slack client does not support thread retrieval")
		return ExitInternal
	}
	messages, err := reader.ConversationReplies(ctx, botToken, channelID, strings.TrimSpace(*threadTS))
	if err != nil {
		fmt.Fprintf(stderr, "thread failed: %v\n", err)
		return ExitAuthPermissions
	}
	sort.Slice(messages, func(i, j int) bool { return messages[i].TS < messages[j].TS })
	for _, message := range messages {
		message.Channel = channelID
		if message.ThreadTS == message.TS {
			message.ThreadTS = ""
		}
		event, include := slackevents.ConvertEvent(slackevents.SocketEvent{Event: message}, slackevents.Options{IncludeSelf: true, Source: "thread"})
		if !include {
			continue
		}
		if err := slackevents.WriteEvent(stdout, event); err != nil {
			fmt.Fprintf(stderr, "write stdout: %v\n", err)
			return ExitInternal
		}
	}
	return ExitOK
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

func requiredBotToken(env Env, stderr io.Writer) (string, bool) {
	botToken := env.Getenv("SLACK_BOT_TOKEN")
	if botToken == "" {
		fmt.Fprintln(stderr, "missing SLACK_BOT_TOKEN")
		return "", false
	}
	return botToken, true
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

func tailStatePath(stateDir string, profile string) (string, error) {
	if _, err := tailLockPath(".", profile); err != nil {
		return "", err
	}
	if stateDir == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		stateDir = filepath.Join(cacheDir, "slack-watch", "state")
	}
	return filepath.Join(stateDir, profile+".db"), nil
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `slack-watch - stream Slack Socket Mode message events as NDJSON.

SYNOPSIS
  slack-watch
  slack-watch doctor
  slack-watch update
  slack-watch tail [--no-state] [--include-self] [--channel ID_OR_NAME]
                   [--once | --max-events N] [--profile NAME]
  slack-watch thread --channel ID_OR_NAME --thread-ts TS
  slack-watch post --channel ID_OR_NAME (--text TEXT | --text-file PATH|-)
                   [--image PATH]
  slack-watch reply --channel ID_OR_NAME --thread-ts TS
                    (--text TEXT | --text-file PATH|-) [--image PATH]
  slack-watch reaction {add|remove} --channel ID_OR_NAME --ts TS --name REACTION
  slack-watch {-h|--help|help}
  slack-watch {doctor|tail|thread|post|reply|reaction|update} {-h|--help|help}

  Running with no arguments also prints this reference. Every help form exits
  0 without reading local configuration or calling Slack.

COMMANDS
  doctor
    Validate both Slack credentials, call auth.test, and verify that Socket Mode
    can open a connection URL. On success, write one JSON object containing ok,
    team_id, bot_user_id, bot_id, and socket_mode_ok. Tokens are never printed.

  tail
    Connect to Socket Mode, recover messages missed since the profile's prior
    run, then write live message events to stdout as UTF-8 NDJSON. The first
    stateful run records a 30-day baseline without emitting old messages.

  thread
    Fetch the currently available messages in one Slack thread with
    conversations.replies and write them chronologically as NDJSON. Requires
    SLACK_BOT_TOKEN but not SLACK_APP_TOKEN.

  post
    Post one Bot-authored message to a preflighted channel. Text is required;
    one local PNG, JPEG, or GIF image may be included.

  reply
    Post one Bot-authored reply to a thread root timestamp. Text is required;
    one local PNG, JPEG, or GIF image may be included.

  reaction add | reaction remove
    Add or remove this Bot's own named emoji reaction on one message. Removal
    never attempts to remove another user's reaction.

  update
    Install the latest stable slack-watch release over the currently running
    binary. This command accepts no arguments and does not read Slack
    configuration or call the Slack API.

TAIL OPTIONS
  --no-state
    Stream live events without SQLite catch-up. No messages or replies received
    while tail is stopped are recovered in this mode.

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
    Use NAME for the local process lock and profile-specific SQLite recovery
    state. Default: default. A profile does not select a Slack workspace or
    credential set. NAME must not be empty, ".", or ".." and
    must not contain "/" or "\\".

THREAD OPTIONS
  --channel ID_OR_NAME
    Required Slack channel ID or name containing the thread.

  --thread-ts TS
    Required timestamp string of the thread's root message.

WRITE OPTIONS
  --channel ID_OR_NAME
    Required channel. ID-like values are checked as IDs first; failed IDs and
    names fall back to conversations.list, followed by an access check.

  --text TEXT | --text-file PATH|-
    post and reply require exactly one text source. --text-file - reads stdin;
    stdin is never read implicitly. Text must be nonempty UTF-8 with at most
    40000 characters.

  --thread-ts TS
    Required by reply and forbidden on post. Always pass the root message's
    timestamp, not a reply timestamp.

  --image PATH
    Optional for post and reply. PATH must be an unchanged regular PNG, JPEG,
    or GIF file; symlinks, directories, missing files, empty files, and content
    whose detected type is unsupported fail before any Slack API call.

  reaction {add|remove} --ts TS --name REACTION
    TS identifies the target message. REACTION is Slack's emoji name without
    surrounding colons, for example eyes or white_check_mark.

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
  - Write scopes: chat:write for post/reply, reactions:write for reactions,
    and files:write when --image is used.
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
      no_state: false
      include_self: false

  Supported keys are tail.channel, tail.profile, tail.no_state, and
  tail.include_self.

CHANNEL PREFLIGHT
  An ID-like --channel value is checked first with conversations.history. If
  that fails, or the value is a name, conversations.list searches conversation
  types public_channel,private_channel, then conversations.history verifies the
  resolved ID. Failure exits 77 before waiting on Socket Mode.

  post, reply, and reaction use the same preflight and make no write/upload/
  reaction call when configuration, arguments, local image validation, or
  channel access fails. The Bot must be a channel member.

  --channel verifies visibility only. Socket Mode still emits every supported
  message event visible to the bot; downstream tools must filter channel_id if
  they need a single-channel stream.

OUTPUT CONTRACT
  tail writes exactly one compact JSON object per stdout line using schema
  slack-watch.event.v1. Diagnostics and errors go to stderr, never stdout.

  post, reply, and reaction write exactly one compact success JSON object to
  stdout. post returns ok, operation, channel_id, and ts. reply also returns
  thread_ts. Image writes also return file_id. Reactions return ok, operation,
  channel_id, ts, and name. No input text or image content is echoed.

  Write failures leave stdout empty, write one JSON object to stderr, and exit
  nonzero: {"ok":false,"error":{"code":"...","message":"...","partial":false}}.
  If a private image remains, Slack reports an uncertain provider outcome, or
  Slack succeeds but stdout cannot accept the result, partial is true. Known
  operation/channel/timestamp/reaction/file identifiers are then included for
  recovery and safe retry decisions. Tokens, input text, image content, and
  local image paths are never included. --help remains text on stdout.

  Important fields:
    schema       Always slack-watch.event.v1.
    event        Currently message.
    source       live, catch_up, or thread.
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
  - Stateful tail connects Socket Mode first, buffers live events during
    catch-up, and deduplicates overlap using profile-specific SQLite metadata.
  - On later runs, new top-level messages and new replies whose root message is
    no older than 30 days are recovered before buffered live events are emitted.
  - Replies to roots older than 30 days, stopped reactions, edits, deletions,
    and messages unavailable due to Slack retention, permissions, or rate
    limits are not recovered. Use thread for an explicit current snapshot.
  - There is no consumer acknowledgment or end-to-end exactly-once guarantee.

PROCESS AND STATE
  Only one tail process per profile can run at once because tail holds a local
  non-blocking lock. Use a single stream plus tee for multiple local
  consumers. The lock is released when the process exits.

  Stateful tail stores only synchronization timestamps, thread reply_count and
  latest_reply values, and delivered identifiers. It never stores message text,
  file bodies, private file URLs, or Slack tokens. State advances after stdout
  writes succeed. If the process stops at that boundary, replay is possible;
  loss is avoided where Slack still exposes the event.

  SIGINT stops the foreground process. slack-watch does not install or run an
  OS daemon, background service, LLM, or MCP server.

EXIT CODES
  0   success
  2   command or flag usage error
  70  internal, update, lock/profile, Socket Mode, or stdout write error
  73  another tail process already holds the profile lock
  77  Slack authentication, permission, channel-access, or write API error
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

  Recover missed events with the default profile, then continue live:
    slack-watch tail

  Fetch the current contents of one thread:
    slack-watch thread --channel example-channel --thread-ts 1700000000.000001

  Post text, then reply from stdin with an image:
    slack-watch post --channel example-channel --text "Build finished"
    echo "Screenshot attached" | slack-watch reply \
      --channel example-channel --thread-ts 1700000000.000001 \
      --text-file - --image ./screenshot.png

  Add and remove this Bot's reaction:
    slack-watch reaction add --channel example-channel \
      --ts 1700000000.000001 --name eyes
    slack-watch reaction remove --channel example-channel \
      --ts 1700000000.000001 --name eyes

  Verify channel visibility before streaming:
    slack-watch tail --no-state --channel example-channel

  Emit one event for a shell pipeline:
    slack-watch tail --no-state --once | jq .

  With tail.no_state and tail.channel in .slack-watch.yaml:
    slack-watch tail

NOT IMPLEMENTED
  - Message editing/deletion commands or arbitrary file upload.
  - File body downloads (metadata is available on message events).
  - OS service installation, daemon mode, GUI, LLM orchestration, or MCP.

PROJECT
  Source and full setup documentation:
  https://github.com/bloom-and-co/slack-watch
`)
}
