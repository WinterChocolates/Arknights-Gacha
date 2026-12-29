package gacha

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestToCSVFormatting(t *testing.T) {
	recs := []Record{{
		ID:         `1700000000000|0|Amiya, "CEO"`,
		GachaTS:    1700000000000,
		CharName:   `Amiya, "CEO"`,
		Rarity:     6,
		IsNew:      true,
		PoolName:   "限定,寻访",
		CategoryID: "cat1",
	}}
	csv := ToCSV(recs)
	if !strings.HasPrefix(csv, "\uFEFF时间,卡池,分类,干员,星级,首次获得,记录键\r\n") {
		t.Fatalf("CSV BOM or header wrong: %q", csv[:min(len(csv), 60)])
	}
	if !strings.Contains(csv, `"Amiya, ""CEO"""`) {
		t.Fatalf("expected quoted comma+quote escaping, got: %s", csv)
	}
	if !strings.Contains(csv, `"限定,寻访"`) || !strings.Contains(csv, ",6,是,") {
		t.Fatalf("CSV row fields wrong: %s", csv)
	}
	withoutBOM := strings.TrimPrefix(csv, "\uFEFF")
	if strings.Count(withoutBOM, "\r\n") != 2 || strings.Contains(strings.ReplaceAll(withoutBOM, "\r\n", ""), "\n") {
		t.Fatal("CSV must use CRLF line endings only")
	}
	if !strings.HasSuffix(csv, "\r\n") {
		t.Fatal("CSV must end with CRLF")
	}
}

func TestToRawJSON(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 890000000, time.FixedZone("UTC+8", 8*3600))
	raw, err := ToRawJSON("10001", nil, DefaultSettings, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(raw, "\n") {
		t.Fatal("ToRawJSON should end with newline")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	if m["format"] != "arknights-gacha/v1" || m["uid"] != "10001" {
		t.Fatalf("unexpected format/uid: %+v", m)
	}
	exportedAt, _ := m["exportedAt"].(string)
	if !strings.HasSuffix(exportedAt, "Z") || exportedAt != "2026-03-03T21:06:07.890Z" {
		t.Fatalf("unexpected exportedAt: %q", exportedAt)
	}
	if _, ok := m["settings"].(map[string]any); !ok {
		t.Fatal("missing settings object")
	}
	arr, ok := m["records"].([]any)
	if !ok || arr == nil || len(arr) != 0 {
		t.Fatalf("nil records should serialize as [], got %T %v", m["records"], m["records"])
	}
}

func TestFormatHelpers(t *testing.T) {
	if FormatCount(12345) != "12,345" || FormatCount(-1234567) != "-1,234,567" || FormatCount(0) != "0" {
		t.Fatal("FormatCount mismatch")
	}
	if FormatPercent(0.12345, 2) != "12.35%" || FormatDuration(500) != "500 毫秒" ||
		FormatDuration(1500) != "1.5 秒" || FormatDuration(65000) != "1 分 5 秒" || FormatDuration(-1) != "—" {
		t.Fatal("FormatPercent/FormatDuration mismatch")
	}
	now := time.UnixMilli(1700000000000)
	ts := now.Add(-5 * time.Minute).UnixMilli()
	if FormatRelative(&ts, now) != "5 分钟前" || FormatRelative(nil, now) != "从未" {
		t.Fatal("FormatRelative mismatch")
	}
}
