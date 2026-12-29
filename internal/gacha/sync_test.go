package gacha

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func baseAuthTransport(t *testing.T) roundTripperFunc {
	t.Helper()
	return func(r *http.Request) (*http.Response, error) {
		p := r.URL.Path
		switch {
		case r.Method == "GET" && p == "/user":
			return jsonResp(200, "ok", nil), nil
		case r.Method == "POST" && strings.HasSuffix(p, "/grant"):
			return jsonResp(200, `{"code":0,"data":{"token":"APP"}}`, nil), nil
		case r.Method == "GET" && strings.HasSuffix(p, "/binding_list"):
			return jsonResp(200, `{"code":0,"data":{"list":[{"bindingList":[{"uid":"10001","nickName":"测试博士","isDefault":true}]}]}}`, nil), nil
		case r.Method == "POST" && strings.HasSuffix(p, "/u8_token_by_uid"):
			return jsonResp(200, `{"code":0,"data":{"token":"U8"}}`, nil), nil
		case r.Method == "POST" && strings.HasSuffix(p, "/role/login"):
			return jsonResp(200, `{"code":0,"data":null}`, nil), nil
		default:
			return jsonResp(404, `{"code":404,"msg":"not found"}`, nil), nil
		}
	}
}

func makeHistoryItem(ts int64, pos int, charID, name string, rarity int) map[string]any {
	return map[string]any{
		"gachaTs":  ts,
		"pos":      pos,
		"charId":   charID,
		"charName": name,
		"rarity":   rarity,
	}
}

func historyBody(t *testing.T, items []map[string]any, hasMore bool) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"code": 0,
		"data": map[string]any{"list": items, "hasMore": hasMore},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func syncDepsForTransport(store *Store, tr http.RoundTripper) SyncDeps {
	return SyncDeps{
		Store: store,
		NewHTTP: func(s Settings) *HTTPClient {
			o := DefaultHTTPOptions()
			o.MaxRetries = s.MaxRetries
			o.Transport = tr
			return NewHTTPClient(o)
		},
		Sleep: func(ctx context.Context, d time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return nil
			}
		},
	}
}

func TestSyncIncrementalStopsAtKnown(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")
	existing := []Record{
		{ID: RecordKey(1700000000000, 0, "old1", "旧干员1"), GachaTS: 1700000000000, Pos: 0, CharID: "old1", CharName: "旧干员1", Rarity: 3, CategoryID: "cat1"},
		{ID: RecordKey(1700000100000, 0, "old2", "旧干员2"), GachaTS: 1700000100000, Pos: 0, CharID: "old2", CharName: "旧干员2", Rarity: 3, CategoryID: "cat1"},
	}
	if err := store.WriteRecords("10001", existing); err != nil {
		t.Fatal(err)
	}

	auth := baseAuthTransport(t)
	var historyCalls atomic.Int32
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/gacha/cate") {
			return jsonResp(200, `{"code":0,"data":[{"id":"cat1","name":"限定"}]}`, nil), nil
		}
		if strings.HasSuffix(r.URL.Path, "/gacha/history") {
			historyCalls.Add(1)
			items := []map[string]any{
				makeHistoryItem(1700000300000, 2, "new1", "新1", 5),
				makeHistoryItem(1700000200000, 1, "new2", "新2", 4),
				makeHistoryItem(1700000100000, 0, "new3", "新3", 3),
				makeHistoryItem(1700000000000, 0, "old1", "旧干员1", 2), // 已知 key
			}
			return jsonResp(200, historyBody(t, items, true), nil), nil
		}
		return auth(r)
	})

	res := SyncAccount(context.Background(), syncDepsForTransport(store, tr), StoredAccount{Account: Account{UID: "10001", Channel: ChannelOfficial}, Token: "TOK"}, ModeIncremental, "task-1", nil)
	if res.Status != StatusSuccess || res.Added != 3 || historyCalls.Load() != 1 {
		t.Fatalf("unexpected incremental result: %+v historyCalls=%d", res, historyCalls.Load())
	}
	acc, _ := store.FindAccount("10001")
	if acc.RecordCount != 5 || acc.LastSyncStatus == nil || *acc.LastSyncStatus != StatusSuccess || acc.LastSyncAt == nil {
		t.Fatalf("account not updated after sync: %+v", acc)
	}
	if acc.U8Token != "U8" {
		t.Fatalf("expected U8Token saved, got %q", acc.U8Token)
	}
	all, _ := store.ReadRecords("10001")
	if len(all) != 5 {
		t.Fatalf("expected 5 stored records, got %d", len(all))
	}
}

