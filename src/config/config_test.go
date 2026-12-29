package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func intPtr(v int) *int { return &v }

func TestIsAllowedTag(t *testing.T) {
	task := Task{Tags: []string{"approve", "Group1"}}
	other := Task{}

	tests := []struct {
		name string
		task Task
		tag  string
		want bool
	}{
		{"listed tag", task, "approve", true},
		{"listed tag case-insensitive", task, "APPROVE", true},
		{"listed tag mixed case in config", task, "group1", true},
		{"unlisted tag", task, "reject", false},
		{"empty allow-list", other, "approve", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.task.IsAllowedTag(tt.tag); got != tt.want {
				t.Errorf("IsAllowedTag(%q) = %v, want %v", tt.tag, got, tt.want)
			}
		})
	}
}

func TestGetWaitingPeriod(t *testing.T) {
	tests := []struct {
		name string
		task Task
		want time.Duration
	}{
		{"unset defaults to 24h", Task{}, DefaultWaitingPeriod},
		{"explicit 48h", Task{WaitingPeriodHours: intPtr(48)}, 48 * time.Hour},
		{"zero means no threshold", Task{WaitingPeriodHours: intPtr(0)}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.task.GetWaitingPeriod(); got != tt.want {
				t.Errorf("GetWaitingPeriod() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadConfig_WaitingPeriodHours(t *testing.T) {
	path := writeTempConfig(t, `
tasks:
  - id: "task1"
    title: "Lab 1"
    waiting_period_hours: 48
  - id: "task2"
    title: "Lab 2"
    waiting_period_hours: 0
  - id: "task3"
    title: "Lab 3"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if got := cfg.GetTask("task1").GetWaitingPeriod(); got != 48*time.Hour {
		t.Errorf("task1 waiting period = %v, want 48h", got)
	}
	if got := cfg.GetTask("task2").GetWaitingPeriod(); got != 0 {
		t.Errorf("task2 waiting period = %v, want 0 (no threshold)", got)
	}
	if got := cfg.GetTask("task3").GetWaitingPeriod(); got != DefaultWaitingPeriod {
		t.Errorf("task3 waiting period = %v, want default %v", got, DefaultWaitingPeriod)
	}
}

func TestLoadConfig_Name(t *testing.T) {
	path := writeTempConfig(t, `
name: "csa.2026.2"
tasks:
  - id: "task1"
    title: "Lab 1"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := cfg.GetName(); got != "csa.2026.2" {
		t.Errorf("GetName() = %q, want %q", got, "csa.2026.2")
	}
}

func TestLoadConfig_NameDefaults(t *testing.T) {
	path := writeTempConfig(t, `
tasks:
  - id: "task1"
    title: "Lab 1"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := cfg.GetName(); got != DefaultName {
		t.Errorf("GetName() = %q, want default %q", got, DefaultName)
	}
}

func TestLoadConfig_NegativeWaitingPeriodRejected(t *testing.T) {
	path := writeTempConfig(t, `
tasks:
  - id: "task1"
    title: "Lab 1"
    waiting_period_hours: -5
`)
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected error for negative waiting_period_hours, got nil")
	}
}

func TestGetTokenDuration(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want time.Duration
	}{
		{"unset defaults to 24h", Config{}, DefaultTokenDuration},
		{"explicit 1h", Config{TokenDurationHours: intPtr(1)}, time.Hour},
		{"explicit 720h (30 days)", Config{TokenDurationHours: intPtr(720)}, 720 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.GetTokenDuration(); got != tt.want {
				t.Errorf("GetTokenDuration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadConfig_TokenDurationHours(t *testing.T) {
	path := writeTempConfig(t, `
token_duration_hours: 2
tasks:
  - id: "task1"
    title: "Lab 1"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := cfg.GetTokenDuration(); got != 2*time.Hour {
		t.Errorf("GetTokenDuration() = %v, want 2h", got)
	}
}

func TestLoadConfig_TokenDurationHoursRejectsNonPositive(t *testing.T) {
	for _, v := range []int{0, -5} {
		path := writeTempConfig(t, fmt.Sprintf(`
token_duration_hours: %d
tasks:
  - id: "task1"
    title: "Lab 1"
`, v))
		if _, err := LoadConfig(path); err == nil {
			t.Fatalf("expected error for token_duration_hours=%d, got nil", v)
		}
	}
}

func TestGetLessonDuration(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want time.Duration
	}{
		{"unset defaults to 90m", Config{}, DefaultLessonDuration},
		{"explicit 45m", Config{LessonDurationMinutes: intPtr(45)}, 45 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.GetLessonDuration(); got != tt.want {
				t.Errorf("GetLessonDuration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadConfig_LessonDurationMinutesRejectsNonPositive(t *testing.T) {
	for _, v := range []int{0, -5} {
		path := writeTempConfig(t, fmt.Sprintf(`
lesson_duration_minutes: %d
tasks:
  - id: "task1"
    title: "Lab 1"
`, v))
		if _, err := LoadConfig(path); err == nil {
			t.Fatalf("expected error for lesson_duration_minutes=%d, got nil", v)
		}
	}
}

func TestLoadConfig_ReportToken(t *testing.T) {
	token := strings.Repeat("a", MinReportTokenLen)
	path := writeTempConfig(t, fmt.Sprintf(`
report_token: %q
tasks:
  - id: "task1"
    title: "Lab 1"
`, token))
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.ReportToken != token {
		t.Errorf("ReportToken = %q, want %q", cfg.ReportToken, token)
	}
}

func TestLoadConfig_ReportTokenRejectsShort(t *testing.T) {
	path := writeTempConfig(t, `
report_token: "short"
tasks:
  - id: "task1"
    title: "Lab 1"
`)
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected error for a short report_token, got nil")
	}
}

func TestLoadConfig_ScoreRuleCheckedAfterTask(t *testing.T) {
	const tasks = `
tasks:
  - id: "scheme"
    title: "Scheme"
  - id: "vliw"
    title: "VLIW"
  - id: "wasm"
    title: "WASM"
`
	tests := []struct {
		name    string
		rule    string
		wantErr string
	}{
		{
			name: "valid",
			rule: `
    task_ids: ["scheme"]
    condition:
      checked_after_task: ["vliw", "wasm"]`,
		},
		{
			name: "valid with grace_hours",
			rule: `
    task_ids: ["scheme"]
    condition:
      checked_after_task: ["vliw", "wasm"]
      grace_hours: 12`,
		},
		{
			name: "combined with a date",
			rule: `
    task_ids: ["scheme"]
    condition:
      checked_after_task: ["vliw"]
      checked_before: "2026-05-01T23:59:00+03:00"`,
			wantErr: "cannot be combined",
		},
		{
			name: "unknown task",
			rule: `
    task_ids: ["scheme"]
    condition:
      checked_after_task: ["lab4"]`,
			wantErr: "non-existent task: lab4",
		},
		{
			name: "task in both lists",
			rule: `
    task_ids: ["scheme"]
    condition:
      checked_after_task: ["scheme", "vliw"]`,
			wantErr: "in both task_ids and checked_after_task",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTempConfig(t, tasks+`
score_rules:
  - name: "Scheme first"
    effect: -4`+tt.rule+"\n")
			cfg, err := LoadConfig(path)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadConfig: %v", err)
				}
				got := cfg.ScoreRules[0].Condition.CheckedAfterTask
				if len(got) != 2 || got[0] != "vliw" || got[1] != "wasm" {
					t.Errorf("CheckedAfterTask = %v, want [vliw wasm]", got)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("LoadConfig error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfig_ScoreRuleOptions(t *testing.T) {
	path := writeTempConfig(t, `
tasks:
  - id: "lab1"
    title: "Lab 1"
  - id: "lab4"
    title: "Lab 4"
score_rules:
  - name: "Lab 1 late"
    task_ids: ["lab1"]
    condition:
      min_checked_before: 1
      checked_before: "2026-05-01T23:59:00+03:00"
      grace_hours: 24
    effect: -2
    penalize_unscored: true
  - name: "Lab 1 before Lab 4"
    task_ids: ["lab1"]
    condition:
      checked_after_task: ["lab4"]
      checked_at:
        "lab1": last_score
        "lab4": first_score
    effect: -1
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	rule := cfg.ScoreRules[0]
	if rule.Condition.GraceHours != 24 || !rule.PenalizeUnscored {
		t.Errorf("grace_hours = %d, penalize_unscored = %v; want 24, true", rule.Condition.GraceHours, rule.PenalizeUnscored)
	}
	if got := cfg.ScoreRules[0].Condition.CheckedAt; len(got) != 0 {
		t.Errorf("rule 0 checked_at = %v, want empty (first score)", got)
	}
	got := cfg.ScoreRules[1].Condition.CheckedAt
	if got["lab1"] != CheckedAtLastScore || got["lab4"] != CheckedAtFirstScore {
		t.Errorf("rule 1 checked_at = %v, want lab1: last_score, lab4: first_score", got)
	}
}

func TestLoadConfig_CheckedAtRejected(t *testing.T) {
	tests := []struct {
		name, task, checkedAt, wantErr string
	}{
		{"unknown value", "", `"lab1": best_score`, `checked_at for lab1 must be first_score or last_score`},
		{"task not in rule", "", `"lab2": last_score`, `checked_at names lab2, which is not one of the rule's tasks`},
		{"old task key", "\n    checked_at_last_score: true", `"lab1": first_score`, "checked_at_last_score is replaced by checked_at in score rules"},
		{"task-level checked_at", "\n    checked_at: last_score", `"lab1": first_score`, "checked_at is set in score rules"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTempConfig(t, `
tasks:
  - id: "lab1"
    title: "Lab 1"`+tt.task+`
  - id: "lab2"
    title: "Lab 2"
  - id: "lab4"
    title: "Lab 4"
score_rules:
  - name: "Lab 1 before Lab 4"
    task_ids: ["lab1"]
    condition:
      checked_after_task: ["lab4"]
      checked_at:
        `+tt.checkedAt+`
    effect: -1
`)
			_, err := LoadConfig(path)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadConfig error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfig_ScoreRuleGraceHoursRejected(t *testing.T) {
	tests := []struct {
		name, condition, wantErr string
	}{
		{"negative", `
      checked_after: "2026-05-01T23:59:00+03:00"
      grace_hours: -1`, "grace_hours cannot be negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTempConfig(t, `
tasks:
  - id: "lab1"
    title: "Lab 1"
  - id: "lab4"
    title: "Lab 4"
score_rules:
  - name: "Lab 1 late"
    task_ids: ["lab1"]
    effect: -2
    condition:`+tt.condition+"\n")
			if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("LoadConfig error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestCanCheck(t *testing.T) {
	c := Config{Teachers: []Teacher{
		{ID: "all"},
		{ID: "limited", Tasks: []string{"t1"}},
	}}
	tests := []struct {
		teacher, task string
		want          bool
	}{
		{"all", "t1", true},
		{"limited", "t1", true},
		{"limited", "t2", false},
	}
	for _, tt := range tests {
		if got := c.CanCheck(tt.teacher, tt.task); got != tt.want {
			t.Errorf("CanCheck(%q, %q) = %v, want %v", tt.teacher, tt.task, got, tt.want)
		}
	}
}

func TestLoadConfig_Teachers(t *testing.T) {
	base := "tasks:\n  - id: t1\n    title: T1\n"
	tests := []struct {
		name, extra, wantErr string
	}{
		{"valid", "teachers:\n  - id: \"123\"\n  - id: \"456\"\n    tasks: [t1]\n", ""},
		{"unknown task", "teachers:\n  - id: \"123\"\n    tasks: [nope]\n", "non-existent task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfig(writeTempConfig(t, base+tt.extra))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
