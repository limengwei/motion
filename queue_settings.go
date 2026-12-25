package main

import (
	"context"
	"errors"
)

type QueueOverview struct {
	Concurrency int `json:"concurrency"`
	Occupied    int `json:"occupied"`
	Queued      int `json:"queued"`
}

func (s *Studio) loadQueueSettings(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS queue_settings (
		id INTEGER PRIMARY KEY CHECK(id=1),
		concurrency INTEGER NOT NULL DEFAULT 1 CHECK(concurrency>0)
	);
	INSERT INTO queue_settings(id) VALUES(1) ON CONFLICT(id) DO NOTHING`)
	if err != nil {
		return err
	}
	return s.db.QueryRowContext(ctx, "SELECT concurrency FROM queue_settings WHERE id=1").Scan(&s.concurrency)
}

func (s *Studio) RenderQueue() (QueueOverview, error) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	status := QueueOverview{Concurrency: s.concurrency, Occupied: len(s.active)}
	err := s.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE state='queued'").Scan(&status.Queued)
	return status, err
}

func (s *Studio) SetRenderConcurrency(limit int) error {
	if limit < 1 {
		return errors.New("并发任务数至少为 1")
	}
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if _, err := s.db.Exec("UPDATE queue_settings SET concurrency=? WHERE id=1", limit); err != nil {
		return err
	}
	s.concurrency = limit
	s.notify()
	return nil
}
