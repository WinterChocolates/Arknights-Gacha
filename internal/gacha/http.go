package gacha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/systemproxy"
)

const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

var ErrAborted = errors.New("请求已取消")

type HTTPError struct {
	Status        int
	Body          string
	RetryAfter    time.Duration
	HasRetryAfter bool
	Msg           string
}

func (e *HTTPError) Error() string { return e.Msg }

type HTTPOptions struct {
	Transport      http.RoundTripper
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	Sleep          func(ctx context.Context, d time.Duration) error
	RandFloat      func() float64
	Now            func() time.Time
}

func DefaultHTTPOptions() HTTPOptions {
	return HTTPOptions{
		Timeout:        15 * time.Second,
		MaxRetries:     3,
		RetryBaseDelay: 400 * time.Millisecond,
	}
}

type HTTPClient struct {
	client         *http.Client
	timeout        time.Duration
	maxRetries     int
	retryBaseDelay time.Duration
	sleep          func(ctx context.Context, d time.Duration) error
	randFloat      func() float64
	now            func() time.Time
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func NewHTTPClient(opts HTTPOptions) *HTTPClient {
	tr := opts.Transport
	if tr == nil {
		cloned := http.DefaultTransport.(*http.Transport).Clone()
		cloned.Proxy = systemproxy.ForRequest
		tr = cloned
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Transport: tr, Jar: jar}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	baseDelay := opts.RetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = 400 * time.Millisecond
	}
	maxRetries := opts.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = defaultSleep
	}
	randFloat := opts.RandFloat
	if randFloat == nil {
		randFloat = rand.Float64
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &HTTPClient{
		client:         client,
		timeout:        timeout,
		maxRetries:     maxRetries,
		retryBaseDelay: baseDelay,
		sleep:          sleep,
		randFloat:      randFloat,
		now:            nowFn,
	}
}

func shouldRetryStatus(status int) bool {
	return status == 0 || status == 408 || status == 425 || status == 429 || status >= 500
}

func parseRetryAfter(raw string, now time.Time) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	var d time.Duration
	if sec, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(sec) && !math.IsInf(sec, 0) {
		if sec <= 0 {
			return 0, true
		}
		if sec >= 10 {
			return 10 * time.Second, true
		}
		d = time.Duration(sec * float64(time.Second))
	} else if t, err := http.ParseTime(raw); err == nil {
		d = t.Sub(now)
	} else {
		return 0, false
	}
	if d < 0 {
		d = 0
	}
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return d, true
}

var wsRegexp = regexp.MustCompile(`\s+`)

func truncateText(text string, max int) string {
	trimmed := strings.TrimSpace(wsRegexp.ReplaceAllString(text, " "))
	runes := []rune(trimmed)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return string(runes)
}

func (h *HTTPClient) doAttempt(ctx context.Context, method, rawURL string, headers map[string]string, body []byte, timeout time.Duration) (int, string, error) {
	if ctx.Err() != nil {
		return 0, "", ErrAborted
	}
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(attemptCtx, method, rawURL, reader)
	if err != nil {
		return 0, "", &HTTPError{Status: 0, Msg: "网络请求失败：" + err.Error()}
	}
	req.Header.Set("user-agent", DefaultUserAgent)
	req.Header.Set("accept", "application/json, text/plain, */*")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, "", ErrAborted
		}
		return 0, "", &HTTPError{Status: 0, Msg: "网络请求失败：" + err.Error()}
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return 0, "", ErrAborted
		}
		return resp.StatusCode, "", &HTTPError{Status: 0, Msg: "读取响应失败：" + err.Error()}
	}
	bodyText := string(b)
	status := resp.StatusCode

	if status < 200 || status >= 300 {
		msg := fmt.Sprintf("请求失败（HTTP %d）", status)
		if bodyText != "" {
			msg += "：" + truncateText(bodyText, 200)
		}
		he := &HTTPError{Status: status, Body: bodyText, Msg: msg}
		if shouldRetryStatus(status) {
			if d, ok := parseRetryAfter(resp.Header.Get("Retry-After"), h.now()); ok {
				he.RetryAfter = d
				he.HasRetryAfter = true
			}
		}
		return status, bodyText, he
	}
	return status, bodyText, nil
}

func withRetry[T any](ctx context.Context, h *HTTPClient, run func() (T, error)) (T, error) {
	var zero T
	attempts := h.maxRetries + 1
	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		if ctx.Err() != nil {
			return zero, ErrAborted
		}
		res, err := run()
		if err == nil {
			return res, nil
		}
		lastErr = err
		if ctx.Err() != nil || errors.Is(err, ErrAborted) {
			return zero, ErrAborted
		}

		retryable := true
		var he *HTTPError
		isHTTP := errors.As(err, &he)
		if isHTTP {
			retryable = shouldRetryStatus(he.Status)
		}
		if !retryable || attempt == attempts {
			break
		}

		var wait time.Duration
		if isHTTP && he.HasRetryAfter {
			wait = he.RetryAfter
		} else {
			shift := min(attempt-1, 20)
			backoff := h.retryBaseDelay * time.Duration(1<<shift)
			jitter := time.Duration(math.Floor(h.randFloat()*200)) * time.Millisecond
			wait = backoff + jitter
			if wait > 8000*time.Millisecond {
				wait = 8000 * time.Millisecond
			}
		}
		if err := h.sleep(ctx, wait); err != nil {
			return zero, ErrAborted
		}
	}
	return zero, lastErr
}

func (h *HTTPClient) Request(ctx context.Context, method, rawURL string, headers map[string]string, body []byte, timeout time.Duration) (int, string, error) {
	if timeout <= 0 {
		timeout = h.timeout
	}
	type result struct {
		status int
		body   string
	}
	r, err := withRetry(ctx, h, func() (result, error) {
		st, bodyText, err := h.doAttempt(ctx, method, rawURL, headers, body, timeout)
		if err != nil {
			return result{}, err
		}
		return result{status: st, body: bodyText}, nil
	})
	if err != nil {
		return 0, "", err
	}
	return r.status, r.body, nil
}

func parseJSONObject(status int, bodyText string) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(bodyText), &m); err != nil {
		return nil, &HTTPError{Status: 0, Body: bodyText, Msg: fmt.Sprintf("响应不是合法的 JSON（HTTP %d）", status)}
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func (h *HTTPClient) GetJSON(ctx context.Context, rawURL string, headers map[string]string) (map[string]any, error) {
	return withRetry(ctx, h, func() (map[string]any, error) {
		st, bodyText, err := h.doAttempt(ctx, http.MethodGet, rawURL, headers, nil, h.timeout)
		if err != nil {
			return nil, err
		}
		return parseJSONObject(st, bodyText)
	})
}

func (h *HTTPClient) PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string) (map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	merged := map[string]string{"content-type": "application/json"}
	for k, v := range headers {
		merged[k] = v
	}
	return withRetry(ctx, h, func() (map[string]any, error) {
		st, bodyText, err := h.doAttempt(ctx, http.MethodPost, rawURL, merged, body, h.timeout)
		if err != nil {
			return nil, err
		}
		return parseJSONObject(st, bodyText)
	})
}
