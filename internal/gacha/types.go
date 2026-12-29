package gacha

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type Channel string

const (
	ChannelOfficial Channel = "official"
	ChannelBilibili Channel = "bilibili"
)

type Mode string

const (
	ModeIncremental Mode = "incremental"
	ModeFull        Mode = "full"
)

type Status string

const (
	StatusSuccess Status = "success"
	StatusPartial Status = "partial"
	StatusFailed  Status = "failed"
)

type Phase string

const (
	PhaseQueued     Phase = "queued"
	PhaseAuth       Phase = "auth"
	PhaseCategories Phase = "categories"
	PhaseHistory    Phase = "history"
	PhaseSaving     Phase = "saving"
	PhaseDone       Phase = "done"
	PhaseError      Phase = "error"
)

type Record struct {
	ID         string `json:"id"`
	GachaTS    int64  `json:"gachaTs"`
	Pos        int    `json:"pos"`
	CharID     string `json:"charId"`
	CharName   string `json:"charName"`
	Rarity     int    `json:"rarity"`
	IsNew      bool   `json:"isNew"`
	PoolID     string `json:"poolId"`
	PoolName   string `json:"poolName"`
	CategoryID string `json:"categoryId"`
}

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Account struct {
	UID            string     `json:"uid"`
	NickName       string     `json:"nickName"`
	Channel        Channel    `json:"channel"`
	CreatedAt      int64      `json:"createdAt"`
	UpdatedAt      int64      `json:"updatedAt"`
	LastSyncAt     *int64     `json:"lastSyncAt"`
	LastSyncMode   *Mode      `json:"lastSyncMode"`
	LastSyncStatus *Status    `json:"lastSyncStatus"`
	RecordCount    int        `json:"recordCount"`
	Categories     []Category `json:"categories"`
}

type StoredAccount struct {
	Account
	Token   string `json:"token"`
	U8Token string `json:"u8Token,omitempty"`
}

type Settings struct {
	PageSize            int `json:"pageSize"`
	DelayMinMS          int `json:"delayMinMs"`
	DelayMaxMS          int `json:"delayMaxMs"`
	MaxRetries          int `json:"maxRetries"`
	RequestTimeoutMS    int `json:"requestTimeoutMs"`
	MaxPagesPerCategory int `json:"maxPagesPerCategory"`
}

var DefaultSettings = Settings{
	PageSize:            50,
	DelayMinMS:          400,
	DelayMaxMS:          900,
	MaxRetries:          3,
	RequestTimeoutMS:    15000,
	MaxPagesPerCategory: 400,
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// NormalizeSettings 把 struct 形式的设置按范围钳制（0 对延迟与重试次数是合法值）。
func NormalizeSettings(s Settings, _ Settings) Settings {
	delayMin := clampInt(s.DelayMinMS, 0, 10000)
	return Settings{
		PageSize:            clampInt(s.PageSize, 1, 50),
		DelayMinMS:          delayMin,
		DelayMaxMS:          clampInt(s.DelayMaxMS, delayMin, 20000),
		MaxRetries:          clampInt(s.MaxRetries, 0, 10),
		RequestTimeoutMS:    clampInt(s.RequestTimeoutMS, 1000, 120000),
		MaxPagesPerCategory: clampInt(s.MaxPagesPerCategory, 1, 5000),
	}
}

func settingNumber(m map[string]any, key string, fallback float64) float64 {
	v, ok := m[key]
	if !ok || v == nil {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return fallback
		}
		return n
	case float32:
		f := float64(n)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return fallback
		}
		return f
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fallback
		}
		return f
	case string:
		t := strings.TrimSpace(n)
		if t == "" {
			return fallback
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fallback
		}
		return f
	default:
		return fallback
	}
}

func clampTruncated(n float64, minVal, maxVal int) int {
	t := int(math.Trunc(n))
	return clampInt(t, minVal, maxVal)
}

