package handlers

import (
	"testing"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

// These tests pin the observable behaviour of EvaluateForStudent (Applies /
// IsActive / Status) for every condition kind, so the evaluation core can be
// refactored without changing what students see.
func TestEvaluateForStudent(t *testing.T) {
	ownLast := map[storage.TaskID]string{"s": config.CheckedAtLastScore}
	d := time.Date(2026, 5, 5, 0, 0, 0, 0, time.UTC)
	beforeD := d.Add(-time.Hour)
	afterD := d.Add(time.Hour)
	nowBefore := d.Add(-2 * time.Hour)
	nowAfter := d.Add(2 * time.Hour)

	tp := func(t time.Time) *time.Time { return &t }

	tests := []struct {
		name       string
		rule       config.ScoreRule
		now        time.Time
		checked    map[storage.TaskID]*time.Time
		lastScore  map[storage.TaskID]*time.Time // latest score, when it differs from checked
		wantApply  bool
		wantActive bool
		wantStatus string
	}{
		{
			name: "min_checked_before: enough checked -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b", "c"}, Effect: -1,
				Condition: config.Condition{MinCheckedBefore: 2, CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD), "b": tp(beforeD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "min_checked_before: too few and deadline passed -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b", "c"}, Effect: -1,
				Condition: config.Condition{MinCheckedBefore: 2, CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "min_checked_before: too few but deadline open -> active",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b", "c"}, Effect: -1,
				Condition: config.Condition{MinCheckedBefore: 2, CheckedBefore: &d}},
			now:        nowBefore,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD)},
			wantApply:  false,
			wantActive: true,
			wantStatus: "active",
		},
		{
			name: "after: all on time -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{CheckedAfter: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD), "b": tp(beforeD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "after: one late and deadline passed -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{CheckedAfter: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD), "b": tp(afterD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "after: deadline still open -> active",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: -2,
				Condition: config.Condition{CheckedAfter: &d}},
			now:        nowBefore,
			checked:    map[storage.TaskID]*time.Time{"a": tp(afterD)},
			wantApply:  false,
			wantActive: true,
			wantStatus: "active",
		},
		{
			name: "before (bonus): checked in time -> applied immediately",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: 1,
				Condition: config.Condition{CheckedBefore: &d}},
			now:        nowBefore,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD)},
			wantApply:  true,
			wantActive: true,
			wantStatus: "applied",
		},
		{
			name: "before (bonus): not checked in time -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: 1,
				Condition: config.Condition{CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(afterD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			// Documents CURRENT behaviour: a rule with both bounds and no min is
			// handled by the "before" branch (the "interval" branch is shadowed),
			// so a task checked before the lower bound still counts.
			name: "both bounds, no min: currently treated as before",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: -1,
				Condition: config.Condition{CheckedAfter: &d, CheckedBefore: tp(d.Add(10 * time.Hour))}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD)}, // before the lower bound
			wantApply:  true,
			wantActive: true, // IsActive comes from the far-future CheckedBefore in the "before" branch
			wantStatus: "applied",
		},
		{
			name: "after_task: checked before all references -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d), "w": tp(afterD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "after_task: checked after one reference -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(d), "v": tp(beforeD), "w": tp(afterD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "after_task: checked after all references -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(afterD), "v": tp(beforeD), "w": tp(d)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "after_task: unchecked while a reference is checked, penalize_unscored -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4, PenalizeUnscored: true,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"v": tp(beforeD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			// The student hasn't scored the rule's task yet, so the penalty
			// waits until they do.
			name: "after_task: unchecked while a reference is checked -> unscored",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"v": tp(beforeD)},
			wantApply:  false,
			wantActive: true,
			wantStatus: "unscored",
		},
		{
			name: "min_checked_before: nothing scored and deadline passed -> unscored",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{MinCheckedBefore: 1, CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{},
			wantApply:  false,
			wantActive: true,
			wantStatus: "unscored",
		},
		{
			name: "min_checked_before: nothing scored, penalize_unscored -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2, PenalizeUnscored: true,
				Condition: config.Condition{MinCheckedBefore: 1, CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "min_checked_before: scored late -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{MinCheckedBefore: 1, CheckedBefore: &d}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(afterD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "min_checked_before: scored within grace -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{MinCheckedBefore: 1, CheckedBefore: &d, GraceHours: 2}},
			now:        d.Add(3 * time.Hour),
			checked:    map[storage.TaskID]*time.Time{"a": tp(afterD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "min_checked_before: grace keeps the deadline open -> active",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -2,
				Condition: config.Condition{MinCheckedBefore: 2, CheckedBefore: &d, GraceHours: 3}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD)},
			wantApply:  false,
			wantActive: true,
			wantStatus: "active",
		},
		{
			name: "after: checked within grace -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: -2,
				Condition: config.Condition{CheckedAfter: &d, GraceHours: 1}},
			now:        d.Add(3 * time.Hour),
			checked:    map[storage.TaskID]*time.Time{"a": tp(d.Add(30 * time.Minute))},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "after: checked past grace -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a"}, Effect: -2,
				Condition: config.Condition{CheckedAfter: &d, GraceHours: 1}},
			now:        d.Add(3 * time.Hour),
			checked:    map[storage.TaskID]*time.Time{"a": tp(nowAfter)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			// The own task is first scored before the reference, but rescored
			// after the reference's first score: not finished in time.
			name: "after_task: own task rescored after a reference -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v"}, CheckedAt: ownLast}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d)},
			lastScore:  map[storage.TaskID]*time.Time{"s": tp(afterD), "v": tp(nowAfter)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "after_task: own last score within grace of a reference -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v"}, GraceHours: 12, CheckedAt: ownLast}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d)},
			lastScore:  map[storage.TaskID]*time.Time{"s": tp(d.Add(11 * time.Hour))},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			name: "after_task: own last score past grace of a reference -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v"}, GraceHours: 12, CheckedAt: ownLast}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d)},
			lastScore:  map[storage.TaskID]*time.Time{"s": tp(d.Add(13 * time.Hour))},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			// Without checked_at every task is dated by its first score: the
			// rescore after the reference doesn't count.
			name: "after_task: own task by first score by default -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d)},
			lastScore:  map[storage.TaskID]*time.Time{"s": tp(afterD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			// The reference is first scored before the own task is finished,
			// but its final (last) score comes after: in time.
			name: "after_task: reference by last score -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v"},
					CheckedAt: map[storage.TaskID]string{"s": config.CheckedAtLastScore, "v": config.CheckedAtLastScore}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(beforeD), "v": tp(d)},
			lastScore:  map[storage.TaskID]*time.Time{"s": tp(afterD), "v": tp(nowAfter)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
		{
			// Two tasks of one rule dated differently: "a" by its last score
			// (late), "b" by its first (on time).
			name: "min_checked_before: one task by last score -> applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"a", "b"}, Effect: -1,
				Condition: config.Condition{MinCheckedBefore: 2, CheckedBefore: &d,
					CheckedAt: map[storage.TaskID]string{"a": config.CheckedAtLastScore}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"a": tp(beforeD), "b": tp(beforeD)},
			lastScore:  map[storage.TaskID]*time.Time{"a": tp(afterD), "b": tp(afterD)},
			wantApply:  true,
			wantActive: false,
			wantStatus: "applied",
		},
		{
			name: "after_task: nothing checked yet -> active",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{},
			wantApply:  false,
			wantActive: true,
			wantStatus: "active",
		},
		{
			name: "after_task: references never checked -> not applied",
			rule: config.ScoreRule{TaskIDs: []storage.TaskID{"s"}, Effect: -4,
				Condition: config.Condition{CheckedAfterTask: []storage.TaskID{"v", "w"}}},
			now:        nowAfter,
			checked:    map[storage.TaskID]*time.Time{"s": tp(afterD)},
			wantApply:  false,
			wantActive: false,
			wantStatus: "not_applied",
		},
	}

	evaluator := NewEvaluator(&config.Config{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			get := func(id storage.TaskID, last bool) (*time.Time, error) {
				if t, ok := tt.lastScore[id]; ok && last {
					return t, nil
				}
				return tt.checked[id], nil
			}
			ev, err := evaluator.EvaluateForStudent(tt.rule, tt.now, get)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ev.Applies != tt.wantApply {
				t.Errorf("Applies = %v, want %v", ev.Applies, tt.wantApply)
			}
			if ev.IsActive != tt.wantActive {
				t.Errorf("IsActive = %v, want %v", ev.IsActive, tt.wantActive)
			}
			if got := ev.Status(); got != tt.wantStatus {
				t.Errorf("Status = %q, want %q", got, tt.wantStatus)
			}
		})
	}
}
