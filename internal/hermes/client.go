package hermes

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// ErrNotFound is a missing Hermes session.
var ErrNotFound = errors.New("сессия не найдена")

// Events receives a turn as it streams.
type Events struct {
	Delta     func(string)
	Assistant func(string)
	End       func()
	Tool      func(phase, name, preview string)
	Problem   func(text string)
	Run       func(id string)
}

// Message is one transcript row worth showing.
type Message struct {
	Role     string
	Content  string
	ToolName string
}

// Client talks to the Hermes API server.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// New builds a client. Request deadlines come from the context.
func New(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{},
	}
}

// Check reports when Hermes is unreachable or the runtime is not ready.
func (c *Client) Check(ctx context.Context) error {
	if err := c.ping(ctx, "/health"); err != nil {
		return fmt.Errorf("Hermes недоступен: %w", err)
	}
	resp, err := c.do(ctx, http.MethodGet, "/health/detailed", nil)
	if err != nil {
		return fmt.Errorf("Hermes недоступен: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Hermes недоступен: %s", resp.Status)
	}
	var body struct {
		Status    string `json:"status"`
		Readiness struct {
			Checks map[string]struct {
				Status string `json:"status"`
			} `json:"checks"`
		} `json:"readiness"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return fmt.Errorf("Hermes недоступен: %w", err)
	}
	if model, ok := body.Readiness.Checks["model"]; ok && model.Status != "" && model.Status != "ok" {
		return fmt.Errorf("модель недоступна")
	}
	if body.Status != "" && body.Status != "ok" {
		var bad []string
		for name, check := range body.Readiness.Checks {
			if check.Status != "" && check.Status != "ok" {
				bad = append(bad, name+" "+check.Status)
			}
		}
		sort.Strings(bad)
		if len(bad) == 0 {
			return fmt.Errorf("Hermes недоступен: %s", body.Status)
		}
		return fmt.Errorf("Hermes недоступен: %s", strings.Join(bad, ", "))
	}
	return nil
}

func (c *Client) ping(ctx context.Context, path string) error {
	resp, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return nil
}

// CreateSession starts an empty Hermes session and returns its id.
func (c *Client) CreateSession(ctx context.Context, title string) (string, error) {
	payload := map[string]string{}
	if title != "" {
		payload["title"] = title
	}
	resp, err := c.do(ctx, http.MethodPost, "/api/sessions", payload)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", readAPIError(resp)
	}
	var created struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	if err := json.NewDecoder(bodyReader(resp)).Decode(&created); err != nil {
		return "", err
	}
	if created.Session.ID == "" {
		return "", fmt.Errorf("Hermes не вернул id сессии")
	}
	return created.Session.ID, nil
}

// Messages loads the session transcript in chronological order.
func (c *Client) Messages(ctx context.Context, sessionID string) ([]Message, error) {
	var all []Message
	offset := 0
	for {
		q := url.Values{}
		q.Set("order", "oldest")
		q.Set("limit", "500")
		q.Set("offset", strconv.Itoa(offset))
		path := "/api/sessions/" + url.PathEscape(sessionID) + "/messages?" + q.Encode()
		resp, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			err := readAPIError(resp)
			resp.Body.Close()
			return nil, err
		}
		var page struct {
			Data []struct {
				Role     string          `json:"role"`
				Content  json.RawMessage `json:"content"`
				ToolName string          `json:"tool_name"`
			} `json:"data"`
		}
		err = json.NewDecoder(bodyReader(resp)).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, row := range page.Data {
			all = append(all, Message{
				Role:     row.Role,
				Content:  textContent(row.Content),
				ToolName: row.ToolName,
			})
		}
		if len(page.Data) < 500 {
			return all, nil
		}
		offset += len(page.Data)
	}
}

// Chat runs one turn. instructions is layered on the Hermes system prompt.
// The request does not name a model.
func (c *Client) Chat(ctx context.Context, sessionID, message, instructions string, events Events) error {
	path := "/api/sessions/" + url.PathEscape(sessionID) + "/chat/stream"
	body := map[string]string{
		"message":      message,
		"instructions": instructions,
	}
	resp, err := c.do(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		io.Copy(io.Discard, resp.Body)
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return readAPIError(resp)
	}

	gotDelta := false
	reported := false
	report := func(text string) {
		if reported || events.Problem == nil {
			reported = true
			return
		}
		reported = true
		events.Problem(text)
	}
	return ReadEvents(resp.Body, func(ev Event) error {
		if events.Run != nil {
			var meta struct {
				RunID string `json:"run_id"`
			}
			if json.Unmarshal(ev.Data, &meta) == nil && meta.RunID != "" {
				events.Run(meta.RunID)
			}
		}
		switch ev.Name {
		case "assistant.delta":
			var payload struct {
				Delta string `json:"delta"`
			}
			if json.Unmarshal(ev.Data, &payload) != nil || payload.Delta == "" || events.Delta == nil {
				return nil
			}
			gotDelta = true
			events.Delta(payload.Delta)
		case "assistant.commentary":
			var payload struct {
				Text            string `json:"text"`
				AlreadyStreamed bool   `json:"already_streamed"`
			}
			if json.Unmarshal(ev.Data, &payload) != nil || payload.AlreadyStreamed || strings.TrimSpace(payload.Text) == "" {
				return nil
			}
			if events.Assistant != nil {
				events.Assistant(payload.Text)
			}
		case "assistant.completed":
			var payload struct {
				Content string `json:"content"`
			}
			_ = json.Unmarshal(ev.Data, &payload)
			if gotDelta {
				if events.End != nil {
					events.End()
				}
				return nil
			}
			if events.Assistant != nil && strings.TrimSpace(payload.Content) != "" {
				events.Assistant(payload.Content)
			}
		case "tool.started", "tool.completed", "tool.failed":
			if events.Tool == nil {
				return nil
			}
			name, preview := toolInfo(ev.Data)
			phase := strings.TrimPrefix(ev.Name, "tool.")
			events.Tool(phase, name, preview)
		case "run.failed":
			report(firstText(ev.Data, "ход не выполнен"))
		case "run.cancelled":
			report(firstText(ev.Data, "ход отменён"))
		case "error":
			report(firstText(ev.Data, "ход не выполнен"))
		}
		return nil
	})
}

// Stop asks Hermes to interrupt a running turn.
func (c *Client) Stop(ctx context.Context, runID string) error {
	path := "/v1/runs/" + url.PathEscape(runID) + "/stop"
	resp, err := c.do(ctx, http.MethodPost, path, map[string]string{})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return readAPIError(resp)
	}
	io.Copy(io.Discard, resp.Body)
	return nil
}

// Event is one SSE frame.
type Event struct {
	Name string
	Data json.RawMessage
}

// ReadEvents parses an SSE stream. Lines that start with ':' are ignored.
func ReadEvents(r io.Reader, fn func(Event) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var name string
	var data strings.Builder
	flush := func() error {
		if data.Len() == 0 && name == "" {
			return nil
		}
		raw := strings.TrimSpace(data.String())
		ev := Event{Name: name, Data: json.RawMessage(raw)}
		name = ""
		data.Reset()
		if raw == "" {
			return nil
		}
		return fn(ev)
	}
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return flush()
}

func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	return c.http.Do(req)
}

func readAPIError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	text := strings.TrimSpace(string(raw))
	if resp.StatusCode == http.StatusNotFound {
		if text == "" {
			return ErrNotFound
		}
		return fmt.Errorf("%w: %s", ErrNotFound, text)
	}
	if text == "" {
		return fmt.Errorf("Hermes: %s", resp.Status)
	}
	return fmt.Errorf("Hermes: %s: %s", resp.Status, text)
}

func bodyReader(resp *http.Response) io.Reader {
	return io.LimitReader(resp.Body, 8<<20)
}

func textContent(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part.Text)
		}
		return b.String()
	}
	return ""
}

func toolInfo(raw json.RawMessage) (name, preview string) {
	var payload struct {
		ToolName string          `json:"tool_name"`
		Preview  any             `json:"preview"`
		Args     json.RawMessage `json:"args"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return "", ""
	}
	preview = scalar(payload.Preview)
	if preview == "" && len(payload.Args) > 0 && string(payload.Args) != "null" {
		preview = string(payload.Args)
	}
	return payload.ToolName, preview
}

func scalar(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		raw, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

func firstText(raw json.RawMessage, fallback string) string {
	var payload struct {
		Message        string `json:"message"`
		TurnExitReason string `json:"turn_exit_reason"`
	}
	if json.Unmarshal(raw, &payload) == nil {
		if payload.Message != "" {
			return payload.Message
		}
		if payload.TurnExitReason != "" {
			return payload.TurnExitReason
		}
	}
	return fallback
}
