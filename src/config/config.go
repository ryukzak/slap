package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ryukzak/slap/src/storage"
	"gopkg.in/yaml.v3"
)

const DefaultWaitingPeriod = 24 * time.Hour

// DefaultName is the instance name used when `name` is not set in the config.
const DefaultName = "slap"

// DefaultTokenDuration is how long a JWT session token (and its cookie)
// stays valid when `token_duration_hours` is not set in the config.
const DefaultTokenDuration = 24 * time.Hour

// DefaultLessonDuration is the length of a lesson's calendar event when
// `lesson_duration_minutes` is not set in the config.
const DefaultLessonDuration = 90 * time.Minute

// DefaultLessonCheckWindowBefore and DefaultLessonCheckWindowAfter bound how
// far from a lesson's start a teacher's check still counts as that lesson's
// work when it is left from the task page instead of the lesson page.
const (
	DefaultLessonCheckWindowBefore = 1 * time.Hour
	DefaultLessonCheckWindowAfter  = 6 * time.Hour
)

// Config represents the application configuration
type Config struct {
	// Name identifies this SLAP instance (e.g. "csa.2026.2") and is shown in
	// the page header so several courses can be told apart. When unset,
	// DefaultName applies — read it through GetName.
	Name  string `yaml:"name"`
	Tasks []Task `yaml:"tasks"`
	// Teachers lists users who get the teacher role. Read through IsTeacher
	// and CanCheck.
	Teachers                 []Teacher   `yaml:"teachers"`
	TitleMaxLen              int         `yaml:"title_max_len"`
	DefaultLessonDescription string      `yaml:"default_lesson_description"`
	ScoreRules               []ScoreRule `yaml:"score_rules"`
	// CourseStart and CourseEnd bound the shared time scale used by the
	// student page's task activity timeline. When both are set, every
	// student's timeline is plotted on this same scale, so positions are
	// directly comparable across students. When unset, each student page
	// falls back to that student's own earliest-to-latest task activity.
	CourseStart *time.Time `yaml:"course_start,omitempty"`
	CourseEnd   *time.Time `yaml:"course_end,omitempty"`
	// TokenDurationHours is how long a signed-in session (JWT + cookie) stays
	// valid before requiring sign-in again. When unset, DefaultTokenDuration
	// applies. Must be positive when set.
	TokenDurationHours *int `yaml:"token_duration_hours,omitempty"`
	// LessonDurationMinutes is the length of a lesson, used for the end time
	// of its calendar (.ics) event. When unset, DefaultLessonDuration
	// applies. Must be positive when set.
	LessonDurationMinutes *int `yaml:"lesson_duration_minutes,omitempty"`

	// LessonCheckWindowBeforeHours and LessonCheckWindowAfterHours bound the
	// window around a lesson's start in which a check left from the task page
	// still counts as that lesson's work, provided the acting teacher owns the
	// lesson. Outside it the check is treated as taken outside the lesson: the
	// registration is dropped first, so the lesson neither keeps the student
	// queued nor claims the check. Reviews submitted from the lesson page itself
	// are always that lesson's work and ignore the window. When unset, the
	// Default* constants apply — read them through GetLessonCheckWindow.
	LessonCheckWindowBeforeHours *int `yaml:"lesson_check_window_before_hours,omitempty"`
	LessonCheckWindowAfterHours  *int `yaml:"lesson_check_window_after_hours,omitempty"`

	// VariantsFile is a `;`-separated CSV assigning each student a variant per
	// task (header `id;<task-id>;...`). A relative path is resolved against
	// the config file's directory. Loaded into Variants; read through
	// GetVariant.
	VariantsFile string   `yaml:"variants_file,omitempty"`
	Variants     Variants `yaml:"-"`

	// CatalogFile is a YAML file with the teacher-only question catalog
	// (format: conf/catalog.yaml). A relative path is resolved against the
	// config file's directory. Loaded into Topics.
	CatalogFile string  `yaml:"catalog_file,omitempty"`
	Topics      []Topic `yaml:"-"`
	// TopicScoring holds the weights of the prompter's question scoring
	// (ScoringFeatures): DefaultScoring, overridden by the catalog file.
	TopicScoring map[string]float64 `yaml:"-"`

	// ReportToken, when set, lets a non-browser client (e.g. a Google Apps
	// Script syncing a spreadsheet) fetch the students CSV report by sending
	// `Authorization: Bearer <token>` instead of a teacher session. Must be
	// at least MinReportTokenLen characters. When unset, the report stays
	// reachable only through a teacher session.
	ReportToken string `yaml:"report_token,omitempty"`
}

// MinReportTokenLen is the shortest report_token accepted, so a guessable
// token can't expose every student's scores.
const MinReportTokenLen = 32

