package sync

import (
	"context"
	"time"

	"github.com/y-moriya/koyo-doist/internal/config"
	"github.com/y-moriya/koyo-doist/internal/model"
	"github.com/y-moriya/koyo-doist/internal/store"
	"github.com/y-moriya/koyo-doist/internal/todoist"
)

type Options struct {
	DryRun bool
}

type Result struct {
	Created int
	Updated int
	Closed  int
	Skipped int
}

type Sync struct {
	st  *store.Store
	td  *todoist.Client
	cfg *config.Config
}

func New(st *store.Store, td *todoist.Client, cfg *config.Config) *Sync {
	return &Sync{st: st, td: td, cfg: cfg}
}

func (s *Sync) Sync(ctx context.Context, opt Options) (*Result, error) {
	items, err := s.st.ListLives()
	if err != nil {
		return nil, err
	}
	mapping, err := s.st.LoadMapping()
	if err != nil {
		return nil, err
	}

	res := &Result{}
	for i := range items {
		l := &items[i]
		if !(l.Status == model.StatusUpcoming || l.Status == model.StatusLive) {
			// close if completed/canceled
			if l.Todoist != nil && l.Todoist.TaskID != "" {
				if !opt.DryRun {
					_ = s.td.CloseTask(ctx, l.Todoist.TaskID)
				}
				res.Closed++
			} else {
				res.Skipped++
			}
			continue
		}
		taskID := mapping.Items[l.VideoID]
		task := todoist.BuildTask(l, s.cfg.Todoist.ProjectID, s.cfg.Todoist.Label, s.cfg.Todoist.Priority, s.cfg.Timezone)
		if taskID == "" {
			if !opt.DryRun {
				nt, err := s.td.CreateTask(ctx, task)
				if err != nil {
					return nil, err
				}
				taskID = nt.ID
				mapping.Items[l.VideoID] = taskID
				now := time.Now().UTC()
				if l.Todoist == nil {
					l.Todoist = &model.TodoistInfo{}
				}
				l.Todoist.TaskID = taskID
				l.Todoist.LastSyncedAt = &now
				_, _ = s.st.SaveLive(l)
				_ = s.st.SaveMapping(mapping)
			}
			res.Created++
		} else {
			if !opt.DryRun {
				_ = s.td.UpdateTask(ctx, taskID, task)
				now := time.Now().UTC()
				if l.Todoist == nil {
					l.Todoist = &model.TodoistInfo{}
				}
				l.Todoist.TaskID = taskID
				l.Todoist.LastSyncedAt = &now
				_, _ = s.st.SaveLive(l)
				_ = s.st.SaveMapping(mapping)
			}
			res.Updated++
		}
	}
	return res, nil
}