func TestSyncPartialFailureNonFatalCategory(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")

	auth := baseAuthTransport(t)
	var bRequested atomic.Int32
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/gacha/cate"):
			return jsonResp(200, `{"code":0,"data":{"list":[{"id":"A","name":"池A"},{"id":"B","name":"池B"}]}}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/history"):
			cat := r.URL.Query().Get("category")
			if cat == "A" {
				return jsonResp(400, "bad request for A", nil), nil
			}
			if cat == "B" {
				bRequested.Add(1)
				items := []map[string]any{makeHistoryItem(1700000500000, 0, "b1", "B干员", 5)}
				return jsonResp(200, historyBody(t, items, false), nil), nil
			}
		}
		return auth(r)
	})

	res := SyncAccount(context.Background(), syncDepsForTransport(store, tr), StoredAccount{Account: Account{UID: "10001", Channel: ChannelOfficial}, Token: "TOK"}, ModeIncremental, "t2", nil)
	if res.Status != StatusPartial || bRequested.Load() != 1 {
		t.Fatalf("expected partial status and B requested, got %+v bReq=%d", res, bRequested.Load())
	}
	if len(res.FailedCategories) != 1 || res.FailedCategories[0] != "池A" {
		t.Fatalf("unexpected failedCategories: %+v", res.FailedCategories)
	}
	if len(res.Categories) != 2 || res.Categories[0].Status != StatusFailed || res.Categories[1].Status != StatusSuccess {
		t.Fatalf("unexpected category results: %+v", res.Categories)
	}
	recs, _ := store.ReadRecords("10001")
	if len(recs) != 1 || recs[0].CategoryID != "B" {
		t.Fatalf("expected B records saved, got %+v", recs)
	}
}

func TestSyncFatal401AbortsRemainingCategories(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")

	auth := baseAuthTransport(t)
	var bRequested atomic.Int32
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/gacha/cate"):
			return jsonResp(200, `{"code":0,"data":[{"id":"A","name":"池A"},{"id":"B","name":"池B"}]}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/history"):
			if r.URL.Query().Get("category") == "A" {
				return jsonResp(401, "unauthorized", nil), nil
			}
			bRequested.Add(1)
			return jsonResp(200, historyBody(t, nil, false), nil), nil
		}
		return auth(r)
	})

	res := SyncAccount(context.Background(), syncDepsForTransport(store, tr), StoredAccount{Account: Account{UID: "10001", Channel: ChannelOfficial}, Token: "TOK"}, ModeIncremental, "t3", nil)
	if res.Status != StatusFailed || bRequested.Load() != 0 || res.Error == "" || len(res.FailedCategories) != 1 {
		t.Fatalf("expected fatal failure aborting B, got %+v bReq=%d", res, bRequested.Load())
	}
}

func TestSyncCancelPreservesCollected(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")
	// Make max pages high enough that cancel happens between pages, and page 1 of B hasMore=true.
	store.SaveSettings(Settings{PageSize: 50, DelayMinMS: 0, DelayMaxMS: 0, MaxRetries: 0, RequestTimeoutMS: 15000, MaxPagesPerCategory: 400})

	auth := baseAuthTransport(t)
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/gacha/cate"):
			return jsonResp(200, `{"code":0,"data":[{"id":"A","name":"池A"},{"id":"B","name":"池B"}]}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/history"):
			cat := r.URL.Query().Get("category")
			if cat == "A" {
				return jsonResp(200, historyBody(t, []map[string]any{
					makeHistoryItem(1700000001000, 0, "a1", "A1", 3),
					makeHistoryItem(1700000001010, 1, "a2", "A2", 4),
				}, false), nil), nil
			}
			if cat == "B" {
				if r.URL.Query().Get("gachaTs") != "" {
					return jsonResp(200, historyBody(t, []map[string]any{makeHistoryItem(1700000000500, 0, "b2", "B2", 3)}, false), nil), nil
				}
				return jsonResp(200, historyBody(t, []map[string]any{makeHistoryItem(1700000002000, 0, "b1", "B1", 5)}, true), nil), nil
			}
		}
		return auth(r)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	deps := syncDepsForTransport(store, tr)
	res := SyncAccount(ctx, deps, StoredAccount{Account: Account{UID: "10001", Channel: ChannelOfficial}, Token: "TOK"}, ModeFull, "t4", func(p Progress) {
		if p.CategoryID == "B" && p.Page == 1 {
			cancel()
		}
	})
	if res.Error != "同步已取消" {
		t.Fatalf("expected cancelled error text, got %+v", res)
	}
	recs, _ := store.ReadRecords("10001")
	// A's 2 + B's first page 1 = 3 records persisted.
	if len(recs) != 3 || res.Added != 3 {
		t.Fatalf("expected 3 records persisted after cancel, got len=%d res.Added=%d", len(recs), res.Added)
	}
}

func TestSyncUnparseablePageFailsCategory(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")

	auth := baseAuthTransport(t)
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/gacha/cate"):
			return jsonResp(200, `{"code":0,"data":[{"id":"A","name":"池A"}]}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/history"):
			return jsonResp(200, `{"code":0,"data":{"list":[{"foo":1}],"hasMore":false}}`, nil), nil
		}
		return auth(r)
	})

	res := SyncAccount(context.Background(), syncDepsForTransport(store, tr), StoredAccount{Account: Account{UID: "10001", Channel: ChannelOfficial}, Token: "TOK"}, ModeIncremental, "t5", nil)
	if len(res.Categories) != 1 || res.Categories[0].Status != StatusFailed ||
		res.Categories[0].Error != "第 1 页返回 1 条数据但无法解析，可能是官方接口字段变更" {
		t.Fatalf("unexpected category failure result: %+v", res.Categories)
	}
}