// GetLessonCheckWindow returns how far before and after a lesson's start a
// task-page check still belongs to that lesson.
func (c *Config) GetLessonCheckWindow() (before, after time.Duration) {
	before, after = DefaultLessonCheckWindowBefore, DefaultLessonCheckWindowAfter
	if c.LessonCheckWindowBeforeHours != nil {
		before = time.Duration(*c.LessonCheckWindowBeforeHours) * time.Hour
	}
	if c.LessonCheckWindowAfterHours != nil {
		after = time.Duration(*c.LessonCheckWindowAfterHours) * time.Hour
	}
	return before, after
}

// ScoreRule defines a rule that adds effect to student's total score
type ScoreRule struct {
	Name      string           `yaml:"name"`
	TaskIDs   []storage.TaskID `yaml:"task_ids"`
	Condition Condition        `yaml:"condition"`
	Effect    int              `yaml:"effect"`
	// PenalizeUnscored applies the rule even to a student who has no score on
	// any of its tasks. By default such a student hasn't taken part in the
	// tasks yet, and the rule waits (no score yet) instead of applying.
	PenalizeUnscored bool `yaml:"penalize_unscored,omitempty"`
}

// Condition defines when the rule applies
type Condition struct {
	CheckedAfter     *time.Time       `yaml:"checked_after,omitempty"`
	CheckedBefore    *time.Time       `yaml:"checked_before,omitempty"`
	MinCheckedBefore int              `yaml:"min_checked_before,omitempty"`
	CheckedAfterTask []storage.TaskID `yaml:"checked_after_task,omitempty"`
	// GraceHours moves the checked_after / checked_before deadlines this many
	// hours later, so work done shortly after a deadline still counts as on
	// time. In a checked_after_task rule, the rule's tasks may be checked up
	// to this many hours after a reference task.
	GraceHours int `yaml:"grace_hours,omitempty"`
	// CheckedAt picks, per task of this rule (its task_ids or
	// checked_after_task), the scored teacher review whose submission dates
	// the task: CheckedAtFirstScore (default for a task not listed) or
	// CheckedAtLastScore, for a task whose first score is not final (e.g.
	// raised after the student answers questions).
	CheckedAt map[storage.TaskID]string `yaml:"checked_at,omitempty"`
}

// Condition.CheckedAt values.
const (
	CheckedAtFirstScore = "first_score"
	CheckedAtLastScore  = "last_score"
)

// Task represents a task in the system
type Task struct {
	ID          storage.TaskID `yaml:"id"`
	Title       string         `yaml:"title"`
	Description string         `yaml:"description"`
	// WaitingPeriodHours is the minimum number of hours that must pass since the
	// last teacher review before a student may re-register the task for a lesson.
	// When unset, DefaultWaitingPeriod applies. A value of 0 disables the check.
	WaitingPeriodHours *int `yaml:"waiting_period_hours,omitempty"`
	// Visible, when true, lets any signed-in student see a short excerpt and
	// tags of other students' submissions for this task on a lesson page they
	// share — not just their own — so students can self-check for duplicate
	// topics/groups. Full content stays restricted to the author and teachers.
	Visible bool `yaml:"visible,omitempty"`
	// Tags is this task's allow-list of tag names shown on the lesson page.
	// Scoped per task so a tag meant for one task (e.g. a group tag on a
	// presentation task) can't unexpectedly show up as "allowed" for another
	// task. A tag found in record content that isn't listed here still
	// exists and shows on the task page — it just isn't surfaced on the
	// lesson page until added here. See IsAllowedTag.
	Tags []string `yaml:"tags,omitempty"`
	// OldCheckedAtLastScore and OldCheckedAt only catch task keys replaced by
	// a score rule's checked_at, which would otherwise be ignored silently.
	OldCheckedAtLastScore *bool  `yaml:"checked_at_last_score,omitempty"`
	OldCheckedAt          string `yaml:"checked_at,omitempty"`
}

// Teacher is a user with the teacher role. Tasks is a white list of tasks
// they check; empty means every task.
type Teacher struct {
	ID    string           `yaml:"id"`
	Tasks []storage.TaskID `yaml:"tasks,omitempty"`
}

func (c *Config) GetTeacher(userID string) *Teacher {
	for i := range c.Teachers {
		if c.Teachers[i].ID == userID {
			return &c.Teachers[i]
		}
	}
	return nil
}

// CanCheck reports whether the teacher may review taskID: leave a check on
// it and have students register it to the teacher's lessons.
func (c *Config) CanCheck(teacherID string, taskID storage.TaskID) bool {
	t := c.GetTeacher(teacherID)
	return t == nil || len(t.Tasks) == 0 || slices.Contains(t.Tasks, taskID)
}

func (c *Config) IsTeacher(userID string) bool {
	return c.GetTeacher(userID) != nil
}

