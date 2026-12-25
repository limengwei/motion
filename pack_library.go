package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	pack "motion/studio"
)

type PackInput struct {
	Directory string `json:"directory"`
}
type PackReceipt struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Status   string `json:"status"`
}
type packState struct {
	Active  string `json:"active"`
	Pending string `json:"pending,omitempty"`
}
type installedPack struct {
	state    packState
	manifest pack.Manifest
	// source 标记来源：registered 复制入库；scanned 为根目录直接索引。
	source string
	// dir 是素材包源码目录：注册包为库内版本目录，扫描包为磁盘原目录。
	dir string
}
type PackReview struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Active    string `json:"active"`
	Pending   string `json:"pending"`
	Directory string `json:"directory"`
}

func (s *Studio) versionDir(id, revision string) string {
	return filepath.Join(s.root, "versions", revision, id)
}
func (s *Studio) registryDir() string { return filepath.Join(s.root, "library") }
func (s *Studio) loadPacks() error {
	s.packs = make(map[string]installedPack)
	if err := os.MkdirAll(s.registryDir(), 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.registryDir())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		raw, err := os.ReadFile(filepath.Join(s.registryDir(), entry.Name()))
		if err != nil {
			return err
		}
		var st packState
		if err = json.Unmarshal(raw, &st); err != nil {
			return err
		}
		if !validRevision(st.Active) || (st.Pending != "" && !validRevision(st.Pending)) {
			return fmt.Errorf("无效的版本记录 %s", id)
		}
		m, err := pack.Load(s.versionDir(id, st.Active))
		if err != nil {
			return fmt.Errorf("读取素材 %s: %w", id, err)
		}
		s.packs[id] = installedPack{st, m, packSourceRegistered, s.versionDir(id, st.Active)}
	}
	return nil
}
func validRevision(v string) bool { return len(v) == 64 && strings.Trim(v, "0123456789abcdef") == "" }

func (s *Studio) savePack(m pack.Manifest, st packState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.registryDir(), ".publish-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(s.registryDir(), m.ID+".json")); err != nil {
		return err
	}
	s.packs[m.ID] = installedPack{st, m, packSourceRegistered, s.versionDir(m.ID, st.Active)}
	select {
	case s.stillWake <- struct{}{}:
	default:
	}
	return nil
}
func (s *Studio) installed(id string) (installedPack, bool) {
	s.packMu.RLock()
	defer s.packMu.RUnlock()
	p, ok := s.packs[id]
	return p, ok
}

