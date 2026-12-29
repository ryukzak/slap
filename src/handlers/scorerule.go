package handlers

import (
	"fmt"
	"slices"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
	"github.com/ryukzak/slap/src/util"
)

// taskStatusLabel maps a stored record type to the label shown in the UI.
func taskStatusLabel(s storage.TaskRecordType) string {
	switch s {
	case storage.SubmitRecord:
		return "Pending"
	case storage.RegisterRecord:
		return "Queued"
	case storage.RevokeRecord:
		return "Dropped"
	case storage.ReviewedRecord:
		return "Checked"
	default:
		return string(s)
	}
}

// checkedInfo returns the time score rules compare a task against, and a label
// saying where it came from. A task counts as checked only once a teacher has
// scored it: a review without a score (a topic #approve, a question, a fix
// request) does not count. The time is the student's submission time
// (SubmitAt) of the scored work, not the review time (CreatedAt), so a late
// review of on-time work still counts as on time. The first scored review
// dates the task, unless last is set (a rule's checked_at: last_score).
func checkedInfo(records []storage.TaskRecord, last bool) (*time.Time, string) {
	if len(records) == 0 {
		return nil, "not submitted"
	}

	var at *time.Time
	for i := range records { // newest-first
		r := &records[i]
		if r.Type != storage.ReviewedRecord || r.AuthorID == r.StudentID || util.ExtractScore(r.Content) == "" {
			continue
		}
		at = &r.SubmitAt
		if last {
			return at, "last score"
		}
	}
	if at == nil {
		return nil, "not scored (" + taskStatusLabel(records[0].Type) + ")"
	}
	return at, "first score"
}

type Evaluation struct {
	Rule     config.ScoreRule
	Applies  bool
	IsActive bool
	// Unscored: the rule would apply, but no task of it is scored yet, so it
	// waits (IsActive) until one is.
	Unscored    bool
	CountBefore int
	// Debug captures the per-task and per-rule details of this evaluation so
	// the score-rules debug endpoint can show why a rule did or did not apply.
	// It is populated on the real evaluation path, so it always reflects the
	// actual behaviour rather than a re-implementation.
	Debug EvaluationDebug
}

// TaskCheckDebug records, for one task referenced by a rule, the timestamp the
// evaluator compared against the rule's deadline and whether that task passed
// the rule's per-task predicate.
type TaskCheckDebug struct {
	TaskID    string     `json:"task_id"`
	CheckedAt *time.Time `json:"checked_at"`      // nil = task was never scored
	State     string     `json:"state,omitempty"` // record state the checked time came from (or why none)
	Pass      bool       `json:"pass"`            // satisfies this condition's per-task predicate
}

// EvaluationDebug is a self-describing trace of a single rule evaluation.
type EvaluationDebug struct {
	Rule          string                    `json:"rule"`
	ConditionKind string                    `json:"condition_kind"` // min_checked_before | after | before | interval | after_task | none
	Now           time.Time                 `json:"now"`
	CheckedAfter  *time.Time                `json:"checked_after,omitempty"`  // grace included
	CheckedBefore *time.Time                `json:"checked_before,omitempty"` // grace included
	GraceHours    int                       `json:"grace_hours,omitempty"`
	CheckedAt     map[storage.TaskID]string `json:"checked_at,omitempty"` // per task: first_score (default) | last_score
	MinRequired   int                       `json:"min_required,omitempty"`
	Tasks         []TaskCheckDebug          `json:"tasks"`
	AfterTasks    []TaskCheckDebug          `json:"after_tasks,omitempty"` // checked_after_task references
	Count         int                       `json:"count"`                 // number of tasks that passed the per-task predicate
	IsActive      bool                      `json:"is_active"`
	Unscored      bool                      `json:"unscored,omitempty"` // would apply, but no task is scored yet
	Applies       bool                      `json:"applies"`
	Status        string                    `json:"status"`
	Effect        int                       `json:"effect"`         // the rule's configured effect
	AppliedEffect int                       `json:"applied_effect"` // effect actually contributed (0 unless Applies)
}

type Evaluator struct {
	config *config.Config
}

func NewEvaluator(cfg *config.Config) *Evaluator {
	return &Evaluator{config: cfg}
}

// checkedBefore reports whether a task's checked time exists and is before cutoff.
func checkedBefore(t *time.Time, cutoff time.Time) bool {
	return t != nil && t.Before(cutoff)
}

// withGrace returns deadline moved grace later, or nil when there is no
// deadline.
func withGrace(deadline *time.Time, grace time.Duration) *time.Time {
	if deadline == nil {
		return nil
	}
	t := deadline.Add(grace)
	return &t
}

// earliestChecked returns the earliest checked time, or nil if none.
func earliestChecked(tasks []TaskCheckDebug) *time.Time {
	var first *time.Time
	for _, tc := range tasks {
		if tc.CheckedAt != nil && (first == nil || tc.CheckedAt.Before(*first)) {
			first = tc.CheckedAt
		}
	}
	return first
}

// markPasses sets Pass on each task to pred(checkedTime) and returns the number
// that passed.
func markPasses(tasks []TaskCheckDebug, pred func(*time.Time) bool) int {
	n := 0
	for i := range tasks {
		tasks[i].Pass = pred(tasks[i].CheckedAt)
		if tasks[i].Pass {
			n++
		}
	}
	return n
}