// ParseSettings 按 TS 的 {...base, ...patch} 语义从 JSON 对象解析设置：
// 键缺失或非数值时回退 base，存在时截断取整再夹范围。
func ParseSettings(m map[string]any, base Settings) Settings {
	delayMin := clampTruncated(settingNumber(m, "delayMinMs", float64(base.DelayMinMS)), 0, 10000)
	delayMax := clampTruncated(settingNumber(m, "delayMaxMs", float64(base.DelayMaxMS)), delayMin, 20000)
	return Settings{
		PageSize:            clampTruncated(settingNumber(m, "pageSize", float64(base.PageSize)), 1, 50),
		DelayMinMS:          delayMin,
		DelayMaxMS:          delayMax,
		MaxRetries:          clampTruncated(settingNumber(m, "maxRetries", float64(base.MaxRetries)), 0, 10),
		RequestTimeoutMS:    clampTruncated(settingNumber(m, "requestTimeoutMs", float64(base.RequestTimeoutMS)), 1000, 120000),
		MaxPagesPerCategory: clampTruncated(settingNumber(m, "maxPagesPerCategory", float64(base.MaxPagesPerCategory)), 1, 5000),
	}
}

func (s *Settings) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*s = ParseSettings(m, DefaultSettings)
	return nil
}

type ConfigFile struct {
	Version  int             `json:"version"`
	Settings Settings        `json:"settings"`
	Accounts []StoredAccount `json:"accounts"`
}

type RecordsFile struct {
	Version   int      `json:"version"`
	UID       string   `json:"uid"`
	UpdatedAt int64    `json:"updatedAt"`
	Records   []Record `json:"records"`
}

type BindingOption struct {
	UID       string
	NickName  string
	Channel   Channel
	IsDefault bool
}

type RoleSession struct {
	UID      string
	NickName string
	Channel  Channel
	Token    string
	U8Token  string
}

type Cursor struct {
	GachaTS int64
	Pos     int
}

type HistoryPage struct {
	Records []Record
	HasMore bool
	Raw     int
}

type RecordsQuery struct {
	CategoryID string
	Rarity     int
	Search     string
}

type RecordsPage struct {
	Items    []Record
	Total    int
	Page     int
	PageSize int
}

type RarityBucket struct {
	Rarity int
	Count  int
	Ratio  float64
}

type PoolStats struct {
	PoolID       string
	PoolName     string
	CategoryID   string
	Count        int
	FirstTS      int64
	LastTS       int64
	RarityCounts map[int]int
}

type SixStarEntry struct {
	Record            Record
	PullsSinceLastSix int
}

type Stats struct {
	TotalPulls             int
	RarityBuckets          []RarityBucket
	SixStars               []SixStarEntry
	SixStarCount           int
	AveragePullsPerSixStar *float64
	AverageSixStarGap      *float64
	PullsSinceLastSixStar  int
	NewCharCount           int
	PoolCount              int
	Pools                  []PoolStats
	FirstTS                *int64
	LastTS                 *int64
	CategoryID             string
}

type Progress struct {
	TaskID          string
	UID             string
	Mode            Mode
	Phase           Phase
	CategoryID      string
	CategoryName    string
	CategoryIndex   int
	TotalCategories int
	Page            int
	Fetched         int
	Added           int
	Message         string
	UpdatedAt       int64
}

type CategoryResult struct {
	ID      string
	Name    string
	Pages   int
	Fetched int
	Added   int
	Status  Status
	Error   string
}

type Result struct {
	TaskID           string
	UID              string
	Mode             Mode
	Status           Status
	Added            int
	Fetched          int
	DurationMS       int64
	Categories       []CategoryResult
	FailedCategories []string
	Warnings         []string
	Error            string
	FinishedAt       int64
}

type TaskState struct {
	Progress Progress
	Result   *Result
	Running  bool
	Error    string
}
