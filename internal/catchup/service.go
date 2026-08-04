package catchup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"time"

	"github.com/bloom-and-co/slack-watch/internal/slackapi"
	"github.com/bloom-and-co/slack-watch/internal/slackevents"
	"github.com/bloom-and-co/slack-watch/internal/watchstate"
)

const recoveryWindow = 30 * 24 * time.Hour

var ErrLimitReached = errors.New("event limit reached")

type SlackReader interface {
	ListJoinedChannels(context.Context, string) ([]slackapi.Channel, error)
	ConversationHistory(context.Context, string, string, string) ([]slackevents.SlackMessage, error)
	ConversationReplies(context.Context, string, string, string) ([]slackevents.SlackMessage, error)
}

type State interface {
	Initialized(context.Context) (bool, error)
	Channel(context.Context, string) (watchstate.ChannelState, bool, error)
	Thread(context.Context, string, string) (watchstate.ThreadState, bool, error)
	SaveSnapshot(context.Context, []watchstate.ChannelState, []watchstate.ThreadState, bool) error
	Delivered(context.Context, string, string) (bool, error)
	MarkDelivered(context.Context, string, string) error
	PruneDelivered(context.Context, string) error
}

type Service struct {
	Slack       SlackReader
	State       State
	BotToken    string
	BotUserID   string
	BotID       string
	IncludeSelf bool
	Out         io.Writer
	Now         func() time.Time
	MaxEvents   int

	mu      sync.Mutex
	emitted int
}

func (s *Service) Sync(ctx context.Context) error {
	if s.Slack == nil || s.State == nil {
		return errors.New("catch-up service is not configured")
	}
	initialized, err := s.State.Initialized(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	cutoff := slackTimestamp(now.Add(-recoveryWindow))
	channels, err := s.Slack.ListJoinedChannels(ctx, s.BotToken)
	if err != nil {
		return fmt.Errorf("list joined channels: %w", err)
	}

	channelSnapshot := make([]watchstate.ChannelState, 0, len(channels))
	threadSnapshot := make([]watchstate.ThreadState, 0)
	events := make([]slackevents.Event, 0)
	for _, channel := range channels {
		previousChannel, trackedChannel, err := s.State.Channel(ctx, channel.ID)
		if err != nil {
			return err
		}
		messages, err := s.Slack.ConversationHistory(ctx, s.BotToken, channel.ID, cutoff)
		if err != nil {
			return fmt.Errorf("fetch channel %s history: %w", channel.ID, err)
		}
		latestTS := previousChannel.LatestTS
		for _, message := range messages {
			if message.ThreadTS != "" && message.ThreadTS != message.TS {
				continue
			}
			message.ThreadTS = ""
			if message.TS > latestTS {
				latestTS = message.TS
			}
			threadSnapshot = append(threadSnapshot, watchstate.ThreadState{
				ChannelID:   channel.ID,
				RootTS:      message.TS,
				ReplyCount:  message.ReplyCount,
				LatestReply: message.LatestReply,
			})
			if !initialized || !trackedChannel {
				continue
			}
			if message.TS > previousChannel.LatestTS {
				if event, ok := s.convert(message); ok {
					events = append(events, event)
				}
			}
			previousThread, trackedThread, err := s.State.Thread(ctx, channel.ID, message.TS)
			if err != nil {
				return err
			}
			if !threadChanged(message, previousThread, trackedThread, previousChannel.LatestTS) {
				continue
			}
			replies, err := s.Slack.ConversationReplies(ctx, s.BotToken, channel.ID, message.TS)
			if err != nil {
				return fmt.Errorf("fetch channel %s thread %s: %w", channel.ID, message.TS, err)
			}
			threshold := message.TS
			if trackedThread {
				threshold = previousThread.LatestReply
				if threshold == "" {
					threshold = message.TS
				}
			}
			for _, reply := range replies {
				if reply.TS == message.TS || reply.TS <= threshold {
					continue
				}
				if reply.ThreadTS == "" {
					reply.ThreadTS = message.TS
				}
				if event, ok := s.convert(reply); ok {
					events = append(events, event)
				}
			}
		}
		channelSnapshot = append(channelSnapshot, watchstate.ChannelState{ChannelID: channel.ID, LatestTS: latestTS})
	}

	sortSnapshots(channelSnapshot, threadSnapshot)
	if !initialized {
		if err := s.State.SaveSnapshot(ctx, channelSnapshot, threadSnapshot, true); err != nil {
			return err
		}
		return s.State.PruneDelivered(ctx, cutoff)
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].TS == events[j].TS {
			return events[i].ChannelID < events[j].ChannelID
		}
		return events[i].TS < events[j].TS
	})
	for _, event := range events {
		if _, err := s.Deliver(ctx, event); err != nil {
			return err
		}
	}
	if err := s.State.SaveSnapshot(ctx, channelSnapshot, threadSnapshot, false); err != nil {
		return err
	}
	return s.State.PruneDelivered(ctx, cutoff)
}

func threadChanged(message slackevents.SlackMessage, previous watchstate.ThreadState, tracked bool, previousChannelTS string) bool {
	if !tracked {
		return message.TS > previousChannelTS && message.ReplyCount > 0
	}
	return message.ReplyCount != previous.ReplyCount || message.LatestReply != previous.LatestReply
}

func (s *Service) convert(message slackevents.SlackMessage) (slackevents.Event, bool) {
	return slackevents.ConvertEvent(slackevents.SocketEvent{Event: message}, slackevents.Options{
		BotUserID:   s.BotUserID,
		BotID:       s.BotID,
		IncludeSelf: s.IncludeSelf,
		Source:      "catch_up",
	})
}

func (s *Service) Deliver(ctx context.Context, event slackevents.Event) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.MaxEvents > 0 && s.emitted >= s.MaxEvents {
		return false, ErrLimitReached
	}
	delivered, err := s.State.Delivered(ctx, event.ChannelID, event.TS)
	if err != nil {
		return false, err
	}
	if delivered {
		return false, nil
	}
	out := s.Out
	if out == nil {
		out = io.Discard
	}
	if err := slackevents.WriteEvent(out, event); err != nil {
		return false, fmt.Errorf("write event: %w", err)
	}
	if err := s.State.MarkDelivered(ctx, event.ChannelID, event.TS); err != nil {
		return false, err
	}
	s.emitted++
	return true, nil
}

func (s *Service) Emitted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emitted
}

func sortSnapshots(channels []watchstate.ChannelState, threads []watchstate.ThreadState) {
	sort.Slice(channels, func(i, j int) bool { return channels[i].ChannelID < channels[j].ChannelID })
	sort.Slice(threads, func(i, j int) bool {
		if threads[i].ChannelID == threads[j].ChannelID {
			return threads[i].RootTS < threads[j].RootTS
		}
		return threads[i].ChannelID < threads[j].ChannelID
	})
}

func slackTimestamp(value time.Time) string {
	return fmt.Sprintf("%d.%06d", value.Unix(), value.Nanosecond()/1000)
}
