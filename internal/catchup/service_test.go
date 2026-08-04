package catchup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/slackevents"
	"github.com/bloom-and-co/slack-watch/internal/watchstate"
)

func TestInitialSyncRecordsBaselineWithoutOutput(t *testing.T) {
	ctx := context.Background()
	store := openStore(t)
	slack := &fakeSlack{
		channels: []slackapi.Channel{{ID: "C1", IsMember: true}},
		history: map[string][]slackevents.SlackMessage{
			"C1": {{Type: "message", Channel: "C1", TS: "1700000001.000001", ThreadTS: "1700000001.000001", ReplyCount: 2, LatestReply: "1700000003.000003"}},
		},
	}
	var out bytes.Buffer
	service := newService(store, slack, &out)

	if err := service.Sync(ctx); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("initial output = %q", out.String())
	}
	initialized, err := store.Initialized(ctx)
	if err != nil || !initialized {
		t.Fatalf("Initialized = %v, %v", initialized, err)
	}
	channel, ok, err := store.Channel(ctx, "C1")
	if err != nil || !ok || channel.LatestTS != "1700000001.000001" {
		t.Fatalf("Channel = %#v, %v, %v", channel, ok, err)
	}
	thread, ok, err := store.Thread(ctx, "C1", "1700000001.000001")
	if err != nil || !ok || thread.ReplyCount != 2 || thread.LatestReply != "1700000003.000003" {
		t.Fatalf("Thread = %#v, %v, %v", thread, ok, err)
	}
	if len(slack.replyCalls) != 0 {
		t.Fatalf("initial baseline fetched replies: %v", slack.replyCalls)
	}
}

