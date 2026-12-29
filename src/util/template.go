package util

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

// scoreRe matches a leading integer (group 1) followed by whitespace or the
// end of the text, so a numbered list ("1. fix", "1) fix") or "0x00" is not a
// score. Besides "-", the minus may be an en dash or a minus sign, which
// phones and editors often substitute for a hyphen.
var scoreRe = regexp.MustCompile(`^([-\x{2013}\x{2212}]?\d+)(?:\s|$)`)

var minusReplacer = strings.NewReplacer("\u2013", "-", "\u2212", "-")

// ExtractScore returns the leading integer from s, sign included (e.g.
// "10 good" → "10", "-1 late" → "-1", "–1 late" → "-1"), or "" if s doesn't
// start with one followed by whitespace or the end ("1. fix" → ""). The sign
// is always returned as an ASCII "-".
func ExtractScore(s string) string {
	m := scoreRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	return minusReplacer.Replace(m[1])
}

// BoldScore wraps a leading score (see ExtractScore) in <strong> if present,
// returning safe HTML.
func BoldScore(s string) string {
	loc := scoreRe.FindStringSubmatchIndex(strings.TrimSpace(s))
	if loc == nil {
		return html.EscapeString(s)
	}
	return "<strong>" + s[:loc[3]] + "</strong>" + html.EscapeString(s[loc[3]:])
}

const newlineSeparator = " ↵ "

// headingRe matches a Markdown heading marker ("## ") at the start of a line;
// a tag like "#approve" has no space after the hashes and is kept.
var headingRe = regexp.MustCompile(`^#{1,6}\s+`)

// oneLine flattens Markdown text for a one-line preview: every line is
// trimmed and loses its heading marker, blank lines are skipped, and the rest
// are joined with a visible separator.
func oneLine(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = headingRe.ReplaceAllString(strings.TrimSpace(line), "")
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, newlineSeparator)
}

// GetTitle returns a preview of s suitable for display in a table cell, as
// flattened by oneLine and capped at maxLen runes (unicode-safe). No trailing
// "…" is added — use CSS truncation (e.g. Tailwind "truncate") to clip the
// text visually.
func GetTitle(s string, maxLen int) string {
	s = oneLine(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

// GetRestText returns the portion of s that follows the first maxLen runes
// (after oneLine flattening), i.e. the overflow not shown by GetTitle.
func GetRestText(s string, maxLen int) string {
	s = oneLine(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return ""
	}
	return string(runes[maxLen:])
}

// FormatUptime renders a duration as "Hh%02dm" when under a day, and prepends
// "Xd" once the duration reaches 24h (e.g. "2d5h12m").
func FormatUptime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days := int(d / (24 * time.Hour))
	rem := d - time.Duration(days)*24*time.Hour
	h := int(rem.Hours())
	m := int(rem.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd%dh%02dm", days, h, m)
	}
	return fmt.Sprintf("%dh%02dm", h, m)
}

func FormatDateTime(fstName string, fstLoc *time.Location, sndName string, sndLoc *time.Location) func(time.Time) string {
	return formatDateTimeWithClock(fstName, fstLoc, sndName, sndLoc, "15:04")
}

// FormatDateTimeSeconds is FormatDateTime with seconds included in the clock
// time \u2014 for spots that need finer-grained ordering than a minute, such as
// the teacher score log.
func FormatDateTimeSeconds(fstName string, fstLoc *time.Location, sndName string, sndLoc *time.Location) func(time.Time) string {
	return formatDateTimeWithClock(fstName, fstLoc, sndName, sndLoc, "15:04:05")
}

func formatDateTimeWithClock(fstName string, fstLoc *time.Location, sndName string, sndLoc *time.Location, clockFormat string) func(time.Time) string {
	return func(t time.Time) string {
		return fmt.Sprintf("%s\u00a0%s(%s)/%s(%s)",
			t.In(fstLoc).Format("Mon\u00a02.1.2006"),
			t.In(fstLoc).Format(clockFormat),
			fstName,
			t.In(sndLoc).Format(clockFormat),
			sndName,
		)
	}
}
