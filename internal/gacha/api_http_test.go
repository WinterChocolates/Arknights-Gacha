package gacha

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string, hdr map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range hdr {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestHTTPRetryAndBackoff(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	var waits []time.Duration

	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		c := calls
		mu.Unlock()
		if c < 3 {
			return jsonResp(500, "server error", nil), nil
		}
		return jsonResp(200, `{"ok":true}`, nil), nil
	})
	opts := DefaultHTTPOptions()
	opts.Transport = tr
	opts.RandFloat = func() float64 { return 0.5 }
	opts.Sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		return nil
	}
	h := NewHTTPClient(opts)
	res, err := h.GetJSON(context.Background(), "https://example.com/api", nil)
	if err != nil || res["ok"] != true {
		t.Fatalf("expected success after retries, got %v %v", res, err)
	}
	mu.Lock()
	if calls != 3 || len(waits) != 2 {
		t.Fatalf("expected 3 calls and 2 waits, got calls=%d waits=%v", calls, waits)
	}
	for _, w := range waits {
		if w > 8*time.Second {
			t.Fatalf("wait %v exceeds 8s cap", w)
		}
	}
	mu.Unlock()

	// 400 -> no retry
	calls = 0
	tr400 := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return jsonResp(400, "bad request", nil), nil
	})
	opts.Transport = tr400
	h = NewHTTPClient(opts)
	_, err = h.GetJSON(context.Background(), "https://example.com/api", nil)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 400 || calls != 1 {
		t.Fatalf("expected single 400 failure, got err=%v calls=%d", err, calls)
	}

	// 429 Retry-After: 2 -> 2s; Retry-After: 99 -> 10s
	waits = nil
	calls = 0
	tr429 := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return jsonResp(429, "rate", map[string]string{"Retry-After": "2"}), nil
		}
		if calls == 2 {
			return jsonResp(429, "rate", map[string]string{"Retry-After": "99"}), nil
		}
		return jsonResp(200, `{}`, nil), nil
	})
	opts.Transport = tr429
	h = NewHTTPClient(opts)
	if _, err := h.GetJSON(context.Background(), "https://example.com/api", nil); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 2 || waits[0] != 2*time.Second || waits[1] != 10*time.Second {
		t.Fatalf("expected Retry-After waits [2s 10s], got %v", waits)
	}

	// Non-JSON HTML page treated as retryable Status==0
	calls = 0
	trHTML := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return jsonResp(200, "<html>风控</html>", nil), nil
	})
	opts.MaxRetries = 1
	opts.Transport = trHTML
	h = NewHTTPClient(opts)
	_, err = h.GetJSON(context.Background(), "https://example.com/api", nil)
	if !errors.As(err, &he) || he.Status != 0 || calls != 2 || !strings.Contains(err.Error(), "响应不是合法的 JSON") {
		t.Fatalf("expected retryable JSON error, got err=%v calls=%d", err, calls)
	}
}

func TestHTTPCancellation(t *testing.T) {
	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	opts := DefaultHTTPOptions()
	opts.Transport = tr
	h := NewHTTPClient(opts)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	_, _, err := h.Request(ctx, "GET", "https://example.com/slow", nil, nil, 0)
	if !errors.Is(err, ErrAborted) {
		t.Fatalf("expected ErrAborted, got %v", err)
	}
}

