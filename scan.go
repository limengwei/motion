package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	pack "motion/studio"
)

// 素材包来源：registered 为复制入库的注册包（库内版本目录为权威），
// scanned 为素材根目录直接索引的扫描包（磁盘原目录为权威，不复制入库）。
const (
	packSourceRegistered = "registered"
	packSourceScanned    = "scanned"
)

type ScanReport struct {
	Root    string   `json:"root"`
	Added   []string `json:"added"`
	Updated []string `json:"updated"`
	Removed []string `json:"removed"`
	Skipped []string `json:"skipped"`
	Indexed int      `json:"indexed"`
}

// loadAppSettings 建立并读取应用设置（单行表）与扫描包登记表。
func (s *Studio) loadAppSettings(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS app_settings (
		id INTEGER PRIMARY KEY CHECK(id=1),
		scan_root TEXT NOT NULL DEFAULT ''
	);
	INSERT INTO app_settings(id) VALUES(1) ON CONFLICT(id) DO NOTHING;
	CREATE TABLE IF NOT EXISTS scanned_packs (
		id TEXT PRIMARY KEY,
		directory TEXT NOT NULL UNIQUE,
		fingerprint TEXT NOT NULL
	)`)
	return err
}

func (s *Studio) scanRootSetting() string {
	var root string
	_ = s.db.QueryRow("SELECT scan_root FROM app_settings WHERE id=1").Scan(&root)
	return root
}

// GetScanRoot 返回当前素材扫描根目录（桌面 service 方法）。
func (s *Studio) GetScanRoot() string {
	return s.scanRootSetting()
}

// SetScanRoot 设置素材扫描根目录并立即扫描；空目录清除全部索引素材。
func (s *Studio) SetScanRoot(dir string) (ScanReport, error) {
	if dir != "" {
		if !filepath.IsAbs(dir) {
			return ScanReport{}, errors.New("扫描根目录须为本机绝对路径")
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return ScanReport{}, errors.New("扫描根目录不可用")
		}
	}
	if _, err := s.db.Exec("UPDATE app_settings SET scan_root=? WHERE id=1", dir); err != nil {
		return ScanReport{}, err
	}
	return s.rescan()
}

// rescan 扫描根目录的一级子目录并直接索引合法素材包；注册库为权威，
// 同 ID 冲突时扫描版跳过，目录内容变化通过指纹检测自动重载。
func (s *Studio) rescan() (ScanReport, error) {
	report := ScanReport{Root: s.scanRootSetting()}
	s.packMu.Lock()
	defer s.packMu.Unlock()

	type scannedRecord struct{ directory, fingerprint string }
	known := map[string]scannedRecord{}
	rows, err := s.db.Query("SELECT id, directory, fingerprint FROM scanned_packs")
	if err != nil {
		return report, err
	}
	for rows.Next() {
		var id string
		var rec scannedRecord
		if err = rows.Scan(&id, &rec.directory, &rec.fingerprint); err != nil {
			rows.Close()
			return report, err
		}
		known[id] = rec
	}
	rows.Close()

	scanned := map[string]bool{}
	if report.Root != "" {
		entries, err := os.ReadDir(report.Root)
		if err != nil {
			return report, err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			dir := filepath.Join(report.Root, name)
			m, loadErr := pack.Load(dir)
			if loadErr != nil {
				report.Skipped = append(report.Skipped, name+": "+loadErr.Error())
				continue
			}
			if m.ID != name {
				report.Skipped = append(report.Skipped, name+": 目录名与模板 ID 不一致")
				continue
			}
			if s.hasBuiltinID(name) {
				report.Skipped = append(report.Skipped, name+": ID 已由内置动效使用")
				continue
			}
			if existing, ok := s.packs[name]; ok && existing.source == packSourceRegistered {
				report.Skipped = append(report.Skipped, name+": ID 已由注册素材使用")
				continue
			}
			fingerprint, err := dirFingerprint(dir)
			if err != nil {
				report.Skipped = append(report.Skipped, name+": "+err.Error())
				continue
			}
			if old, exists := known[name]; !exists {
				report.Added = append(report.Added, name)
			} else if old.fingerprint != fingerprint {
				report.Updated = append(report.Updated, name)
			}
			s.packs[name] = installedPack{state: packState{Active: fingerprint}, manifest: m, source: packSourceScanned, dir: dir}
			scanned[name] = true
			if _, err = s.db.Exec("INSERT INTO scanned_packs(id,directory,fingerprint) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET directory=excluded.directory,fingerprint=excluded.fingerprint", name, dir, fingerprint); err != nil {
				return report, err
			}
		}
	}

	for id := range known {
		if scanned[id] {
			continue
		}
		if _, err = s.db.Exec("DELETE FROM scanned_packs WHERE id=?", id); err != nil {
			return report, err
		}
		if p, ok := s.packs[id]; ok && p.source == packSourceScanned {
			delete(s.packs, id)
		}
		report.Removed = append(report.Removed, id)
	}
	report.Indexed = len(scanned)
	sort.Strings(report.Skipped)
	return report, nil
}

func (s *Studio) hasBuiltinID(id string) bool {
	for _, item := range s.items {
		if item.ID == id {
			return true
		}
	}
	return false
}

// packDirFor 返回素材包源码目录：注册包为库内版本目录，扫描包为磁盘原目录；
// 扫描包只支持当前指纹版本。
func (s *Studio) packDirFor(id, revision string) (string, error) {
	s.packMu.RLock()
	p, ok := s.packs[id]
	s.packMu.RUnlock()
	if ok && p.source == packSourceScanned {
		if revision != "" && revision != p.state.Active {
			return "", errors.New("索引素材仅支持当前版本")
		}
		return p.dir, nil
	}
	return s.versionDir(id, revision), nil
}

// dirFingerprint 哈希目录内全部文件（相对路径+内容），格式与注册版本号一致。
func dirFingerprint(src string) (string, error) {
	root, err := os.OpenRoot(src)
	if err != nil {
		return "", err
	}
	defer root.Close()
	sum := sha256.New()
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("素材包只接受普通文件：%s", name)
		}
		input, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		defer input.Close()
		hash := sha256.New()
		if _, err = io.Copy(hash, input); err != nil {
			return err
		}
		fmt.Fprintf(sum, "%d:%s%x\n", len(name), name, hash.Sum(nil))
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sum.Sum(nil)), nil
}
