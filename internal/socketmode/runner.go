package socketmode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/bloom-and-co/slack-watch/internal/slackevents"
	"github.com/gorilla/websocket"
)

type Conn interface {
	ReadJSON(v any) error
	WriteJSON(v any) error
	Close() error
}

type Runner struct {
	OpenSocketURL func(context.Context, string) (string, error)
	Dial          func(context.Context, string) (Conn, error)
	AppToken      string
	BotUserID     string
	BotID         string
	IncludeSelf   bool
	Out           io.Writer
	Err           io.Writer
	MaxEvents     int
	Ready         chan struct{}
	Emit          func(context.Context, slackevents.Event) error
}

type Envelope struct {
	EnvelopeID string  `json:"envelope_id"`
	Type       string  `json:"type"`
	Payload    Payload `json:"payload"`
}

type Payload struct {
	EventID string       `json:"event_id"`
	TeamID  string       `json:"team_id"`
	Event   EventPayload `json:"event"`
}

type EventPayload = slackevents.SlackMessage

func (r Runner) Run(ctx context.Context) error {
	if r.OpenSocketURL == nil {
		return errors.New("socket mode runner missing OpenSocketURL")
	}
	if r.Dial == nil {
		r.Dial = Dial
	}
	out := r.Out
	if out == nil {
		out = io.Discard
	}
	errOut := r.Err
	if errOut == nil {
		errOut = io.Discard
	}

	emitted := 0
	seenEventIDs := map[string]struct{}{}
	var readyOnce sync.Once
	for {
		if ctx.Err() != nil {
			return nil
		}
		socketURL, err := r.OpenSocketURL(ctx, r.AppToken)
		if err != nil {
			return err
		}
		conn, err := r.Dial(ctx, socketURL)
		if err != nil {
			return err
		}
		readyOnce.Do(func() {
			if r.Ready != nil {
				close(r.Ready)
			}
		})
		cancelCloseDone := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = conn.Close()
			case <-cancelCloseDone:
			}
		}()

		reconnect, err := r.readLoop(ctx, conn, out, errOut, seenEventIDs, &emitted)
		close(cancelCloseDone)
		_ = conn.Close()
		if err != nil {
			return err
		}
		if r.MaxEvents > 0 && emitted >= r.MaxEvents {
			return nil
		}
		if !reconnect {
			return nil
		}
		fmt.Fprintln(errOut, "reconnecting after socket read failure")
	}
}

func (r Runner) readLoop(ctx context.Context, conn Conn, out io.Writer, errOut io.Writer, seen map[string]struct{}, emitted *int) (bool, error) {
	for {
		if ctx.Err() != nil {
			return false, nil
		}

		var envelope Envelope
		if err := conn.ReadJSON(&envelope); err != nil {
			if ctx.Err() != nil {
				return false, nil
			}
			return true, nil
		}
		if envelope.EnvelopeID != "" {
			if err := conn.WriteJSON(map[string]string{"envelope_id": envelope.EnvelopeID}); err != nil {
				return false, err
			}
		}
		if envelope.Type != "events_api" {
			continue
		}
		if envelope.Payload.EventID != "" {
			if _, ok := seen[envelope.Payload.EventID]; ok {
				continue
			}
			seen[envelope.Payload.EventID] = struct{}{}
		}

		event, ok := slackevents.ConvertEvent(slackevents.SocketEvent{
			EventID: envelope.Payload.EventID,
			TeamID:  envelope.Payload.TeamID,
			Event:   slackevents.SlackMessage(envelope.Payload.Event),
		}, slackevents.Options{
			BotUserID:   r.BotUserID,
			BotID:       r.BotID,
			IncludeSelf: r.IncludeSelf,
			Source:      "live",
		})
		if !ok {
			continue
		}
		if r.Emit != nil {
			if err := r.Emit(ctx, event); err != nil {
				return false, err
			}
		} else {
			if err := slackevents.WriteEvent(out, event); err != nil {
				return false, err
			}
		}
		*emitted++
		if r.MaxEvents > 0 && *emitted >= r.MaxEvents {
			return false, nil
		}
	}
}

func Dial(ctx context.Context, socketURL string) (Conn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	conn, _, err := dialer.DialContext(ctx, socketURL, nil)
	if err != nil {
		return nil, err
	}
	return conn, nil
}
