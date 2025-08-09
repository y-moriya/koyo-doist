package todoist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/y-moriya/koyo-doist/internal/model"
)

type Client struct {
	token string
	http  *http.Client
}

func NewClient(token string) *Client {
	return &Client{token: token, http: &http.Client{Timeout: 15 * time.Second}}
}

type Due struct {
	String   string `json:"string,omitempty"`
	Datetime string `json:"datetime,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

type Task struct {
	ID          string   `json:"id"`
	ProjectID   string   `json:"project_id"`
	Content     string   `json:"content"`
	Description string   `json:"description,omitempty"`
	DueString   string   `json:"due_string,omitempty"`
	Due         *Due     `json:"due,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	Priority    int      `json:"priority,omitempty"`
}

func (c *Client) CreateTask(ctx context.Context, t *Task) (*Task, error) {
	b, _ := json.Marshal(t)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.todoist.com/rest/v2/tasks", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("todoist create: %s", resp.Status)
	}
	var out Task
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateTask(ctx context.Context, id string, t *Task) error {
	b, _ := json.Marshal(t)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.todoist.com/rest/v2/tasks/"+id, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("todoist update: %s", resp.Status)
	}
	return nil
}

func (c *Client) CloseTask(ctx context.Context, id string) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.todoist.com/rest/v2/tasks/"+id+"/close", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("todoist close: %s", resp.Status)
	}
	return nil
}

// BuildTask constructs a Todoist Task from a Live and config-like parameters.
func BuildTask(l *model.Live, projectID string, label string, priority int, timezone string) *Task {
	// タスク名は動画名のみ。description は動画の概要欄。
	content := l.Title
	desc := l.Description
	// due_string は開始時刻があればRFC3339、なければフォールバック
	var dueString string
	if l.ScheduledStart.IsZero() {
		dueString = "today"
	} else {
		dueString = l.ScheduledStart.Format(time.RFC3339)
	}
	// ラベル/優先度はconfig値を反映（空/0はomitempty）
	labels := []string{}
	if label != "" {
		labels = []string{label}
	}
	return &Task{ProjectID: projectID, Content: content, Description: desc, DueString: dueString, Labels: labels, Priority: priority}
}
