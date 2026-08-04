package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bloom-and-co/slack-watch/internal/settings"
	"github.com/bloom-and-co/slack-watch/internal/slackapi"
)

func TestPostWritesMachineReadableResultAfterChannelPreflight(t *testing.T) {
	client := newFakeWriteClient()
	client.resolvedChannelID = "C1"
	client.messageResult = slackapi.MessageResult{ChannelID: "C1", TS: "1700000000.000001"}
	stdout, stderr, code := runWrite(t, client, []string{"post", "--channel", "test-channel", "--text", "hello"}, nil)

	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	assertJSONObject(t, stdout, map[string]any{
		"ok": true, "operation": "post", "channel_id": "C1", "ts": "1700000000.000001",
	})
	if client.channelChecks != 1 || client.nameResolutions != 1 || len(client.postRequests) != 1 {
		t.Fatalf("checks=%d resolutions=%d posts=%d", client.channelChecks, client.nameResolutions, len(client.postRequests))
	}
	if got := client.postRequests[0]; got.ChannelID != "C1" || got.Text != "hello" || got.ThreadTS != "" {
		t.Fatalf("request = %#v", got)
	}
}

func TestReplyReadsExplicitStdinAndReturnsRootTimestamp(t *testing.T) {
	client := newFakeWriteClient()
	client.messageResult = slackapi.MessageResult{ChannelID: "C123", TS: "1700000001.000002"}
	stdout, stderr, code := runWrite(t, client, []string{
		"reply", "--channel", "C123", "--thread-ts", "1700000000.000001", "--text-file", "-",
	}, strings.NewReader("reply from stdin"))

	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	assertJSONObject(t, stdout, map[string]any{
		"ok": true, "operation": "reply", "channel_id": "C123",
		"thread_ts": "1700000000.000001", "ts": "1700000001.000002",
	})
	if got := client.postRequests[0]; got.Text != "reply from stdin" || got.ThreadTS != "1700000000.000001" {
		t.Fatalf("request = %#v", got)
	}
}

func TestImageReplyUploadsOneValidatedImageAndReturnsFileID(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "image.png")
	pngData := validPNG(t, 1)
	if err := os.WriteFile(imagePath, pngData, 0o600); err != nil {
		t.Fatal(err)
	}
	client := newFakeWriteClient()
	client.uploadedFileID = "F1"
	client.messageResult = slackapi.MessageResult{ChannelID: "C123", TS: "1700000001.000002"}
	stdout, stderr, code := runWrite(t, client, []string{
		"reply", "--channel", "C123", "--thread-ts", "1700000000.000001",
		"--text", "see image", "--image", imagePath,
	}, nil)

	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	assertJSONObject(t, stdout, map[string]any{
		"ok": true, "operation": "reply", "channel_id": "C123",
		"thread_ts": "1700000000.000001", "ts": "1700000001.000002", "file_id": "F1",
	})
	if client.uploadFilename != "image.png" || client.uploadContentType != "image/png" || !bytes.Equal(client.uploadBody, pngData) {
		t.Fatalf("upload filename=%q contentType=%q body=%q", client.uploadFilename, client.uploadContentType, client.uploadBody)
	}
	if len(client.postRequests) != 1 || client.postRequests[0].ImageFileID != "F1" {
		t.Fatalf("posts = %#v", client.postRequests)
	}
}

func TestReactionAddAndRemoveReturnJSON(t *testing.T) {
	for _, operation := range []string{"add", "remove"} {
		t.Run(operation, func(t *testing.T) {
			client := newFakeWriteClient()
			stdout, stderr, code := runWrite(t, client, []string{
				"reaction", operation, "--channel", "C123", "--ts", "1700000000.000001", "--name", "eyes",
			}, nil)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit=%d stderr=%q", code, stderr)
			}
			assertJSONObject(t, stdout, map[string]any{
				"ok": true, "operation": "reaction." + operation, "channel_id": "C123",
				"ts": "1700000000.000001", "name": "eyes",
			})
			if operation == "add" && len(client.addReactionRequests) != 1 {
				t.Fatalf("add calls = %d", len(client.addReactionRequests))
			}
			if operation == "remove" && len(client.removeReactionRequests) != 1 {
				t.Fatalf("remove calls = %d", len(client.removeReactionRequests))
			}
		})
	}
}

