package appui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
)

func makeSeedRecords(uid string, count int, baseTS int64) []gacha.Record {
	recs := make([]gacha.Record, 0, count)
	for i := 0; i < count; i++ {
		ts := baseTS + int64(i)*60_000
		pos := i
		charID := "char_" + uid
		charName := "干员" + uid
		rarity := 3
		if i%6 == 5 {
			rarity = 6
			charName = "六星" + uid
		}
		catID := "c1"
		poolID := "p1"
		recs = append(recs, gacha.Record{
			ID:         gacha.RecordKey(ts, pos, charID, charName),
			GachaTS:    ts,
			Pos:        pos,
			CharID:     charID,
			CharName:   charName,
			Rarity:     rarity,
			IsNew:      i%12 == 5,
			PoolID:     poolID,
			PoolName:   "池" + poolID,
			CategoryID: catID,
		})
	}
	return recs
}

// 用例 2：账号切换与分类筛选重算
func TestUIAccountSwitchAndCategoryFilter(t *testing.T) {
	dataDir := t.TempDir()
	store := gacha.NewStore(dataDir)

	cats := []gacha.Category{{ID: "c1", Name: "限定寻访"}, {ID: "c2", Name: "常驻寻访"}}
	var recsA []gacha.Record
	// 5 pulls in c1, 7 pulls in c2 -> total 12.
	recsC1 := makeSeedRecords("c1", 5, 1700000000000)
	for i := range recsC1 {
		recsC1[i].CategoryID = "c1"
		recsC1[i].PoolID = "p1"
		recsC1[i].PoolName = "限定池"
		recsC1[i].Rarity = 3
	}
	recsC2 := makeSeedRecords("c2", 7, 1700001000000)
	for i := range recsC2 {
		recsC2[i].CategoryID = "c2"
		recsC2[i].PoolID = "p2"
		recsC2[i].PoolName = "常驻池"
		recsC2[i].Rarity = 3
	}
	recsA = append(recsC1, recsC2...)
	seedAccount(t, store, "A", "博士A", "tokA", gacha.ChannelOfficial, cats, recsA)
	seedAccount(t, store, "B", "博士B", "tokB", gacha.ChannelOfficial, []gacha.Category{{ID: "c1", Name: "限定寻访"}}, makeSeedRecords("B", 5, 1700005000000))

	app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: t.TempDir()})

	if got, ok := textOf(app, "id:kpi-total-pulls"); !ok || got != "12" {
		t.Fatalf("expected initial KPI 12 for account A, got %q ok=%v", got, ok)
	}

	app.Press("id:stats-category")
	app.Press("role:option 常驻寻访")
	app.WaitUntil(3*time.Second, func() bool {
		got, ok := textOf(app, "id:kpi-total-pulls")
		return ok && got == "7"
	})

	app.Press("id:stats-category")
	app.Press("role:option 全部卡池")
	app.WaitUntil(3*time.Second, func() bool {
		got, ok := textOf(app, "id:kpi-total-pulls")
		return ok && got == "12"
	})

	app.Press("id:account-select")
	app.Press("role:option 博士B")
	app.WaitUntil(3*time.Second, func() bool {
		got, ok := textOf(app, "id:kpi-total-pulls")
		return ok && got == "5"
	})
}

