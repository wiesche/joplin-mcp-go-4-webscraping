package joplinapi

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
	"time"
)

// Client provides typed access to the Joplin Web Clipper REST API.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// Item represents a Joplin note or folder.
type Item struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Body            string `json:"body,omitempty"`
	ParentID        string `json:"parent_id,omitempty"`
	CreatedTime     int64  `json:"created_time,omitempty"`
	UpdatedTime     int64  `json:"updated_time,omitempty"`
	UserCreatedTime int64  `json:"user_created_time,omitempty"`
	UserUpdatedTime int64  `json:"user_updated_time,omitempty"`
	IsTodo          int    `json:"is_todo,omitempty"`
	TodoCompleted   int64  `json:"todo_completed,omitempty"`
	TodoDue         int64  `json:"todo_due,omitempty"`
	SourceURL       string `json:"source_url,omitempty"`
}

// Page is a paginated Joplin API response.
type Page struct {
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
	Total   int    `json:"total,omitempty"`
}

// New creates a Joplin API client.
func New(baseURL string, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

// DiscoverBaseURL probes common clipper ports and returns an available base URL.
func DiscoverBaseURL(ctx context.Context, preferred string) string {
	candidates := []string{}
	if strings.TrimSpace(preferred) != "" {
		candidates = append(candidates, strings.TrimRight(preferred, "/"))
	}
	for port := 41184; port <= 41194; port++ {
		candidates = append(candidates, fmt.Sprintf("http://127.0.0.1:%d", port))
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		client := New(candidate, "")
		if client.Ping(ctx) {
			return candidate
		}
	}
	if strings.TrimSpace(preferred) != "" {
		return strings.TrimRight(preferred, "/")
	}
	return "http://127.0.0.1:41184"
}

// Ping returns true when the Web Clipper service responds.
func (c *Client) Ping(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/ping", nil)
	if err != nil {
		return false
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return err == nil && resp.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "JoplinClipperServer"
}

// GetAll retrieves all pages from a Joplin endpoint.
func (c *Client) GetAll(ctx context.Context, path string, query url.Values) ([]Item, error) {
	if query == nil {
		query = url.Values{}
	}
	items := []Item{}
	for page := 1; ; page++ {
		q := cloneValues(query)
		q.Set("page", strconv.Itoa(page))
		var result Page
		if err := c.Get(ctx, path, q, &result); err != nil {
			return nil, err
		}
		items = append(items, result.Items...)
		if !result.HasMore {
			break
		}
	}
	return items, nil
}

// Get sends a GET request and decodes JSON.
func (c *Client) Get(ctx context.Context, path string, query url.Values, target interface{}) error {
	return c.do(ctx, http.MethodGet, path, query, nil, target)
}

// Post sends a POST request and decodes JSON.
func (c *Client) Post(ctx context.Context, path string, body interface{}, target interface{}) error {
	return c.do(ctx, http.MethodPost, path, nil, body, target)
}

// Put sends a PUT request and decodes JSON.
func (c *Client) Put(ctx context.Context, path string, body interface{}, target interface{}) error {
	return c.do(ctx, http.MethodPut, path, nil, body, target)
}

// Delete sends a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil, nil)
}

func (c *Client) do(ctx context.Context, method string, path string, query url.Values, body interface{}, target interface{}) error {
	if strings.TrimSpace(c.token) == "" {
		return errors.New("Joplin API token is missing")
	}
	endpoint, err := url.Parse(c.baseURL + path)
	if err != nil {
		return fmt.Errorf("build URL: %w", err)
	}
	q := endpoint.Query()
	for key, values := range query {
		for _, value := range values {
			q.Add(key, value)
		}
	}
	q.Set("token", c.token)
	endpoint.RawQuery = q.Encode()

	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("Joplin API request failed: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Joplin API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if target == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func cloneValues(values url.Values) url.Values {
	copied := url.Values{}
	for key, entries := range values {
		for _, entry := range entries {
			copied.Add(key, entry)
		}
	}
	return copied
}