// IsAllowedTag reports whether name is in this task's configured tag
// allow-list (case-insensitive). Only allow-listed tags render on the lesson
// page.
func (t *Task) IsAllowedTag(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(t.Tags, func(tag string) bool {
		return strings.ToLower(tag) == name
	})
}

// GetName returns the instance name, defaulting to DefaultName when unset.
func (c *Config) GetName() string {
	if c.Name == "" {
		return DefaultName
	}
	return c.Name
}

// GetWaitingPeriod returns the task's waiting period, defaulting to 24h.
// A configured value of 0 hours disables the check (no threshold).
func (t *Task) GetWaitingPeriod() time.Duration {
	if t.WaitingPeriodHours != nil {
		return time.Duration(*t.WaitingPeriodHours) * time.Hour
	}
	return DefaultWaitingPeriod
}

// GetTokenDuration returns how long a session token should stay valid,
// defaulting to DefaultTokenDuration.
func (c *Config) GetTokenDuration() time.Duration {
	if c.TokenDurationHours != nil {
		return time.Duration(*c.TokenDurationHours) * time.Hour
	}
	return DefaultTokenDuration
}

// GetLessonDuration returns how long a lesson lasts, defaulting to
// DefaultLessonDuration.
func (c *Config) GetLessonDuration() time.Duration {
	if c.LessonDurationMinutes != nil {
		return time.Duration(*c.LessonDurationMinutes) * time.Minute
	}
	return DefaultLessonDuration
}

