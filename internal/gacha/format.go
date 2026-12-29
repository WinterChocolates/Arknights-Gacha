package gacha

import (
	"math"
	"strconv"
	"strings"
	"time"
)

func FormatDateTime(ts int64) string {
	if ts == 0 {
		return "—"
	}
	return time.UnixMilli(ts).Local().Format("2006-01-02 15:04")
}

func FormatDateTimeSeconds(ts int64) string {
	if ts == 0 {
		return "—"
	}
	return time.UnixMilli(ts).Local().Format("2006-01-02 15:04:05")
}

func FormatDate(ts int64) string {
	if ts == 0 {
		return "—"
	}
	return time.UnixMilli(ts).Local().Format("2006-01-02")
}

func FormatPercent(ratio float64, digits int) string {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return "—"
	}
	return strconv.FormatFloat(ratio*100, 'f', digits, 64) + "%"
}

func FormatDuration(ms int64) string {
	if ms < 0 {
		return "—"
	}
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + " 毫秒"
	}
	seconds := float64(ms) / 1000
	if seconds < 60 {
		return strconv.FormatFloat(seconds, 'f', 1, 64) + " 秒"
	}
	minutes := int64(math.Floor(seconds / 60))
	rest := int64(math.Round(math.Mod(seconds, 60)))
	return strconv.FormatInt(minutes, 10) + " 分 " + strconv.FormatInt(rest, 10) + " 秒"
}

func FormatRelative(ts *int64, now time.Time) string {
	if ts == nil || *ts == 0 {
		return "从未"
	}
	diff := now.UnixMilli() - *ts
	switch {
	case diff < 0:
		return FormatDateTime(*ts)
	case diff < 60_000:
		return "刚刚"
	case diff < 3_600_000:
		return strconv.FormatInt(diff/60_000, 10) + " 分钟前"
	case diff < 86_400_000:
		return strconv.FormatInt(diff/3_600_000, 10) + " 小时前"
	case diff < 30*86_400_000:
		return strconv.FormatInt(diff/86_400_000, 10) + " 天前"
	default:
		return FormatDate(*ts)
	}
}

func FormatCount(v int) string {
	neg := v < 0
	u := uint64(v)
	if neg {
		u = uint64(-(v + 1)) + 1
	}
	digits := strconv.FormatUint(u, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	n := len(digits)
	for i := range n {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}
