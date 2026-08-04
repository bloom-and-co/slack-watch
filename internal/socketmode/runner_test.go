package socketmode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bloom-and-co/slack-watch/internal/slackevents"
)

func TestRunnerSignalsReadyAndEmitsStructuredEvent(t *testing.T) {
	conn := &fakeConn{reads: []any{Envelope{
		EnvelopeID: "env-1",
		Type:       "events_api",
		Payload: Payload{EventID: "Ev1", TeamID: "T1", Event: EventPayload{
			Type: "message", Channel: "C1", User: "U1", TS: "1785400000.000100", Text: "hello",
		}},
	}}}
	ready := make(chan struct{})
	var emitted []slackevents.Event
	runner := Runner{
		OpenSocketURL: func(context.Context, string) (string, error) { return "ws://example.test", nil },
		Dial:          func(context.Context, string) (Conn, error) { return conn, nil },
		AppToken:      "xapp-test",
		Ready:         ready,
		Emit: func(_ context.Context, event slackevents.Event) error {
			emitted = append(emitted, event)
			return nil
		},
		Err:       io.Discard,
		MaxEvents: 1,
	}
	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	select {
	case <-ready:
	default:
		t.Fatal("Ready was not closed after dial")
	}
	if len(emitted) != 1 || emitted[0].TS != "1785400000.000100" || emitted[0].EventID != "Ev1" {
		t.Fatalf("emitted = %#v", emitted)
	}
}

func TestRunnerAcksAndOutputsMessage(t *testing.T) {
	conn := &fakeConn{reads: []any{
		Envelope{
			EnvelopeID: "env-1",
			Type:       "events_api",
			Payload: Payload{
				EventID: "Ev1",
				TeamID:  "T1",
				Event: EventPayload{
					Type:    "message",
					Channel: "C1",
					User:    "U1",
					TS:      "1785400000.000100",
					Text:    "hello",
				},
			},
		},
	}}
	var out bytes.Buffer
	runner := Runner{
		OpenSocketURL: func(context.Context, string) (string, error) { return "ws://example.test", nil },
		Dial:          func(context.Context, string) (Conn, error) { return conn, nil },
		AppToken:      "xapp-test",
		BotUserID:     "UBOT",
		Out:           &out,
		Err:           io.Discard,
		MaxEvents:     1,
	}
	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(conn.writes) != 1 || conn.writes[0]["envelope_id"] != "env-1" {
		t.Fatalf("acks = %#v", conn.writes)
	}
	var event map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &event); err != nil {
		t.Fatalf("stdout is not JSON: %v", err)
	}
	if event["schema"] != "slack-watch.event.v1" || event["root_ts"] != "1785400000.000100" {
		t.Fatalf("event = %#v", event)
	}
}

func TestRunnerReconnectsAfterReadError(t *testing.T) {
	first := &fakeConn{readErr: errors.New("socket closed")}
	second := &fakeConn{reads: []any{
		Envelope{
			EnvelopeID: "env-2",
			Type:       "events_api",
			Payload: Payload{
				EventID: "Ev2",
				TeamID:  "T1",
				Event: EventPayload{
					Type:    "message",
					Channel: "C1",
					User:    "U1",
					TS:      "1785400000.000100",
				},
			},
		},
	}}
	conns := []Conn{first, second}
	dials := 0
	var stderr bytes.Buffer
	runner := Runner{
		OpenSocketURL: func(context.Context, string) (string, error) { return "ws://example.test", nil },
		Dial: func(context.Context, string) (Conn, error) {
			conn := conns[dials]
			dials++
			return conn, nil
		},
		AppToken:  "xapp-test",
		BotUserID: "UBOT",
		Out:       io.Discard,
		Err:       &stderr,
		MaxEvents: 1,
	}
	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if dials != 2 {
		t.Fatalf("dials = %d, want 2", dials)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("reconnecting")) {
		t.Fatalf("stderr = %q, want reconnecting log", stderr.String())
	}
}

func TestRunnerClosesConnectionOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	conn := newBlockingConn()
	dialed := make(chan struct{})
	runner := Runner{
		OpenSocketURL: func(context.Context, string) (string, error) { return "ws://example.test", nil },
		Dial: func(context.Context, string) (Conn, error) {
			close(dialed)
			return conn, nil
		},
		AppToken: "xapp-test",
		Out:      io.Discard,
		Err:      io.Discard,
	}

	done := make(chan error, 1)
	go func() {
		done <- runner.Run(ctx)
	}()
	<-dialed
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run returned error after cancel: %v", err)
	}
	if !conn.closed.Load() {
		t.Fatal("connection was not closed after context cancel")
	}
}

type fakeConn struct {
	reads   []any
	readErr error
	writes  []map[string]string
}

func (c *fakeConn) ReadJSON(v any) error {
	if len(c.reads) == 0 {
		if c.readErr != nil {
			return c.readErr
		}
		return io.EOF
	}
	next := c.reads[0]
	c.reads = c.reads[1:]
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, v)
}

func (c *fakeConn) WriteJSON(v any) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var ack map[string]string
	if err := json.Unmarshal(encoded, &ack); err != nil {
		return err
	}
	c.writes = append(c.writes, ack)
	return nil
}

func (c *fakeConn) Close() error { return nil }

type blockingConn struct {
	closed atomic.Bool
	once   sync.Once
	done   chan struct{}
}

func newBlockingConn() *blockingConn {
	return &blockingConn{done: make(chan struct{})}
}

func (c *blockingConn) ReadJSON(any) error {
	<-c.done
	return io.ErrClosedPipe
}

func (c *blockingConn) WriteJSON(any) error { return nil }

func (c *blockingConn) Close() error {
	c.closed.Store(true)
	c.once.Do(func() { close(c.done) })
	return nil
}
