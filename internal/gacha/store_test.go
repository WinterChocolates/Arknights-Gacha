package gacha

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeSettings(t *testing.T) {
	cases := []struct {
		name string
		in   Settings
		want func(Settings) bool
	}{
		{"pageSize high", Settings{PageSize: 999}, func(s Settings) bool { return s.PageSize == 50 }},
		{"pageSize low", Settings{PageSize: -3}, func(s Settings) bool { return s.PageSize == 1 }},
		{"delayMax >= delayMin", Settings{DelayMinMS: 500, DelayMaxMS: 100}, func(s Settings) bool { return s.DelayMaxMS == 500 && s.DelayMinMS == 500 }},
		{"delayMax cap", Settings{DelayMinMS: 400, DelayMaxMS: 99999}, func(s Settings) bool { return s.DelayMaxMS == 20000 }},
		{"timeout floor", Settings{RequestTimeoutMS: 100}, func(s Settings) bool { return s.RequestTimeoutMS == 1000 }},
		{"maxRetries cap", Settings{MaxRetries: 99}, func(s Settings) bool { return s.MaxRetries == 10 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeSettings(tc.in, DefaultSettings)
			if !tc.want(got) {
				t.Fatalf("NormalizeSettings(%+v) = %+v", tc.in, got)
			}
		})
	}

	parsed := ParseSettings(map[string]any{
		"pageSize":         "20.7",
		"maxRetries":       "",
		"delayMinMs":       600.0,
		"delayMaxMs":       "100",
		"requestTimeoutMs": "abc",
	}, DefaultSettings)
	if parsed.PageSize != 20 || parsed.MaxRetries != DefaultSettings.MaxRetries ||
		parsed.DelayMinMS != 600 || parsed.DelayMaxMS != 600 ||
		parsed.RequestTimeoutMS != DefaultSettings.RequestTimeoutMS ||
		parsed.MaxPagesPerCategory != DefaultSettings.MaxPagesPerCategory {
		t.Fatalf("unexpected ParseSettings result: %+v", parsed)
	}

	var s Settings
	if err := json.Unmarshal([]byte(`{"pageSize":999,"delayMaxMs":50,"delayMinMs":80}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.PageSize != 50 || s.DelayMinMS != 80 || s.DelayMaxMS != 80 {
		t.Fatalf("unexpected UnmarshalJSON settings: %+v", s)
	}
}

func TestStoreAtomicBackupAndFallback(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	if err := s.WriteConfig(ConfigFile{Accounts: []StoredAccount{}}); err != nil {
		t.Fatal(err)
	}
	acc1, err := s.UpsertAccount("10001", "博士甲", ChannelOfficial, "TOKEN_ONE")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSettings(Settings{PageSize: 30, DelayMinMS: 100, DelayMaxMS: 200, MaxRetries: 2, RequestTimeoutMS: 5000, MaxPagesPerCategory: 100}); err != nil {
		t.Fatal(err)
	}

	bak, err := os.ReadFile(filepath.Join(dir, "config.json.bak"))
	if err != nil {
		t.Fatalf("expected .bak to exist: %v", err)
	}
	if !strings.Contains(string(bak), "10001") {
		t.Fatalf(".bak should contain account from previous write, got: %s", bak)
	}

	// Make the latest config also have a second account, so .bak differs from live once corrupted.
	if _, err := s.UpsertAccount("10002", "博士乙", ChannelBilibili, "TOKEN_TWO"); err != nil {
		t.Fatal(err)
	}

	// Corrupt main file -> should fall back to .bak (which has 10001 and pageSize=30, not 10002).
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.ReadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Accounts) != 1 || cfg.Accounts[0].UID != "10001" || cfg.Settings.PageSize != 30 {
		t.Fatalf("expected backup config, got %+v", cfg)
	}

	// Blank main file -> also fall back to .bak.
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("   \n\t "), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg2, err := s.ReadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg2.Accounts) != 1 || cfg2.Accounts[0].UID != "10001" {
		t.Fatalf("expected backup config on blank main, got %+v", cfg2)
	}
	_ = acc1

	// Both corrupted -> zero-value config without error.
	if err := os.WriteFile(filepath.Join(dir, "config.json.bak"), []byte("oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg3, err := s.ReadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg3.Accounts) != 0 || cfg3.Settings != DefaultSettings || cfg3.Version != ConfigVersion {
		t.Fatalf("expected default config on double corruption, got %+v", cfg3)
	}
}

func TestReadRecordsV1MigrationAndValidation(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	s.SetClock(func() int64 { return 1700000000000 })

	raw := `{"version":1,"uid":"u1","updatedAt":1,"records":[{"id":"a","gachaTs":1000,"pos":1,"charName":"能天使","rarity":0},{"id":"b","gachaTs":2000,"pos":2,"charName":"阿米娅","rarity":5},{"id":"c","gachaTs":3000,"pos":3,"charName":"","rarity":2}]}`
	p := filepath.Join(dir, "gachaData", "u1.json")
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	recs, err := s.ReadRecords("u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 valid records, got %d", len(recs))
	}
	// Sorted desc: gachaTs 2000 first (rarity 5 -> 6), then 1000 (rarity 0 -> 1).
	if recs[0].CharName != "阿米娅" || recs[0].Rarity != 6 || recs[1].CharName != "能天使" || recs[1].Rarity != 1 {
		t.Fatalf("unexpected migrated records: %+v", recs)
	}

	disk, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var rf RecordsFile
	if err := json.Unmarshal(disk, &rf); err != nil {
		t.Fatal(err)
	}
	if rf.Version != RecordsVersion || len(rf.Records) != 2 {
		t.Fatalf("expected v2 file on disk, got %+v", rf)
	}
}

func TestUpsertAndDeleteAccount(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	now := int64(1000)
	s.SetClock(func() int64 { return now })

	acc, err := s.UpsertAccount("u/1", "初始昵称", ChannelOfficial, "tok1")
	if err != nil {
		t.Fatal(err)
	}
	if acc.CreatedAt != 1000 || acc.Categories == nil {
		t.Fatalf("unexpected new account: %+v", acc)
	}

	now = 2000
	if _, _, err := s.UpdateAccount("u/1", func(a *StoredAccount) {
		a.RecordCount = 42
		a.Categories = []Category{{ID: "c1", Name: "限定"}}
	}); err != nil {
		t.Fatal(err)
	}

	// Empty nick & channel fall back to previous values; token replaced; CreatedAt & RecordCount kept.
	updated, err := s.UpsertAccount("u/1", "", "", "tok2")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Token != "tok2" || updated.NickName != "初始昵称" || updated.Channel != ChannelOfficial ||
		updated.CreatedAt != 1000 || updated.UpdatedAt != 2000 || updated.RecordCount != 42 || len(updated.Categories) != 1 {
		t.Fatalf("unexpected updated account: %+v", updated)
	}

	// Write records twice so both .json and .json.bak exist.
	for i := range 2 {
		if err := s.WriteRecords("u/1", []Record{{ID: "r", GachaTS: int64(i + 1), CharName: "干员", Rarity: 3}}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "gachaData", "u_1.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal(err)
	}

	// Non-existent uid: returns false and leaves orphan files alone.
	orphan := filepath.Join(dir, "gachaData", "ghost.json")
	if err := os.WriteFile(orphan, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	deleted, err := s.DeleteAccount("ghost")
	if err != nil || deleted {
		t.Fatalf("expected (false, nil) for missing account, got (%v, %v)", deleted, err)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatal("orphan file must not be deleted when account is absent from config")
	}

	deleted, err = s.DeleteAccount("u/1")
	if err != nil || !deleted {
		t.Fatalf("expected delete success, got (%v, %v)", deleted, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected .json removed, err=%v", err)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected .json.bak removed, err=%v", err)
	}
	accounts, _ := s.ListAccounts()
	if len(accounts) != 0 {
		t.Fatalf("expected no accounts left, got %+v", accounts)
	}
}

func TestResolveDataDir(t *testing.T) {
	work := t.TempDir()
	exeDir := t.TempDir()
	fb := t.TempDir()

	got, err := ResolveDataDir(DataDirEnv{Executable: filepath.Join(exeDir, "app.exe"), WorkDir: work, IsDev: true, Fallback: fb})
	if err != nil || got != filepath.Join(work, "userData") {
		t.Fatalf("dev mode dir = %q, err = %v", got, err)
	}

	got, err = ResolveDataDir(DataDirEnv{Executable: filepath.Join(exeDir, "app.exe"), WorkDir: work, IsDev: false, Fallback: fb})
	if err != nil || got != filepath.Join(exeDir, "userData") {
		t.Fatalf("prod mode dir = %q, err = %v", got, err)
	}

	// Put executable inside a regular file's "directory" so MkdirAll fails.
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fb2 := t.TempDir()
	got, err = ResolveDataDir(DataDirEnv{Executable: filepath.Join(blocker, "app.exe"), WorkDir: work, IsDev: false, Fallback: fb2})
	if err != nil || got != fb2 {
		t.Fatalf("fallback dir = %q, err = %v (want %q)", got, err, fb2)
	}

	// Both unwritable -> wrapped Chinese error.
	_, err = ResolveDataDir(DataDirEnv{Executable: filepath.Join(blocker, "app.exe"), IsDev: false, Fallback: filepath.Join(blocker, "fb")})
	if err == nil || !strings.Contains(err.Error(), "无法创建数据目录：") {
		t.Fatalf("expected wrapped Chinese error, got %v", err)
	}
}

func TestExportFileAndMergeStore(t *testing.T) {
	dir := t.TempDir()
	dl := filepath.Join(t.TempDir(), "downloads")
	s := NewStore(dir)
	s.SetExportDir(dl)

	p, err := s.ExportFile("报告 2026:01.csv", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "报告-2026-01.csv" {
		t.Fatalf("unexpected sanitized filename: %s", p)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "hello" {
		t.Fatalf("exported content mismatch: %q %v", b, err)
	}

	added, total, err := s.MergeRecords("u", []Record{{GachaTS: 100, Pos: 1, CharID: "c1", CharName: "A", Rarity: 6}})
	if err != nil || added != 1 || total != 1 {
		t.Fatalf("first merge = (%d, %d, %v)", added, total, err)
	}
	added, total, err = s.MergeRecords("u", []Record{{GachaTS: 100, Pos: 1, CharID: "c1", CharName: "A", Rarity: 6}})
	if err != nil || added != 0 || total != 1 {
		t.Fatalf("duplicate merge = (%d, %d, %v)", added, total, err)
	}
}
