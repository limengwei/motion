package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryDeletion(t *testing.T) {
	for _, scenario := range []string{"keep", "recycle", "missing", "replaced", "legacy", "recycle failure", "active"} {
		t.Run(scenario, func(t *testing.T) {
			s, err := openStudio(context.Background(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.db.Close()
			// Use a custom output directory, as an MCP client can do.
			path := filepath.Join(t.TempDir(), "result.mov")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			fp, err := fileFingerprint(path)
			if err != nil {
				t.Fatal(err)
			}
			state := "completed"
			if scenario == "active" {
				state = "running"
			}
			if _, err = s.db.Exec(`INSERT INTO tasks(id,state,input,output) VALUES('job',?,'{"id":"data.counter"}',?)`, state, path); err != nil {
				t.Fatal(err)
			}
			if _, err = s.db.Exec("INSERT INTO batch_items VALUES('batch',0,'job')"); err != nil {
				t.Fatal(err)
			}
			if scenario != "legacy" {
				if _, err = s.db.Exec("INSERT INTO task_history(task_id,origin,fingerprint) VALUES('job','mcp',?)", fp); err != nil {
					t.Fatal(err)
				}
			}
			switch scenario {
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "replaced":
				// Retain the original inode to force a distinct replacement, even with equal bytes.
				if err := os.Rename(path, path+".original"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			called := false
			recycle := func(p string) error {
				called = true
				if p != path {
					t.Fatalf("unexpected path %s", p)
				}
				if scenario == "recycle failure" {
					return errors.New("trash unavailable")
				}
				return os.Rename(p, path+".recycled")
			}
			err = s.deleteHistory("job", scenario != "keep", recycle)
			blocked := scenario == "replaced" || scenario == "legacy" || scenario == "active" || scenario == "recycle failure"
			if (err != nil) != blocked {
				t.Fatalf("delete returned %v", err)
			}
			if called != (scenario == "recycle" || scenario == "recycle failure") {
				t.Fatalf("recycler called: %t", called)
			}
			_, err = s.Status("job")
			if errors.Is(err, sql.ErrNoRows) == blocked {
				t.Fatalf("unexpected persisted task: %v", err)
			}
			_, err = s.BatchStatus("batch")
			if (err == nil) != blocked {
				t.Fatalf("batch lookup: %v", err)
			}
			_, err = os.Stat(path)
			if errors.Is(err, os.ErrNotExist) != (scenario == "missing" || scenario == "recycle") {
				t.Fatalf("file state: %v", err)
			}
			if scenario == "legacy" || scenario == "replaced" {
				if err := s.DeleteHistory("job", false); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestHistoryPagination(t *testing.T) {
	s, err := openStudio(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	for i := 0; i < 41; i++ {
		if _, err := s.db.Exec(`INSERT INTO tasks(id,state,input) VALUES(?,'queued','{"id":"data.counter"}')`, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.History(0)
	if err != nil || len(p.Entries) != 40 || !p.HasMore || p.Entries[0].ID != "40" {
		t.Fatalf("first page %+v, %v", p, err)
	}
	last, err := s.History(p.Entries[39].Cursor)
	if err != nil || len(last.Entries) != 1 || last.HasMore || last.Entries[0].ID != "0" {
		t.Fatalf("last page %+v, %v", last, err)
	}
}
