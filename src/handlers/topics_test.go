package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

func testTopic(id string, n int) *config.Topic {
	t := &config.Topic{ID: id, Title: id}
	for i := 0; i < n; i++ {
		t.Questions = append(t.Questions, config.Question{Text: "q"})
	}
	return t
}

func check(ref, result string, at time.Time) storage.TopicCheck {
	return storage.TopicCheck{Question: ref, Result: result, TeacherName: "T", CreatedAt: at}
}

func TestTopicViewStatus(t *testing.T) {
	now := time.Now()
	topic := testTopic("lists", 3)
	cases := []struct {
		name    string
		checks  []storage.TopicCheck
		status  string
		covered bool
	}{
		{"untouched", nil, topicUntouched, false},
		{"one OK answer covers", []storage.TopicCheck{check("lists.1", "ok", now)}, topicCovered, true},
		{"fail, then OK covers", []storage.TopicCheck{check("lists.1", "fail", now), check("lists.2", "ok", now)}, topicCovered, true},
		{"later fail asks for a re-check", []storage.TopicCheck{check("lists.1", "ok", now), check("lists.3", "fail", now)}, topicFailed, true},
		{"partly answered needs a re-check", []storage.TopicCheck{check("lists.1", "partial", now)}, topicFailed, false},
		{"other topic ignored", []storage.TopicCheck{check("listsx.1", "fail", now)}, topicUntouched, false},
	}
	for _, c := range cases {
		v := newTopicView(topic, c.checks)
		if v.Status != c.status || v.Covered != c.covered {
			t.Errorf("%s: got %s covered=%v, want %s covered=%v", c.name, v.Status, v.Covered, c.status, c.covered)
		}
	}
}

func TestScoreWithinTopic(t *testing.T) {
	PrimaryLoc = time.UTC
	now := time.Now()
	task := &config.Task{ID: "m68k"}
	topic := *testTopic("m", 4)
	topic.RelatedTasks, topic.Ask = []storage.TaskID{"m68k", "acc32"}, config.AskOnce
	user := &storage.UserData{ID: "s1", Checks: []storage.TopicCheck{
		check("m.1", "ok", now.Add(-48*time.Hour)),
		check("m.2", "fail", now.Add(-24*time.Hour)),
		check("m.3", "partial", now.Add(-72*time.Hour)),
	}}
	user.Checks[0].TaskID = "m68k"

	score := func(recent map[string]int) map[string]candidate {
		out := map[string]candidate{}
		for _, c := range scoreCandidates(task, []config.Topic{topic}, user, recentAsks{Count: recent, Scope: "in this lesson"}, nil) {
			out[c.Ref] = c
		}
		return out
	}

	// The topic's last answer (m.2, fail) makes it a re-check for every question:
	// 100; never asked +5; failed before −3; answered OK before −10.
	cs := score(nil)
	want := map[string]float64{"m.1": 90, "m.2": 97, "m.3": 97, "m.4": 105}
	for ref, w := range want {
		if cs[ref].Score != w {
			t.Errorf("%s score = %v, want %v (%s)", ref, cs[ref].Score, w, cs[ref].Comment)
		}
	}
	if !cs["m.4"].Offered || cs["m.1"].Offered || !cs["m.4"].First {
		t.Errorf("offered: m.4=%v m.1=%v", cs["m.4"].Offered, cs["m.1"].Offered)
	}

	// Asked to 1 other student in this lesson: −15, so m.2/m.3 win.
	cs = score(map[string]int{"m.4": 1})
	if cs["m.4"].Score != 90 || cs["m.4"].Offered || (!cs["m.2"].Offered && !cs["m.3"].Offered) {
		t.Errorf("with m.4 heard: %+v", cs["m.4"])
	}
	for _, part := range []string{"once: answers in any task", "last answer partial", "shared: related to 2 tasks", "never asked", "asked 1 other student(s) in this lesson"} {
		if c := cs["m.4"].Comment; !strings.Contains(c, part) {
			t.Errorf("comment %q lacks %q", c, part)
		}
	}
}