func TestWriteUsageErrorsAreJSONAndMakeNoSlackCalls(t *testing.T) {
	for _, args := range [][]string{
		{"post", "--channel", "C123"},
		{"post", "--channel", "C123", "--text", "one", "--text-file", "-"},
		{"reply", "--channel", "C123", "--text", "missing thread"},
		{"reaction", "delete", "--channel", "C123", "--ts", "1", "--name", "eyes"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			client := newFakeWriteClient()
			stdout, stderr, code := runWrite(t, client, args, strings.NewReader("stdin secret"))
			if code != ExitUsage || stdout != "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			assertErrorJSON(t, stderr, "usage_error", false)
			if client.totalSlackCalls() != 0 {
				t.Fatalf("Slack calls = %d", client.totalSlackCalls())
			}
		})
	}
}

func TestMalformedTimestampsFailBeforeSlackCalls(t *testing.T) {
	for _, args := range [][]string{
		{"reply", "--channel", "C123", "--thread-ts", "not-a-timestamp", "--text", "reply"},
		{"reaction", "add", "--channel", "C123", "--ts", "1700000000", "--name", "eyes"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			client := newFakeWriteClient()
			stdout, stderr, code := runWrite(t, client, args, nil)
			if code != ExitUsage || stdout != "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			assertErrorJSON(t, stderr, "invalid_timestamp", false)
			if client.totalSlackCalls() != 0 {
				t.Fatalf("Slack calls = %d", client.totalSlackCalls())
			}
		})
	}
}

func TestWriteConfigAndPreflightErrorsMakeNoWriteCalls(t *testing.T) {
	t.Run("missing token", func(t *testing.T) {
		client := newFakeWriteClient()
		var stdout, stderr bytes.Buffer
		code := Run(t.Context(), Config{
			Args: []string{"post", "--channel", "C123", "--text", "private text"},
			Env:  mapEnv{}, Client: client, Stdout: &stdout, Stderr: &stderr,
		})
		if code != ExitConfig || stdout.Len() != 0 {
			t.Fatalf("exit=%d stdout=%q", code, stdout.String())
		}
		assertErrorJSON(t, stderr.String(), "missing_bot_token", false)
		if client.totalSlackCalls() != 0 || strings.Contains(stderr.String(), "private text") {
			t.Fatalf("calls=%d stderr=%q", client.totalSlackCalls(), stderr.String())
		}
	})

	t.Run("channel preflight", func(t *testing.T) {
		client := newFakeWriteClient()
		client.channelAccessError = &slackapi.APIError{Method: "conversations.history", Code: "not_in_channel"}
		client.nameResolveError = &slackapi.APIError{Method: "conversations.list", Code: "missing_scope"}
		stdout, stderr, code := runWrite(t, client, []string{"post", "--channel", "C123", "--text", "private text"}, nil)
		if code != ExitAuthPermissions || stdout != "" {
			t.Fatalf("exit=%d stdout=%q", code, stdout)
		}
		assertErrorJSON(t, stderr, "channel_preflight_failed", false)
		if len(client.postRequests) != 0 || client.uploadCalls != 0 || strings.Contains(stderr, "private text") {
			t.Fatalf("posts=%d uploads=%d stderr=%q", len(client.postRequests), client.uploadCalls, stderr)
		}
	})
}

func TestImageValidationFailsBeforeSlackCalls(t *testing.T) {
	dir := t.TempDir()
	nonImage := filepath.Join(dir, "not-image.png")
	if err := os.WriteFile(nonImage, []byte("plain text"), 0o600); err != nil {
		t.Fatal(err)
	}
	realImage := filepath.Join(dir, "real.png")
	if err := os.WriteFile(realImage, validPNG(t, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(dir, "link.png")
	if err := os.Symlink(realImage, symlink); err != nil {
		t.Fatal(err)
	}

	prefixedGarbage := filepath.Join(dir, "prefixed-garbage.png")
	if err := os.WriteFile(prefixedGarbage, []byte("\x89PNG\r\n\x1a\nnot-an-image"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Join(dir, "missing.png"), nonImage, prefixedGarbage, symlink, dir} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			client := newFakeWriteClient()
			stdout, stderr, code := runWrite(t, client, []string{
				"post", "--channel", "C123", "--text", "private text", "--image", path,
			}, nil)
			if code != ExitUsage || stdout != "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			assertErrorJSON(t, stderr, "invalid_image", false)
			if client.totalSlackCalls() != 0 || strings.Contains(stderr, "private text") {
				t.Fatalf("calls=%d stderr=%q", client.totalSlackCalls(), stderr)
			}
		})
	}
}

