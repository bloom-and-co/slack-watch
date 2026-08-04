package slackapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestPostMessageReturnsSlackIdentifiers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat.postMessage" || r.Method != http.MethodPost {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer xoxb-test" {
			t.Fatalf("Authorization = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		want := map[string]any{"channel": "C1", "text": "hello"}
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("body = %#v, want %#v", body, want)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "channel": "C1", "ts": "1700000000.000001"})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api", HTTPClient: server.Client()})
	result, err := client.PostMessage(t.Context(), "xoxb-test", MessageRequest{ChannelID: "C1", Text: "hello"})
	if err != nil {
		t.Fatalf("PostMessage: %v", err)
	}
	if result.ChannelID != "C1" || result.TS != "1700000000.000001" {
		t.Fatalf("result = %#v", result)
	}
}

func TestPostMessageUsesThreadAndSlackImageBlock(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Channel  string           `json:"channel"`
			ThreadTS string           `json:"thread_ts"`
			Text     string           `json:"text"`
			Blocks   []map[string]any `json:"blocks"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Channel != "C1" || body.ThreadTS != "1700000000.000001" || body.Text != "reply text" {
			t.Fatalf("body = %#v", body)
		}
		if len(body.Blocks) != 2 || body.Blocks[0]["type"] != "section" || body.Blocks[1]["type"] != "image" {
			t.Fatalf("blocks = %#v", body.Blocks)
		}
		slackFile, ok := body.Blocks[1]["slack_file"].(map[string]any)
		if !ok || slackFile["id"] != "F1" {
			t.Fatalf("slack_file = %#v", body.Blocks[1]["slack_file"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "channel": "C1", "ts": "1700000001.000002"})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	_, err := client.PostMessage(t.Context(), "xoxb-test", MessageRequest{
		ChannelID: "C1", ThreadTS: "1700000000.000001", Text: "reply text", ImageFileID: "F1",
	})
	if err != nil {
		t.Fatalf("PostMessage: %v", err)
	}
}

func TestUploadImageUsesExternalFlowWithoutLeakingTokenToUploadURL(t *testing.T) {
	var paths []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/api/files.getUploadURLExternal":
			if got := r.Header.Get("Authorization"); got != "Bearer xoxb-secret" {
				t.Fatalf("get upload Authorization = %q", got)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			if r.Form.Get("filename") != "image.png" || r.Form.Get("length") != "8" {
				t.Fatalf("form = %#v", r.Form)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "upload_url": server.URL + "/upload", "file_id": "F1"})
		case "/upload":
			if got := r.Header.Get("Authorization"); got != "" {
				t.Fatalf("upload URL received Authorization = %q", got)
			}
			if got := r.Header.Get("Content-Type"); got != "image/png" {
				t.Fatalf("Content-Type = %q", got)
			}
			body, _ := io.ReadAll(r.Body)
			if string(body) != "PNG DATA" {
				t.Fatalf("upload body = %q", body)
			}
			_, _ = io.WriteString(w, "OK - 8")
		case "/api/files.completeUploadExternal":
			if got := r.Header.Get("Authorization"); got != "Bearer xoxb-secret" {
				t.Fatalf("complete Authorization = %q", got)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode complete body: %v", err)
			}
			if _, exists := body["channel_id"]; exists {
				t.Fatalf("complete unexpectedly shared file: %#v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "files": []map[string]any{{"id": "F1", "title": "image.png"}}})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL + "/api", HTTPClient: server.Client()})
	fileID, err := client.UploadImage(t.Context(), "xoxb-secret", "image.png", "image/png", 8, bytes.NewBufferString("PNG DATA"))
	if err != nil {
		t.Fatalf("UploadImage: %v", err)
	}
	if fileID != "F1" {
		t.Fatalf("fileID = %q", fileID)
	}
	wantPaths := []string{"/api/files.getUploadURLExternal", "/upload", "/api/files.completeUploadExternal"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("paths = %#v, want %#v", paths, wantPaths)
	}
}

func TestUploadImagePreservesFileIDWhenCompletionOutcomeIsUncertain(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files.getUploadURLExternal":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "upload_url": server.URL + "/upload", "file_id": "F1"})
		case "/upload":
			_, _ = io.WriteString(w, "OK")
		case "/files.completeUploadExternal":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "internal_error"})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	fileID, err := client.UploadImage(t.Context(), "xoxb-secret", "image.png", "image/png", 8, bytes.NewBufferString("PNG DATA"))
	var outcomeErr *OutcomeError
	if fileID != "F1" || !errors.As(err, &outcomeErr) || outcomeErr.FileID != "F1" {
		t.Fatalf("fileID=%q error=%#v", fileID, err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "internal_error" {
		t.Fatalf("API error = %#v", err)
	}
}

func TestUploadImagePreservesFileIDWhenExternalUploadOutcomeIsUncertain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files.getUploadURLExternal" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "upload_url": "https://upload.invalid/body", "file_id": "F1",
		})
	}))
	defer server.Close()

	serverTransport := server.Client().Transport
	httpClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "upload.invalid" {
			return serverTransport.RoundTrip(request)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		if string(body) != "PNG DATA" {
			t.Fatalf("upload body = %q", body)
		}
		return nil, fmt.Errorf("response lost after upload body was sent")
	})}

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: httpClient})
	fileID, err := client.UploadImage(t.Context(), "xoxb-secret", "image.png", "image/png", 8, bytes.NewBufferString("PNG DATA"))
	var outcomeErr *OutcomeError
	if fileID != "F1" || !errors.As(err, &outcomeErr) || outcomeErr.FileID != "F1" {
		t.Fatalf("fileID=%q error=%#v", fileID, err)
	}
}

func TestPostMessageMarksInternalErrorOutcomeUncertain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "fatal_error"})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	_, err := client.PostMessage(t.Context(), "xoxb-secret", MessageRequest{ChannelID: "C1", Text: "text"})
	var outcomeErr *OutcomeError
	if !errors.As(err, &outcomeErr) {
		t.Fatalf("error = %#v, want OutcomeError", err)
	}
}

func TestReactionMethodsCallOnlyCurrentBotsReactionEndpoints(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		want := map[string]string{"channel": "C1", "timestamp": "1700000000.000001", "name": "eyes"}
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("body = %#v, want %#v", body, want)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	request := ReactionRequest{ChannelID: "C1", TS: "1700000000.000001", Name: "eyes"}
	if err := client.AddReaction(t.Context(), "xoxb-test", request); err != nil {
		t.Fatalf("AddReaction: %v", err)
	}
	if err := client.RemoveReaction(t.Context(), "xoxb-test", request); err != nil {
		t.Fatalf("RemoveReaction: %v", err)
	}
	if !reflect.DeepEqual(paths, []string{"/reactions.add", "/reactions.remove"}) {
		t.Fatalf("paths = %#v", paths)
	}
}

func TestSlackAPIErrorHasMachineReadableCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "missing_scope"})
	}))
	defer server.Close()

	client := New(ClientConfig{BaseURL: server.URL, HTTPClient: server.Client()})
	_, err := client.PostMessage(t.Context(), "xoxb-secret", MessageRequest{ChannelID: "C1", Text: "secret text"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "missing_scope" || apiErr.Method != "chat.postMessage" {
		t.Fatalf("error = %#v", err)
	}
	if contains(err.Error(), "xoxb-secret") || contains(err.Error(), "secret text") {
		t.Fatalf("error leaked input: %q", err)
	}
}
