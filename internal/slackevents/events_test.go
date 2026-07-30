package slackevents

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestMessageEventSetsRootTimestamp(t *testing.T) {
	top, ok := ConvertEvent(SocketEvent{
		EventID: "Ev1",
		TeamID:  "T1",
		Event: SlackMessage{
			Type:        "message",
			Channel:     "C1",
			ChannelType: "channel",
			User:        "U1",
			TS:          "1785400000.000100",
			Text:        "deployed",
		},
	}, Options{})
	if !ok {
		t.Fatal("top-level message was filtered")
	}
	if top.RootTS != top.TS {
		t.Fatalf("top-level root_ts = %q, want %q", top.RootTS, top.TS)
	}

	reply, ok := ConvertEvent(SocketEvent{
		EventID: "Ev2",
		TeamID:  "T1",
		Event: SlackMessage{
			Type:        "message",
			Channel:     "C1",
			ChannelType: "channel",
			User:        "U2",
			TS:          "1785400010.000200",
			ThreadTS:    "1785400000.000100",
			Text:        "confirmed",
		},
	}, Options{})
	if !ok {
		t.Fatal("thread reply was filtered")
	}
	if reply.RootTS != "1785400000.000100" {
		t.Fatalf("reply root_ts = %q", reply.RootTS)
	}
	if reply.ThreadTS != "1785400000.000100" {
		t.Fatalf("reply thread_ts = %q", reply.ThreadTS)
	}
}

func TestMessageFiltering(t *testing.T) {
	self := SocketEvent{
		EventID: "Ev1",
		TeamID:  "T1",
		Event: SlackMessage{
			Type:    "message",
			Channel: "C1",
			User:    "UBOT",
			TS:      "1785400000.000100",
			Text:    "from me",
		},
	}
	if _, ok := ConvertEvent(self, Options{BotUserID: "UBOT"}); ok {
		t.Fatal("self message was not filtered")
	}
	if _, ok := ConvertEvent(self, Options{BotUserID: "UBOT", IncludeSelf: true}); !ok {
		t.Fatal("self message was filtered with IncludeSelf")
	}

	botSelf := self
	botSelf.Event.User = ""
	botSelf.Event.BotID = "BBOT"
	botSelf.Event.Subtype = "bot_message"
	if _, ok := ConvertEvent(botSelf, Options{BotID: "BBOT"}); ok {
		t.Fatal("bot self message was not filtered by bot_id")
	}
	if _, ok := ConvertEvent(botSelf, Options{BotID: "BBOT", IncludeSelf: true}); !ok {
		t.Fatal("bot self message was filtered with IncludeSelf")
	}

	edited := self
	edited.Event.User = "U1"
	edited.Event.Subtype = "message_changed"
	if _, ok := ConvertEvent(edited, Options{BotUserID: "UBOT"}); ok {
		t.Fatal("message_changed was not filtered")
	}

	deleted := edited
	deleted.Event.Subtype = "message_deleted"
	if _, ok := ConvertEvent(deleted, Options{BotUserID: "UBOT"}); ok {
		t.Fatal("message_deleted was not filtered")
	}

	joined := edited
	joined.Event.Subtype = "channel_join"
	if _, ok := ConvertEvent(joined, Options{BotUserID: "UBOT"}); ok {
		t.Fatal("channel_join was not filtered")
	}
}

func TestEncodeEventWritesSingleLineJSON(t *testing.T) {
	var buf bytes.Buffer
	err := WriteEvent(&buf, Event{
		Schema:    Schema,
		Event:     "message",
		Source:    "live",
		EventID:   "Ev1",
		TeamID:    "T1",
		ChannelID: "C1",
		TS:        "1785400000.000100",
		RootTS:    "1785400000.000100",
		Text:      "hello",
	})
	if err != nil {
		t.Fatalf("WriteEvent failed: %v", err)
	}
	if got := buf.String(); got == "" || got[len(got)-1] != '\n' {
		t.Fatalf("WriteEvent output = %q, want newline-terminated JSON", got)
	}
	lines := bytes.Split(bytes.TrimSuffix(buf.Bytes(), []byte("\n")), []byte("\n"))
	if len(lines) != 1 {
		t.Fatalf("WriteEvent wrote %d lines", len(lines))
	}
	var decoded map[string]any
	if err := json.Unmarshal(lines[0], &decoded); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if _, ok := decoded["thread_ts"]; ok {
		t.Fatal("optional empty thread_ts was encoded")
	}
}
