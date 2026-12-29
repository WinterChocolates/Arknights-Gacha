package gacha

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

var csvHeader = []string{"时间", "卡池", "分类", "干员", "星级", "首次获得", "记录键"}

func csvCell(s string) string {
	if strings.ContainsAny(s, "\",\n\r") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func ToCSV(records []Record) string {
	var b strings.Builder
	b.WriteString("\uFEFF")
	b.WriteString(strings.Join(csvHeader, ","))
	b.WriteString("\r\n")
	for _, r := range records {
		isNew := "否"
		if r.IsNew {
			isNew = "是"
		}
		cells := []string{
			FormatDateTimeSeconds(r.GachaTS),
			csvCell(r.PoolName),
			csvCell(r.CategoryID),
			csvCell(r.CharName),
			strconv.Itoa(r.Rarity),
			isNew,
			csvCell(r.ID),
		}
		// 时间等已格式化的字段不含分隔符，直接拼接即可
		b.WriteString(cells[0])
		b.WriteByte(',')
		b.WriteString(strings.Join(cells[1:], ","))
		b.WriteString("\r\n")
	}
	return b.String()
}

type BackupFile struct {
	Format     string   `json:"format"`
	UID        string   `json:"uid"`
	ExportedAt string   `json:"exportedAt"`
	Settings   Settings `json:"settings"`
	Records    []Record `json:"records"`
}

func ToRawJSON(uid string, records []Record, settings Settings, now time.Time) (string, error) {
	if records == nil {
		records = []Record{}
	}
	v := BackupFile{
		Format:     "arknights-gacha/v1",
		UID:        uid,
		ExportedAt: now.UTC().Format("2006-01-02T15:04:05.000Z"),
		Settings:   settings,
		Records:    records,
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}
