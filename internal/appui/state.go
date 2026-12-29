// Package appui implements the NSGo desktop interface for Arknights Gacha.
package appui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/WinterChocolates/Arknights-Gacha/internal/gacha"
	"github.com/WinterChocolates/Arknights-Gacha/locales"
)

// Deps injects filesystem and HTTP seams so tests never touch real user data or the network.
type Deps struct {
	DataDir      string
	DownloadsDir string
	Transport    http.RoundTripper
}

func DefaultDeps() Deps { return Deps{} }

// Root builds the main screen with default dependencies.
func Root(cx *core.Scope) core.Node { return NewRoot(DefaultDeps())(cx) }

type App struct {
	cx           *core.Scope
	deps         Deps
	store        *gacha.Store
	syncMgr      *gacha.Manager
	toaster      *ui.Toaster
	dataDir      string
	downloadsDir string
	transport    http.RoundTripper

	mu          sync.Mutex
	probeCancel context.CancelFunc
	addCancel   context.CancelFunc
	searchStop  func() bool

	page           *core.Signal[string]
	accounts       *core.Signal[[]gacha.Account]
	settings       *core.Signal[gacha.Settings]
	currentUID     *core.Signal[string]
	stats          *core.Signal[*gacha.Stats]
	records        *core.Signal[gacha.RecordsPage]
	filterCategory *core.Signal[string]
	filterRarity   *core.Signal[int]
	filterSearch   *core.Signal[string]
	pageNum        *core.Signal[int]

	progress *core.Signal[*gacha.Progress]
	result   *core.Signal[*gacha.Result]
	running  *core.Signal[bool]
	syncErr  *core.Signal[string]

	addOpen       *core.Signal[bool]
	pageLoadErr   *core.Signal[string]
	confirmingUID *core.Signal[string]
	exporting     *core.Signal[string]

	formPageSize   *core.Signal[string]
	formDelayMin   *core.Signal[string]
	formDelayMax   *core.Signal[string]
	formMaxRetries *core.Signal[string]
	formTimeout    *core.Signal[string]
	formMaxPages   *core.Signal[string]

	modalToken       *core.Signal[string]
	modalStage       *core.Signal[string]
	modalBindings    *core.Signal[[]gacha.BindingOption]
	modalSelectedUID *core.Signal[string]
	modalBusy        *core.Signal[bool]
	modalErr         *core.Signal[string]
}

func alwaysNew[T any](a, b T) bool { return false }

