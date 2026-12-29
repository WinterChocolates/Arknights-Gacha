package gacha

import "testing"

func TestComputeStatsPerCategoryPity(t *testing.T) {
	// A: ts 1000,1010,...,1050 (5 non-6), 1060 (6★), 1070,1080,1090,1100 (4 more pulls).
	// B: 10 non-6 pulls interleaved at 995,1005,...,1085 so B's last is BEFORE A's last (1100).
	var recs []Record
	for i := range 5 {
		recs = append(recs, Record{GachaTS: int64(1000 + i*10), Pos: i, CharName: "A普通", Rarity: 3, CategoryID: "A", PoolID: "pa"})
	}
	recs = append(recs, Record{GachaTS: 1060, Pos: 5, CharName: "A六星", Rarity: 6, CategoryID: "A", PoolID: "pa"})
	for i := range 4 {
		recs = append(recs, Record{GachaTS: int64(1070 + i*10), Pos: 6 + i, CharName: "A后续", Rarity: 4, CategoryID: "A", PoolID: "pa"})
	}
	for i := range 10 {
		recs = append(recs, Record{GachaTS: int64(995 + i*10), Pos: i, CharName: "B普通", Rarity: 3, CategoryID: "B", PoolID: "pb"})
	}

	all := ComputeStats(recs, "")
	if all.TotalPulls != 20 || all.SixStarCount != 1 {
		t.Fatalf("expected 20 pulls and 1 six-star, got %d / %d", all.TotalPulls, all.SixStarCount)
	}
	// Last record overall is A's at ts=1100 (4 pulls after A's six-star), NOT B's 10.
	if all.PullsSinceLastSixStar != 4 {
		t.Fatalf("expected pity 4 for last category A, got %d", all.PullsSinceLastSixStar)
	}
	if len(all.SixStars) != 1 || all.SixStars[0].PullsSinceLastSix != 6 {
		t.Fatalf("expected A's six-star gap 6, got %+v", all.SixStars)
	}

	// Move B's records after A: last record belongs to B -> pity 10.
	for i := range 10 {
		for j := range recs {
			if recs[j].CategoryID == "B" && recs[j].GachaTS == int64(995+i*10) {
				recs[j].GachaTS = int64(2000 + i)
			}
		}
	}
	all2 := ComputeStats(recs, "")
	if all2.PullsSinceLastSixStar != 10 {
		t.Fatalf("expected pity 10 when B is last, got %d", all2.PullsSinceLastSixStar)
	}

	scoped := ComputeStats(recs, "A")
	if scoped.TotalPulls != 10 || scoped.SixStarCount != 1 || scoped.PullsSinceLastSixStar != 4 || scoped.PoolCount != 1 || scoped.Pools[0].PoolID != "pa" {
		t.Fatalf("category A scoped stats mismatch: %+v", scoped)
	}
}

func TestComputeStatsAveragesAndPoolsOrder(t *testing.T) {
	// 6★ at pulls 10, 25, 41, 60 -> pullsSinceLastSix: 10, 15, 16, 19.
	// sixStarsAsc[1:] gaps = 15, 16, 19 -> mean = 50/3 = 16.67.
	var recs []Record
	ts := int64(1)
	sixAt := map[int]bool{10: true, 25: true, 41: true, 60: true}
	for i := 1; i <= 60; i++ {
		r := 3
		name := "三星"
		if sixAt[i] {
			r = 6
			name = "六星"
		}
		poolID := "p1"
		if i > 30 {
			poolID = "p2"
		}
		recs = append(recs, Record{GachaTS: ts * 1000, Pos: i, CharID: "id", CharName: name, Rarity: r, PoolID: poolID, PoolName: poolID, CategoryID: "c", IsNew: sixAt[i]})
		ts++
	}
	s := ComputeStats(recs, "")
	if s.AverageSixStarGap == nil || *s.AverageSixStarGap != 16.67 {
		t.Fatalf("AverageSixStarGap = %v, want 16.67", s.AverageSixStarGap)
	}
	if s.AveragePullsPerSixStar == nil || *s.AveragePullsPerSixStar != 15 { // 60/4 = 15
		t.Fatalf("AveragePullsPerSixStar = %v, want 15", s.AveragePullsPerSixStar)
	}
	// SixStars returned newest first: last six-star was at pull 60 with gap 19.
	if len(s.SixStars) != 4 || s.SixStars[0].PullsSinceLastSix != 19 || s.SixStars[3].PullsSinceLastSix != 10 {
		t.Fatalf("SixStars order/gaps wrong: %+v", s.SixStars)
	}
	if s.NewCharCount != 4 {
		t.Fatalf("NewCharCount = %d, want 4", s.NewCharCount)
	}
	// p2 last seen at i=60, p1 last seen at i=30 -> p2 first.
	if len(s.Pools) != 2 || s.Pools[0].PoolID != "p2" || s.Pools[1].PoolID != "p1" {
		t.Fatalf("Pools order wrong: %+v", s.Pools)
	}
	if s.RarityBuckets[0].Rarity != 6 || s.RarityBuckets[0].Count != 4 || s.RarityBuckets[0].Ratio != 0.0667 {
		t.Fatalf("RarityBuckets[0] wrong: %+v", s.RarityBuckets)
	}

	noSix := ComputeStats([]Record{{GachaTS: 1, Rarity: 3, CharName: "a"}, {GachaTS: 2, Rarity: 4, CharName: "b"}}, "")
	if noSix.AveragePullsPerSixStar != nil || noSix.AverageSixStarGap != nil {
		t.Fatal("expected nil averages when no 6-star")
	}
	oneSix := ComputeStats([]Record{{GachaTS: 1, Rarity: 6, CharName: "a"}}, "")
	if oneSix.AverageSixStarGap != nil || oneSix.AveragePullsPerSixStar == nil {
		t.Fatal("expected nil gap and non-nil avg for single 6-star")
	}
	empty := ComputeStats(nil, "")
	if empty.SixStars == nil || empty.RarityBuckets == nil || empty.Pools == nil || empty.TotalPulls != 0 {
		t.Fatal("empty stats slices must be non-nil")
	}
}