func snapshotPack(src, dst string) (string, error) {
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
		dest := filepath.Join(dst, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("素材包只接受普通文件：%s", name)
		}
		input, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		defer input.Close()
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(io.MultiWriter(f, hash), input)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Fprintf(sum, "%d:%s%x\n", len(name), name, hash.Sum(nil))
		return nil
	})
	return fmt.Sprintf("%x", sum.Sum(nil)), err
}
func validatePack(dir string) (pack.Manifest, error) {
	m, err := pack.Load(dir)
	if err != nil {
		return m, err
	}
	if _, err := m.Presets(dir); err != nil {
		return m, err
	}
	for _, orientation := range []string{"landscape", "portrait"} {
		for _, kind := range []string{"cover", "sheet"} {
			err := checkWebP(filepath.Join(dir, "preview", orientation, kind+".webp"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return m, err
			}
		}
		if _, err := pack.HTML(dir, m, orientation, "1080p", "", nil, 0); err != nil {
			return m, err
		}
	}
	info, err := os.Stat(filepath.Join(dir, "motion.js"))
	if err != nil {
		return m, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return m, errors.New("motion.js 必须为非空文件")
	}
	return m, nil
}

func (s *Studio) Presets(id string) (map[string]map[string]any, error) {
	if p, ok := s.installed(id); ok {
		return p.manifest.Presets(p.dir)
	}
	for _, t := range s.items {
		if t.ID == id {
			return map[string]map[string]any{}, nil
		}
	}
	return nil, errors.New("未知动效")
}
func (s *Studio) RegisterPack(directory string) (PackReceipt, error) {
	return s.importPack(directory, false)
}

var templateCategories = map[string]bool{"文字": true, "数据": true, "标注": true, "转场": true, "背景": true, "UI": true, "包装": true, "图形": true, "商品": true, "服装": true, "知识": true}

// UpdateTemplateMeta 编辑已注册 v1 素材包的名称、描述、分类和标签并写回 motion.json；
// 元数据变更按新版本发布，原版本目录保持不变（桌面 service 方法）。
func (s *Studio) UpdateTemplateMeta(id, name, description, category string, tags []string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(description) == "" {
		return errors.New("名称与描述不能为空")
	}
	if !templateCategories[category] {
		return errors.New("分类应为支持的类别之一")
	}
	if len(tags) == 0 {
		return errors.New("至少填写一个标签")
	}
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			return errors.New("标签须非空且不重复")
		}
		seen[tag] = true
	}
	s.packMu.Lock()
	defer s.packMu.Unlock()
	p, ok := s.packs[id]
	if !ok {
		if s.hasBuiltinID(id) {
			return errors.New("内置样例不支持编辑元数据")
		}
		return errors.New("未知动效")
	}
	if p.source != packSourceRegistered {
		return errors.New("索引素材请在磁盘上直接修改 motion.json")
	}
	if p.state.Pending != "" {
		return errors.New("该素材已有待审批的更新，请先处理审批")
	}
	if p.manifest.Name == name && p.manifest.Description == description && p.manifest.Category == category && fmt.Sprint(p.manifest.Tags) == fmt.Sprint(tags) {
		return nil
	}
	tmp, err := os.MkdirTemp(s.root, ".meta-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, id)
	if _, err = snapshotPack(p.dir, dest); err != nil {
		return err
	}
	manifestPath := filepath.Join(dest, "motion.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	doc["name"] = name
	doc["description"] = description
	doc["category"] = category
	doc["tags"] = tags
	out, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err = os.WriteFile(manifestPath, out, 0600); err != nil {
		return err
	}
	m, err := validatePack(dest)
	if err != nil {
		return err
	}
	rev, err := dirFingerprint(dest)
	if err != nil {
		return err
	}
	target := s.versionDir(id, rev)
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	if _, err = os.Stat(target); errors.Is(err, os.ErrNotExist) {
		err = os.Rename(dest, target)
	}
	if err != nil {
		return err
	}
	return s.savePack(m, packState{Active: rev})
}
func (s *Studio) importPack(dir string, update bool) (PackReceipt, error) {
	var result PackReceipt
	if !filepath.IsAbs(dir) {
		return result, errors.New("directory 必须是本机素材包的绝对路径")
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return result, err
	}
	realRoot, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		return result, err
	}
	if rel, err := filepath.Rel(dir, realRoot); err == nil && (rel == "." || filepath.IsLocal(rel)) {
		return result, errors.New("素材目录包含应用数据目录")
	}
	if _, err := pack.Load(dir); err != nil {
		return result, err
	}
	tmp, err := os.MkdirTemp(s.root, ".submission-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, filepath.Base(dir))
	rev, err := snapshotPack(dir, dest)
	if err != nil {
		return result, err
	}
	m, err := validatePack(dest)
	if err != nil {
		return result, err
	}
	result = PackReceipt{ID: m.ID, Revision: rev}
	s.packMu.Lock()
	defer s.packMu.Unlock()
	for _, b := range s.items {
		if b.ID == m.ID || builtinSlots[b.ID] == m.CatalogID {
			return result, errors.New("ID 或清单编号已由内置动效使用")
		}
	}
	old, exists := s.packs[m.ID]
	if exists && old.source == packSourceScanned {
		// 扫描条目只是索引，注册包直接接管该 ID。
		exists = false
		old = installedPack{}
	}
	for id, p := range s.packs {
		if id != m.ID && p.manifest.CatalogID == m.CatalogID {
			return result, fmt.Errorf("清单编号已分配给 %s", id)
		}
	}
	if update && !exists {
		return result, errors.New("新素材请调用 register_motion")
	}
	st := old.state
	if exists {
		if old.manifest.CatalogID != m.CatalogID {
			return result, errors.New("更新必须保留原清单编号")
		}
		if st.Active == rev {
			result.Status = "already_registered"
			return result, nil
		}
		if !update {
			return result, errors.New("同 ID 的内容已有变化，请调用 propose_motion_update 申请更新")
		}
		if st.Pending == rev {
			result.Status = "pending_review"
			return result, nil
		}
		if st.Pending != "" {
			return result, errors.New("该素材已有待审批的更新")
		}
	}
	target := s.versionDir(m.ID, rev)
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return result, err
	}
	if _, err = os.Stat(target); errors.Is(err, os.ErrNotExist) {
		err = os.Rename(dest, target)
	}
	if err != nil {
		return result, err
	}
	if exists {
		st.Pending = rev
		m = old.manifest
		result.Status = "pending_review"
	} else {
		st.Active = rev
		result.Status = "registered"
	}
	return result, s.savePack(m, st)
}

var builtinSlots = map[string]string{"data.counter": "D01", "packaging.lower-third": "P05", "transition.shutters": "TR04"}

func (s *Studio) PendingUpdates() []PackReview {
	s.packMu.RLock()
	defer s.packMu.RUnlock()
	out := []PackReview{}
	for id, p := range s.packs {
		if p.state.Pending != "" {
			out = append(out, PackReview{id, p.manifest.Name, p.state.Active, p.state.Pending, s.versionDir(id, p.state.Pending)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Studio) ReviewUpdate(id, revision string, approve bool) error {
	s.packMu.Lock()
	defer s.packMu.Unlock()
	p, ok := s.packs[id]
	if !ok || revision == "" || p.state.Pending != revision {
		return errors.New("待审批版本已变化，请刷新")
	}
	if approve {
		m, err := validatePack(s.versionDir(id, revision))
		if err != nil {
			return err
		}
		p.manifest = m
		p.state.Active = revision
	}
	p.state.Pending = ""
	return s.savePack(p.manifest, p.state)
}
func (s *Studio) Manifest(id string) (map[string]any, error) {
	p, ok := s.installed(id)
	if !ok {
		return nil, errors.New("未找到已入库的 v1 素材包")
	}
	data, err := os.ReadFile(filepath.Join(p.dir, "motion.json"))
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	err = json.Unmarshal(data, &raw)
	return raw, err
}
