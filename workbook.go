package messagio

import (
	"encoding/xml"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	messageColumns = []string{"message_id", "created_at_utc", "resolved_type", "state", "mode",
		"recipient_mask", "title_bytes", "body_bytes", "media_count"}
	walletColumns = []string{"entry_id", "kind", "delta_minor", "created_at"}
	smallCount    = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})$`)
	deltaPattern  = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,18})$`)
)

const (
	sheetPrefix = `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`
	sheetSuffix = `</sheetData></worksheet>`
	cellEnd     = `</t></is></c>`
)

// sheetRows reads the canonical inline-string sheet: numbered rows, lettered cells, and
// nothing else.
func sheetRows(document string, columns, maximum int) ([][]string, bool) {
	if !strings.HasPrefix(document, sheetPrefix) || !strings.HasSuffix(document, sheetSuffix) ||
		len(document) < len(sheetPrefix)+len(sheetSuffix) {
		return nil, false
	}
	body := document[len(sheetPrefix) : len(document)-len(sheetSuffix)]
	var rows [][]string
	for at := 0; at < len(body); {
		if len(rows) >= maximum {
			return nil, false
		}
		n := strconv.Itoa(len(rows) + 1)
		start := `<row r="` + n + `">`
		if !strings.HasPrefix(body[at:], start) {
			return nil, false
		}
		at += len(start)
		values := make([]string, 0, columns)
		for column := 0; column < columns; column++ {
			cell := `<c r="` + string(rune('A'+column)) + n + `" t="inlineStr"><is><t xml:space="preserve">`
			if !strings.HasPrefix(body[at:], cell) {
				return nil, false
			}
			at += len(cell)
			end := strings.Index(body[at:], cellEnd)
			if end < 0 || strings.Contains(body[at:at+end], "<") {
				return nil, false
			}
			value, ok := cellText(body[at : at+end])
			if !ok {
				return nil, false
			}
			values = append(values, value)
			at += end + len(cellEnd)
		}
		if !strings.HasPrefix(body[at:], "</row>") {
			return nil, false
		}
		at += len("</row>")
		rows = append(rows, values)
	}
	return rows, true
}

// cellText resolves the predefined XML entities and character references of one cell.
func cellText(raw string) (string, bool) {
	var cell struct {
		Text string `xml:",chardata"`
	}
	decoder := xml.NewDecoder(strings.NewReader("<t>" + raw + "</t>"))
	decoder.Strict = true
	if err := decoder.Decode(&cell); err != nil {
		return "", false
	}
	return cell.Text, true
}

func equalRows(got [][]string, want [][]string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if strings.Join(got[i], "\x00") != strings.Join(want[i], "\x00") || len(got[i]) != len(want[i]) {
			return false
		}
	}
	return true
}

func messageSheet(rows, metadata [][]string, q MessageFilter) bool {
	from, _ := timestamp(q.From)
	to, _ := timestamp(q.To)
	if !equalRows(rows[:1], [][]string{messageColumns}) || !equalRows(metadata, [][]string{{"field", "value"},
		{"from", from}, {"to", to}, {"status", q.Status}, {"type", string(q.Type)},
		{"row_count", strconv.Itoa(len(rows) - 1)}, {"time_semantics", "created_at>=from;created_at<to"}}) {
		return false
	}
	previous := ""
	for _, r := range rows[1:] {
		at, ok := instant(r[1])
		if !ok || !visiblePattern.MatchString(r[0]) || r[0] <= previous || at.Before(q.From) || !at.Before(q.To) ||
			(r[2] != "SMS" && r[2] != "LMS") || !stateSet[r[3]] || (r[4] != "NORMAL" && r[4] != "TEST") ||
			!messageMask.MatchString(r[5]) || (q.Status != "" && q.Status != r[3]) || (q.Type != "" && string(q.Type) != r[2]) {
			return false
		}
		for _, value := range r[6:9] {
			if !smallCount.MatchString(value) {
				return false
			}
		}
		title, _ := strconv.Atoi(r[6])
		body, _ := strconv.Atoi(r[7])
		if title > 64 || body < 1 || body > 2000 || r[8] != "0" {
			return false
		}
		previous = r[0]
	}
	return true
}

func walletSheet(rows, metadata [][]string, q MessageFilter) bool {
	if !equalRows(rows[:1], [][]string{walletColumns}) {
		return false
	}
	sum := new(big.Int)
	var previousTime time.Time
	previousID := ""
	kinds := setOf("CREDIT", "DEBIT", "CAPTURE", "ADJUSTMENT")
	for index, r := range rows[1:] {
		at, ok := instant(r[3])
		if !ok || !visiblePattern.MatchString(r[0]) || !kinds[r[1]] || !deltaPattern.MatchString(r[2]) || r[2] == "-0" ||
			at.Before(q.From) || !at.Before(q.To) ||
			(index > 0 && !(at.After(previousTime) || at.Equal(previousTime) && r[0] > previousID)) {
			return false
		}
		delta, err := strconv.ParseInt(r[2], 10, 64)
		if err != nil || delta == 0 || (r[1] == "CREDIT" && delta <= 0) || ((r[1] == "DEBIT" || r[1] == "CAPTURE") && delta >= 0) {
			return false
		}
		sum.Add(sum, big.NewInt(delta))
		previousTime, previousID = at, r[0]
	}
	from, _ := timestamp(q.From)
	until, _ := timestamp(q.To)
	return equalRows(metadata, [][]string{{"field", "value"}, {"from", from}, {"until", until},
		{"row_count", strconv.Itoa(len(rows) - 1)}, {"delta_sum_minor", sum.String()}})
}
