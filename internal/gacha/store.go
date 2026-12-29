package gacha

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	ConfigVersion  = 1
	RecordsVersion = 2
)

type DataDirEnv struct {
	Executable string
	WorkDir    string
	IsDev      bool
	Fallback   string
}

func dirWritable(dir string) (bool, error) {
	if dir == "" {
		return false, errors.New("目录为空")
	}
	if err := os.MkdirAll(filepath.Join(dir, "gachaData"), 0o755); err != nil {
		return false, err
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false, err
	}
	name := f.Name()
	closeErr := f.Close()
	rmErr := os.Remove(name)
	if closeErr != nil {
		return false, closeErr
	}
	if rmErr != nil {
		return false, rmErr
	}
	return true, nil
}

func ResolveDataDir(env DataDirEnv) (string, error) {
	var candidate string
	if env.IsDev {
		candidate = filepath.Join(env.WorkDir, "userData")
	} else {
		candidate = filepath.Join(filepath.Dir(env.Executable), "userData")
	}
	ok, firstErr := dirWritable(candidate)
	if ok {
		return candidate, nil
	}
	if env.Fallback != "" {
		ok, fbErr := dirWritable(env.Fallback)
		if ok {
			return env.Fallback, nil
		}
		if firstErr == nil {
			firstErr = fbErr
		}
	}
	if firstErr == nil {
		firstErr = errors.New("未知原因")
	}
	return "", fmt.Errorf("无法创建数据目录：%w", firstErr)
}

type Store struct {
	mu           sync.Mutex
	dir          string
	downloadsDir string
	cache        map[string][]Record
	now          func() int64
}

func NewStore(dir string) *Store {
	_ = os.MkdirAll(filepath.Join(dir, "gachaData"), 0o755)
	return &Store{
		dir:   dir,
		cache: make(map[string][]Record),
		now:   func() int64 { return time.Now().UnixMilli() },
	}
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) SetClock(fn func() int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn != nil {
		s.now = fn
	}
}

func (s *Store) SetExportDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadsDir = dir
}

func safeUID(uid string) string {
	return strings.Map(func(c rune) rune {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			return c
		}
		return '_'
	}, uid)
}

func (s *Store) configPath() string {
	return filepath.Join(s.dir, "config.json")
}

func (s *Store) recordPath(uid string) string {
	return filepath.Join(s.dir, "gachaData", safeUID(uid)+".json")
}

func readJSONWithBackup[T any](path string) (T, bool) {
	var zero T
	for _, candidate := range []string{path, path + ".bak"} {
		b, err := os.ReadFile(candidate)
		if err != nil || len(bytes.TrimSpace(b)) == 0 {
			continue
		}
		var v T
		if err := json.Unmarshal(b, &v); err == nil {
			return v, true
		}
	}
	return zero, false
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if b, err := os.ReadFile(path); err == nil {
		_ = os.WriteFile(path+".bak", b, 0o644)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) readConfigLocked() ConfigFile {
	raw, ok := readJSONWithBackup[map[string]any](s.configPath())
	cfg := ConfigFile{
		Version:  ConfigVersion,
		Settings: DefaultSettings,
		Accounts: []StoredAccount{},
	}
	if !ok || raw == nil {
		return cfg
	}
	if sm, ok := raw["settings"].(map[string]any); ok {
		cfg.Settings = ParseSettings(sm, DefaultSettings)
	}
	if rawAccounts, exists := raw["accounts"]; exists && rawAccounts != nil {
		if b, err := json.Marshal(rawAccounts); err == nil {
			var list []json.RawMessage
			if err := json.Unmarshal(b, &list); err == nil {
				for _, item := range list {
					var acc StoredAccount
					if err := json.Unmarshal(item, &acc); err != nil {
						continue
					}
					if acc.Categories == nil {
						acc.Categories = []Category{}
					}
					cfg.Accounts = append(cfg.Accounts, acc)
				}
			}
		}
	}
	return cfg
}

func (s *Store) writeConfigLocked(c ConfigFile) error {
	c.Version = ConfigVersion
	if c.Accounts == nil {
		c.Accounts = []StoredAccount{}
	}
	for i := range c.Accounts {
		if c.Accounts[i].Categories == nil {
			c.Accounts[i].Categories = []Category{}
		}
	}
	return writeJSONAtomic(s.configPath(), c)
}

func (s *Store) ReadConfig() (ConfigFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readConfigLocked(), nil
}

func (s *Store) WriteConfig(c ConfigFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeConfigLocked(c)
}

func (s *Store) GetSettings() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readConfigLocked().Settings, nil
}

func (s *Store) SaveSettings(candidate Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	cfg.Settings = NormalizeSettings(candidate, cfg.Settings)
	if err := s.writeConfigLocked(cfg); err != nil {
		return Settings{}, err
	}
	return cfg.Settings, nil
}

func (s *Store) ListAccounts() ([]StoredAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	out := make([]StoredAccount, len(cfg.Accounts))
	copy(out, cfg.Accounts)
	return out, nil
}

