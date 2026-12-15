package messagio

import "time"

const crmInstant = "2006-01-02T15:04:05.000Z"

func formatCRM(at time.Time) string { return at.UTC().Truncate(time.Millisecond).Format(crmInstant) }

// clockOutcome is the server's skew correction and time window for one item timestamp.
type clockOutcome struct {
	outcome   string // accepted, clamped or too_old
	timestamp string // empty for too_old
	adjusted  bool
}

// adjustClock mirrors the server: an offset between received_at and sent_at beyond a minute
// shifts the item; an item older than 30 days is too_old and one more than 10 minutes ahead is
// clamped to received_at. sentAt may be empty.
func adjustClock(receivedAt, sentAt, stamp string) clockOutcome {
	received, _ := time.Parse(time.RFC3339Nano, receivedAt)
	occurred, _ := time.Parse(time.RFC3339Nano, stamp)
	receivedMs, occurredMs := received.UnixMilli(), occurred.UnixMilli()
	adjusted := false
	if sentAt != "" {
		sent, _ := time.Parse(time.RFC3339Nano, sentAt)
		offset := receivedMs - sent.UnixMilli()
		if offset > 60_000 || offset < -60_000 {
			occurredMs += offset
			adjusted = true
		}
	}
	switch {
	case occurredMs < receivedMs-2_592_000_000:
		return clockOutcome{outcome: "too_old", adjusted: adjusted}
	case occurredMs > receivedMs+600_000:
		return clockOutcome{outcome: "clamped", timestamp: formatCRM(time.UnixMilli(receivedMs)), adjusted: true}
	}
	return clockOutcome{outcome: "accepted", timestamp: formatCRM(time.UnixMilli(occurredMs)), adjusted: adjusted}
}

// splitBatch cuts items greedily in order: overhead plus every item plus one comma per item
// after the first must fit maxBytes, and a chunk holds at most maxItems. An item that cannot
// fit even alone is reported in oversize and never sent.
func splitBatch(sizes []int, maxItems, maxBytes, overhead int) (chunks [][]int, oversize []int) {
	chunks, oversize = [][]int{}, []int{}
	current := []int{}
	used := overhead
	for index, size := range sizes {
		if overhead+size > maxBytes {
			oversize = append(oversize, index)
			continue
		}
		extra := size
		if len(current) > 0 {
			extra++
		}
		if len(current) == maxItems || used+extra > maxBytes {
			chunks = append(chunks, current)
			current, used, extra = []int{}, overhead, size
		}
		used += extra
		current = append(current, index)
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks, oversize
}
