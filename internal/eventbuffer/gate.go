package eventbuffer

import (
	"errors"
	"sync"

	"github.com/bloom-and-co/slack-watch/internal/slackevents"
)

type Gate struct {
	mu      sync.Mutex
	opened  bool
	pending []slackevents.Event
	deliver func(slackevents.Event) error
}

func New(deliver func(slackevents.Event) error) *Gate {
	return &Gate{deliver: deliver}
}

func (g *Gate) Add(event slackevents.Event) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.opened {
		g.pending = append(g.pending, event)
		return nil
	}
	return g.deliverEvent(event)
}

func (g *Gate) Open() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.opened {
		return nil
	}
	for _, event := range g.pending {
		if err := g.deliverEvent(event); err != nil {
			return err
		}
	}
	g.pending = nil
	g.opened = true
	return nil
}

func (g *Gate) deliverEvent(event slackevents.Event) error {
	if g.deliver == nil {
		return errors.New("event buffer has no delivery function")
	}
	return g.deliver(event)
}
