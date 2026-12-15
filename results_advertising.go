package messagio

import (
	"regexp"
	"unicode/utf8"
)

// warningCodes is the contract's compliance_warning enum in answer order
// (contracts/v1 message-composition $defs.compliance_warning).
var warningCodes = []string{"ad_prefix_missing", "ad_optout_missing", "ad_sender_missing", "ad_night_window",
	"ad_label_changed_type", "ad_night_deferred", "looks_like_advertisement"}

var (
	optOutNumber  = regexp.MustCompile(`^080[0-9]{5,10}$`)
	labelFixes    = setOf("exact", "leading_space_removed", "lookalike_replaced", "inserted")
	composeModes  = setOf("auto", "manual")
	nightPolicies = setOf("defer", "refuse", "allow")
	sendTypes     = setOf("SMS", "LMS", "MMS")
)

// adOptionsWire writes the advertising request fields; any of them on a TRANSACTIONAL send is
// refused locally, as the server would refuse it.
func adOptionsWire(classification Classification, ad AdOptions, wire map[string]any) error {
	if ad == (AdOptions{}) {
		return nil
	}
	if classification != Advertisement {
		return validation()
	}
	if ad.Compose != "" {
		if !composeModes[ad.Compose] {
			return validation()
		}
		wire["ad_compose"] = ad.Compose
	}
	if ad.SenderName != "" {
		if text(ad.SenderName, 60, true) != nil || utf8.RuneCountInString(ad.SenderName) > 20 {
			return validation()
		}
		wire["ad_sender_name"] = ad.SenderName
	}
	if ad.NightPolicy != "" {
		if !nightPolicies[ad.NightPolicy] {
			return validation()
		}
		wire["night_policy"] = ad.NightPolicy
	}
	return nil
}

// warnings projects an optional compliance_warnings member: 1-7 distinct known codes.
func warnings(f *fields) []ComplianceWarning {
	result := []ComplianceWarning{}
	if _, present := f.m["compliance_warnings"]; !present {
		return result
	}
	rows := f.list("compliance_warnings")
	f.check(len(rows) > 0 && len(rows) <= len(warningCodes))
	known, seen := setOf(warningCodes...), map[string]bool{}
	for _, row := range rows {
		w := read(row)
		warning := ComplianceWarning{Code: w.str("code"), Severity: w.str("severity")}
		w.check(known[warning.Code] && !seen[warning.Code] &&
			(warning.Severity == "ADVISORY" || warning.Severity == "ENFORCED"))
		seen[warning.Code] = true
		f.ok = f.ok && w.ok
		result = append(result, warning)
	}
	return result
}

// optional reads an optional string member; absent is "".
func (f *fields) optional(key string) string {
	if _, present := f.m[key]; !present {
		return ""
	}
	return f.str(key)
}

// optionalNum reads an optional non-negative integer member; absent is nil.
func (f *fields) optionalNum(key string) *int64 {
	if _, present := f.m[key]; !present {
		return nil
	}
	value := f.num(key)
	return &value
}

func (f *fields) sendType(key string, optional bool) MessageType {
	if _, present := f.m[key]; optional && !present {
		return ""
	}
	value := f.str(key)
	f.check(sendTypes[value])
	return MessageType(value)
}

// advertising projects the optional advertising composition object.
func advertising(f *fields) *AdvertisingComposition {
	if _, present := f.m["advertising"]; !present {
		return nil
	}
	a := read(f.m["advertising"])
	ad := &AdvertisingComposition{Applied: a.flag("applied"), Compose: a.optional("compose"),
		SenderName: a.optional("sender_name"), OptOutNumber: a.optional("opt_out_number"),
		TitleLabelFix: a.str("title_label_fix"), LabelFix: a.optional("label_fix"),
		SenderInserted: a.flag("sender_inserted"), FooterAppended: a.flag("footer_appended"),
		RenderedPrefix: a.str("rendered_prefix"), RenderedSuffix: a.str("rendered_suffix"),
		AddedBytes: a.signed("added_bytes"), TypeBefore: a.sendType("type_before", true),
		TypeAfter: a.sendType("type_after", true)}
	_, hasLabel := a.m["label_fix"]
	_, hasName := a.m["sender_name"]
	_, hasNumber := a.m["opt_out_number"]
	_, hasCompose := a.m["compose"]
	a.check((!hasCompose || composeModes[ad.Compose]) && (!hasLabel || labelFixes[ad.LabelFix]) &&
		(ad.TitleLabelFix == "" || labelFixes[ad.TitleLabelFix]) &&
		(!hasName || (ad.SenderName != "" && utf8.RuneCountInString(ad.SenderName) <= 20)) &&
		(!hasNumber || optOutNumber.MatchString(ad.OptOutNumber)))
	f.ok = f.ok && a.ok
	return ad
}

// price projects the optional price object.
func price(f *fields) *MessagePrice {
	if _, present := f.m["price"]; !present {
		return nil
	}
	p := read(f.m["price"])
	result := &MessagePrice{ResolvedType: p.sendType("resolved_type", false), UnitMinor: p.optionalNum("unit_minor"),
		CostMinor: p.optionalNum("cost_minor")}
	if _, present := p.m["before"]; present {
		b := read(p.m["before"])
		result.Before = &PriceBefore{ResolvedType: b.sendType("resolved_type", false), UnitMinor: b.optionalNum("unit_minor")}
		p.ok = p.ok && b.ok
	}
	f.ok = f.ok && p.ok
	return result
}

// deferral projects the night deferral members, which come together or not at all.
func deferral(f *fields) *Deferral {
	_, status := f.m["status"]
	_, scheduled := f.m["scheduled_at"]
	_, from := f.m["deferred_from"]
	if !status && !scheduled && !from {
		return nil
	}
	d := &Deferral{Status: f.str("status")}
	var okAt, okFrom bool
	d.ScheduledAt, okAt = looseInstant(f.str("scheduled_at"))
	d.DeferredFrom, okFrom = looseInstant(f.str("deferred_from"))
	f.check(d.Status == "SCHEDULED" && okAt && okFrom)
	return d
}

// adKeywords projects the optional ad_keywords list: 1-32 words of 1-32 characters.
func adKeywords(f *fields) []string {
	if _, present := f.m["ad_keywords"]; !present {
		return nil
	}
	rows := f.list("ad_keywords")
	f.check(len(rows) > 0 && len(rows) <= 32)
	words := make([]string, 0, len(rows))
	for _, row := range rows {
		word, ok := row.(string)
		f.check(ok && word != "" && utf8.RuneCountInString(word) <= 32)
		words = append(words, word)
	}
	return words
}