// NewRoot builds a root component using the supplied dependencies.
func NewRoot(deps Deps) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		a := &App{
			cx:        cx,
			deps:      deps,
			transport: deps.Transport,
		}

		a.page = core.NewSignal(cx, "stats")
		a.accounts = core.NewSignalFunc(cx, []gacha.Account{}, alwaysNew[[]gacha.Account])
		a.settings = core.NewSignal(cx, gacha.DefaultSettings)
		a.currentUID = core.NewSignal(cx, "")
		a.stats = core.NewSignal[*gacha.Stats](cx, nil)
		a.records = core.NewSignalFunc(cx, gacha.RecordsPage{Items: []gacha.Record{}, Page: 1, PageSize: gacha.PageSize}, alwaysNew[gacha.RecordsPage])
		a.filterCategory = core.NewSignal(cx, "")
		a.filterRarity = core.NewSignal(cx, 0)
		a.filterSearch = core.NewSignal(cx, "")
		a.pageNum = core.NewSignal(cx, 1)

		a.progress = core.NewSignal[*gacha.Progress](cx, nil)
		a.result = core.NewSignal[*gacha.Result](cx, nil)
		a.running = core.NewSignal(cx, false)
		a.syncErr = core.NewSignal(cx, "")

		a.addOpen = core.NewSignal(cx, false)
		a.pageLoadErr = core.NewSignal(cx, "")
		a.confirmingUID = core.NewSignal(cx, "")
		a.exporting = core.NewSignal(cx, "")

		a.formPageSize = core.NewSignal(cx, "50")
		a.formDelayMin = core.NewSignal(cx, "400")
		a.formDelayMax = core.NewSignal(cx, "900")
		a.formMaxRetries = core.NewSignal(cx, "3")
		a.formTimeout = core.NewSignal(cx, "15000")
		a.formMaxPages = core.NewSignal(cx, "400")

		a.modalToken = core.NewSignal(cx, "")
		a.modalStage = core.NewSignal(cx, "token")
		a.modalBindings = core.NewSignalFunc(cx, []gacha.BindingOption{}, alwaysNew[[]gacha.BindingOption])
		a.modalSelectedUID = core.NewSignal(cx, "")
		a.modalBusy = core.NewSignal(cx, false)
		a.modalErr = core.NewSignal(cx, "")

		desktop.SetTitle(cx, locales.WindowTitle(cx))
		a.toaster = ui.NewToaster(cx)

		storeDir := deps.DataDir
		if storeDir == "" {
			exe, err := os.Executable()
			if err != nil {
				exe = ""
			}
			wd, err := os.Getwd()
			if err != nil {
				wd = cx.DataDir()
			}
			fallback := cx.DataDir()
			if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
				fallback = filepath.Join(cacheDir, "com.winterchocolates.arknightsgacha")
			}
			resolved, err := gacha.ResolveDataDir(gacha.DataDirEnv{
				Executable: exe,
				WorkDir:    wd,
				IsDev:      os.Getenv("NSGO_DEV_SERVER") != "",
				Fallback:   fallback,
			})
			if err != nil {
				storeDir = cx.DataDir()
			} else {
				storeDir = resolved
			}
		}
		a.store = gacha.NewStore(storeDir)
		a.dataDir = a.store.Dir()

		downloadsDir := deps.DownloadsDir
		if downloadsDir == "" {
			if d, err := desktop.UserDir(cx, desktop.DownloadsDir); err == nil && d != "" {
				downloadsDir = d
			} else if home, err := os.UserHomeDir(); err == nil {
				downloadsDir = home
			}
		}
		a.downloadsDir = downloadsDir
		a.store.SetExportDir(downloadsDir)

		a.syncMgr = gacha.NewManager(a.store, gacha.SyncDeps{NewHTTP: a.newHTTP})

		a.RefreshAccounts()
		a.setFormFromSettings(a.settings.GetUntracked())
		a.RefreshStats()
		a.RefreshRecords(1)
		a.RefreshSyncState()

		cx.Cleanup(func() {
			if a.searchStop != nil {
				a.searchStop()
			}
			a.mu.Lock()
			if a.probeCancel != nil {
				a.probeCancel()
				a.probeCancel = nil
			}
			if a.addCancel != nil {
				a.addCancel()
				a.addCancel = nil
			}
			a.mu.Unlock()
			a.syncMgr.CancelAll()
		})

		return a.shellView()
	}
}

func (a *App) newHTTP(s gacha.Settings) *gacha.HTTPClient {
	o := gacha.DefaultHTTPOptions()
	o.MaxRetries = s.MaxRetries
	o.Timeout = time.Duration(s.RequestTimeoutMS) * time.Millisecond
	o.Transport = a.transport
	return gacha.NewHTTPClient(o)
}

func (a *App) newAPIClient() *gacha.APIClient {
	s, err := a.store.GetSettings()
	if err != nil {
		s = gacha.DefaultSettings
	}
	return gacha.NewAPIClient(a.newHTTP(s))
}

func (a *App) setFormFromSettings(s gacha.Settings) {
	a.formPageSize.Set(strconv.Itoa(s.PageSize))
	a.formDelayMin.Set(strconv.Itoa(s.DelayMinMS))
	a.formDelayMax.Set(strconv.Itoa(s.DelayMaxMS))
	a.formMaxRetries.Set(strconv.Itoa(s.MaxRetries))
	a.formTimeout.Set(strconv.Itoa(s.RequestTimeoutMS))
	a.formMaxPages.Set(strconv.Itoa(s.MaxPagesPerCategory))
}

func (a *App) RefreshAccounts() {
	list, err := a.store.ListAccounts()
	if err != nil {
		a.pageLoadErr.Set(err.Error())
		return
	}
	a.pageLoadErr.Set("")
	pub := make([]gacha.Account, 0, len(list))
	cur := a.currentUID.GetUntracked()
	found := false
	for _, sa := range list {
		pub = append(pub, sa.Account)
		if sa.UID == cur {
			found = true
		}
	}
	a.accounts.Set(pub)
	if s, err := a.store.GetSettings(); err == nil {
		a.settings.Set(s)
	}
	if len(pub) == 0 {
		a.currentUID.Set("")
	} else if !found {
		a.currentUID.Set(pub[0].UID)
	}
}

func (a *App) currentAccount() *gacha.Account {
	uid := a.currentUID.Get()
	for _, acc := range a.accounts.Get() {
		if acc.UID == uid {
			cp := acc
			return &cp
		}
	}
	return nil
}

