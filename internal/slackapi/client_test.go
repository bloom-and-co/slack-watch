package slackapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthTestReturnsBotIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer xoxb-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if r.URL.Path != "/api/auth.test" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"team_id": "T1",
			"user_id": "UBOT",
			"bot_id":  "BBOT",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	identity, err := client.AuthTest(t.Context(), "xoxb-test")
	if err != nil {
		t.Fatalf("AuthTest failed: %v", err)
	}
	if identity.TeamID != "T1" || identity.UserID != "UBOT" || identity.BotID != "BBOT" {
		t.Fatalf("identity = %+v", identity)
	}
}

func TestOpenSocketURLUsesAppToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer xapp-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if r.URL.Path != "/api/apps.connections.open" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":  true,
			"url": "ws://example.test/socket",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	url, err := client.OpenSocketURL(t.Context(), "xapp-test")
	if err != nil {
		t.Fatalf("OpenSocketURL failed: %v", err)
	}
	if url != "ws://example.test/socket" {
		t.Fatalf("url = %q", url)
	}
}

func TestCheckChannelAccessUsesBotToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer xoxb-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if r.URL.Path != "/api/conversations.history" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("channel"); got != "C1" {
			t.Fatalf("channel = %q", got)
		}
		if got := r.URL.Query().Get("limit"); got != "1" {
			t.Fatalf("limit = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	if err := client.CheckChannelAccess(t.Context(), "xoxb-test", "C1"); err != nil {
		t.Fatalf("CheckChannelAccess failed: %v", err)
	}
}

func TestCheckChannelAccessErrorDoesNotExposeToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"error": "channel_not_found",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	err := client.CheckChannelAccess(t.Context(), "xoxb-secret-token", "C1")
	if err == nil {
		t.Fatal("CheckChannelAccess succeeded unexpectedly")
	}
	got := err.Error()
	if !contains(got, "channel_not_found") {
		t.Fatalf("error = %q, want Slack error", got)
	}
	if contains(got, "xoxb-secret-token") {
		t.Fatalf("error exposed token: %q", got)
	}
}

func TestResolveChannelNameFindsVisibleChannel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer xoxb-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if r.URL.Path != "/api/conversations.list" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("types"); got != "public_channel,private_channel" {
			t.Fatalf("types = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"channels": []map[string]any{
				{"id": "C1", "name": "general"},
				{"id": "C2", "name": "example-channel"},
			},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	channelID, err := client.ResolveChannelName(t.Context(), "xoxb-test", "example-channel")
	if err != nil {
		t.Fatalf("ResolveChannelName failed: %v", err)
	}
	if channelID != "C2" {
		t.Fatalf("channelID = %q", channelID)
	}
}

func TestResolveChannelNameUsesCursor(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":       true,
				"channels": []map[string]any{{"id": "C1", "name": "general"}},
				"response_metadata": map[string]any{
					"next_cursor": "next-page",
				},
			})
			return
		}
		if got := r.URL.Query().Get("cursor"); got != "next-page" {
			t.Fatalf("cursor = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"channels": []map[string]any{{"id": "C2", "name": "example-channel"}},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	channelID, err := client.ResolveChannelName(t.Context(), "xoxb-test", "#example-channel")
	if err != nil {
		t.Fatalf("ResolveChannelName failed: %v", err)
	}
	if channelID != "C2" {
		t.Fatalf("channelID = %q", channelID)
	}
	if requests != 2 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestResolveChannelNameNotFoundDoesNotExposeToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"channels": []map[string]any{{"id": "C1", "name": "general"}},
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	_, err := client.ResolveChannelName(t.Context(), "xoxb-secret-token", "example-channel")
	if err == nil {
		t.Fatal("ResolveChannelName succeeded unexpectedly")
	}
	got := err.Error()
	if !contains(got, "channel name not found") {
		t.Fatalf("error = %q", got)
	}
	if contains(got, "xoxb-secret-token") {
		t.Fatalf("error exposed token: %q", got)
	}
}

func TestResolveChannelNameMissingScopeDoesNotExposeToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       false,
			"error":    "missing_scope",
			"needed":   "channels:read,groups:read",
			"provided": "channels:history",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	_, err := client.ResolveChannelName(t.Context(), "xoxb-secret-token", "example-channel")
	if err == nil {
		t.Fatal("ResolveChannelName succeeded unexpectedly")
	}
	got := err.Error()
	if !contains(got, "missing_scope") {
		t.Fatalf("error = %q, want missing_scope", got)
	}
	if contains(got, "xoxb-secret-token") {
		t.Fatalf("error exposed token: %q", got)
	}
}

func TestSlackAPIErrorDoesNotExposeToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"error": "invalid_auth",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	_, err := client.AuthTest(t.Context(), "xoxb-secret-token")
	if err == nil {
		t.Fatal("AuthTest succeeded unexpectedly")
	}
	got := err.Error()
	if got == "" || got == "xoxb-secret-token" {
		t.Fatalf("bad error: %q", got)
	}
	if contains(got, "xoxb-secret-token") {
		t.Fatalf("error exposed token: %q", got)
	}
}

func TestSlackAPIHTTPErrorDoesNotExposeToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"error": "invalid_auth",
		})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api"})
	_, err := client.AuthTest(t.Context(), "xoxb-secret-token")
	if err == nil {
		t.Fatal("AuthTest succeeded unexpectedly")
	}
	got := err.Error()
	if !contains(got, "HTTP 401") {
		t.Fatalf("error = %q, want HTTP status", got)
	}
	if contains(got, "xoxb-secret-token") {
		t.Fatalf("error exposed token: %q", got)
	}
}

func contains(s, needle string) bool {
	for i := 0; i+len(needle) <= len(s); i++ {
		if s[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
