package messagio

import "math"

// addExact adds two non-negative counts, failing on overflow.
func addExact(total, value int64) (int64, bool) {
	if value > math.MaxInt64-total {
		return 0, false
	}
	return total + value, true
}

// stateTotal sums a state_counts object that names exactly the declared states.
func stateTotal(value any) (int64, bool) {
	counts := read(value)
	var total int64
	for _, state := range States {
		var ok bool
		if total, ok = addExact(total, counts.num(state)); !ok {
			return 0, false
		}
	}
	return total, counts.ok
}

// channelBreakdown checks a per-channel slice: only declared channels, an absent one is zero,
// each channel's states add up to its own total and the channels add up to total.
func channelBreakdown(value any, total int64) bool {
	f := read(value)
	for key := range f.m {
		f.check(channelSet[key])
	}
	var sum int64
	for _, channel := range Channels {
		slice, present := f.m[channel]
		if !present {
			continue
		}
		s := read(slice)
		inner, ok := stateTotal(s.m["state_counts"])
		s.check(ok && inner == s.num("total"))
		if sum, ok = addExact(sum, inner); !ok {
			return false
		}
		f.ok = f.ok && s.ok
	}
	return f.ok && sum == total
}

func summaryResult(body map[string]any, from, to string) (map[string]any, error) {
	f := read(body)
	f.check(f.str("from") == from && f.str("to") == to)
	total, ok := stateTotal(body["state_counts"])
	f.check(ok && total == f.num("total") && channelBreakdown(body["channels"], total))
	return body, f.err()
}

// metricsResult refuses months out of order, a different month count, or totals that disagree
// with the counts they carry.
func metricsResult(body map[string]any, months int) (map[string]any, error) {
	f := read(body)
	_, fromOK := instant(f.str("from"))
	_, toOK := instant(f.str("to"))
	rows := f.list("months")
	f.check(fromOK && toOK && len(rows) == months)
	var total int64
	previous := ""
	for _, value := range rows {
		month := read(value)
		label := month.str("month")
		month.check(label != "" && label > previous)
		previous = label
		sum, ok := stateTotal(month.m["state_counts"])
		month.check(ok && sum == month.num("total") && channelBreakdown(month.m["channels"], sum))
		if total, ok = addExact(total, sum); !ok {
			month.ok = false
		}
		f.ok = f.ok && month.ok
	}
	f.check(total == f.num("total"))
	return body, f.err()
}
