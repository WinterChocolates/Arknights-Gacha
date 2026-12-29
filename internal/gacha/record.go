package gacha

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	RarityOffset = 1
	MaxRarity    = 6
	PageSize     = 50
)

func NormalizeRarity(raw float64) int {
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		return RarityOffset
	}
	f := math.Floor(raw) + RarityOffset
	if f < 1 {
		return 1
	}
	if f > MaxRarity {
		return MaxRarity
	}
	return int(f)
}

func ToMillis(v float64) int64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v < 1e12 {
		return int64(math.Round(v * 1000))
	}
	return int64(math.Round(v))
}

func finiteFloat(v any) (float64, bool) {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func pickString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := m[key]
		if !ok {
			continue
		}
		if s, ok := v.(string); ok {
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
		if f, ok := finiteFloat(v); ok {
			if f == math.Trunc(f) {
				return strconv.FormatInt(int64(f), 10)
			}
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
	}
	return ""
}

func pickNumber(m map[string]any, keys ...string) float64 {
	for _, key := range keys {
		v, ok := m[key]
		if !ok {
			continue
		}
		if f, ok := finiteFloat(v); ok {
			return f
		}
		if s, ok := v.(string); ok {
			t := strings.TrimSpace(s)
			if t != "" {
				if f, err := strconv.ParseFloat(t, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
					return f
				}
			}
		}
	}
	return 0
}

func pickBool(m map[string]any, keys ...string) bool {
	for _, key := range keys {
		v, ok := m[key]
		if !ok {
			continue
		}
		switch b := v.(type) {
		case bool:
			return b
		case float64:
			return b != 0
		case string:
			if b == "true" || b == "1" {
				return true
			}
			if b == "false" || b == "0" {
				return false
			}
		}
	}
	return false
}

func NormalizeRecord(raw map[string]any, categoryID string) (Record, bool) {
	gachaTS := ToMillis(pickNumber(raw, "gachaTs", "gacha_ts", "ts", "timestamp", "time"))
	pos := int(pickNumber(raw, "pos", "position", "index"))
	charID := pickString(raw, "charId", "char_id", "charID", "id")
	charName := pickString(raw, "charName", "char_name", "name")
	rarity := NormalizeRarity(pickNumber(raw, "rarity", "star", "starLevel"))
	if gachaTS == 0 || charName == "" {
		return Record{}, false
	}

	poolID := pickString(raw, "poolId", "pool_id")
	poolName := pickString(raw, "poolName", "pool_name", "pool")
	if poolName == "" {
		poolName = poolID
	}
	if poolName == "" {
		poolName = "未知卡池"
	}

	return Record{
		ID:         RecordKey(gachaTS, pos, charID, charName),
		GachaTS:    gachaTS,
		Pos:        pos,
		CharID:     charID,
		CharName:   charName,
		Rarity:     rarity,
		IsNew:      pickBool(raw, "isNew", "is_new"),
		PoolID:     poolID,
		PoolName:   poolName,
		CategoryID: categoryID,
	}, true
}

func RecordKey(gachaTS int64, pos int, charID, charName string) string {
	charKey := charID
	if charKey == "" {
		charKey = charName
	}
	return fmt.Sprintf("%d|%d|%s", gachaTS, pos, charKey)
}

func SortRecordsAsc(records []Record) []Record {
	out := make([]Record, len(records))
	copy(out, records)
	c := collate.New(language.Chinese)
	slices.SortStableFunc(out, func(a, b Record) int {
		if a.GachaTS != b.GachaTS {
			return cmp.Compare(a.GachaTS, b.GachaTS)
		}
		if a.Pos != b.Pos {
			return cmp.Compare(a.Pos, b.Pos)
		}
		return c.CompareString(a.CharName, b.CharName)
	})
	return out
}

func SortRecordsDesc(records []Record) []Record {
	out := make([]Record, len(records))
	copy(out, records)
	c := collate.New(language.Chinese)
	slices.SortStableFunc(out, func(a, b Record) int {
		if a.GachaTS != b.GachaTS {
			return cmp.Compare(b.GachaTS, a.GachaTS)
		}
		if a.Pos != b.Pos {
			return cmp.Compare(b.Pos, a.Pos)
		}
		return c.CompareString(a.CharName, b.CharName)
	})
	return out
}

func MergeRecords(existing, incoming []Record) (merged []Record, added, total int) {
	byKey := make(map[string]Record, len(existing)+len(incoming))
	for _, r := range existing {
		byKey[RecordKey(r.GachaTS, r.Pos, r.CharID, r.CharName)] = r
	}
	for _, in := range incoming {
		key := RecordKey(in.GachaTS, in.Pos, in.CharID, in.CharName)
		if cur, ok := byKey[key]; ok {
			if in.CharName != "" {
				cur.CharName = in.CharName
			}
			if in.PoolName != "" {
				cur.PoolName = in.PoolName
			}
			if in.PoolID != "" {
				cur.PoolID = in.PoolID
			}
			if in.Rarity != 0 {
				cur.Rarity = in.Rarity
			}
			cur.IsNew = cur.IsNew || in.IsNew
			byKey[key] = cur
			continue
		}
		rec := in
		rec.ID = key
		byKey[key] = rec
		added++
	}
	list := make([]Record, 0, len(byKey))
	for _, r := range byKey {
		list = append(list, r)
	}
	merged = SortRecordsDesc(list)
	return merged, added, len(merged)
}

func FilterRecords(records []Record, q RecordsQuery) []Record {
	search := strings.ToLower(strings.TrimSpace(q.Search))
	out := make([]Record, 0, len(records))
	for _, r := range records {
		if q.CategoryID != "" && r.CategoryID != q.CategoryID {
			continue
		}
		if q.Rarity != 0 && r.Rarity != q.Rarity {
			continue
		}
		if search != "" {
			haystack := strings.ToLower(r.CharName + " " + r.PoolName + " " + r.CharID)
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}
