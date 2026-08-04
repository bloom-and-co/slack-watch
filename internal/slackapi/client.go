package slackapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/bloom-and-co/slack-watch/internal/slackevents"
)

const defaultBaseURL = "https://slack.com/api"

type ClientConfig struct {
	BaseURL    string
	HTTPClient *http.Client
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type Identity struct {
	TeamID string
	UserID string
	BotID  string
}

type apiResponse struct {
	OK               bool                       `json:"ok"`
	Error            string                     `json:"error,omitempty"`
	Channel          string                     `json:"channel,omitempty"`
	TS               string                     `json:"ts,omitempty"`
	TeamID           string                     `json:"team_id,omitempty"`
	UserID           string                     `json:"user_id,omitempty"`
	BotID            string                     `json:"bot_id,omitempty"`
	URL              string                     `json:"url,omitempty"`
	UploadURL        string                     `json:"upload_url,omitempty"`
	FileID           string                     `json:"file_id,omitempty"`
	Files            []uploadedFile             `json:"files,omitempty"`
	Channels         []Channel                  `json:"channels,omitempty"`
	Messages         []slackevents.SlackMessage `json:"messages,omitempty"`
	ResponseMetadata responseMetadata           `json:"response_metadata,omitempty"`
}

type uploadedFile struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

type APIError struct {
	Method     string
	Code       string
	HTTPStatus int
}

func (e *APIError) Error() string {
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("slack API %s failed: HTTP %d: %s", e.Method, e.HTTPStatus, e.Code)
	}
	return fmt.Sprintf("slack API %s failed: %s", e.Method, e.Code)
}

type Channel struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameNormalized string `json:"name_normalized,omitempty"`
	IsMember       bool   `json:"is_member,omitempty"`
	IsArchived     bool   `json:"is_archived,omitempty"`
}

type responseMetadata struct {
	NextCursor string `json:"next_cursor,omitempty"`
}

func New(config ClientConfig) *Client {
	baseURL := strings.TrimRight(config.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{baseURL: baseURL, httpClient: httpClient}
}

func (c *Client) AuthTest(ctx context.Context, botToken string) (Identity, error) {
	var response apiResponse
	if err := c.post(ctx, "auth.test", botToken, &response); err != nil {
		return Identity{}, err
	}
	return Identity{TeamID: response.TeamID, UserID: response.UserID, BotID: response.BotID}, nil
}

func (c *Client) OpenSocketURL(ctx context.Context, appToken string) (string, error) {
	var response apiResponse
	if err := c.post(ctx, "apps.connections.open", appToken, &response); err != nil {
		return "", err
	}
	if response.URL == "" {
		return "", fmt.Errorf("slack API apps.connections.open response missing url")
	}
	return response.URL, nil
}

func (c *Client) CheckChannelAccess(ctx context.Context, botToken string, channelID string) error {
	var response apiResponse
	values := url.Values{}
	values.Set("channel", channelID)
	values.Set("limit", "1")
	return c.get(ctx, "conversations.history", botToken, values, &response)
}

func (c *Client) ResolveChannelName(ctx context.Context, botToken string, channelName string) (string, error) {
	name := normalizeChannelName(channelName)
	if name == "" {
		return "", fmt.Errorf("channel name is empty")
	}

	cursor := ""
	for {
		var response apiResponse
		values := url.Values{}
		values.Set("types", "public_channel,private_channel")
		values.Set("limit", "200")
		if cursor != "" {
			values.Set("cursor", cursor)
		}
		if err := c.get(ctx, "conversations.list", botToken, values, &response); err != nil {
			return "", err
		}
		for _, channel := range response.Channels {
			if channel.Name == name || channel.NameNormalized == name {
				if channel.ID == "" {
					return "", fmt.Errorf("slack API conversations.list matched %q but response missing id", name)
				}
				return channel.ID, nil
			}
		}
		cursor = response.ResponseMetadata.NextCursor
		if cursor == "" {
			return "", fmt.Errorf("channel name not found: %s", name)
		}
	}
}

func (c *Client) ListJoinedChannels(ctx context.Context, botToken string) ([]Channel, error) {
	channels := make([]Channel, 0)
	cursor := ""
	for {
		var response apiResponse
		values := url.Values{}
		values.Set("types", "public_channel,private_channel")
		values.Set("exclude_archived", "true")
		values.Set("limit", "200")
		if cursor != "" {
			values.Set("cursor", cursor)
		}
		if err := c.get(ctx, "conversations.list", botToken, values, &response); err != nil {
			return nil, err
		}
		for _, channel := range response.Channels {
			if channel.IsMember && !channel.IsArchived && channel.ID != "" {
				channels = append(channels, channel)
			}
		}
		cursor = response.ResponseMetadata.NextCursor
		if cursor == "" {
			return channels, nil
		}
	}
}

func (c *Client) ConversationHistory(ctx context.Context, botToken string, channelID string, oldest string) ([]slackevents.SlackMessage, error) {
	values := url.Values{}
	values.Set("channel", channelID)
	if oldest != "" {
		values.Set("oldest", oldest)
	}
	return c.paginatedMessages(ctx, "conversations.history", botToken, values, channelID)
}

func (c *Client) ConversationReplies(ctx context.Context, botToken string, channelID string, rootTS string) ([]slackevents.SlackMessage, error) {
	values := url.Values{}
	values.Set("channel", channelID)
	values.Set("ts", rootTS)
	return c.paginatedMessages(ctx, "conversations.replies", botToken, values, channelID)
}

func (c *Client) paginatedMessages(ctx context.Context, method string, token string, baseValues url.Values, channelID string) ([]slackevents.SlackMessage, error) {
	messages := make([]slackevents.SlackMessage, 0)
	seen := make(map[string]struct{})
	cursor := ""
	for {
		values := cloneValues(baseValues)
		values.Set("limit", "200")
		if cursor != "" {
			values.Set("cursor", cursor)
		}
		var response apiResponse
		if err := c.get(ctx, method, token, values, &response); err != nil {
			return nil, err
		}
		for _, message := range response.Messages {
			if message.TS == "" {
				continue
			}
			if _, ok := seen[message.TS]; ok {
				continue
			}
			seen[message.TS] = struct{}{}
			message.Channel = channelID
			messages = append(messages, message)
		}
		cursor = response.ResponseMetadata.NextCursor
		if cursor == "" {
			return messages, nil
		}
	}
}

func cloneValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, entries := range values {
		cloned[key] = append([]string(nil), entries...)
	}
	return cloned
}

func normalizeChannelName(channelName string) string {
	return strings.TrimPrefix(strings.TrimSpace(channelName), "#")
}

func (c *Client) post(ctx context.Context, method string, token string, out *apiResponse) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/"+method, bytes.NewReader(nil))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return c.do(req, method, out)
}

func (c *Client) get(ctx context.Context, method string, token string, values url.Values, out *apiResponse) error {
	endpoint, err := url.Parse(c.baseURL + "/" + method)
	if err != nil {
		return err
	}
	endpoint.RawQuery = values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	return c.do(req, method, out)
}

func (c *Client) do(req *http.Request, method string, out *apiResponse) error {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		apiError := out.Error
		if apiError == "" {
			apiError = "unknown_error"
		}
		return &APIError{Method: method, Code: apiError, HTTPStatus: resp.StatusCode}
	}
	if !out.OK {
		if out.Error == "" {
			out.Error = "unknown_error"
		}
		return &APIError{Method: method, Code: out.Error}
	}
	return nil
}
