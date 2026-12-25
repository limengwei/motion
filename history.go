package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mono0x/trash"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type HistoryEntry struct {
	Task
	Cursor     int64  `json:"cursor"`
	TemplateID string `json:"templateId"`
	Origin     string `json:"origin"`
	CreatedAt  string `json:"createdAt"`
}

type HistoryPage struct {
	Entries []HistoryEntry `json:"entries"`
	HasMore bool           `json:"hasMore"`
}

func (s *Studio) History(before int64) (HistoryPage, error) {
	const pageSize = 40
	page := HistoryPage{Entries: []HistoryEntry{}}
	rows, err := s.db.Query(`SELECT t.rowid,t.id,t.state,t.output,t.detail,json_extract(t.input,'$.id'),
		COALESCE(h.origin,''),COALESCE(h.created_at,'')
		FROM tasks t LEFT JOIN task_history h ON h.task_id=t.id
		WHERE (?=0 OR t.rowid<?) ORDER BY t.rowid DESC LIMIT ?`, before, before, pageSize+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(page.Entries) == pageSize {
			page.HasMore = true
			break
		}
		var e HistoryEntry
		if err := rows.Scan(&e.Cursor, &e.ID, &e.State, &e.Output, &e.Detail, &e.TemplateID, &e.Origin, &e.CreatedAt); err != nil {
			return page, err
		}
		page.Entries = append(page.Entries, e)
	}
	return page, rows.Err()
}

func (s *Studio) OpenOutputFolder(id string) error {
	task, err := s.Status(id)
	if err != nil {
		return err
	}
	if task.State != "completed" || task.Output == "" {
		return errors.New("该任务还没有成品目录")
	}
	return application.Get().Env.OpenFileManager(filepath.Dir(task.Output), false)
}

// Capture identity on the staged file. Publishing renames it on the same volume.
func fileFingerprint(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("路径未指向普通文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, current) {
		return "", errors.New("文件已被替换")
	}
	id, err := fileIdentity(file, current)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d/%d", id, current.Size(), current.ModTime().UnixNano()), nil
}

func (s *Studio) preparePublication(id, staged, output string) error {
	fp, err := fileFingerprint(staged)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO task_history(task_id,origin,fingerprint) VALUES(?,'',?)
		ON CONFLICT(task_id) DO UPDATE SET fingerprint=excluded.fingerprint`, id, fp); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE tasks SET state='publishing',output=? WHERE id=?", output, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Studio) DeleteHistory(id string, recycleOutput bool) error {
	return s.deleteHistory(id, recycleOutput, trash.Move)
}

func (s *Studio) deleteHistory(id string, recycleOutput bool, recycle func(string) error) error {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state, path, expected string
	err = tx.QueryRow(`SELECT t.state,t.output,COALESCE(h.fingerprint,'')
		FROM tasks t LEFT JOIN task_history h ON t.id=h.task_id WHERE t.id=?`, id).Scan(&state, &path, &expected)
	if err != nil {
		return err
	}
	switch state {
	case "completed", "failed", "cancelled":
	default:
		return errors.New("请先取消任务或等待渲染完成")
	}
	if _, err = tx.Exec("DELETE FROM batch_items WHERE task_id=?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM task_history WHERE task_id=?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM tasks WHERE id=?", id); err != nil {
		return err
	}
	if recycleOutput && path != "" {
		fp, err := fileFingerprint(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// The user already moved or deleted the file.
		case err != nil:
			return fmt.Errorf("无法确认成品身份，可选择仅删除记录：%w", err)
		case expected == "" || expected != fp:
			return errors.New("文件已更改或缺少原始文件标识，可选择仅删除记录")
		default:
			if err := recycle(path); err != nil {
				return fmt.Errorf("移入回收站失败：%w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.removeSnapshot(id)
	return nil
}