func TestAPIClientFullChain(t *testing.T) {
	var historyQueries []url.Values
	var grantAppCodeChecked bool

	tr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		path := r.URL.Path
		switch {
		case r.Method == "GET" && r.URL.Host == "ak.hypergryph.com" && path == "/user":
			return jsonResp(200, "<html>ok</html>", map[string]string{"Set-Cookie": "session=abc; Path=/"}), nil
		case r.Method == "POST" && path == "/user/oauth2/v2/grant":
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), `"appCode":"`+AppCode+`"`) {
				grantAppCodeChecked = true
			}
			return jsonResp(200, `{"code":0,"data":{"token":"APP_TOKEN"}}`, nil), nil
		case r.Method == "GET" && strings.HasSuffix(path, "/binding_list"):
			// binding_list key, official default + bilibili channelMasterId 2
			body := `{"code":0,"data":{"list":[{"binding_list":[{"uid":"10001","nickName":"官服博士","isDefault":true,"channelMasterId":"1"},{"uid":"10002","nickName":"B服博士","isDefault":false,"channelMasterId":"2"}]}]}}`
			return jsonResp(200, body, nil), nil
		case r.Method == "POST" && strings.HasSuffix(path, "/u8_token_by_uid"):
			return jsonResp(200, `{"code":0,"data":{"token":"U8_TOKEN_XYZ"}}`, nil), nil
		case r.Method == "POST" && strings.HasSuffix(path, "/role/login"):
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"token":"U8_TOKEN_XYZ"`) {
				return jsonResp(200, `{"code":401,"msg":"bad token"}`, nil), nil
			}
			return jsonResp(200, `{"code":0,"data":null}`, nil), nil
		case r.Method == "GET" && strings.HasSuffix(path, "/gacha/cate"):
			if r.Header.Get("X-Role-Token") != "U8_TOKEN_XYZ" {
				return jsonResp(200, `{"code":1001,"msg":"token invalid"}`, nil), nil
			}
			body := `{"code":0,"data":{"list":[{"cateId":"cat1","cateName":"限定寻访"},{"id":"cat1","name":"重复"},{"poolType":"cat2"}]}}`
			return jsonResp(200, body, nil), nil
		case r.Method == "GET" && strings.HasSuffix(path, "/gacha/history"):
			q := r.URL.Query()
			historyQueries = append(historyQueries, q)
			if q.Get("gachaTs") == "" {
				return jsonResp(200, `{"code":0,"data":{"list":[{"gachaTs":1700000000,"pos":1,"charId":"c1","charName":"能天使","rarity":5}],"hasMore":true}}`, nil), nil
			}
			return jsonResp(200, `{"code":0,"data":{"list":[{"gachaTs":1699999999,"pos":2,"charId":"c2","charName":"阿米娅","rarity":0}]}}`, nil), nil
		default:
			return nil, fmt.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	})

	opts := DefaultHTTPOptions()
	opts.MaxRetries = 0
	opts.Transport = tr
	client := NewAPIClient(NewHTTPClient(opts))
	ctx := context.Background()

	bindings, err := client.ListBindings(ctx, "  MY_TOKEN  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 2 || bindings[0].UID != "10001" || bindings[0].NickName != "官服博士" ||
		bindings[0].Channel != ChannelOfficial || !bindings[0].IsDefault ||
		bindings[1].UID != "10002" || bindings[1].Channel != ChannelBilibili {
		t.Fatalf("unexpected bindings: %+v", bindings)
	}

	session, err := client.OpenSession(ctx, "MY_TOKEN", "10002", "")
	if err != nil {
		t.Fatal(err)
	}
	if session.UID != "10002" || session.NickName != "B服博士" || session.Channel != ChannelBilibili ||
		session.U8Token != "U8_TOKEN_XYZ" || session.Token != "MY_TOKEN" {
		t.Fatalf("unexpected session: %+v", session)
	}

	cats, err := client.FetchCategories(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].ID != "cat1" || cats[0].Name != "限定寻访" || cats[1].ID != "cat2" || cats[1].Name != "cat2" {
		t.Fatalf("unexpected categories: %+v", cats)
	}

	p1, err := client.FetchHistoryPage(ctx, session, "cat1", 50, nil)
	if err != nil || len(p1.Records) != 1 || p1.Raw != 1 || !p1.HasMore || p1.Records[0].Rarity != 6 {
		t.Fatalf("unexpected page1: %+v err=%v", p1, err)
	}
	p2, err := client.FetchHistoryPage(ctx, session, "cat1", 50, &Cursor{GachaTS: p1.Records[0].GachaTS, Pos: p1.Records[0].Pos})
	if err != nil || len(p2.Records) != 1 || p2.Records[0].Rarity != 1 || p2.HasMore {
		t.Fatalf("unexpected page2: %+v err=%v", p2, err)
	}
	if len(historyQueries) != 2 || historyQueries[0].Get("gachaTs") != "" ||
		historyQueries[1].Get("gachaTs") != "1700000000000" || historyQueries[1].Get("pos") != "1" ||
		historyQueries[1].Get("category") != "cat1" || historyQueries[1].Get("uid") != "10002" {
		t.Fatalf("unexpected cursor query params: %+v", historyQueries)
	}
	if !grantAppCodeChecked {
		t.Fatal("grant request missing appCode be36d44aa36bfb5b")
	}

	// code 1001 -> TokenHint appended
	trAuthErr := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(200, `{"code":1001,"msg":"invalid token"}`, nil), nil
	})
	optsAuth := DefaultHTTPOptions()
	optsAuth.MaxRetries = 0
	optsAuth.Transport = trAuthErr
	apiAuth := NewAPIClient(NewHTTPClient(optsAuth))
	_, err = apiAuth.FetchCategories(ctx, session)
	if err == nil || !strings.Contains(err.Error(), TokenHint) || !strings.Contains(err.Error(), "[1001]") {
		t.Fatalf("expected token hint error, got %v", err)
	}
}