func TestSubsequentSyncCombinesNewTopLevelAndChangedThreadReplies(t *testing.T) {
	ctx := context.Background()
	store := openStore(t)
	slack := &fakeSlack{
		channels: []slackapi.Channel{{ID: "C1", IsMember: true}},
		history: map[string][]slackevents.SlackMessage{
			"C1": {{Type: "message", Channel: "C1", TS: "1700000001.000001", ReplyCount: 1, LatestReply: "1700000002.000002"}},
		},
	}
	service := newService(store, slack, io.Discard)
	if err := service.Sync(ctx); err != nil {
		t.Fatalf("baseline: %v", err)
	}

	slack.history["C1"] = []slackevents.SlackMessage{
		{Type: "message", Channel: "C1", TS: "1700000004.000004", ThreadTS: "1700000004.000004", Text: "new top"},
		{Type: "message", Channel: "C1", TS: "1700000001.000001", ThreadTS: "1700000001.000001", Text: "root", ReplyCount: 2, LatestReply: "1700000003.000003"},
	}
	slack.replies = map[string][]slackevents.SlackMessage{
		"C1/1700000001.000001": {
			{Type: "message", Channel: "C1", TS: "1700000001.000001", Text: "root"},
			{Type: "message", Channel: "C1", TS: "1700000002.000002", ThreadTS: "1700000001.000001", Text: "old reply"},
			{Type: "message", Channel: "C1", TS: "1700000003.000003", ThreadTS: "1700000001.000001", Text: "new reply"},
		},
	}
	var out bytes.Buffer
	service = newService(store, slack, &out)
	if err := service.Sync(ctx); err != nil {
		t.Fatalf("catch-up: %v", err)
	}
	lines := nonemptyLines(out.String())
	if len(lines) != 2 {
		t.Fatalf("output lines = %d: %q", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"ts":"1700000003.000003"`) || !strings.Contains(lines[0], `"source":"catch_up"`) ||
		!strings.Contains(lines[1], `"ts":"1700000004.000004"`) {
		t.Fatalf("output order/content = %q", out.String())
	}
	if strings.Contains(lines[1], `"thread_ts"`) {
		t.Fatalf("top-level catch-up message looks like a reply: %q", lines[1])
	}
	thread, _, _ := store.Thread(ctx, "C1", "1700000001.000001")
	if thread.ReplyCount != 2 || thread.LatestReply != "1700000003.000003" {
		t.Fatalf("updated thread = %#v", thread)
	}
	duplicate := slackevents.Event{Schema: slackevents.Schema, Event: "message", Source: "live", ChannelID: "C1", TS: "1700000004.000004", RootTS: "1700000004.000004"}
	delivered, err := service.Deliver(ctx, duplicate)
	if err != nil || delivered {
		t.Fatalf("duplicate Deliver = %v, %v", delivered, err)
	}

	out.Reset()
	service = newService(store, slack, &out)
	if err := service.Sync(ctx); err != nil {
		t.Fatalf("repeat catch-up: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("repeat output = %q", out.String())
	}
}

func TestSyncDoesNotAdvanceSnapshotPastFailedStdoutAndDedupesSuccessfulWrites(t *testing.T) {
	ctx := context.Background()
	store := openStore(t)
	slack := &fakeSlack{
		channels: []slackapi.Channel{{ID: "C1", IsMember: true}},
		history: map[string][]slackevents.SlackMessage{
			"C1": {{Type: "message", Channel: "C1", TS: "1700000001.000001"}},
		},
	}
	if err := newService(store, slack, io.Discard).Sync(ctx); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	slack.history["C1"] = []slackevents.SlackMessage{
		{Type: "message", Channel: "C1", TS: "1700000003.000003", Text: "third"},
		{Type: "message", Channel: "C1", TS: "1700000002.000002", Text: "second"},
	}
	failing := &failAfterWriter{successfulWrites: 1}
	if err := newService(store, slack, failing).Sync(ctx); err == nil {
		t.Fatal("Sync succeeded despite stdout failure")
	}
	channel, _, _ := store.Channel(ctx, "C1")
	if channel.LatestTS != "1700000001.000001" {
		t.Fatalf("snapshot advanced to %q", channel.LatestTS)
	}

	var retry bytes.Buffer
	if err := newService(store, slack, &retry).Sync(ctx); err != nil {
		t.Fatalf("retry: %v", err)
	}
	lines := nonemptyLines(retry.String())
	if len(lines) != 1 || !strings.Contains(lines[0], `"ts":"1700000003.000003"`) {
		t.Fatalf("retry output = %q", retry.String())
	}
}

type fakeSlack struct {
	channels   []slackapi.Channel
	history    map[string][]slackevents.SlackMessage
	replies    map[string][]slackevents.SlackMessage
	replyCalls []string
}

func (f *fakeSlack) ListJoinedChannels(context.Context, string) ([]slackapi.Channel, error) {
	return append([]slackapi.Channel(nil), f.channels...), nil
}

func (f *fakeSlack) ConversationHistory(_ context.Context, _ string, channelID string, _ string) ([]slackevents.SlackMessage, error) {
	return append([]slackevents.SlackMessage(nil), f.history[channelID]...), nil
}

func (f *fakeSlack) ConversationReplies(_ context.Context, _ string, channelID string, rootTS string) ([]slackevents.SlackMessage, error) {
	key := channelID + "/" + rootTS
	f.replyCalls = append(f.replyCalls, key)
	return append([]slackevents.SlackMessage(nil), f.replies[key]...), nil
}

type failAfterWriter struct {
	successfulWrites int
	calls            int
}

func (w *failAfterWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls > w.successfulWrites {
		return 0, errors.New("stdout closed")
	}
	return len(p), nil
}

func newService(store *watchstate.Store, slack *fakeSlack, out io.Writer) *Service {
	return &Service{
		Slack:    slack,
		State:    store,
		BotToken: "bot-secret",
		Out:      out,
		Now:      func() time.Time { return time.Unix(1700001000, 0).UTC() },
	}
}

func openStore(t *testing.T) *watchstate.Store {
	t.Helper()
	store, err := watchstate.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("Open state: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func nonemptyLines(value string) []string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}
