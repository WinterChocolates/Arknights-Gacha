package gacha

import (
	"context"
	crand "crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"strings"
	"sync"
	"time"
)

type SyncDeps struct {
	Store     *Store
	NewHTTP   func(s Settings) *HTTPClient
	Sleep     func(ctx context.Context, d time.Duration) error
	RandFloat func() float64
}

func defaultSyncHTTPClient(s Settings) *HTTPClient {
	o := DefaultHTTPOptions()
	o.MaxRetries = s.MaxRetries
	o.Timeout = time.Duration(s.RequestTimeoutMS) * time.Millisecond
	return NewHTTPClient(o)
}

var fatalAPIRe = regexp.MustCompile(`(?i)token|登录|失效|过期|绑定角色`)

func isFatal(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrAborted) {
		return true
	}
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Status == 401 || he.Status == 403 || he.Status == 0
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return fatalAPIRe.MatchString(ae.Message)
	}
	return false
}

func resolveStatus(fatalErr error, categoryResults []CategoryResult, categories []Category) Status {
	countStatus := func(s Status) int {
		n := 0
		for _, c := range categoryResults {
			if c.Status == s {
				n++
			}
		}
		return n
	}
	if fatalErr != nil {
		if countStatus(StatusSuccess) == 0 {
			return StatusFailed
		}
		return StatusPartial
	}
	if len(categories) > 0 && len(categoryResults) < len(categories) {
		return StatusPartial
	}
	failed := countStatus(StatusFailed)
	if failed == 0 {
		return StatusSuccess
	}
	if failed == len(categoryResults) {
		return StatusFailed
	}
	return StatusPartial
}

func describeResult(r Result) string {
	parts := []string{fmt.Sprintf("新增 %d 条记录", r.Added)}
	if r.Fetched > r.Added {
		parts = append(parts, fmt.Sprintf("（共请求 %d 条，其余已存在）", r.Fetched))
	}
	if len(r.FailedCategories) > 0 {
		parts = append(parts, "失败卡池："+strings.Join(r.FailedCategories, "、"))
	}
	if r.Error != "" {
		parts = append(parts, "错误："+r.Error)
	}
	return strings.Join(parts, "，")
}

func ProgressPercent(p Progress) int {
	if p.Phase == PhaseDone {
		return 100
	}
	if p.Phase == PhaseSaving {
		return 96
	}
	if p.TotalCategories == 0 {
		if p.Phase == PhaseQueued {
			return 2
		}
		return 8
	}
	perCategory := 100.0 / float64(p.TotalCategories)
	done := float64(max(p.CategoryIndex-1, 0)) * perCategory
	within := float64(min(p.Page, 8)) / 8.0
	return min(99, int(math.Round(done+perCategory*within*0.92)))
}

