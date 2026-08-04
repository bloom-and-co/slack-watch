package eventbuffer

import (
	"errors"
	"testing"

	"github.com/bloom-and-co/slack-watch/internal/slackevents"
)

func TestGateBuffersUntilOpenThenDeliversInOrder(t *testing.T) {
	var delivered []string
	gate := New(func(event slackevents.Event) error {
		delivered = append(delivered, event.TS)
		return nil
	})
	if err := gate.Add(slackevents.Event{TS: "2"}); err != nil {
		t.Fatalf("Add 2: %v", err)
	}
	if err := gate.Add(slackevents.Event{TS: "1"}); err != nil {
		t.Fatalf("Add 1: %v", err)
	}
	if len(delivered) != 0 {
		t.Fatalf("delivered before open = %v", delivered)
	}
	if err := gate.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := join(delivered); got != "2,1" {
		t.Fatalf("delivered after open = %q", got)
	}
	if err := gate.Add(slackevents.Event{TS: "3"}); err != nil {
		t.Fatalf("Add 3: %v", err)
	}
	if got := join(delivered); got != "2,1,3" {
		t.Fatalf("delivered after live add = %q", got)
	}
}

func TestGatePropagatesDeliveryFailure(t *testing.T) {
	want := errors.New("stdout failed")
	gate := New(func(slackevents.Event) error { return want })
	if err := gate.Add(slackevents.Event{TS: "1"}); err != nil {
		t.Fatalf("buffer Add: %v", err)
	}
	if err := gate.Open(); !errors.Is(err, want) {
		t.Fatalf("Open error = %v", err)
	}

	gate = New(func(slackevents.Event) error { return want })
	if err := gate.Open(); err != nil {
		t.Fatalf("empty Open: %v", err)
	}
	if err := gate.Add(slackevents.Event{TS: "2"}); !errors.Is(err, want) {
		t.Fatalf("live Add error = %v", err)
	}
}

func join(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ","
		}
		result += value
	}
	return result
}
