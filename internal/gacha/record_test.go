package gacha

import (
	"math"
	"testing"
)

func TestNormalizeRarityAndToMillis(t *testing.T) {
	if NormalizeRarity(0) != 1 || NormalizeRarity(5) != 6 || NormalizeRarity(2.0) != 3 || NormalizeRarity(math.NaN()) != 1 {
		t.Fatal("NormalizeRarity mismatch")
	}
	if NormalizeRarity(-10) != 1 || NormalizeRarity(99) != 6 || NormalizeRarity(math.Inf(1)) != 1 {
		t.Fatal("NormalizeRarity clamp mismatch")
	}
	if ToMillis(1700000000) != 1700000000000 || ToMillis(1700000000123) != 1700000000123 || ToMillis(-5) != 0 || ToMillis(0) != 0 || ToMillis(math.NaN()) != 0 {
		t.Fatal("ToMillis mismatch")
	}
}

func TestNormalizeRecordFormats(t *testing.T) {
	snake := map[string]any{
		"gacha_ts":  float64(1700000000),
		"pos":       float64(3),
		"char_id":   "char_100",
		"char_name": "阿米娅",
		"star":      float64(4),
		"pool_id":   "pool_1",
		"pool_name": "标准寻访",
		"is_new":    true,
	}
	r, ok := NormalizeRecord(snake, "cat1")
	if !ok {
		t.Fatal("expected snake_case record to parse")
	}
	if r.GachaTS != 1700000000000 || r.Pos != 3 || r.CharID != "char_100" || r.CharName != "阿米娅" ||
		r.Rarity != 5 || !r.IsNew || r.PoolID != "pool_1" || r.PoolName != "标准寻访" || r.CategoryID != "cat1" {
		t.Fatalf("unexpected record: %+v", r)
	}

	camel := map[string]any{
		"gachaTs":  float64(1700000000000),
		"pos":      "2",
		"charName": "能天使",
		"rarity":   float64(5),
	}
	r2, ok := NormalizeRecord(camel, "cat2")
	if !ok || r2.Rarity != 6 || r2.Pos != 2 || r2.PoolName != "未知卡池" {
		t.Fatalf("unexpected camelCase record: %+v ok=%v", r2, ok)
	}
	// charId empty -> ID uses charName.
	wantKey := RecordKey(r2.GachaTS, r2.Pos, "", "能天使")
	if r2.ID != wantKey {
		t.Fatalf("expected ID %q, got %q", wantKey, r2.ID)
	}

	if _, ok := NormalizeRecord(map[string]any{"gachaTs": float64(1700000000000)}, "c"); ok {
		t.Fatal("missing charName must return false")
	}
	if _, ok := NormalizeRecord(map[string]any{"charName": "x", "gachaTs": float64(0)}, "c"); ok {
		t.Fatal("zero gachaTs must return false")
	}
}

func TestMergeRecordsRules(t *testing.T) {
	existing := []Record{
		{ID: "1|1|c1", GachaTS: 100, Pos: 1, CharID: "c1", CharName: "旧名字", Rarity: 5, IsNew: true, PoolName: "旧池", CategoryID: "catA"},
	}
	incoming := []Record{
		{GachaTS: 100, Pos: 1, CharID: "c1", CharName: "新名字", Rarity: 6, IsNew: false, PoolName: "新池", CategoryID: "catB"},
		{GachaTS: 200, Pos: 0, CharID: "c2", CharName: "新干员", Rarity: 4, CategoryID: "catA"},
		{GachaTS: 200, Pos: 1, CharID: "c3", CharName: "同批靠后", Rarity: 3, CategoryID: "catA"},
	}
	merged, added, total := MergeRecords(existing, incoming)
	if added != 2 || total != 3 {
		t.Fatalf("expected added=2 total=3, got added=%d total=%d", added, total)
	}
	// Sorted desc: gachaTs 200 pos 1, then 200 pos 0, then 100 pos 1.
	if merged[0].Pos != 1 || merged[0].GachaTS != 200 || merged[1].Pos != 0 || merged[2].GachaTS != 100 {
		t.Fatalf("expected desc order, got %+v", merged)
	}
	old := merged[2]
	if !old.IsNew || old.CharName != "新名字" || old.PoolName != "新池" || old.Rarity != 6 {
		t.Fatalf("existing record merge mismatch: %+v", old)
	}
	if old.CategoryID != "catA" || old.ID != "1|1|c1" {
		t.Fatalf("CategoryID/ID must keep current's values: %+v", old)
	}
}

func TestFilterRecords(t *testing.T) {
	recs := []Record{
		{CharName: "阿米娅", PoolName: "限定寻访", CharID: "c1", CategoryID: "a", Rarity: 6},
		{CharName: "能天使", PoolName: "常驻寻访", CharID: "c2", CategoryID: "b", Rarity: 6},
		{CharName: "芙蓉", PoolName: "限定寻访", CharID: "c3", CategoryID: "a", Rarity: 3},
	}
	if got := FilterRecords(recs, RecordsQuery{CategoryID: "a", Rarity: 6}); len(got) != 1 || got[0].CharName != "阿米娅" {
		t.Fatalf("filter category+rarity failed: %+v", got)
	}
	if got := FilterRecords(recs, RecordsQuery{Search: "  限定 "}); len(got) != 2 {
		t.Fatalf("search pool name failed: %+v", got)
	}
	if got := FilterRecords(recs, RecordsQuery{Search: "AM"}); len(got) != 0 {
		t.Fatalf("unexpected case search: %+v", got)
	}
	if got := FilterRecords(recs, RecordsQuery{Search: "c2"}); len(got) != 1 || got[0].CharName != "能天使" {
		t.Fatalf("search charID failed: %+v", got)
	}
}