func (a *App) RefreshSyncState() {
	uid := a.currentUID.GetUntracked()
	if uid != "" {
		if st, ok := a.syncMgr.Latest(uid); ok {
			p := st.Progress
			a.progress.Set(&p)
			a.result.Set(st.Result)
			a.running.Set(st.Running)
			a.syncErr.Set(st.Error)
			return
		}
	}
	a.progress.Set(nil)
	a.result.Set(nil)
	a.running.Set(false)
	a.syncErr.Set("")
}

func (a *App) RefreshStats() {
	uid := a.currentUID.GetUntracked()
	if uid == "" {
		a.stats.Set(nil)
		return
	}
	all, err := a.store.ReadRecords(uid)
	if err != nil {
		a.stats.Set(nil)
		return
	}
	s := gacha.ComputeStats(all, a.filterCategory.GetUntracked())
	a.stats.Set(&s)
}

func (a *App) RefreshRecords(pageNum int) {
	uid := a.currentUID.GetUntracked()
	if uid == "" {
		a.records.Set(gacha.RecordsPage{Items: []gacha.Record{}, Total: 0, Page: 1, PageSize: gacha.PageSize})
		a.pageNum.Set(1)
		return
	}
	all, err := a.store.ReadRecords(uid)
	if err != nil {
		a.pageLoadErr.Set(err.Error())
		return
	}
	q := gacha.RecordsQuery{
		CategoryID: a.filterCategory.GetUntracked(),
		Rarity:     a.filterRarity.GetUntracked(),
		Search:     a.filterSearch.GetUntracked(),
	}
	filtered := gacha.FilterRecords(all, q)
	total := len(filtered)
	ps := gacha.PageSize
	lastPage := max(1, (total+ps-1)/ps)
	p := min(max(pageNum, 1), lastPage)
	start := (p - 1) * ps
	end := min(start+ps, total)
	items := make([]gacha.Record, end-start)
	copy(items, filtered[start:end])
	a.records.Set(gacha.RecordsPage{Items: items, Total: total, Page: p, PageSize: ps})
	a.pageNum.Set(p)
}

func (a *App) SelectAccount(uid string) {
	if uid == "" || uid == a.currentUID.GetUntracked() {
		return
	}
	a.currentUID.Set(uid)
	a.stats.Set(nil)
	a.records.Set(gacha.RecordsPage{Items: []gacha.Record{}, Page: 1, PageSize: gacha.PageSize})
	a.RefreshSyncState()
	a.RefreshStats()
	a.RefreshRecords(1)
}

func (a *App) SetFilterCategory(id string) {
	changed := id != a.filterCategory.GetUntracked()
	a.filterCategory.Set(id)
	if changed {
		a.RefreshStats()
	}
	a.RefreshRecords(1)
}

func (a *App) SetFilterRarity(r int) {
	a.filterRarity.Set(r)
	a.RefreshRecords(1)
}

func (a *App) QueueSearch(text string) {
	a.filterSearch.Set(text)
	if a.searchStop != nil {
		a.searchStop()
	}
	a.cx.Run(func() {
		a.searchStop = a.cx.AfterFunc(320*time.Millisecond, func() {
			a.RefreshRecords(1)
		})
	})
}

func (a *App) GoPage(n int) {
	rp := a.records.GetUntracked()
	totalPages := max(1, (rp.Total+gacha.PageSize-1)/gacha.PageSize)
	if n < 1 || n > totalPages {
		return
	}
	a.RefreshRecords(n)
}

func (a *App) StartSync(mode gacha.Mode) {
	uid := a.currentUID.GetUntracked()
	if uid == "" || a.running.GetUntracked() {
		return
	}
	a.syncErr.Set("")
	a.result.Set(nil)
	a.running.Set(true)

	finished := false
	_, err := a.syncMgr.Start(uid, mode, func(state gacha.TaskState) {
		a.cx.Post(func() {
			isCurrent := state.Progress.UID == a.currentUID.GetUntracked()
			if isCurrent {
				p := state.Progress
				a.progress.Set(&p)
				a.result.Set(state.Result)
				a.running.Set(state.Running)
				a.syncErr.Set(state.Error)
			}
			if !state.Running && state.Result != nil && !finished {
				finished = true
				a.RefreshAccounts()
				a.RefreshStats()
				a.RefreshRecords(1)
			}
		})
	})
	if err != nil {
		a.running.Set(false)
		a.syncErr.Set(err.Error())
		a.toaster.Show(ui.ToastContent{Type: ui.ToastError, Title: locales.SyncStartFailed(a.cx), Description: err.Error()})
		return
	}
	title := locales.SyncStartedIncremental(a.cx)
	if mode == gacha.ModeFull {
		title = locales.SyncStartedFull(a.cx)
	}
	a.toaster.Show(ui.ToastContent{Type: ui.ToastInfo, Title: title})
}