// EvaluateForStudent evaluates a rule at a specific point in time.
//
// The branch order below is significant and preserved as-is: a rule with both
// checked_after and checked_before but no min is handled by the "before" branch,
// so the "interval" branch is only reachable in theory. The debug trace reports
// whichever branch actually ran, so it stays faithful to real behaviour.
//
// getCheckedTime returns a task's checked time; last asks for its latest score
// instead of its first.
func (e *Evaluator) EvaluateForStudent(rule config.ScoreRule, now time.Time, getCheckedTime func(taskID storage.TaskID, last bool) (*time.Time, error)) (Evaluation, error) {
	eval := Evaluation{
		Rule:    rule,
		Applies: false,
	}
	c := rule.Condition
	grace := time.Duration(c.GraceHours) * time.Hour
	after, before := withGrace(c.CheckedAfter, grace), withGrace(c.CheckedBefore, grace)
	dbg := EvaluationDebug{
		Rule:          rule.Name,
		Now:           now,
		CheckedAfter:  after,
		CheckedBefore: before,
		GraceHours:    c.GraceHours,
		CheckedAt:     c.CheckedAt,
		MinRequired:   c.MinCheckedBefore,
		Effect:        rule.Effect,
	}

	// Collect checked times in rule order so the debug trace is stable. Each
	// task is dated by its first score unless the rule's checked_at says
	// last_score for it.
	last := func(taskID storage.TaskID) bool { return c.CheckedAt[taskID] == config.CheckedAtLastScore }
	tasks := make([]TaskCheckDebug, 0, len(rule.TaskIDs))
	for _, taskID := range rule.TaskIDs {
		t, err := getCheckedTime(taskID, last(taskID))
		if err != nil {
			return Evaluation{}, fmt.Errorf("failed to get checked time for task %s: %w", taskID, err)
		}
		tasks = append(tasks, TaskCheckDebug{TaskID: taskID, CheckedAt: t})
	}

	switch {
	// Penalty if a task is checked after any reference task (plus grace), or
	// unchecked once one is.
	case len(c.CheckedAfterTask) > 0:
		dbg.ConditionKind = "after_task"
		for _, taskID := range c.CheckedAfterTask {
			t, err := getCheckedTime(taskID, last(taskID))
			if err != nil {
				return Evaluation{}, fmt.Errorf("failed to get checked time for task %s: %w", taskID, err)
			}
			dbg.AfterTasks = append(dbg.AfterTasks, TaskCheckDebug{TaskID: taskID, CheckedAt: t})
		}
		first := withGrace(earliestChecked(dbg.AfterTasks), grace)
		inOrder := markPasses(tasks, func(t *time.Time) bool { return first == nil || checkedBefore(t, *first) })
		eval.Applies = inOrder < len(tasks)
		eval.IsActive = !eval.Applies && slices.ContainsFunc(tasks, func(tc TaskCheckDebug) bool { return tc.CheckedAt == nil })

	// Penalty if fewer than N of the tasks are checked before the deadline.
	case c.MinCheckedBefore > 0:
		dbg.ConditionKind = "min_checked_before"
		eval.CountBefore = markPasses(tasks, func(t *time.Time) bool { return checkedBefore(t, *before) })
		if eval.CountBefore < c.MinCheckedBefore {
			eval.IsActive = !now.After(*before)
			eval.Applies = !eval.IsActive
		}

	// Penalty if any task is checked after the deadline (i.e. not all on time).
	// Equivalent to a min_checked_before of len(tasks) with CheckedAfter as the
	// deadline.
	case after != nil && before == nil:
		dbg.ConditionKind = "after"
		onTime := markPasses(tasks, func(t *time.Time) bool { return checkedBefore(t, *after) })
		eval.IsActive = !now.After(*after)
		eval.Applies = !eval.IsActive && onTime < len(tasks)

	// Bonus as soon as any task is checked before the deadline. Also handles a
	// rule with both bounds (no min): the "interval" case below is shadowed.
	case before != nil:
		dbg.ConditionKind = "before"
		eval.IsActive = !now.After(*before)
		eval.Applies = markPasses(tasks, func(t *time.Time) bool { return checkedBefore(t, *before) }) > 0

	// Unreachable today (the "before" case above already matches both bounds).
	// Kept to document the intended interval rule; firing it needs a routing
	// decision first.
	case after != nil && before != nil:
		dbg.ConditionKind = "interval"
		eval.Applies = markPasses(tasks, func(t *time.Time) bool {
			return t != nil && t.After(*after) && t.Before(*before)
		}) > 0

	default:
		dbg.ConditionKind = "none"
	}

	// No score on any of the rule's tasks: the student hasn't taken part in
	// them yet, so the rule waits instead of applying.
	if eval.Applies && !rule.PenalizeUnscored && !slices.ContainsFunc(tasks, func(tc TaskCheckDebug) bool { return tc.CheckedAt != nil }) {
		eval.Applies, eval.IsActive, eval.Unscored = false, true, true
		dbg.Unscored = true
	}

	for _, tc := range tasks {
		if tc.Pass {
			dbg.Count++
		}
	}
	dbg.Tasks = tasks
	dbg.IsActive = eval.IsActive
	dbg.Applies = eval.Applies
	dbg.Status = eval.Status()
	if eval.Applies {
		dbg.AppliedEffect = rule.Effect
	}
	eval.Debug = dbg

	return eval, nil
}

// Status returns "applied", "unscored", "active", or "not_applied"
func (e Evaluation) Status() string {
	if e.Applies {
		return "applied"
	}
	if e.Unscored {
		return "unscored"
	}
	if e.IsActive {
		return "active"
	}
	return "not_applied"
}

// Color returns color for status and effect
func (e Evaluation) Color() string {
	if e.Applies {
		if e.Rule.Effect < 0 {
			return "red"
		}
		return "green"
	}
	if e.IsActive {
		return "yellow"
	}
	return "gray"
}