func SyncAccount(ctx context.Context, deps SyncDeps, account StoredAccount, mode Mode, taskID string, onProgress func(Progress)) Result {
	store := deps.Store
	startedAt := time.Now().UnixMilli()
	settings, err := store.GetSettings()
	if err != nil {
		settings = DefaultSettings
	}
	sleep := deps.Sleep
	if sleep == nil {
		sleep = defaultSleep
	}
	randFloat := deps.RandFloat
	if randFloat == nil {
		randFloat = rand.Float64
	}

	progress := Progress{
		TaskID:    taskID,
		UID:       account.UID,
		Mode:      mode,
		Phase:     PhaseQueued,
		Message:   "同步任务已创建",
		UpdatedAt: startedAt,
	}
	emit := func(patch func(*Progress)) {
		patch(&progress)
		progress.UpdatedAt = time.Now().UnixMilli()
		if onProgress != nil {
			onProgress(progress)
		}
	}

	existing, _ := store.ReadRecords(account.UID)
	knownKeys := make(map[string]bool, len(existing))
	for _, r := range existing {
		knownKeys[r.ID] = true
	}
	collected := make([]Record, 0)
	categoryResults := make([]CategoryResult, 0)
	warnings := make([]string, 0)
	var fatalErr error
	var categories []Category

	emit(func(p *Progress) {
		p.Phase = PhaseAuth
		p.Message = "正在登录鹰角账号…"
	})

	var session RoleSession
	var client *APIClient

	runAuthAndCategories := func() error {
		httpClient := defaultSyncHTTPClient(settings)
		if deps.NewHTTP != nil {
			httpClient = deps.NewHTTP(settings)
		}
		client = NewAPIClient(httpClient)

		s, err := client.OpenSession(ctx, account.Token, account.UID, account.Channel)
		if err != nil {
			return err
		}
		session = s

		emit(func(p *Progress) {
			p.Phase = PhaseCategories
			p.Message = "正在获取卡池分类…"
		})
		cats, err := client.FetchCategories(ctx, session)
		if err != nil {
			return err
		}
		categories = cats
		if len(categories) == 0 {
			return &APIError{Code: -1, Message: "官方未返回卡池分类，暂时无法同步"}
		}

		_, _, err = store.UpdateAccount(account.UID, func(a *StoredAccount) {
			if session.NickName != "" {
				a.NickName = session.NickName
			}
			a.U8Token = session.U8Token
			a.Categories = categories
		})
		return err
	}

	fatalErr = runAuthAndCategories()

	pullCategory := func(c Category, categoryIndex, totalCategories, fetchedBefore int) (CategoryResult, error) {
		pages, fetched, added := 0, 0, 0
		var cursor *Cursor
		res := CategoryResult{ID: c.ID, Name: c.Name, Status: StatusSuccess}

		fail := func(err error) (CategoryResult, error) {
			res.Status = StatusFailed
			res.Error = err.Error()
			res.Pages = pages
			res.Fetched = fetched
			res.Added = added
			if isFatal(err) {
				return res, err
			}
			return res, nil
		}

		for pages < settings.MaxPagesPerCategory {
			if ctx.Err() != nil {
				return fail(ErrAborted)
			}
			if pages > 0 {
				minMs := max(settings.DelayMinMS, 0)
				maxMs := max(settings.DelayMaxMS, minMs)
				wait := minMs + int(randFloat()*float64(max(maxMs-minMs, 1)))
				if err := sleep(ctx, time.Duration(wait)*time.Millisecond); err != nil {
					return fail(ErrAborted)
				}
			}

			page, err := client.FetchHistoryPage(ctx, session, c.ID, settings.PageSize, cursor)
			if err != nil {
				return fail(err)
			}

			pages++
			fetched += page.Raw
			res.Pages = pages
			res.Fetched = fetched

			if page.Raw == 0 {
				break
			}
			if len(page.Records) == 0 {
				return fail(&APIError{Code: -1, Message: fmt.Sprintf("第 %d 页返回 %d 条数据但无法解析，可能是官方接口字段变更", pages, page.Raw)})
			}

			hitKnown := false
			for _, r := range page.Records {
				if knownKeys[r.ID] {
					hitKnown = true
					continue
				}
				knownKeys[r.ID] = true
				collected = append(collected, r)
				added++
			}
			res.Added = added
			emit(func(p *Progress) {
				p.Phase = PhaseHistory
				p.Page = pages
				p.Fetched = fetchedBefore + fetched
				p.Added = added
				p.CategoryID = c.ID
				p.CategoryName = c.Name
				p.CategoryIndex = categoryIndex
				p.TotalCategories = totalCategories
				p.Message = fmt.Sprintf("「%s」第 %d 页，新增 %d 条", c.Name, pages, added)
			})

			last := page.Records[len(page.Records)-1]
			nextCursor := Cursor{GachaTS: last.GachaTS, Pos: last.Pos}

			if mode == ModeIncremental && hitKnown {
				break
			}
			if !page.HasMore {
				break
			}
			if cursor != nil && *cursor == nextCursor {
				warnings = append(warnings, fmt.Sprintf("「%s」游标未推进，已停止翻页", c.Name))
				break
			}
			next := nextCursor
			cursor = &next
		}

		if pages >= settings.MaxPagesPerCategory {
			warnings = append(warnings, fmt.Sprintf("「%s」达到单池翻页上限 %d 页，已停止", c.Name, settings.MaxPagesPerCategory))
		}
		res.Pages = pages
		res.Fetched = fetched
		res.Added = added
		return res, nil
	}

	if fatalErr == nil {
		for i, c := range categories {
			if ctx.Err() != nil {
				fatalErr = ErrAborted
				break
			}
			idx := i + 1
			totalCats := len(categories)
			fetchedBefore := progress.Fetched
			emit(func(p *Progress) {
				p.Phase = PhaseHistory
				p.CategoryID = c.ID
				p.CategoryName = c.Name
				p.CategoryIndex = idx
				p.TotalCategories = totalCats
				p.Page = 0
				p.Message = fmt.Sprintf("正在同步「%s」…", c.Name)
			})

			catRes, catFatal := pullCategory(c, idx, totalCats, fetchedBefore)
			categoryResults = append(categoryResults, catRes)
			if catFatal != nil {
				fatalErr = catFatal
				break
			}
		}
	}

	aborted := errors.Is(fatalErr, ErrAborted)
	status := resolveStatus(fatalErr, categoryResults, categories)

	emit(func(p *Progress) {
		if fatalErr != nil {
			p.Phase = PhaseError
			p.Message = "同步中断：" + fatalErr.Error()
		} else {
			p.Phase = PhaseSaving
			p.Message = fmt.Sprintf("正在写入本地记录（新增 %d 条）…", len(collected))
		}
	})

	added := 0
	total := len(existing)
	mergedAdded, mergedTotal, mergeErr := store.MergeRecords(account.UID, collected)
	if mergeErr != nil {
		if fatalErr == nil {
			fatalErr = mergeErr
		}
		warnings = append(warnings, "写入本地记录失败："+mergeErr.Error())
	} else {
		added = mergedAdded
		total = mergedTotal
	}

	finishedAt := time.Now().UnixMilli()
	if categoryResults == nil {
		categoryResults = []CategoryResult{}
	}
	failedNames := make([]string, 0)
	for _, cr := range categoryResults {
		if cr.Status == StatusFailed {
			failedNames = append(failedNames, cr.Name)
		}
	}
	errText := ""
	if fatalErr != nil {
		if aborted {
			errText = "同步已取消"
		} else {
			errText = fatalErr.Error()
		}
	}

	result := Result{
		TaskID:           taskID,
		UID:              account.UID,
		Mode:             mode,
		Status:           status,
		Added:            added,
		Fetched:          progress.Fetched,
		DurationMS:       finishedAt - startedAt,
		Categories:       categoryResults,
		FailedCategories: failedNames,
		Warnings:         warnings,
		Error:            errText,
		FinishedAt:       finishedAt,
	}

	_, _, _ = store.UpdateAccount(account.UID, func(a *StoredAccount) {
		if len(categories) > 0 {
			a.Categories = categories
		} else if a.Categories == nil {
			a.Categories = account.Categories
		}
		a.RecordCount = total
		a.LastSyncAt = &finishedAt
		m := mode
		st := status
		a.LastSyncMode = &m
		a.LastSyncStatus = &st
	})

	emit(func(p *Progress) {
		if fatalErr != nil {
			p.Phase = PhaseError
		} else {
			p.Phase = PhaseDone
		}
		p.Added = added
		p.Fetched = result.Fetched
		p.Message = describeResult(result)
	})

	return result
}

