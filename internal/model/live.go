package model

import (
	"encoding/json"
	"time"
)

type LiveStatus string

const (
	StatusUpcoming  LiveStatus = "upcoming"
	StatusLive      LiveStatus = "live"
	StatusCompleted LiveStatus = "completed"
	StatusCanceled  LiveStatus = "canceled"
	StatusPrivate   LiveStatus = "private"
)

type Live struct {
	VideoID      string     `json:"videoId"`
	URL          string     `json:"url"`
	Title        string     `json:"title"`
	Description  string     `json:"description,omitempty"`
	ChannelID    string     `json:"channelId"`
	ChannelTitle string     `json:"channelTitle"`
	Status       LiveStatus `json:"status"`

	ScheduledStart *time.Time `json:"scheduledStartTime,omitempty"`
	ScheduledEnd   *time.Time `json:"scheduledEndTime,omitempty"`
	ActualStart    *time.Time `json:"actualStartTime,omitempty"`
	ActualEnd      *time.Time `json:"actualEndTime,omitempty"`

	ETag      string    `json:"etag,omitempty"`
	FetchedAt time.Time `json:"fetchedAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	Todoist *TodoistInfo `json:"todoist,omitempty"`
}

type TodoistInfo struct {
	TaskID       string     `json:"taskId"`
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitempty"`
}

func (l *Live) EqualsShallow(o *Live) bool {
	if l == nil || o == nil {
		return false
	}
	if l.Title != o.Title || l.Status != o.Status || l.ETag != o.ETag {
		return false
	}
	// Compare scheduled times (nil-safe)
	a := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.Unix()
	}
	if a(l.ScheduledStart) != a(o.ScheduledStart) {
		return false
	}
	if a(l.ScheduledEnd) != a(o.ScheduledEnd) {
		return false
	}
	return true
}

func (l *Live) Marshal() ([]byte, error) {
	return json.MarshalIndent(l, "", "  ")
}