func TestSkippedNotOffered(t *testing.T) {
	PrimaryLoc = time.UTC
	task := &config.Task{ID: "m68k"}
	live := *testTopic("live", 3)
	live.RelatedTasks, live.Ask = []storage.TaskID{"m68k"}, config.AskOnce
	live.Questions[0].Skip, live.Questions[1].Skip = true, true // only live.3 is offered
	gone := *testTopic("gone", 1)
	gone.RelatedTasks, gone.Ask, gone.Skip = []storage.TaskID{"m68k"}, config.AskOnce, true
	user := &storage.UserData{ID: "s1"}

	cands := scoreCandidates(task, []config.Topic{live, gone}, user, recentAsks{}, nil)
	if len(cands) != 1 || cands[0].Ref != "live.3" || !cands[0].Offered {
		t.Fatalf("candidates = %+v, want only live.3", cands)
	}
	if sv := buildSheet(task, []config.Topic{live, gone}, user, recentAsks{}, nil, "", time.Now()); sv.TotalTopics != 1 || sv.ToAsk != 1 {
		t.Errorf("totals: topics %d, to ask %d; a skipped topic is not counted", sv.TotalTopics, sv.ToAsk)
	}
	if hasTopics([]config.Topic{gone}, "m68k") {
		t.Error("a task with only skipped topics has no topics")
	}
}

func TestFavoriteQuestion(t *testing.T) {
	PrimaryLoc = time.UTC
	task := &config.Task{ID: "m68k"}
	topic := *testTopic("m", 3)
	topic.RelatedTasks, topic.Ask = []storage.TaskID{"m68k"}, config.AskOnce
	other := *testTopic("o", 1)
	other.RelatedTasks, other.Ask = []storage.TaskID{"m68k"}, config.AskOnce
	user := &storage.UserData{ID: "s1"}
	favorites := map[string]bool{"m.3": true}

	// New task-bound topics, questions never asked: 40 + 20 + 5 each; the
	// teacher's favorite gets +10, so it is offered for its topic and its
	// topic goes first.
	sv := buildSheet(task, []config.Topic{other, topic}, user, recentAsks{}, favorites, "", time.Now())
	if len(sv.ToAskRows) != 2 || sv.ToAskRows[0].Ref != "m.3" || !sv.ToAskRows[0].Favorite || sv.ToAskRows[1].Favorite {
		t.Fatalf("rows = %+v, want the favorite m.3 first and starred", sv.ToAskRows)
	}
	for _, c := range scoreCandidates(task, []config.Topic{topic}, user, recentAsks{}, favorites) {
		if fav := strings.Contains(c.Comment, "your favorite"); fav != (c.Ref == "m.3") || (fav && c.Score != 75) {
			t.Errorf("%s: score %v, comment %q", c.Ref, c.Score, c.Comment)
		}
	}
}

func TestBuildTaskStrip(t *testing.T) {
	tasks := []config.Task{
		{ID: "lab1", Title: "Lab 1. Seminar"}, {ID: "acc32", Title: "Lab 3. acc32"},
		{ID: "m68k", Title: "Lab 3. m68k"}, {ID: "ask", Title: "Ask a question"},
	}
	records := map[storage.TaskID][]storage.TaskRecord{
		"lab1":  {{Type: storage.ReviewedRecord, AuthorID: "t", StudentID: "s", Content: "12 good"}},
		"acc32": {{Type: storage.ReviewedRecord, AuthorID: "t", StudentID: "s", Content: "0 redo"}},
		"m68k":  {{Type: storage.RegisterRecord, AuthorID: "s", StudentID: "s"}},
	}
	checks := []storage.TopicCheck{
		{Question: "a.1", Result: "ok", TaskID: "m68k"},
		{Question: "a.2", Result: "partial", TaskID: "m68k"},
		{Question: "", Result: "fail", TaskID: "m68k"},
		{Question: "a.1", Result: "ok", TaskID: "acc32"},
	}
	topics := []config.Topic{
		{ID: "a", RelatedTasks: []storage.TaskID{"acc32", "m68k"}, Questions: []config.Question{{Text: "q"}}},
		{ID: "b", RelatedTasks: []storage.TaskID{"lab1"}, Questions: []config.Question{{Text: "q"}}},
	}
	s := buildTaskStrip(tasks, topics, records, checks, "m68k")
	got := []string{}
	for _, c := range s.Chips {
		got = append(got, c.Short+"|"+c.Status)
	}
	// "Ask a question" has no topics: not in the strip.
	want := []string{"Seminar|passed 12", "acc32|not passed", "m68k|queued"}
	if len(got) != len(want) {
		t.Fatalf("chips = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chips = %v, want %v", got, want)
		}
	}
	if m := s.Chips[2]; !m.Current || m.OK != 1 || m.Partial != 1 || m.Fail != 1 {
		t.Errorf("m68k chip = %+v", m)
	}
	if s.Passed != 1 || s.Failed != 1 || s.Queued != 1 || s.NotStarted != 0 {
		t.Errorf("counts = %+v", s)
	}
}

func TestBuildSheet(t *testing.T) {
	PrimaryLoc = time.UTC
	day := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	task := &config.Task{ID: "m68k", Title: "Lab 3. m68k"}
	topic := func(id string, n int, ask string, tasks ...storage.TaskID) config.Topic {
		tp := *testTopic(id, n)
		tp.Ask, tp.RelatedTasks = ask, tasks
		return tp
	}
	once, each := config.AskOnce, config.AskEachTask
	topics := []config.Topic{
		topic("tooling", 2, once, "acc32", "m68k"), // shared, untouched
		topic("mmio", 2, once, "acc32", "m68k"),    // shared, covered in acc32: not offered
		topic("algo", 2, each, "acc32", "m68k"),    // each task: covered in acc32 only
		topic("addr", 2, once, "m68k"),             // ISA-specific, failed
		topic("done", 3, each, "acc32", "m68k"),    // each task, covered here: not offered
		topic("family", 1, once, "acc32", "m68k"),  // shared, failed in acc32
		topic("elsewhere", 1, once, "acc32"),       // not related to m68k
	}
	user := &storage.UserData{ID: "s1", Checks: []storage.TopicCheck{
		{Question: "mmio.1", Text: "q", Result: "ok", TaskID: "acc32", TeacherName: "T1", CreatedAt: day},
		{Question: "algo.2", Text: "q", Result: "ok", TaskID: "acc32", TeacherName: "T1", CreatedAt: day},
		{Question: "family.1", Text: "q", Result: "fail", TaskID: "acc32", TeacherName: "T1", CreatedAt: day},
		{Question: "elsewhere.1", Text: "q", Result: "fail", TaskID: "acc32", TeacherName: "T1", CreatedAt: day},
		{Question: "addr.1", Text: "q", Result: "fail", TaskID: "m68k", TeacherName: "T2", CreatedAt: day},
		{Question: "done.1", Text: "q", Result: "ok", TaskID: "m68k", TeacherName: "T2", CreatedAt: day},
		{Question: "", Text: "own here", Result: "partial", TaskID: "m68k", TeacherName: "T2", CreatedAt: day},
		{Question: "", Text: "own elsewhere", Result: "ok", TaskID: "acc32", TeacherName: "T1", CreatedAt: day},
	}}
	none := recentAsks{Scope: "in 24h"}

	sv := buildSheet(task, topics, user, none, nil, "", day.Add(time.Hour))

	// Asked: answers that count for this task — its own, ask-once topics from
	// other tasks (mmio, family), own questions of this task. algo.2 was
	// answered in acc32 for an each-task topic: it does not count here.
	if len(sv.Asked) != 5 || sv.OK != 2 || sv.Partial != 1 || sv.Fail != 2 {
		t.Fatalf("asked = %+v", sv.Asked)
	}
	for _, r := range sv.Asked {
		if r.Ref == "algo.2" {
			t.Error("an each-task answer from another task is listed as asked")
		}
	}
	if sv.Asked[0].Meta != "11-24 @T1 in acc32" || sv.Asked[4].Topic != "own question" {
		t.Errorf("asked rows: %q, %q", sv.Asked[0].Meta, sv.Asked[4].Topic)
	}

	// To ask: re-check (task-bound addr before shared family) → new (each-task
	// algo before shared tooling); mmio and done are covered.
	rows := sv.ToAskRows
	refs := []string{}
	for _, r := range rows {
		refs = append(refs, r.Ref[:len(r.Ref)-2])
	}
	want := []string{"addr", "family", "algo", "tooling"}
	if len(refs) != len(want) {
		t.Fatalf("to ask = %v, want %v", refs, want)
	}
	for i := range want {
		if refs[i] != want[i] {
			t.Fatalf("to ask = %v, want %v", refs, want)
		}
	}
	if !rows[0].Selected || rows[0].Ref != "addr.2" || rows[0].N != 6 {
		t.Errorf("first row = %+v, want selected addr.2 #6 (the question not failed before)", rows[0])
	}
	// algo is asked in each task: its acc32 answer doesn't cover m68k, and the
	// question already answered there goes last.
	algo := rows[2]
	if algo.Ref != "algo.1" || algo.Note != "asked before in acc32" {
		t.Errorf("algo row = %+v", algo)
	}
	if rows[1].Note != "fail 11-24 in acc32" {
		t.Errorf("family note = %q", rows[1].Note)
	}
	if sv.Covered != 2 || sv.TotalTopics != 6 || sv.ToAsk != 4 {
		t.Errorf("covered %d/%d, to ask %d", sv.Covered, sv.TotalTopics, sv.ToAsk)
	}

	// Recent asks to other students mark the row and push the question down.
	leak := recentAsks{Count: map[string]int{"addr.2": 2}, Scope: "in this lesson"}
	if lv := buildSheet(task, topics, user, leak, nil, "", day); lv.ToAskRows[0].Ref != "addr.1" {
		t.Errorf("with addr.2 asked in the lesson, first = %s, want addr.1", lv.ToAskRows[0].Ref)
	}
	leak.Count["addr.1"] = 1 // both heard: fewer listeners wins, marked
	if lv := buildSheet(task, topics, user, leak, nil, "", day); lv.ToAskRows[0].Ref != "addr.1" || lv.ToAskRows[0].Leak != "asked 1 other student(s) in this lesson" {
		t.Errorf("first = %s, leak note = %q", lv.ToAskRows[0].Ref, lv.ToAskRows[0].Leak)
	}

	// Clicking a row selects it in place: order and numbers stay.
	cv := buildSheet(task, topics, user, none, nil, algo.Ref, day)
	for i, r := range cv.ToAskRows {
		if r.Ref != rows[i].Ref || r.N != rows[i].N || r.Selected != (i == 2) {
			t.Errorf("after selecting algo, row %d = %s #%d selected=%v; the order must not change", i, r.Ref, r.N, r.Selected)
		}
	}

	// Selecting the own-question row closes every question row.
	ov := buildSheet(task, topics, user, none, nil, ownQuestionRef, day)
	if !ov.OwnSelected {
		t.Error("own question row not selected")
	}
	for _, r := range ov.ToAskRows {
		if r.Selected {
			t.Errorf("row %s selected together with the own question", r.Ref)
		}
	}
	if sv.OwnSelected {
		t.Error("own question row selected by default")
	}

	// The comment lists today's answers given in this task only.
	wantComment := "- ✗ q — no answer\n- ✓ q — answered\n- ~ own here — partly answered"
	if sv.Comment != wantComment {
		t.Errorf("comment = %q, want %q", sv.Comment, wantComment)
	}
	if late := buildSheet(task, topics, user, none, nil, "", day.Add(13*time.Hour)); late.Comment != "" {
		t.Errorf("comment next day = %q, want empty", late.Comment)
	}
	// Asked rows carry what a correction needs.
	if r := sv.Asked[2]; r.Ref != "addr.1" || r.Index != 4 || r.At != day.Format(time.RFC3339Nano) {
		t.Errorf("asked row index/at = %d %q", r.Index, r.At)
	}
}