func (a *App) CancelSync() {
	uid := a.currentUID.GetUntracked()
	if uid == "" {
		return
	}
	if !a.syncMgr.Cancel(uid) {
		a.running.Set(false)
	}
}

func (a *App) SaveSettingsFromForm() {
	parseOr := func(s string, fallback int) int {
		v, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return fallback
		}
		return v
	}
	candidate := gacha.Settings{
		PageSize:            parseOr(a.formPageSize.GetUntracked(), 50),
		DelayMinMS:          parseOr(a.formDelayMin.GetUntracked(), 400),
		DelayMaxMS:          parseOr(a.formDelayMax.GetUntracked(), 900),
		MaxRetries:          parseOr(a.formMaxRetries.GetUntracked(), 3),
		RequestTimeoutMS:    parseOr(a.formTimeout.GetUntracked(), 15000),
		MaxPagesPerCategory: parseOr(a.formMaxPages.GetUntracked(), 400),
	}
	saved, err := a.store.SaveSettings(candidate)
	if err != nil {
		a.toaster.Show(ui.ToastContent{Type: ui.ToastError, Title: locales.SettingsSaveFailed(a.cx), Description: err.Error()})
		return
	}
	a.settings.Set(saved)
	a.setFormFromSettings(saved)
	a.toaster.Show(ui.ToastContent{Type: ui.ToastSuccess, Title: locales.SettingsSaved(a.cx)})
}

func (a *App) RemoveAccount(uid string) {
	_, err := a.store.DeleteAccount(uid)
	if a.currentUID.GetUntracked() == uid {
		a.currentUID.Set("")
		a.stats.Set(nil)
		a.records.Set(gacha.RecordsPage{Items: []gacha.Record{}, Page: 1, PageSize: gacha.PageSize})
		a.progress.Set(nil)
		a.result.Set(nil)
		a.running.Set(false)
		a.syncErr.Set("")
	}
	a.RefreshAccounts()
	if a.currentUID.GetUntracked() != "" {
		a.RefreshStats()
		a.RefreshRecords(1)
		a.RefreshSyncState()
	}
	if err != nil {
		a.toaster.Show(ui.ToastContent{Type: ui.ToastError, Title: locales.AccountDeleteFailed(a.cx), Description: err.Error()})
		return
	}
	a.toaster.Show(ui.ToastContent{Type: ui.ToastSuccess, Title: locales.AccountDeleted(a.cx)})
}

func (a *App) Export(kind string) {
	uid := a.currentUID.GetUntracked()
	if uid == "" || a.exporting.GetUntracked() != "" {
		return
	}
	a.exporting.Set(kind)

	go func() {
		all, err := a.store.ReadRecords(uid)
		var contents, fileName, path string
		if err == nil {
			if kind == "csv" {
				contents = gacha.ToCSV(all)
				stamp := time.Now().UTC().Format("2006-01-02-15-04-05")
				fileName = fmt.Sprintf("arknights-gacha-%s-%s.csv", uid, stamp)
			} else {
				settings, serr := a.store.GetSettings()
				if serr != nil {
					settings = gacha.DefaultSettings
				}
				contents, err = gacha.ToRawJSON(uid, all, settings, time.Now())
				fileName = fmt.Sprintf("arknights-gacha-%s.json", uid)
			}
		}
		if err == nil {
			path, err = a.store.ExportFile(fileName, contents)
		}

		a.cx.Post(func() {
			a.exporting.Set("")
			if err != nil {
				a.toaster.Show(ui.ToastContent{Type: ui.ToastError, Title: locales.ExportFailedTitle(a.cx), Description: err.Error()})
				return
			}
			a.toaster.Show(ui.ToastContent{Type: ui.ToastSuccess, Title: locales.ExportDoneTitle(a.cx), Description: path})
		})
	}()
}

// categoryOptions is shared by the stats and records category dropdowns.
func (a *App) categoryOptions() []ui.Option[string] {
	opts := []ui.Option[string]{{Value: "", Label: locales.FilterAllPools(a.cx)}}
	if acc := a.currentAccount(); acc != nil {
		for _, c := range acc.Categories {
			opts = append(opts, ui.Option[string]{Value: c.ID, Label: c.Name})
		}
	}
	return opts
}

var errNoBinding = errors.New("未找到可绑定的角色")