// 用例 3：记录页筛选、分页与导出
func TestUIRecordsFilterPagingExport(t *testing.T) {
	dataDir := t.TempDir()
	dlDir := t.TempDir()
	store := gacha.NewStore(dataDir)

	var recs []gacha.Record
	base := int64(1700000000000)
	for i := 0; i < 60; i++ {
		ts := base + int64(i)*60_000
		name := fmt.Sprintf("干员%02d", i)
		if i < 5 {
			name = "阿米娅"
		}
		rarity := 3
		if i%10 == 0 {
			rarity = 6
		}
		recs = append(recs, gacha.Record{
			ID:         gacha.RecordKey(ts, i, "cid", name),
			GachaTS:    ts,
			Pos:        i,
			CharID:     "cid",
			CharName:   name,
			Rarity:     rarity,
			PoolID:     "p1",
			PoolName:   "标准寻访",
			CategoryID: "c1",
		})
	}
	seedAccount(t, store, "A", "博士A", "tokA", gacha.ChannelOfficial, []gacha.Category{{ID: "c1", Name: "标准"}}, recs)

	app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: dlDir})
	app.Press("id:nav-records")
	app.WaitFor("id:records-subtitle", 5*time.Second)

	subtitle, _ := textOf(app, "id:records-subtitle")
	if !strings.Contains(subtitle, "第 1 / 2 页") {
		t.Fatalf("expected page 1/2 subtitle, got %q", subtitle)
	}

	app.Press("id:records-pagination >> role:button 2")
	app.WaitUntil(3*time.Second, func() bool {
		s, ok := textOf(app, "id:records-subtitle")
		return ok && strings.Contains(s, "第 2 / 2 页")
	})

	app.Type("id:records-search", "阿米娅")
	app.Advance(400 * time.Millisecond)
	app.Settle()
	app.WaitUntil(3*time.Second, func() bool {
		s, ok := textOf(app, "id:records-subtitle")
		return ok && strings.Contains(s, "共 5 条")
	})

	// Export CSV then JSON (sequential because buttons are disabled while one export runs).
	app.Press("id:records-export-csv")
	app.WaitUntil(5*time.Second, func() bool {
		return len(listFilesByExt(t, dlDir, ".csv")) == 1 && app.Enabled("id:records-export-json")
	})

	app.Press("id:records-export-json")
	app.WaitUntil(5*time.Second, func() bool {
		return len(listFilesByExt(t, dlDir, ".json")) == 1
	})

	csvPath := listFilesByExt(t, dlDir, ".csv")[0]
	csvBytes, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(csvBytes), "\uFEFF时间,卡池,") {
		t.Fatalf("CSV missing BOM or header: %q", string(csvBytes[:min(len(csvBytes), 40)]))
	}

	jsonPath := listFilesByExt(t, dlDir, ".json")[0]
	jsonBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var backup struct {
		UID     string         `json:"uid"`
		Records []gacha.Record `json:"records"`
	}
	if err := json.Unmarshal(jsonBytes, &backup); err != nil {
		t.Fatal(err)
	}
	if backup.UID != "A" || len(backup.Records) != 60 {
		t.Fatalf("JSON backup should export ALL 60 account records regardless of filter, got uid=%q len=%d", backup.UID, len(backup.Records))
	}
}

func listFilesByExt(t *testing.T, dir, ext string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// 用例 4：设置保存钳制与两步删除账号
func TestUISettingsClampAndTwoStepDelete(t *testing.T) {
	dataDir := t.TempDir()
	store := gacha.NewStore(dataDir)
	recs := makeSeedRecords("del", 3, 1700000000000)
	seedAccount(t, store, "U100", "待删博士", "tokDel", gacha.ChannelOfficial, nil, recs)
	// Write twice so .bak exists on disk before deletion.
	if err := store.WriteRecords("U100", recs); err != nil {
		t.Fatal(err)
	}
	jsonPath := filepath.Join(dataDir, "gachaData", "U100.json")
	if _, err := os.Stat(jsonPath + ".bak"); err != nil {
		t.Fatalf("expected .bak seeded: %v", err)
	}

	app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: t.TempDir()})
	app.Press("id:nav-settings")
	app.WaitFor("id:settings-save-btn", 5*time.Second)

	app.Clear("id:input-page-size")
	app.Type("id:input-page-size", "999")
	app.Clear("id:input-max-retries")
	app.Type("id:input-max-retries", "50")

	app.ScrollIntoView("id:settings-save-btn")
	app.Press("id:settings-save-btn")

	app.WaitUntil(3*time.Second, func() bool {
		v1, ok1 := textOf(app, "id:input-page-size")
		v2, ok2 := textOf(app, "id:input-max-retries")
		return ok1 && ok2 && v1 == "50" && v2 == "10"
	})

	freshStore := gacha.NewStore(dataDir)
	saved, err := freshStore.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if saved.PageSize != 50 || saved.MaxRetries != 10 {
		t.Fatalf("expected clamped settings on disk (50, 10), got %+v", saved)
	}

	// Two-step delete.
	app.ScrollIntoView("id:delete-U100")
	app.Press("id:delete-U100")
	if !app.Exists("text:再次点击确认") {
		t.Fatal("expected confirm text after first delete click")
	}
	if accs, _ := freshStore.ListAccounts(); len(accs) != 1 {
		t.Fatal("account should still exist after first delete click")
	}

	app.Press("id:delete-U100")
	app.WaitUntil(3*time.Second, func() bool { return app.Exists("text:还没有账号。") })

	if accs, _ := freshStore.ListAccounts(); len(accs) != 0 {
		t.Fatalf("expected 0 accounts after second delete click, got %d", len(accs))
	}
	if _, err := os.Stat(jsonPath); !os.IsNotExist(err) {
		t.Fatalf("expected .json deleted, err=%v", err)
	}
	if _, err := os.Stat(jsonPath + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected .json.bak deleted, err=%v", err)
	}
}

