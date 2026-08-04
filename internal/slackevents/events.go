package slackevents

import (
	"encoding/json"
	"io"
)

const Schema = "slack-watch.event.v1"

type Options struct {
	BotUserID   string
	BotID       string
	IncludeSelf bool
	Source      string
}

type SocketEvent struct {
	EventID string
	TeamID  string
	Event   SlackMessage
}

type SlackMessage struct {
	Type        string      `json:"type"`
	Subtype     string      `json:"subtype,omitempty"`
	Channel     string      `json:"channel"`
	ChannelType string      `json:"channel_type,omitempty"`
	User        string      `json:"user,omitempty"`
	BotID       string      `json:"bot_id,omitempty"`
	TS          string      `json:"ts"`
	ThreadTS    string      `json:"thread_ts,omitempty"`
	Text        string      `json:"text,omitempty"`
	Files       []SlackFile `json:"files,omitempty"`
	ReplyCount  int         `json:"reply_count,omitempty"`
	LatestReply string      `json:"latest_reply,omitempty"`
}

type SlackFile struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mimetype,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

type Event struct {
	Schema      string `json:"schema"`
	Event       string `json:"event"`
	Source      string `json:"source"`
	EventID     string `json:"event_id,omitempty"`
	TeamID      string `json:"team_id,omitempty"`
	ChannelID   string `json:"channel_id"`
	ChannelType string `json:"channel_type,omitempty"`
	TS          string `json:"ts"`
	ThreadTS    string `json:"thread_ts,omitempty"`
	RootTS      string `json:"root_ts"`
	UserID      string `json:"user_id,omitempty"`
	Text        string `json:"text,omitempty"`
	Files       []File `json:"files,omitempty"`
}

type File struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mimetype,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

func ConvertEvent(socketEvent SocketEvent, opts Options) (Event, bool) {
	msg := socketEvent.Event
	if msg.Type != "message" {
		return Event{}, false
	}
	if msg.Subtype != "" && msg.Subtype != "bot_message" {
		return Event{}, false
	}
	isSelfUser := opts.BotUserID != "" && msg.User == opts.BotUserID
	isSelfBot := opts.BotID != "" && msg.BotID == opts.BotID
	if (isSelfUser || isSelfBot) && !opts.IncludeSelf {
		return Event{}, false
	}

	source := opts.Source
	if source == "" {
		source = "live"
	}
	rootTS := msg.TS
	if msg.ThreadTS != "" {
		rootTS = msg.ThreadTS
	}

	files := make([]File, 0, len(msg.Files))
	for _, file := range msg.Files {
		files = append(files, File{
			ID:       file.ID,
			Name:     file.Name,
			MimeType: file.MimeType,
			Size:     file.Size,
		})
	}

	return Event{
		Schema:      Schema,
		Event:       "message",
		Source:      source,
		EventID:     socketEvent.EventID,
		TeamID:      socketEvent.TeamID,
		ChannelID:   msg.Channel,
		ChannelType: msg.ChannelType,
		TS:          msg.TS,
		ThreadTS:    msg.ThreadTS,
		RootTS:      rootTS,
		UserID:      msg.User,
		Text:        msg.Text,
		Files:       files,
	}, true
}

func WriteEvent(w io.Writer, event Event) error {
	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	_, err = w.Write(encoded)
	return err
}