// LoadConfig loads the configuration from the specified YAML file
func LoadConfig(filePath string) (*Config, error) {
	if filePath == "" {
		return nil, fmt.Errorf("configuration file path cannot be empty")
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("configuration file does not exist: %s", filePath)
	}

	// Read the file
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("error reading configuration file: %w", err)
	}

	// Parse YAML
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("error parsing configuration file: %w", err)
	}

	// Validate tasks
	for i, task := range config.Tasks {
		if task.ID == "" {
			return nil, fmt.Errorf("task at index %d has an empty ID", i)
		}
		if task.Title == "" {
			return nil, fmt.Errorf("task at index %d has an empty title", i)
		}
		if task.WaitingPeriodHours != nil && *task.WaitingPeriodHours < 0 {
			return nil, fmt.Errorf("task %s has a negative waiting_period_hours (use 0 to disable)", task.ID)
		}
		if task.OldCheckedAtLastScore != nil {
			return nil, fmt.Errorf("task %s: checked_at_last_score is replaced by checked_at in score rules", task.ID)
		}
		if task.OldCheckedAt != "" {
			return nil, fmt.Errorf("task %s: checked_at is set in score rules, not on a task", task.ID)
		}
	}

	if config.CourseStart != nil && config.CourseEnd != nil && !config.CourseStart.Before(*config.CourseEnd) {
		return nil, fmt.Errorf("course_start must be before course_end")
	}

	if config.TokenDurationHours != nil && *config.TokenDurationHours <= 0 {
		return nil, fmt.Errorf("token_duration_hours must be positive")
	}

	if config.LessonDurationMinutes != nil && *config.LessonDurationMinutes <= 0 {
		return nil, fmt.Errorf("lesson_duration_minutes must be positive")
	}

	if config.LessonCheckWindowBeforeHours != nil && *config.LessonCheckWindowBeforeHours < 0 {
		return nil, fmt.Errorf("lesson_check_window_before_hours must not be negative (use 0 to disable)")
	}
	if config.LessonCheckWindowAfterHours != nil && *config.LessonCheckWindowAfterHours < 0 {
		return nil, fmt.Errorf("lesson_check_window_after_hours must not be negative (use 0 to disable)")
	}

	if config.ReportToken != "" && len(config.ReportToken) < MinReportTokenLen {
		return nil, fmt.Errorf("report_token must be at least %d characters (generate one with `openssl rand -hex 32`)", MinReportTokenLen)
	}

	// Check all tasks are exist
	taskExists := make(map[storage.TaskID]bool)
	for _, task := range config.Tasks {
		taskExists[task.ID] = true
	}

	for _, teacher := range config.Teachers {
		for _, taskID := range teacher.Tasks {
			if !taskExists[taskID] {
				return nil, fmt.Errorf("teacher %s references non-existent task: %s", teacher.ID, taskID)
			}
		}
	}

	if config.VariantsFile != "" {
		path := config.VariantsFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(filePath), path)
		}
		variants, err := loadVariants(path, taskExists)
		if err != nil {
			return nil, err
		}
		config.Variants = variants
	}

	if config.CatalogFile != "" {
		path := config.CatalogFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(filePath), path)
		}
		topics, scoring, err := loadTopics(path, taskExists)
		if err != nil {
			return nil, err
		}
		config.Topics, config.TopicScoring = topics, scoring
	}

	// Validate score rules
	for i, rule := range config.ScoreRules {
		if rule.Name == "" {
			return nil, fmt.Errorf("score rule at index %d has an empty name", i)
		}
		if len(rule.TaskIDs) == 0 {
			return nil, fmt.Errorf("score rule %s has no task_ids", rule.Name)
		}

		hasMin := rule.Condition.MinCheckedBefore > 0
		hasAfter := rule.Condition.CheckedAfter != nil
		hasBefore := rule.Condition.CheckedBefore != nil
		hasAfterTask := len(rule.Condition.CheckedAfterTask) > 0

		// Count conditions
		condCount := 0
		if hasMin {
			condCount++
		}
		if hasAfter {
			condCount++
		}
		if hasBefore {
			condCount++
		}

		if hasAfterTask && condCount > 0 {
			return nil, fmt.Errorf("score rule %s: checked_after_task cannot be combined with other conditions", rule.Name)
		}

		if rule.Condition.GraceHours < 0 {
			return nil, fmt.Errorf("score rule %s: grace_hours cannot be negative", rule.Name)
		}

		for taskID, at := range rule.Condition.CheckedAt {
			if !slices.Contains(rule.TaskIDs, taskID) && !slices.Contains(rule.Condition.CheckedAfterTask, taskID) {
				return nil, fmt.Errorf("score rule %s: checked_at names %s, which is not one of the rule's tasks", rule.Name, taskID)
			}
			if at != CheckedAtFirstScore && at != CheckedAtLastScore {
				return nil, fmt.Errorf("score rule %s: checked_at for %s must be first_score or last_score, got %q", rule.Name, taskID, at)
			}
		}

		// No conditions
		if condCount == 0 && !hasAfterTask {
			return nil, fmt.Errorf("score rule %s: at least one condition is required", rule.Name)
		}

		// More than 2 conditions
		if condCount > 2 {
			return nil, fmt.Errorf("score rule %s: too many conditions (max 2)", rule.Name)
		}

		// Determine allowed combinations
		switch condCount {
		case 1:
			// allowed single conditions: after, before, min+before (min requires before)
			allowed := (hasAfter && !hasBefore && !hasMin) ||
				(hasBefore && !hasAfter && !hasMin) ||
				(hasMin && hasBefore && !hasAfter)
			if !allowed {
				return nil, fmt.Errorf("score rule %s: invalid single condition (allowed: after, before, min+before)", rule.Name)
			}
		case 2:
			// allowed two-condition combinations: after+before, min+before
			allowed := (hasAfter && hasBefore && !hasMin) ||
				(hasMin && hasBefore && !hasAfter)
			if !allowed {
				return nil, fmt.Errorf("score rule %s: invalid two-condition combination (allowed: after+before, min+before)", rule.Name)
			}
		}

		// Interval validity
		if hasAfter && hasBefore {
			if rule.Condition.CheckedAfter.After(*rule.Condition.CheckedBefore) {
				return nil, fmt.Errorf("score rule %s: checked_after must be before checked_before", rule.Name)
			}
		}

		// Validate effect non-zero
		if rule.Effect == 0 {
			return nil, fmt.Errorf("score rule %s: effect cannot be zero", rule.Name)
		}

		// Validate all task IDs exist
		for _, taskID := range rule.TaskIDs {
			if !taskExists[taskID] {
				return nil, fmt.Errorf("score rule %s references non-existent task: %s", rule.Name, taskID)
			}
		}
		for _, taskID := range rule.Condition.CheckedAfterTask {
			if !taskExists[taskID] {
				return nil, fmt.Errorf("score rule %s: checked_after_task references non-existent task: %s", rule.Name, taskID)
			}
			if slices.Contains(rule.TaskIDs, taskID) {
				return nil, fmt.Errorf("score rule %s: task %s is in both task_ids and checked_after_task", rule.Name, taskID)
			}
		}
	}

	return &config, nil
}

// GetTask returns task by ID
func (c *Config) GetTask(taskID storage.TaskID) *Task {
	for i := range c.Tasks {
		if c.Tasks[i].ID == taskID {
			return &c.Tasks[i]
		}
	}
	return nil
}

// DefaultConfig returns a default configuration for development purposes
func DefaultConfig() *Config {
	return &Config{
		Tasks: []Task{
			{
				ID:          "task1",
				Title:       "Basic Data Structures",
				Description: "Implement stack, queue, and linked list with comprehensive tests.",
			},
			{
				ID:          "task2",
				Title:       "Advanced Algorithms",
				Description: "Sorting and searching algorithm implementations with complexity analysis.",
			},
			{
				ID:          "task3",
				Title:       "Final Project",
				Description: "Implement a custom data structure solving a real-world problem.",
			},
		},
		ScoreRules: []ScoreRule{},
	}
}
