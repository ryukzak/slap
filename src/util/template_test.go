package util

import (
	"testing"
	"time"
)

func TestGetTitle(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"empty", "", 50, ""},
		{"plain line", "Stack machine", 50, "Stack machine"},
		{"heading marker dropped", "# Stack machine", 50, "Stack machine"},
		{"lines joined, blank lines skipped", "## Consultation\n\nQuestions about Lab 2", 50, "Consultation ↵ Questions about Lab 2"},
		{"CRLF and indented heading", "  ### Agenda  \r\n\r\n- item", 50, "Agenda ↵ - item"},
		{"a tag is not a heading", "#approve looks fine", 50, "#approve looks fine"},
		{"only blank lines", "\n \n", 50, ""},
		{"capped at max runes", "# Привет мир", 6, "Привет"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetTitle(tt.in, tt.max); got != tt.want {
				t.Errorf("GetTitle(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
		})
	}
}

func TestFormatUptime(t *testing.T) {
	tests := []struct {
		name string
		in   time.Duration
		want string
	}{
		{"zero", 0, "0h00m"},
		{"sub-hour", 7 * time.Minute, "0h07m"},
		{"hours only", 5*time.Hour + 12*time.Minute, "5h12m"},
		{"exactly one day", 24 * time.Hour, "1d0h00m"},
		{"days and hours", 2*24*time.Hour + 5*time.Hour + 12*time.Minute, "2d5h12m"},
		{"days, no extra hours", 3*24*time.Hour + 7*time.Minute, "3d0h07m"},
		{"negative clamps to zero", -time.Hour, "0h00m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatUptime(tt.in); got != tt.want {
				t.Errorf("FormatUptime(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestExtractScore(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"10 good", "10"},
		{"0 rework", "0"},
		{"-1 late", "-1"},
		{"-1 снимая свой доклад с занятия за 5 минут до начала вы его срываете.", "-1"},
		{"–2 en dash", "-2"},
		{"−3 minus sign", "-3"},
		{"  -3", "-3"},
		{"- not a score", ""},
		{"good job", ""},
		{"10", "10"},
		{"8\nGood work", "8"},
		{"11\r\nover time", "11"},
		{"1. Move data\n2. Explain the cache", ""},
		{"1) fix the stack 2) add tests", ""},
		{"0x00 + magic numbers", ""},
		{"10/15", ""},
	}
	for _, tt := range tests {
		if got := ExtractScore(tt.in); got != tt.want {
			t.Errorf("ExtractScore(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBoldScoreNegative(t *testing.T) {
	if got, want := BoldScore("-1 late"), "<strong>-1</strong> late"; got != want {
		t.Errorf("BoldScore = %q, want %q", got, want)
	}
}

func TestBoldScoreNumberedList(t *testing.T) {
	if got, want := BoldScore("1. fix it"), "1. fix it"; got != want {
		t.Errorf("BoldScore = %q, want %q", got, want)
	}
	if got, want := BoldScore("10"), "<strong>10</strong>"; got != want {
		t.Errorf("BoldScore = %q, want %q", got, want)
	}
}