func (s *Store) FindAccount(uid string) (*StoredAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	for _, a := range cfg.Accounts {
		if a.UID == uid {
			cp := a
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *Store) UpsertAccount(uid, nickName string, channel Channel, token string) (StoredAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	now := s.now()

	idx := -1
	for i, a := range cfg.Accounts {
		if a.UID == uid {
			idx = i
			break
		}
	}

	var acc StoredAccount
	if idx >= 0 {
		prev := cfg.Accounts[idx]
		acc = prev
		if nickName != "" {
			acc.NickName = nickName
		}
		if acc.NickName == "" {
			acc.NickName = "博士 " + uid
		}
		if channel != "" {
			acc.Channel = channel
		}
		if acc.Channel == "" {
			acc.Channel = ChannelOfficial
		}
		acc.Token = token
		acc.UpdatedAt = now
		if acc.Categories == nil {
			acc.Categories = []Category{}
		}
	} else {
		if nickName == "" {
			nickName = "博士 " + uid
		}
		if channel == "" {
			channel = ChannelOfficial
		}
		acc = StoredAccount{
			Account: Account{
				UID:        uid,
				NickName:   nickName,
				Channel:    channel,
				CreatedAt:  now,
				UpdatedAt:  now,
				Categories: []Category{},
			},
			Token: token,
		}
	}

	if idx >= 0 {
		cfg.Accounts[idx] = acc
	} else {
		cfg.Accounts = append(cfg.Accounts, acc)
	}
	if err := s.writeConfigLocked(cfg); err != nil {
		return StoredAccount{}, err
	}
	return acc, nil
}

func (s *Store) UpdateAccount(uid string, fn func(*StoredAccount)) (StoredAccount, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	for i, a := range cfg.Accounts {
		if a.UID != uid {
			continue
		}
		next := a
		if next.Categories != nil {
			cats := make([]Category, len(next.Categories))
			copy(cats, next.Categories)
			next.Categories = cats
		}
		if fn != nil {
			fn(&next)
		}
		next.UpdatedAt = s.now()
		if next.Categories == nil {
			next.Categories = []Category{}
		}
		cfg.Accounts[i] = next
		if err := s.writeConfigLocked(cfg); err != nil {
			return StoredAccount{}, false, err
		}
		return next, true, nil
	}
	return StoredAccount{}, false, nil
}

func (s *Store) DeleteAccount(uid string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.readConfigLocked()
	filtered := make([]StoredAccount, 0, len(cfg.Accounts))
	for _, a := range cfg.Accounts {
		if a.UID != uid {
			filtered = append(filtered, a)
		}
	}
	if len(filtered) == len(cfg.Accounts) {
		return false, nil
	}
	cfg.Accounts = filtered
	if err := s.writeConfigLocked(cfg); err != nil {
		return false, err
	}
	delete(s.cache, uid)
	path := s.recordPath(uid)
	var firstErr error
	for _, p := range []string{path, path + ".bak"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return true, firstErr
}

func (s *Store) readRecordsLocked(uid string) ([]Record, error) {
	if cached, ok := s.cache[uid]; ok {
		out := make([]Record, len(cached))
		copy(out, cached)
		return out, nil
	}

	raw, ok := readJSONWithBackup[map[string]any](s.recordPath(uid))
	var version float64
	var list []any
	if ok && raw != nil {
		version = settingNumber(raw, "version", 0)
		if l, ok := raw["records"].([]any); ok {
			list = l
		}
	}

	records := make([]Record, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		var rec Record
		if err := json.Unmarshal(b, &rec); err != nil {
			continue
		}
		if rec.CharName == "" {
			continue
		}
		records = append(records, rec)
	}

	if !(version >= RecordsVersion) {
		for i := range records {
			records[i].Rarity = NormalizeRarity(float64(records[i].Rarity))
		}
		sorted := SortRecordsDesc(records)
		if err := s.writeRecordsFileLocked(uid, sorted); err != nil {
			return sorted, err
		}
		s.cache[uid] = sorted
		out := make([]Record, len(sorted))
		copy(out, sorted)
		return out, nil
	}

	sorted := SortRecordsDesc(records)
	s.cache[uid] = sorted
	out := make([]Record, len(sorted))
	copy(out, sorted)
	return out, nil
}

func (s *Store) writeRecordsFileLocked(uid string, sorted []Record) error {
	if sorted == nil {
		sorted = []Record{}
	}
	file := RecordsFile{
		Version:   RecordsVersion,
		UID:       uid,
		UpdatedAt: s.now(),
		Records:   sorted,
	}
	return writeJSONAtomic(s.recordPath(uid), file)
}

func (s *Store) writeRecordsLocked(uid string, records []Record) error {
	sorted := SortRecordsDesc(records)
	if err := s.writeRecordsFileLocked(uid, sorted); err != nil {
		return err
	}
	s.cache[uid] = sorted
	return nil
}

func (s *Store) ReadRecords(uid string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readRecordsLocked(uid)
}

func (s *Store) WriteRecords(uid string, records []Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeRecordsLocked(uid, records)
}

func (s *Store) MergeRecords(uid string, incoming []Record) (added int, total int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, err := s.readRecordsLocked(uid)
	if err != nil {
		return 0, len(existing), err
	}
	merged, added, total := MergeRecords(existing, incoming)
	if added > 0 || len(existing) == 0 {
		if err := s.writeRecordsLocked(uid, merged); err != nil {
			return added, total, err
		}
	}
	return added, total, nil
}

func (s *Store) ExportFile(fileName, contents string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.downloadsDir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("找不到下载目录：%w", err)
		}
		dir = home
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '-' || c == '_' || c == '.' {
			return c
		}
		return '-'
	}, fileName)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
