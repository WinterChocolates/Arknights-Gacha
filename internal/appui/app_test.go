package appui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

type uiRoundTripFunc func(*http.Request) (*http.Response, error)

func (f uiRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func uiJSONResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

type fakeAPIHandler struct {
	onGrant       func(body string) (int, string)
	onBindingList func(q url.Values) (int, string)
	onU8Token     func(body string) (int, string)
	onRoleLogin   func(body string) (int, string)
	onCate        func(r *http.Request) (int, string)
	onHistory     func(r *http.Request) (int, string)
}

func (f *fakeAPIHandler) RoundTrip(r *http.Request) (*http.Response, error) {
	p := r.URL.Path
	switch {
	case r.Method == "GET" && r.URL.Host == "ak.hypergryph.com" && p == "/user":
		return uiJSONResp(200, "<html>ok</html>"), nil
	case r.Method == "POST" && strings.HasSuffix(p, "/user/oauth2/v2/grant"):
		b, _ := io.ReadAll(r.Body)
		if f.onGrant != nil {
			st, body := f.onGrant(string(b))
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":{"token":"APP_TOK"}}`), nil
	case r.Method == "GET" && strings.HasSuffix(p, "/binding_list"):
		if f.onBindingList != nil {
			st, body := f.onBindingList(r.URL.Query())
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":{"list":[{"bindingList":[{"uid":"10001","nickName":"测试博士","isDefault":true,"channelMasterId":"1"}]}]}}`), nil
	case r.Method == "POST" && strings.HasSuffix(p, "/u8_token_by_uid"):
		b, _ := io.ReadAll(r.Body)
		if f.onU8Token != nil {
			st, body := f.onU8Token(string(b))
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":{"token":"U8_TOK"}}`), nil
	case r.Method == "POST" && strings.HasSuffix(p, "/role/login"):
		b, _ := io.ReadAll(r.Body)
		if f.onRoleLogin != nil {
			st, body := f.onRoleLogin(string(b))
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":null}`), nil
	case r.Method == "GET" && strings.HasSuffix(p, "/gacha/cate"):
		if f.onCate != nil {
			st, body := f.onCate(r)
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":[{"id":"cat1","name":"限定寻访"}]}`), nil
	case r.Method == "GET" && strings.HasSuffix(p, "/gacha/history"):
		if f.onHistory != nil {
			st, body := f.onHistory(r)
			return uiJSONResp(st, body), nil
		}
		return uiJSONResp(200, `{"code":0,"data":{"list":[],"hasMore":false}}`), nil
	}
	return uiJSONResp(404, `{"code":404,"msg":"no route for `+r.URL.String()+`"}`), nil
}

func textOf(app *nsgotest.App, sel string) (string, bool) {
	vs := app.Query(sel)
	if len(vs) != 1 {
		return "", false
	}
	return vs[0].Text, true
}

func startTestApp(t *testing.T, deps Deps) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, NewRoot(deps), nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(1180, 820))
}

func seedAccount(t *testing.T, store *gacha.Store, uid, nick, token string, channel gacha.Channel, cats []gacha.Category, records []gacha.Record) {
	t.Helper()
	if _, err := store.UpsertAccount(uid, nick, channel, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.UpdateAccount(uid, func(a *gacha.StoredAccount) {
		if cats != nil {
			a.Categories = cats
		}
	}); err != nil {
		t.Fatal(err)
	}
	if records != nil {
		if err := store.WriteRecords(uid, records); err != nil {
			t.Fatal(err)
		}
		if _, _, err := store.UpdateAccount(uid, func(a *gacha.StoredAccount) {
			a.RecordCount = len(records)
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRootSmoke(t *testing.T) {
	deps := Deps{DataDir: t.TempDir(), DownloadsDir: t.TempDir()}
	app := startTestApp(t, deps)
	if !app.Exists("text:还没有账号") {
		t.Fatalf("expected empty no-account state on first launch:\n%s", app.Dump())
	}
	app.WaitFor("id:nav-records", time.Second)
}

// 用例 1：添加账号 → 自动首次同步 → 统计页展示
func TestUIAddAccountAutoSync(t *testing.T) {
	dataDir := t.TempDir()
	dlDir := t.TempDir()

	handler := &fakeAPIHandler{
		onBindingList: func(q url.Values) (int, string) {
			return 200, `{"code":0,"data":{"list":[{"bindingList":[{"uid":"10001","nickName":"测试博士","isDefault":true,"channelMasterId":"1"}]}]}}`
		},
		onCate: func(r *http.Request) (int, string) {
			return 200, `{"code":0,"data":[{"id":"cat1","name":"限定寻访"}]}`
		},
		onHistory: func(r *http.Request) (int, string) {
			body := `{"code":0,"data":{"list":[` +
				`{"gachaTs":1700000300000,"pos":2,"charId":"c6","charName":"维什戴尔","rarity":5,"isNew":true,"poolName":"限定池"},` +
				`{"gachaTs":1700000200000,"pos":1,"charId":"c4a","charName":"阿米娅","rarity":3,"isNew":false,"poolName":"限定池"},` +
				`{"gachaTs":1700000100000,"pos":0,"charId":"c4b","charName":"能天使","rarity":3,"isNew":false,"poolName":"限定池"}` +
				`],"hasMore":false}}`
			return 200, body
		},
	}

	app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: dlDir, Transport: handler})
	if !app.Exists("text:还没有账号") {
		t.Fatal("expected initial no-account prompt")
	}

	app.Press("id:add-account-btn")
	app.WaitFor("id:token-input", 5*time.Second)
	app.Type("id:token-input", "MY_TOKEN")
	app.Press("id:probe-token-btn")

	app.WaitFor("text:测试博士", 5*time.Second)
	app.Press("id:confirm-add-btn")

	app.WaitUntil(5*time.Second, func() bool {
		if app.Exists("id:token-input") || app.Exists("id:confirm-add-btn") {
			return false
		}
		total, ok1 := textOf(app, "id:kpi-total-pulls")
		six, ok2 := textOf(app, "id:kpi-six-count")
		return ok1 && ok2 && total == "3" && six == "1"
	})

	if got, _ := textOf(app, "id:kpi-total-pulls"); got != "3" {
		t.Fatalf("expected KPI total 3, got %q", got)
	}

	// Verify config.json on disk has flat token and recordCount.
	raw, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Accounts) != 1 {
		t.Fatalf("expected 1 account in config.json, got %d", len(cfg.Accounts))
	}
	acc := cfg.Accounts[0]
	if acc["token"] != "MY_TOKEN" || acc["recordCount"] != float64(3) {
		t.Fatalf("config.json account mismatch: token=%v recordCount=%v", acc["token"], acc["recordCount"])
	}
}

func TestUIAddAccountTokenErrors(t *testing.T) {
	dataDir := t.TempDir()
	handler := &fakeAPIHandler{
		onGrant: func(body string) (int, string) {
			return 200, `{"code":1001,"msg":"token 失效"}`
		},
	}
	app := startTestApp(t, Deps{DataDir: dataDir, DownloadsDir: t.TempDir(), Transport: handler})

	// Cancel closes an empty modal cleanly.
	app.Press("id:add-account-btn")
	app.WaitFor("id:modal-cancel-btn", 5*time.Second)
	app.Press("id:modal-cancel-btn")
	app.WaitForGone("id:modal-cancel-btn", 5*time.Second)

	// Invalid token surfaces API error + TokenHint in the modal error box without leaving the modal busy.
	app.Press("id:add-account-btn")
	app.WaitFor("id:token-input", 5*time.Second)
	app.Type("id:token-input", "EXPIRED_TOKEN")
	app.Press("id:probe-token-btn")

	app.WaitFor("id:add-account-error", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool {
		return app.Exists("id:add-account-error >> text:token 可能已失效")
	})
	if accs, _ := gacha.NewStore(dataDir).ListAccounts(); len(accs) != 0 {
		t.Fatal("no account must be written when token validation fails")
	}
}
