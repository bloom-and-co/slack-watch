package slackapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestListJoinedChannelsPaginatesAndFiltersMembership(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got := r.Header.Get("Authorization"); got != "Bearer bot-secret" {
			t.Fatalf("Authorization = %q", got)
		}
		if r.URL.Path != "/conversations.list" || r.URL.Query().Get("types") != "public_channel,private_channel" ||
			r.URL.Query().Get("exclude_archived") != "true" || r.URL.Query().Get("limit") != "200" {
			t.Fatalf("request = %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if requests == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"channels": []map[string]any{
					{"id": "C1", "name": "joined", "is_member": true},
					{"id": "C2", "name": "not-joined", "is_member": false},
				},
				"response_metadata": map[string]string{"next_cursor": "next"},
			})
			return
		}
		if r.URL.Query().Get("cursor") != "next" {
			t.Fatalf("cursor = %q", r.URL.Query().Get("cursor"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"channels": []map[string]any{{"id": "G1", "name": "private", "is_member": true}},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	channels, err := client.ListJoinedChannels(context.Background(), "bot-secret")
	if err != nil {
		t.Fatalf("ListJoinedChannels: %v", err)
	}
	want := []Channel{{ID: "C1", Name: "joined", IsMember: true}, {ID: "G1", Name: "private", IsMember: true}}
	if !reflect.DeepEqual(channels, want) {
		t.Fatalf("channels = %#v, want %#v", channels, want)
	}
}

func TestConversationHistoryPaginatesWithOldestAndPreservesThreadMetadata(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		query := r.URL.Query()
		if r.URL.Path != "/conversations.history" || query.Get("channel") != "C1" ||
			query.Get("oldest") != "1690000000.000000" || query.Get("limit") != "200" {
			t.Fatalf("request = %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if requests == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"messages": []map[string]any{{
					"type": "message", "user": "U2", "text": "new", "ts": "1700000002.000002",
					"reply_count": 2, "latest_reply": "1700000004.000004",
					"files": []map[string]any{{"id": "F1", "name": "image.png", "mimetype": "image/png", "size": 123}},
				}},
				"response_metadata": map[string]string{"next_cursor": "next"},
			})
			return
		}
		if query.Get("cursor") != "next" {
			t.Fatalf("cursor = %q", query.Get("cursor"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"messages": []map[string]any{{
				"type": "message", "user": "U1", "text": "old", "ts": "1700000001.000001",
			}},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	messages, err := client.ConversationHistory(context.Background(), "bot-secret", "C1", "1690000000.000000")
	if err != nil {
		t.Fatalf("ConversationHistory: %v", err)
	}
	if len(messages) != 2 || messages[0].Channel != "C1" || messages[1].Channel != "C1" {
		t.Fatalf("messages = %#v", messages)
	}
	if messages[0].ReplyCount != 2 || messages[0].LatestReply != "1700000004.000004" ||
		len(messages[0].Files) != 1 || messages[0].Files[0].ID != "F1" {
		t.Fatalf("new message metadata = %#v", messages[0])
	}
}

func TestConversationRepliesPaginatesAndSetsChannel(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		query := r.URL.Query()
		if r.URL.Path != "/conversations.replies" || query.Get("channel") != "C1" ||
			query.Get("ts") != "1700000001.000001" || query.Get("limit") != "200" {
			t.Fatalf("request = %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if requests == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"messages": []map[string]any{
					{"type": "message", "user": "U1", "text": "root", "ts": "1700000001.000001"},
					{"type": "message", "user": "U2", "text": "reply", "ts": "1700000002.000002", "thread_ts": "1700000001.000001"},
				},
				"response_metadata": map[string]string{"next_cursor": "next"},
			})
			return
		}
		if query.Get("cursor") != "next" {
			t.Fatalf("cursor = %q", query.Get("cursor"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"messages": []map[string]any{{
				"type": "message", "user": "U3", "text": "reply 2", "ts": "1700000003.000003", "thread_ts": "1700000001.000001",
			}},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	messages, err := client.ConversationReplies(context.Background(), "bot-secret", "C1", "1700000001.000001")
	if err != nil {
		t.Fatalf("ConversationReplies: %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("messages = %#v", messages)
	}
	for _, message := range messages {
		if message.Channel != "C1" {
			t.Fatalf("message channel = %q", message.Channel)
		}
	}
}
