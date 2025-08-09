package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/y-moriya/koyo-doist/internal/model"
)

type Client struct {
	apiKey string
	http   *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{apiKey: apiKey, http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) FetchUpcoming(ctx context.Context, channelID string) ([]model.Live, error) {
	// 1) search for upcoming videos
	type searchResp struct {
		Items []struct {
			ID struct {
				VideoID string `json:"videoId"`
			} `json:"id"`
		} `json:"items"`
	}

	base, _ := url.Parse("https://www.googleapis.com/youtube/v3/search")
	q := base.Query()
	q.Set("part", "snippet")
	q.Set("channelId", channelID)
	q.Set("eventType", "upcoming")
	q.Set("type", "video")
	q.Set("order", "date")
	q.Set("maxResults", "50")
	q.Set("key", c.apiKey)
	base.RawQuery = q.Encode()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("youtube search: %s", resp.Status)
	}
	var sr searchResp
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, err
	}
	if len(sr.Items) == 0 {
		return []model.Live{}, nil
	}

	// join IDs
	ids := make([]string, 0, len(sr.Items))
	for _, it := range sr.Items {
		ids = append(ids, it.ID.VideoID)
	}

	// 2) videos details
	type videosResp struct {
		Items []struct {
			ID      string `json:"id"`
			ETag    string `json:"etag"`
			Snippet struct {
				Title        string `json:"title"`
				Description  string `json:"description"`
				ChannelID    string `json:"channelId"`
				ChannelTitle string `json:"channelTitle"`
			} `json:"snippet"`
			Live struct {
				ScheduledStart string `json:"scheduledStartTime"`
				ScheduledEnd   string `json:"scheduledEndTime"`
				ActualStart    string `json:"actualStartTime"`
				ActualEnd      string `json:"actualEndTime"`
			} `json:"liveStreamingDetails"`
		} `json:"items"`
	}

	base, _ = url.Parse("https://www.googleapis.com/youtube/v3/videos")
	q = base.Query()
	q.Set("part", "snippet,liveStreamingDetails")
	// Set raw comma-joined IDs; Query().Encode() will handle escaping once.
	q.Set("id", joinComma(ids))
	q.Set("key", c.apiKey)
	base.RawQuery = q.Encode()

	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	resp2, err := c.http.Do(req2)
	if err != nil {
		return nil, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("youtube videos: %s", resp2.Status)
	}
	var vr videosResp
	if err := json.NewDecoder(resp2.Body).Decode(&vr); err != nil {
		return nil, err
	}

	out := make([]model.Live, 0, len(vr.Items))
	for _, v := range vr.Items {
		l := model.Live{
			VideoID:      v.ID,
			URL:          "https://www.youtube.com/watch?v=" + v.ID,
			Title:        v.Snippet.Title,
			Description:  v.Snippet.Description,
			ChannelID:    v.Snippet.ChannelID,
			ChannelTitle: v.Snippet.ChannelTitle,
			Status:       model.StatusUpcoming,
			ETag:         v.ETag,
			FetchedAt:    time.Now().UTC(),
			UpdatedAt:    time.Now().UTC(),
		}
		parse := func(s string) *time.Time {
			if s == "" {
				return nil
			}
			t, _ := time.Parse(time.RFC3339, s)
			return &t
		}
		l.ScheduledStart = parse(v.Live.ScheduledStart)
		l.ScheduledEnd = parse(v.Live.ScheduledEnd)
		l.ActualStart = parse(v.Live.ActualStart)
		l.ActualEnd = parse(v.Live.ActualEnd)
		out = append(out, l)
	}
	return out, nil
}

func joinComma(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	s := xs[0]
	for i := 1; i < len(xs); i++ {
		s += "," + xs[i]
	}
	return s
}