// 用例 5：同步部分失败展示 + 取消同步按钮
func TestUIPartialFailureAndCancelSync(t *testing.T) {
	t.Run("partial failure badge", func(t *testing.T) {
		dataDir := t.TempDir()
		store := gacha.NewStore(dataDir)
		seedAccount(t, store, "10001", "测试博士", "TOK", gacha.ChannelOfficial, nil, nil)

		handler := &fakeAPIHandler{
			onCate: func(r *http.Request) (int, string) {
				return 200, `{"code":0,"data":[{"id":"c1","name":"池一"},{"id":"c2","name":"池二"}]}`
			},
			onHistory: func(r *http.Request) (int, string) {
				if r.URL.Query().Get("category") == "c1" {
					return 200, `{"code":0,"data":{"list":[{"gachaTs":1700000100000,"pos":1,"charId":"x1","charName":"新干员1","rarity":5},{"gachaTs":1700000000000,"pos":0,"charId":"x2","charName":"新干员2","rarity":3}],"hasMore":false}}`
				}
				return 400, `bad request for c2`
			},
		}

		app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: t.TempDir(), Transport: handler})
		app.Press("id:sync-inc-btn")
		app.WaitFor("text:部分成功", 5*time.Second)

		fresh := gacha.NewStore(dataDir)
		recs, err := fresh.ReadRecords("10001")
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 2 {
			t.Fatalf("expected 2 records from c1 saved on disk, got %d", len(recs))
		}
		for _, r := range recs {
			if r.CategoryID != "c1" {
				t.Fatalf("expected category c1 record, got %+v", r)
			}
		}
	})

	t.Run("cancel running sync via UI", func(t *testing.T) {
		dataDir := t.TempDir()
		store := gacha.NewStore(dataDir)
		seedAccount(t, store, "10001", "测试博士", "TOK", gacha.ChannelOfficial, nil, nil)

		var started atomic.Int32
		baseHandler := &fakeAPIHandler{
			onCate: func(r *http.Request) (int, string) {
				return 200, `{"code":0,"data":[{"id":"c1","name":"池一"}]}`
			},
		}
		tr := uiRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/gacha/history") {
				started.Add(1)
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return baseHandler.RoundTrip(r)
		})

		app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: t.TempDir(), Transport: tr})
		app.Press("id:sync-inc-btn")
		app.WaitFor("id:sync-cancel-btn", 5*time.Second)
		// Wait until the history request is actually in flight before pressing cancel.
		app.WaitUntil(5*time.Second, func() bool { return started.Load() > 0 })
		app.Press("id:sync-cancel-btn")

		app.WaitUntil(5*time.Second, func() bool {
			return app.Exists("text:同步已取消") || app.Exists("text:请求已取消")
		})
		if started.Load() == 0 {
			t.Fatal("expected history request to have started before cancel")
		}
	})
}