type Manager struct {
	mu      sync.Mutex
	store   *Store
	deps    SyncDeps
	cancels map[string]context.CancelFunc
	states  map[string]TaskState
}

func NewManager(store *Store, deps SyncDeps) *Manager {
	deps.Store = store
	if deps.NewHTTP == nil {
		deps.NewHTTP = defaultSyncHTTPClient
	}
	return &Manager{
		store:   store,
		deps:    deps,
		cancels: make(map[string]context.CancelFunc),
		states:  make(map[string]TaskState),
	}
}

func newTaskID() string {
	var b [16]byte
	if _, err := crand.Read(b[:]); err != nil {
		return fmt.Sprintf("task-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (m *Manager) Start(uid string, mode Mode, onUpdate func(TaskState)) (string, error) {
	m.mu.Lock()
	if _, exists := m.cancels[uid]; exists {
		m.mu.Unlock()
		return "", errors.New("该账号正在同步中，请稍候")
	}

	account, err := m.store.FindAccount(uid)
	if err != nil || account == nil {
		m.mu.Unlock()
		return "", errors.New("账号不存在，请重新添加")
	}

	taskID := newTaskID()
	ctx, cancel := context.WithCancel(context.Background())
	m.cancels[uid] = cancel

	msg := "已创建增量同步任务"
	if mode == ModeFull {
		msg = "已创建全量同步任务"
	}
	state := TaskState{
		Progress: Progress{
			TaskID:    taskID,
			UID:       uid,
			Mode:      mode,
			Phase:     PhaseQueued,
			Message:   msg,
			UpdatedAt: time.Now().UnixMilli(),
		},
		Running: true,
	}
	m.states[uid] = state
	m.mu.Unlock()

	if onUpdate != nil {
		onUpdate(state)
	}

	go func() {
		result := SyncAccount(ctx, m.deps, *account, mode, taskID, func(p Progress) {
			m.mu.Lock()
			st := m.states[uid]
			st.Progress = p
			st.Running = p.Phase != PhaseDone && p.Phase != PhaseError
			m.states[uid] = st
			m.mu.Unlock()
			if onUpdate != nil {
				onUpdate(st)
			}
		})

		m.mu.Lock()
		st := m.states[uid]
		resCopy := result
		st.Result = &resCopy
		st.Running = false
		st.Error = result.Error
		m.states[uid] = st
		delete(m.cancels, uid)
		m.mu.Unlock()

		if onUpdate != nil {
			onUpdate(st)
		}
	}()

	return taskID, nil
}

func (m *Manager) Cancel(uid string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cancel, ok := m.cancels[uid]
	if !ok {
		return false
	}
	cancel()
	return true
}

func (m *Manager) CancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, cancel := range m.cancels {
		cancel()
	}
}

func (m *Manager) Latest(uid string) (TaskState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[uid]
	return st, ok
}