func TestImageUploadUsesValidatedSnapshotWhenSourceChangesDuringPreflight(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "image.png")
	original := validPNG(t, 3)
	if err := os.WriteFile(imagePath, original, 0o600); err != nil {
		t.Fatal(err)
	}
	client := newFakeWriteClient()
	client.uploadedFileID = "F1"
	client.messageResult = slackapi.MessageResult{ChannelID: "C123", TS: "1700000001.000002"}
	client.channelCheckHook = func() {
		if err := os.WriteFile(imagePath, []byte("changed after validation"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, stderr, code := runWrite(t, client, []string{
		"post", "--channel", "C123", "--text", "image", "--image", imagePath,
	}, nil)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !bytes.Equal(client.uploadBody, original) {
		t.Fatalf("uploaded bytes changed: got=%d want=%d", len(client.uploadBody), len(original))
	}
}

func TestImagePostFailureReportsPartialSuccessWithoutInputLeak(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(imagePath, validPNG(t, 4), 0o600); err != nil {
		t.Fatal(err)
	}
	client := newFakeWriteClient()
	client.uploadedFileID = "F1"
	client.postError = &slackapi.APIError{Method: "chat.postMessage", Code: "missing_scope"}
	stdout, stderr, code := runWrite(t, client, []string{
		"post", "--channel", "C123", "--text", "private text", "--image", imagePath,
	}, nil)
	if code != ExitAuthPermissions || stdout != "" {
		t.Fatalf("exit=%d stdout=%q", code, stdout)
	}
	var payload struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Partial bool   `json:"partial"`
			FileID  string `json:"file_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stderr), &payload); err != nil {
		t.Fatalf("stderr is not JSON: %q: %v", stderr, err)
	}
	if payload.OK || payload.Error.Code != "missing_scope" || !payload.Error.Partial || payload.Error.FileID != "F1" {
		t.Fatalf("error = %#v", payload)
	}
	if strings.Contains(stderr, "private text") || strings.Contains(stderr, imagePath) {
		t.Fatalf("stderr leaked input: %q", stderr)
	}
}

func TestUploadCompletionErrorReportsKnownFileAsPartial(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(imagePath, validPNG(t, 5), 0o600); err != nil {
		t.Fatal(err)
	}
	client := newFakeWriteClient()
	client.uploadedFileID = "F1"
	client.uploadError = &slackapi.OutcomeError{Err: &slackapi.APIError{Method: "files.completeUploadExternal", Code: "internal_error"}, FileID: "F1"}
	stdout, stderr, code := runWrite(t, client, []string{
		"post", "--channel", "C123", "--text", "private text", "--image", imagePath,
	}, nil)
	if code != ExitAuthPermissions || stdout != "" {
		t.Fatalf("exit=%d stdout=%q", code, stdout)
	}
	assertPartialError(t, stderr, "internal_error", "post", "C123", "", "", "F1")
}

func TestSuccessfulWriteWithStdoutFailureReportsRecoveryIdentifiers(t *testing.T) {
	client := newFakeWriteClient()
	client.messageResult = slackapi.MessageResult{ChannelID: "C123", TS: "1700000001.000002"}
	var stderr bytes.Buffer
	code := Run(t.Context(), Config{
		Args: []string{"reply", "--channel", "C123", "--thread-ts", "1700000000.000001", "--text", "reply"},
		Env:  mapEnv{"SLACK_BOT_TOKEN": "xoxb-test"}, Client: client,
		Stdout: failingWriter{}, Stderr: &stderr,
	})
	if code != ExitInternal {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	assertPartialError(t, stderr.String(), "result_write_failed", "reply", "C123", "1700000000.000001", "1700000001.000002", "")
}

func TestWriteHelpDoesNotLoadConfigurationOrCallSlack(t *testing.T) {
	for _, args := range [][]string{{"post", "--help"}, {"reply", "--help"}, {"reaction", "--help"}, {"reaction", "add", "--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			client := newFakeWriteClient()
			loaderCalled := false
			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), Config{
				Args: args, Client: client, Stdout: &stdout, Stderr: &stderr,
				LoadSettings: func() (settings.Values, error) {
					loaderCalled = true
					return settings.Values{}, errors.New("must not load")
				},
			})
			if code != ExitOK || stderr.Len() != 0 || loaderCalled || client.totalSlackCalls() != 0 {
				t.Fatalf("exit=%d stderr=%q loader=%v calls=%d", code, stderr.String(), loaderCalled, client.totalSlackCalls())
			}
			if !strings.Contains(stdout.String(), "slack-watch post") || !strings.Contains(stdout.String(), "reaction add") {
				t.Fatalf("help = %q", stdout.String())
			}
		})
	}
}

type fakeWriteClient struct {
	*fakeClient
	messageResult          slackapi.MessageResult
	postError              error
	postRequests           []slackapi.MessageRequest
	uploadedFileID         string
	uploadError            error
	uploadCalls            int
	uploadFilename         string
	uploadContentType      string
	uploadBody             []byte
	addReactionError       error
	removeReactionError    error
	addReactionRequests    []slackapi.ReactionRequest
	removeReactionRequests []slackapi.ReactionRequest
	channelCheckHook       func()
}

func (c *fakeWriteClient) CheckChannelAccess(ctx context.Context, token string, channelID string) error {
	if c.channelCheckHook != nil {
		c.channelCheckHook()
		c.channelCheckHook = nil
	}
	return c.fakeClient.CheckChannelAccess(ctx, token, channelID)
}

func newFakeWriteClient() *fakeWriteClient {
	return &fakeWriteClient{fakeClient: &fakeClient{resolvedChannelID: "C123"}}
}

func (c *fakeWriteClient) PostMessage(_ context.Context, _ string, request slackapi.MessageRequest) (slackapi.MessageResult, error) {
	c.postRequests = append(c.postRequests, request)
	return c.messageResult, c.postError
}

func (c *fakeWriteClient) UploadImage(_ context.Context, _ string, filename string, contentType string, _ int64, body io.Reader) (string, error) {
	c.uploadCalls++
	c.uploadFilename = filename
	c.uploadContentType = contentType
	c.uploadBody, _ = io.ReadAll(body)
	return c.uploadedFileID, c.uploadError
}

func (c *fakeWriteClient) AddReaction(_ context.Context, _ string, request slackapi.ReactionRequest) error {
	c.addReactionRequests = append(c.addReactionRequests, request)
	return c.addReactionError
}

func (c *fakeWriteClient) RemoveReaction(_ context.Context, _ string, request slackapi.ReactionRequest) error {
	c.removeReactionRequests = append(c.removeReactionRequests, request)
	return c.removeReactionError
}

func (c *fakeWriteClient) totalSlackCalls() int {
	return c.authCalls + c.channelChecks + c.nameResolutions + len(c.postRequests) + c.uploadCalls +
		len(c.addReactionRequests) + len(c.removeReactionRequests)
}

func runWrite(t *testing.T, client *fakeWriteClient, args []string, stdin io.Reader) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), Config{
		Args: args, Env: mapEnv{"SLACK_BOT_TOKEN": "xoxb-test"}, Client: client,
		Stdin: stdin, Stdout: &stdout, Stderr: &stderr,
	})
	return stdout.String(), stderr.String(), code
}

func assertJSONObject(t *testing.T, raw string, want map[string]any) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("not JSON: %q: %v", raw, err)
	}
	if len(got) != len(want) {
		t.Fatalf("JSON = %#v, want %#v", got, want)
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("JSON[%q] = %#v, want %#v; full=%#v", key, got[key], value, got)
		}
	}
}

func assertErrorJSON(t *testing.T, raw string, code string, partial bool) {
	t.Helper()
	var got struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Partial bool   `json:"partial"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("not JSON: %q: %v", raw, err)
	}
	if got.OK || got.Error.Code != code || got.Error.Message == "" || got.Error.Partial != partial {
		t.Fatalf("error JSON = %#v", got)
	}
}

func assertPartialError(t *testing.T, raw string, code string, operation string, channelID string, threadTS string, ts string, fileID string) {
	t.Helper()
	var got struct {
		OK    bool `json:"ok"`
		Error struct {
			Code      string `json:"code"`
			Partial   bool   `json:"partial"`
			Operation string `json:"operation"`
			ChannelID string `json:"channel_id"`
			ThreadTS  string `json:"thread_ts"`
			TS        string `json:"ts"`
			FileID    string `json:"file_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("not JSON: %q: %v", raw, err)
	}
	if got.OK || got.Error.Code != code || !got.Error.Partial || got.Error.Operation != operation ||
		got.Error.ChannelID != channelID || got.Error.ThreadTS != threadTS || got.Error.TS != ts || got.Error.FileID != fileID {
		t.Fatalf("partial error JSON = %#v", got)
	}
}

func validPNG(t *testing.T, value uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: value, G: value, B: value, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return encoded.Bytes()
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }
