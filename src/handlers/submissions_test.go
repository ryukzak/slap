package handlers

import (
	"testing"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

func TestScoredSubmission(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	own := func(typ storage.TaskRecordType, content string, h int) storage.TaskRecord {
		return storage.TaskRecord{StudentID: "s", AuthorID: "s", Type: typ, Content: content, CreatedAt: t0.Add(time.Duration(h) * time.Hour)}
	}
	review := func(content string, h int) storage.TaskRecord {
		return storage.TaskRecord{StudentID: "s", AuthorID: "t", Type: storage.ReviewedRecord, Content: content, CreatedAt: t0.Add(time.Duration(h) * time.Hour)}
	}

	// newest-first: a resubmission after the scored check, and a newer
	// remark without a score, do not hide the scored submission.
	records := []storage.TaskRecord{
		own(storage.SubmitRecord, "v3", 5),
		review("see comments", 4),
		review("7 good", 3),
		own(storage.RegisterRecord, "v2", 2),
		own(storage.SubmitRecord, "v2", 1),
		review("3 weak", 0),
	}
	score, sub, ok := scoredSubmission(records)
	if !ok || score != "7" || sub.Content != "v2" {
		t.Errorf("got score=%q content=%q ok=%v, want 7 v2 true", score, sub.Content, ok)
	}

	if _, _, ok := scoredSubmission([]storage.TaskRecord{review("no score", 1), own(storage.SubmitRecord, "v1", 0)}); ok {
		t.Error("unscored task reported as scored")
	}
}

func TestBuildSubmissions(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	scored := func(id, content, score string, h int) []storage.TaskRecord {
		at := t0.Add(time.Duration(h) * time.Hour)
		return []storage.TaskRecord{
			{StudentID: id, AuthorID: "t", Type: storage.ReviewedRecord, Content: score, CreatedAt: at.Add(time.Hour)},
			{StudentID: id, AuthorID: id, Type: storage.SubmitRecord, Content: content, CreatedAt: at, SubmitAt: at},
		}
	}
	cfg := &config.Config{
		Tasks: []config.Task{{ID: "a", Title: "Lab A"}, {ID: "b", Title: "Lab B"}},
		Variants: config.Variants{
			"s1": {"a": "10"}, "s2": {"a": "2"}, "s3": {"a": "10"}, "s6": {"a": "3"},
		},
	}
	users := []*storage.UserData{
		{ID: "s1", Username: "Ann"}, {ID: "s2", Username: "Bob"}, {ID: "s3", Username: "Cid"},
		{ID: "s4", Username: "Dan"}, {ID: "s5", Username: "Eve"}, {ID: "s6", Username: "Fay"}, // Fay never submitted
	}
	records := map[storage.UserID]map[storage.TaskID][]storage.TaskRecord{
		"s1": {"a": scored("s1", "ann work", "5", 2)},
		"s2": {"a": scored("s2", "bob work", "4", 0)},
		"s3": {"a": scored("s3", "cid work", "5", 1)},
		"s4": {"a": scored("s4", "dan work", "3", 3)},
		"s5": {"a": {{StudentID: "s5", AuthorID: "s5", Type: storage.SubmitRecord, Content: "pending"}}},
	}

	v := buildSubmissions(cfg, users, records, "", "")
	if v.Task != nil || len(v.Tasks) != 2 || v.Tasks[0].Label != "Lab A" || v.Tasks[0].Count != "4/6" || v.Tasks[1].Count != "0/6" {
		t.Fatalf("no task chosen: task=%v tasks=%+v", v.Task, v.Tasks)
	}

	v = buildSubmissions(cfg, users, records, "a", "")
	if v.Task == nil || v.Total != 4 || v.Shown != 4 || !v.Tasks[0].Active {
		t.Fatalf("all variants: total=%d shown=%d", v.Total, v.Shown)
	}
	var labels []string
	for _, o := range v.Variants {
		labels = append(labels, o.Label+" "+o.Count)
	}
	// variant 3 has a student but nothing scored: listed, no group.
	if got := labels; len(got) != 5 || got[0] != "all 4/6" || got[1] != "2 1/1" || got[2] != "3 0/1" || got[3] != "10 2/2" || got[4] != "no variant 1/2" {
		t.Errorf("variant options = %v", got)
	}
	if len(v.Groups) != 3 || v.Groups[0].Variant != "2" || v.Groups[2].Variant != "" || v.Groups[2].Assigned != 2 {
		t.Fatalf("groups = %+v", v.Groups)
	}

	v = buildSubmissions(cfg, users, records, "a", "10")
	if v.Shown != 2 || len(v.Groups) != 1 {
		t.Fatalf("variant 10: shown=%d groups=%+v", v.Shown, v.Groups)
	}
	// oldest submission first
	rows := v.Groups[0].Rows
	if rows[0].StudentName != "Cid" || rows[0].N != 1 || rows[1].StudentName != "Ann" || rows[1].Content != "ann work" || rows[1].Score != "5" {
		t.Errorf("variant 10 rows = %+v", rows)
	}

	v = buildSubmissions(cfg, users, records, "a", noVariant)
	if v.Shown != 1 || v.Groups[0].Rows[0].StudentName != "Dan" {
		t.Errorf("no variant: %+v", v.Groups)
	}
}