func TestProgressPercentBounds(t *testing.T) {
	if ProgressPercent(Progress{Phase: PhaseQueued, TotalCategories: 0}) != 2 {
		t.Fatal("queued total=0 should be 2")
	}
	if ProgressPercent(Progress{Phase: PhaseAuth, TotalCategories: 0}) != 8 {
		t.Fatal("auth total=0 should be 8")
	}
	if ProgressPercent(Progress{Phase: PhaseSaving, TotalCategories: 3}) != 96 {
		t.Fatal("saving should be 96")
	}
	if ProgressPercent(Progress{Phase: PhaseDone, TotalCategories: 3}) != 100 {
		t.Fatal("done should be 100")
	}
	if got := ProgressPercent(Progress{Phase: PhaseHistory, CategoryIndex: 3, TotalCategories: 3, Page: 99}); got > 99 || got < 0 {
		t.Fatalf("history percent must be within [0,99], got %d", got)
	}
}

func TestManagerStartAndConcurrentGuard(t *testing.T) {
	store := NewStore(t.TempDir())
	store.UpsertAccount("10001", "测试博士", ChannelOfficial, "TOK")

	release := make(chan struct{})
	var once sync.Once
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/user":
			return jsonResp(200, "ok", nil), nil
		case strings.HasSuffix(r.URL.Path, "/grant"):
			return jsonResp(200, `{"code":0,"data":{"token":"APP"}}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/binding_list"):
			return jsonResp(200, `{"code":0,"data":{"list":[{"bindingList":[{"uid":"10001","nickName":"测试博士","isDefault":true}]}]}}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/u8_token_by_uid"):
			return jsonResp(200, `{"code":0,"data":{"token":"U8"}}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/role/login"):
			return jsonResp(200, `{"code":0,"data":null}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/cate"):
			return jsonResp(200, `{"code":0,"data":[{"id":"A","name":"池A"}]}`, nil), nil
		case strings.HasSuffix(r.URL.Path, "/gacha/history"):
			<-release
			return jsonResp(200, historyBody(t, nil, false), nil), nil
		}
		return nil, fmt.Errorf("unexpected %s", r.URL)
	})
	m := NewManager(store, syncDepsForTransport(store, tr))

	var updates atomic.Int32
	_, err := m.Start("10001", ModeIncremental, func(st TaskState) { updates.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start("10001", ModeIncremental, nil); err == nil || err.Error() != "该账号正在同步中，请稍候" {
		t.Fatalf("expected concurrent guard error, got %v", err)
	}
	once.Do(func() { close(release) })

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st, ok := m.Latest("10001")
		if ok && !st.Running && st.Result != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st, ok := m.Latest("10001")
	if !ok || st.Running || st.Result == nil {
		t.Fatalf("manager task did not finish: %+v", st)
	}
	if updates.Load() == 0 {
		t.Fatal("expected onUpdate callbacks")
	}
	// Now cancel map cleaned -> can start a non-existent account test (fails with account missing)
	if _, err := m.Start("ghost", ModeFull, nil); err == nil || err.Error() != "账号不存在，请重新添加" {
		t.Fatalf("expected missing account error, got %v", err)
	}
}
