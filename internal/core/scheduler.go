package core

import (
	"context"
	"time"
)

// Watch rereads settings and source policies every tick. Cancellation waits for
// an in-flight Git command, so a desktop Quit cannot leave a partial update.
func (m *Manager) Watch(ctx context.Context, notify func([]SyncResult, error)) {
	m.watch(ctx, 15*time.Second, notify)
}

func (m *Manager) watch(ctx context.Context, tick time.Duration, notify func([]SyncResult, error)) {
	timer := time.NewTicker(tick)
	defer timer.Stop()
	var last time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		config, err := m.store.Read()
		if err == nil && (last.IsZero() || time.Since(last) >= time.Duration(config.Settings.IntervalMinutes)*time.Minute) {
			hasGit := false
			for _, source := range config.Sources {
				if source.Type == "git" {
					hasGit = true
					break
				}
			}
			if hasGit {
				results, syncErr := m.Sync(ctx, SyncOptions{Apply: true, Automatic: true})
				if ErrorCode(syncErr) != "BUSY" {
					last = time.Now()
				}
				if ctx.Err() != nil {
					return
				}
				if notify != nil {
					notify(results, syncErr)
				}
			}
		} else if err != nil && notify != nil {
			notify(nil, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
