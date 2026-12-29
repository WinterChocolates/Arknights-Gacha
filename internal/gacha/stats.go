package gacha

import (
	"cmp"
	"math"
	"slices"
)

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func ComputeStats(records []Record, categoryID string) Stats {
	scoped := make([]Record, 0, len(records))
	for _, r := range records {
		if categoryID == "" || r.CategoryID == categoryID {
			scoped = append(scoped, r)
		}
	}
	asc := SortRecordsAsc(scoped)

	rarityCount := make(map[int]int)
	pools := make(map[string]PoolStats)
	poolOrder := make([]string, 0)
	sixStarsAsc := make([]SixStarEntry, 0)
	counters := make(map[string]int)
	lastCategoryID := ""
	newCharCount := 0

	for _, r := range asc {
		key := r.CategoryID
		lastCategoryID = key
		count := counters[key] + 1
		counters[key] = count
		rarityCount[r.Rarity]++
		if r.IsNew {
			newCharCount++
		}

		poolKey := r.PoolID
		if poolKey == "" {
			poolKey = r.PoolName
		}
		if p, ok := pools[poolKey]; ok {
			p.Count++
			p.RarityCounts[r.Rarity]++
			if r.GachaTS < p.FirstTS {
				p.FirstTS = r.GachaTS
			}
			if r.GachaTS > p.LastTS {
				p.LastTS = r.GachaTS
			}
			pools[poolKey] = p
		} else {
			pools[poolKey] = PoolStats{
				PoolID:       r.PoolID,
				PoolName:     r.PoolName,
				CategoryID:   r.CategoryID,
				Count:        1,
				FirstTS:      r.GachaTS,
				LastTS:       r.GachaTS,
				RarityCounts: map[int]int{r.Rarity: 1},
			}
			poolOrder = append(poolOrder, poolKey)
		}

		if r.Rarity >= 6 {
			sixStarsAsc = append(sixStarsAsc, SixStarEntry{Record: r, PullsSinceLastSix: count})
			counters[key] = 0
		}
	}

	totalPulls := len(asc)
	sixStarCount := len(sixStarsAsc)
	pullsSinceLastSixStar := 0
	if len(asc) > 0 {
		pullsSinceLastSixStar = counters[lastCategoryID]
	}

	var avgPerSix *float64
	if sixStarCount > 0 {
		v := round2(float64(totalPulls) / float64(sixStarCount))
		avgPerSix = &v
	}

	var avgGap *float64
	if len(sixStarsAsc) > 1 {
		sum := 0
		for _, e := range sixStarsAsc[1:] {
			sum += e.PullsSinceLastSix
		}
		v := round2(float64(sum) / float64(len(sixStarsAsc)-1))
		avgGap = &v
	}

	sixStars := make([]SixStarEntry, len(sixStarsAsc))
	for i, e := range sixStarsAsc {
		sixStars[len(sixStarsAsc)-1-i] = e
	}

	rarityKeys := make([]int, 0, len(rarityCount))
	for r := range rarityCount {
		rarityKeys = append(rarityKeys, r)
	}
	slices.SortFunc(rarityKeys, func(a, b int) int { return cmp.Compare(b, a) })
	buckets := make([]RarityBucket, 0, len(rarityKeys))
	for _, r := range rarityKeys {
		c := rarityCount[r]
		ratio := 0.0
		if totalPulls > 0 {
			ratio = round4(float64(c) / float64(totalPulls))
		}
		buckets = append(buckets, RarityBucket{Rarity: r, Count: c, Ratio: ratio})
	}

	poolList := make([]PoolStats, 0, len(poolOrder))
	for _, k := range poolOrder {
		poolList = append(poolList, pools[k])
	}
	slices.SortStableFunc(poolList, func(a, b PoolStats) int {
		return cmp.Compare(b.LastTS, a.LastTS)
	})

	var firstTS, lastTS *int64
	if len(asc) > 0 {
		f := asc[0].GachaTS
		l := asc[len(asc)-1].GachaTS
		firstTS = &f
		lastTS = &l
	}

	return Stats{
		TotalPulls:             totalPulls,
		RarityBuckets:          buckets,
		SixStars:               sixStars,
		SixStarCount:           sixStarCount,
		AveragePullsPerSixStar: avgPerSix,
		AverageSixStarGap:      avgGap,
		PullsSinceLastSixStar:  pullsSinceLastSixStar,
		NewCharCount:           newCharCount,
		PoolCount:              len(poolList),
		Pools:                  poolList,
		FirstTS:                firstTS,
		LastTS:                 lastTS,
		CategoryID:             categoryID,
	}
}
