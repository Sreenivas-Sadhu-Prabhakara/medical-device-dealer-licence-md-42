package mdr

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseScaled reads a typed non-negative number into an integer scaled by
// 10^decimals: quantities use 0 (whole units), rupees use 2 (paise).
//
// A comma is accepted only as a well-formed thousands separator, in Indian
// grouping (1,00,000) or international grouping (100,000). Anything else —
// a decimal comma such as 1,5, or a misplaced group such as 1,00,00 — is
// refused with the text that was typed, never silently read as another number.
func ParseScaled(raw string, decimals int) (int64, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "₹")
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "Rs."), "Rs"))
	if text == "" {
		return 0, fmt.Errorf("no number was typed")
	}
	whole, frac, hasPoint := strings.Cut(text, ".")
	if hasPoint && decimals == 0 {
		return 0, fmt.Errorf("%q: this is counted in whole units, with no decimal point", raw)
	}
	if hasPoint && (frac == "" || len(frac) > decimals || !digits(frac)) {
		return 0, fmt.Errorf("%q: write at most %d digits after the decimal point", raw, decimals)
	}
	if strings.Contains(whole, ",") {
		if !wellGrouped(whole) {
			return 0, fmt.Errorf("%q: a comma here is not a thousands separator (write 1,00,000 or 100,000, or leave commas out; a decimal is written with a point)", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if whole == "" || !digits(whole) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%q is too large for this tool", raw)
	}
	for len(frac) < decimals {
		frac += "0"
	}
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	return n, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// wellGrouped accepts 1,234,567 (groups of three) or 12,34,567 (a last group of
// three and groups of two before it). The first group is never empty and never
// longer than the groups after it allow.
func wellGrouped(s string) bool {
	parts := strings.Split(s, ",")
	for _, p := range parts {
		if !digits(p) {
			return false
		}
	}
	last := parts[len(parts)-1]
	if len(last) != 3 {
		return false
	}
	middle := parts[1 : len(parts)-1]
	first := parts[0]
	international, indian := len(first) <= 3, len(first) <= 2
	for _, p := range middle {
		international = international && len(p) == 3
		indian = indian && len(p) == 2
	}
	if len(middle) == 0 {
		return len(first) <= 3 // 1,000 and 100,000 read the same both ways
	}
	return international || indian
}

// FormatRupees writes paise as a rupee amount with Indian grouping, the same
// form ParseScaled reads back: 360000 is "3,600.00".
func FormatRupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	return fmt.Sprintf("%s%s.%02d", sign, groupIndian(paise/100), paise%100)
}

// FormatQty writes a whole-unit quantity with Indian grouping.
func FormatQty(n int64) string {
	if n < 0 {
		return "-" + groupIndian(-n)
	}
	return groupIndian(n)
}

func groupIndian(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	groups = append([]string{head}, groups...)
	return strings.Join(groups, ",") + "," + tail
}
