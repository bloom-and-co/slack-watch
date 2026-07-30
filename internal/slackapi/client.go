package slackapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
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
	OK               bool             `json:"ok"`
	Error            string           `json:"error,omitempty"`
	TeamID           string           `json:"team_id,omitempty"`
	UserID           string           `json:"user_id,omitempty"`
	BotID            string           `json:"bot_id,omitempty"`
	URL              string           `json:"url,omitempty"`
	Channels         []Channel        `json:"channels,omitempty"`
	ResponseMetadata responseMetadata `json:"response_metadata,omitempty"`
}

type Channel struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameNormalized string `json:"name_normalized,omitempty"`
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
		return fmt.Errorf("slack API %s failed: HTTP %d: %s", method, resp.StatusCode, apiError)
	}
	if !out.OK {
		if out.Error == "" {
			out.Error = "unknown_error"
		}
		return fmt.Errorf("slack API %s failed: %s", method, out.Error)
	}
	return nil
}
