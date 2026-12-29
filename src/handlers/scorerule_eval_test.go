package handlers

import (
	"testing"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

// rec is a small helper to build a TaskRecord with the fields checkedInfo
// looks at. SubmitAt defaults to the record's own timestamp; use recAt to model
// a record (e.g. a teacher review) whose submission time differs from when it
// was created.
func rec(typ storage.TaskRecordType, author, student, content string, at time.Time) storage.TaskRecord {
	return recAt(typ, author, student, content, at, at)
}

// recAt builds a TaskRecord with independent CreatedAt (when the record was
// written) and SubmitAt (the submission time it belongs to).
func recAt(typ storage.TaskRecordType, author, student, content string, createdAt, submitAt time.Time) storage.TaskRecord {
	return storage.TaskRecord{
		Type:      typ,
		AuthorID:  author,
		StudentID: student,
		Content:   content,
		CreatedAt: createdAt,
		SubmitAt:  submitAt,
	}
}

func TestCheckedInfo(t *testing.T) {
	t0 := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(24 * time.Hour)
	t2 := t1.Add(24 * time.Hour)
	t3 := t2.Add(24 * time.Hour)
	lastScore := &config.Task{CheckedAt: config.CheckedAtLastScore}

	tests := []struct {
		name      string
		records   []storage.TaskRecord // newest-first
		task      *config.Task
		last      bool
		wantAt    *time.Time
		wantState string
	}{
		{
			name:      "no records",
			records:   nil,
			wantAt:    nil,
			wantState: "not submitted",
		},
		{
			name: "submitted but not checked",
			records: []storage.TaskRecord{
				rec(storage.SubmitRecord, "s", "s", "work", t0),
			},
			wantAt:    nil,
			wantState: "not scored (Pending)",
		},
		{
			// The teacher's review is written at t2 but the work was submitted at
			// t1; scoring must use the submission time (t1), not the review time.
			name: "reviewed by teacher uses submission time",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "8 ok", t2, t1),
				rec(storage.RegisterRecord, "s", "s", "work", t1),
			},
			wantAt:    &t1,
			wantState: "first score",
		},
		{
			// A topic #approve or a question is a review, but not a score.
			name: "review without a score is not a check",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "#approve topic", t1, t0),
				rec(storage.SubmitRecord, "s", "s", "topic", t0),
			},
			wantAt:    nil,
			wantState: "not scored (Checked)",
		},
		{
			// Scored on time, then rescored after a late resubmission: the
			// first score dates the task.
			name: "first scored review dates the task",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "10", t3, t2),
				rec(storage.SubmitRecord, "s", "s", "better work", t2),
				recAt(storage.ReviewedRecord, "teacher", "s", "8 fix names", t1, t0),
				recAt(storage.ReviewedRecord, "teacher", "s", "what is a hazard?", t1, t0),
				rec(storage.SubmitRecord, "s", "s", "work", t0),
			},
			wantAt:    &t0,
			wantState: "first score",
		},
		{
			name: "comments before the first score don't date the task",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "10", t3, t2),
				rec(storage.SubmitRecord, "s", "s", "fixed work", t2),
				recAt(storage.ReviewedRecord, "teacher", "s", "fix the loop", t1, t0),
				rec(storage.SubmitRecord, "s", "s", "work", t0),
			},
			wantAt:    &t2,
			wantState: "first score",
		},
		{
			name: "checked_at: last_score uses the latest scored review",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "answer the questions", t3, t2),
				recAt(storage.ReviewedRecord, "teacher", "s", "30", t3, t2),
				rec(storage.SubmitRecord, "s", "s", "better work", t2),
				recAt(storage.ReviewedRecord, "teacher", "s", "20", t1, t0),
				rec(storage.SubmitRecord, "s", "s", "work", t0),
			},
			task:      lastScore,
			wantAt:    &t2,
			wantState: "last score",
		},
		{
			// A checked_after_task rule asks for its own tasks' latest score.
			name: "last asks for the latest scored review",
			records: []storage.TaskRecord{
				recAt(storage.ReviewedRecord, "teacher", "s", "10", t3, t2),
				rec(storage.SubmitRecord, "s", "s", "better work", t2),
				recAt(storage.ReviewedRecord, "teacher", "s", "8", t1, t0),
				rec(storage.SubmitRecord, "s", "s", "work", t0),
			},
			last:      true,
			wantAt:    &t2,
			wantState: "last score",
		},
		{
			// A drop copies the student's text into a record the teacher
			// authors; it is not a check, whatever the text starts with.
			name: "teacher drop is not a check",
			records: []storage.TaskRecord{
				rec(storage.RevokeRecord, "teacher", "s", "8 work", t1),
				rec(storage.SubmitRecord, "s", "s", "8 work", t0),
			},
			wantAt:    nil,
			wantState: "not scored (Dropped)",
		},
		{
			name: "registered but not yet reviewed",
			records: []storage.TaskRecord{
				rec(storage.RegisterRecord, "s", "s", "work", t1),
			},
			wantAt:    nil,
			wantState: "not scored (Queued)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at, state := checkedInfo(tt.records, tt.task, tt.last)
			if tt.wantAt == nil {
				if at != nil {
					t.Errorf("checked time = %v, want nil", at)
				}
			} else if at == nil || !at.Equal(*tt.wantAt) {
				t.Errorf("checked time = %v, want %v", at, *tt.wantAt)
			}
			if state != tt.wantState {
				t.Errorf("state = %q, want %q", state, tt.wantState)
			}
		})
	}
}
