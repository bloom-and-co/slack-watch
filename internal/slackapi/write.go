package slackapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type MessageRequest struct {
	ChannelID   string
	ThreadTS    string
	Text        string
	ImageFileID string
}

type MessageResult struct {
	ChannelID string
	TS        string
}

type ReactionRequest struct {
	ChannelID string
	TS        string
	Name      string
}

type OutcomeError struct {
	Err    error
	FileID string
}

func (e *OutcomeError) Error() string { return e.Err.Error() }
func (e *OutcomeError) Unwrap() error { return e.Err }

type MessageWriter interface {
	PostMessage(context.Context, string, MessageRequest) (MessageResult, error)
	UploadImage(context.Context, string, string, string, int64, io.Reader) (string, error)
	AddReaction(context.Context, string, ReactionRequest) error
	RemoveReaction(context.Context, string, ReactionRequest) error
}

type messageBlock struct {
	Type      string          `json:"type"`
	Text      *blockText      `json:"text,omitempty"`
	SlackFile *blockSlackFile `json:"slack_file,omitempty"`
	AltText   string          `json:"alt_text,omitempty"`
}

type blockText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type blockSlackFile struct {
	ID string `json:"id"`
}

func (c *Client) PostMessage(ctx context.Context, botToken string, request MessageRequest) (MessageResult, error) {
	payload := struct {
		Channel  string         `json:"channel"`
		ThreadTS string         `json:"thread_ts,omitempty"`
		Text     string         `json:"text"`
		Blocks   []messageBlock `json:"blocks,omitempty"`
	}{Channel: request.ChannelID, ThreadTS: request.ThreadTS, Text: request.Text}
	if request.ImageFileID != "" {
		for _, chunk := range splitRunes(request.Text, 3000) {
			payload.Blocks = append(payload.Blocks, messageBlock{
				Type: "section",
				Text: &blockText{Type: "mrkdwn", Text: chunk},
			})
		}
		payload.Blocks = append(payload.Blocks, messageBlock{
			Type: "image", SlackFile: &blockSlackFile{ID: request.ImageFileID}, AltText: "Attached image",
		})
	}

	var response apiResponse
	if err := c.postJSON(ctx, "chat.postMessage", botToken, payload, &response); err != nil {
		if outcomeUncertain(err) {
			return MessageResult{}, &OutcomeError{Err: err}
		}
		return MessageResult{}, err
	}
	if response.Channel == "" || response.TS == "" {
		return MessageResult{}, &OutcomeError{Err: fmt.Errorf("slack API chat.postMessage response missing channel or ts")}
	}
	return MessageResult{ChannelID: response.Channel, TS: response.TS}, nil
}

func (c *Client) UploadImage(ctx context.Context, botToken string, filename string, contentType string, size int64, body io.Reader) (string, error) {
	values := url.Values{}
	values.Set("filename", filename)
	values.Set("length", strconv.FormatInt(size, 10))
	var target apiResponse
	if err := c.postForm(ctx, "files.getUploadURLExternal", botToken, values, &target); err != nil {
		return "", err
	}
	if target.UploadURL == "" || target.FileID == "" {
		return "", fmt.Errorf("slack API files.getUploadURLExternal response missing upload_url or file_id")
	}
	if err := c.uploadExternal(ctx, target.UploadURL, contentType, size, body); err != nil {
		if outcomeUncertain(err) {
			return target.FileID, &OutcomeError{Err: err, FileID: target.FileID}
		}
		return "", err
	}

	completePayload := struct {
		Files []uploadedFile `json:"files"`
	}{Files: []uploadedFile{{ID: target.FileID, Title: filename}}}
	var completed apiResponse
	if err := c.postJSON(ctx, "files.completeUploadExternal", botToken, completePayload, &completed); err != nil {
		if outcomeUncertain(err) {
			return target.FileID, &OutcomeError{Err: err, FileID: target.FileID}
		}
		return "", err
	}
	if len(completed.Files) == 0 || completed.Files[0].ID == "" {
		return target.FileID, &OutcomeError{
			Err: fmt.Errorf("slack API files.completeUploadExternal response missing file id"), FileID: target.FileID,
		}
	}
	return completed.Files[0].ID, nil
}

func (c *Client) AddReaction(ctx context.Context, botToken string, request ReactionRequest) error {
	return c.reaction(ctx, "reactions.add", botToken, request)
}

func (c *Client) RemoveReaction(ctx context.Context, botToken string, request ReactionRequest) error {
	return c.reaction(ctx, "reactions.remove", botToken, request)
}

func (c *Client) reaction(ctx context.Context, method string, botToken string, request ReactionRequest) error {
	payload := struct {
		Channel   string `json:"channel"`
		Timestamp string `json:"timestamp"`
		Name      string `json:"name"`
	}{Channel: request.ChannelID, Timestamp: request.TS, Name: request.Name}
	var response apiResponse
	err := c.postJSON(ctx, method, botToken, payload, &response)
	if err != nil && outcomeUncertain(err) {
		return &OutcomeError{Err: err}
	}
	return err
}

func (c *Client) postJSON(ctx context.Context, method string, token string, payload any, out *apiResponse) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	return c.do(req, method, out)
}

func (c *Client) postForm(ctx context.Context, method string, token string, values url.Values, out *apiResponse) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/"+method, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, method, out)
}

func (c *Client) uploadExternal(ctx context.Context, uploadURL string, contentType string, size int64, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", contentType)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("external image upload failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &APIError{Method: "external_upload", Code: "upload_failed", HTTPStatus: resp.StatusCode}
	}
	return nil
}

func splitRunes(value string, limit int) []string {
	runes := []rune(value)
	chunks := make([]string, 0, (len(runes)+limit-1)/limit)
	for len(runes) > 0 {
		end := min(limit, len(runes))
		chunks = append(chunks, string(runes[:end]))
		runes = runes[end:]
	}
	return chunks
}

func outcomeUncertain(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return true
	}
	return apiErr.Code == "internal_error" || apiErr.Code == "fatal_error" || apiErr.HTTPStatus >= 500
}
