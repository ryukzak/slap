package handlers

import (
	"hash/fnv"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

// Topic coverage and the prompter's exam sheet (docs/question-catalog.md):
// a strip of the student's tasks, then for the task in focus one numbered list
// — what was already asked, then the questions to ask, sorted. Everything is
// derived from the students' check logs.

// leakWindow: a question asked to any other student within it is pushed down,
// since students share questions right after a defence.
const leakWindow = 24 * time.Hour

// maxCustomQuestionLen bounds a teacher's own question.
const maxCustomQuestionLen = 1000

// Topic status. One OK answer covers a topic; a topic whose latest answer is
// a fail or a partial answer needs a re-check, even if it was covered before.
const (
	topicFailed    = "failed"
	topicUntouched = "untouched"
	topicCovered   = "covered"
)

// Why a question is on the sheet (the topic's status). Covered topics are
// not offered.
const (
	whyRecheck = "re-check"
	whyNew     = "new topic"
)

type topicView struct {
	Topic     *config.Topic
	Status    string
	OKCount   int
	Covered   bool // can be true together with Status == failed
	Last      *storage.TopicCheck
	LastCheck *checkView // Last, ready for display
}

// checkView is a recorded answer with what the prompter shows about it.
type checkView struct {
	storage.TopicCheck
	Date      string // short, e.g. "11-29"
	TaskTitle string // the task it was answered in
}

func newCheckView(c storage.TopicCheck) checkView {
	v := checkView{TopicCheck: c, TaskTitle: c.TaskID}
	loc := PrimaryLoc
	if loc == nil {
		loc = time.UTC
	}
	v.Date = c.CreatedAt.In(loc).Format("01-02")
	if AppConfig != nil {
		if t := AppConfig.GetTask(c.TaskID); t != nil {
			v.TaskTitle = t.Title
		}
	}
	return v
}

func topicChecks(checks []storage.TopicCheck, topicID string) []storage.TopicCheck {
	var out []storage.TopicCheck
	for _, c := range checks {
		if strings.HasPrefix(c.Question, topicID+".") {
			out = append(out, c)
		}
	}
	return out
}

func newTopicView(t *config.Topic, checks []storage.TopicCheck) topicView {
	v := topicView{Topic: t, Status: topicUntouched}
	own := topicChecks(checks, t.ID)
	okRefs := map[string]bool{}
	for _, c := range own {
		if c.Result == storage.CheckOK {
			okRefs[c.Question] = true
		}
	}
	v.OKCount = len(okRefs)
	v.Covered = v.OKCount > 0
	if len(own) > 0 {
		v.Last = &own[len(own)-1]
		lc := newCheckView(*v.Last)
		v.LastCheck = &lc
	}
	switch {
	case v.Last != nil && v.Last.Result != storage.CheckOK:
		v.Status = topicFailed
	case v.Covered:
		v.Status = topicCovered
	}
	return v
}

// taskChip is a task in the prompter's top strip.
type taskChip struct {
	Task    *config.Task
	Short   string // the title after "Lab N. ", e.g. "m68k"
	Status  string // passed 10 / not passed / queued / submitted / dropped / —
	State   string // passed, failed, queued, submitted, dropped, none
	Current bool
	OK      int // answers given in this task
	Partial int
	Fail    int
}

// taskStripView is the top strip with its counts.
type taskStripView struct {
	Chips                                                  []taskChip
	Passed, Failed, Queued, Submitted, Dropped, NotStarted int
}

func shortTitle(title string) string {
	if i := strings.Index(title, ". "); i >= 0 && i+2 < len(title) {
		return title[i+2:]
	}
	return title
}

// hasTopics reports whether any active (not skipped) topic is related to the
// task.
func hasTopics(topics []config.Topic, taskID storage.TaskID) bool {
	for i := range topics {
		if topics[i].IsRelated(taskID) && topics[i].Active() {
			return true
		}
	}
	return false
}

// buildTaskStrip lists the tasks that have questions (related topics) with
// the student's status, score and answers given in each. records are per
// task, newest first.
func buildTaskStrip(tasks []config.Task, topics []config.Topic, records map[storage.TaskID][]storage.TaskRecord, checks []storage.TopicCheck, current storage.TaskID) taskStripView {
	var s taskStripView
	for i := range tasks {
		t := &tasks[i]
		if !hasTopics(topics, t.ID) {
			continue
		}
		c := taskChip{Task: t, Short: shortTitle(t.Title), Status: "—", State: "none", Current: t.ID == current}
		if recs := records[t.ID]; len(recs) > 0 {
			switch recs[0].Type {
			case storage.ReviewedRecord, storage.CheckedElsewhereRecord:
				score := buildTaskSummary(recs).Score
				if score == "0" {
					c.Status, c.State = "not passed", "failed"
				} else {
					c.Status, c.State = strings.TrimSpace("passed "+score), "passed"
				}
			case storage.RegisterRecord:
				c.Status, c.State = "queued", "queued"
			case storage.SubmitRecord:
				c.Status, c.State = "submitted", "submitted"
			case storage.RevokeRecord:
				c.Status, c.State = "dropped", "dropped"
			}
		}
		for _, ch := range checks {
			if ch.TaskID != t.ID {
				continue
			}
			switch ch.Result {
			case storage.CheckOK:
				c.OK++
			case storage.CheckPartial:
				c.Partial++
			default:
				c.Fail++
			}
		}
		switch c.State {
		case "passed":
			s.Passed++
		case "failed":
			s.Failed++
		case "queued":
			s.Queued++
		case "submitted":
			s.Submitted++
		case "dropped":
			s.Dropped++
		default:
			s.NotStarted++
		}
		s.Chips = append(s.Chips, c)
	}
	return s
}

// sheetRow is one numbered line of the exam sheet: an answer already given,
// or a question to ask.
type sheetRow struct {
	N      int
	Index  int    // asked rows: position in the student's check log
	At     string // asked rows: CreatedAt, guards a correction against a stale page
	Ref    string // "" for the teacher's own question
	Text   string
	Topic  string
	Result string // asked rows: ok / partial / fail
	Meta   string // asked rows: "11-24 @T2", plus " in <task>" when asked elsewhere, plus a correction
	Why    string // rows to ask: re-check / continue / new topic
	Note   string // rows to ask: the reason in detail
	Leak   string // rows to ask: "asked 2 other students in this lesson"
	// Favorite: rows to ask, the teacher marked the question with ★.
	Favorite bool
	// Selected: the row to ask now — opened with the answer buttons.
	Selected bool
}

// recentAsks counts, per question, how many other students were asked it
// recently; Scope says what "recently" was ("in this lesson", "in 24h").
type recentAsks struct {
	Count map[string]int
	Scope string
	// For the scoring page: where the counts come from.
	Lesson   *storage.Lesson // the current lesson, nil for the 24h fallback
	Since    time.Time       // answers counted from this moment
	Students int             // other students whose answers were counted
}

// sheetView is the prompter's exam sheet for one task.
type sheetView struct {
	Task      *config.Task
	Asked     []sheetRow
	ToAskRows []sheetRow // by score; one of them is Selected
	// OwnSelected: the teacher's own question row is open instead.
	OwnSelected          bool
	OK, Partial, Fail    int
	Covered, TotalTopics int
	ToAsk                int
	// Comment is a suggested review text: today's answers in this task.
	Comment string
}

// ownQuestionRef selects the teacher's own question row on the sheet.
const ownQuestionRef = "own"

// commentWindow bounds which answers go into the suggested review comment:
// roughly "this defence".
const commentWindow = 12 * time.Hour

var resultWords = map[string]string{
	storage.CheckOK:      "answered",
	storage.CheckPartial: "partly answered",
	storage.CheckFail:    "no answer",
}

var resultMarks = map[string]string{storage.CheckOK: "✓", storage.CheckPartial: "~", storage.CheckFail: "✗"}

// stableRand seeds question choice per student and topic, so the sheet keeps
// its order between reloads and an answer in one topic doesn't reshuffle the
// others.
func stableRand(studentID storage.UserID, topicID string) *rand.Rand {
	a, b := fnv.New64a(), fnv.New64a()
	_, _ = a.Write([]byte(studentID))
	_, _ = b.Write([]byte(topicID))
	return rand.New(rand.NewPCG(a.Sum64(), b.Sum64()))
}

// topicLabel is "<group> · <title>", or the title alone.
func topicLabel(t *config.Topic) string {
	if t.Group == "" {
		return t.Title
	}
	return t.Group + " · " + t.Title
}

// checksIn returns the checks recorded in the task.
func checksIn(checks []storage.TopicCheck, taskID storage.TaskID) []storage.TopicCheck {
	var out []storage.TopicCheck
	for _, c := range checks {
		if c.TaskID == taskID {
			out = append(out, c)
		}
	}
	return out
}

// candidate is a question of a topic related to the task, scored by the
// prompter's objective function: Score = Σ Values[f] × weight(f) over
// config.ScoringFeatures.
type candidate struct {
	Topic   *config.Topic
	Ref     string
	Text    string
	Values  []float64 // aligned with config.ScoringFeatures
	Score   float64
	Comment string // how the values were derived
	// First marks the first candidate of its topic (for per-topic counts);
	// Covered: the topic has enough OK answers (it may still need a re-check);
	// Done: covered and not failed since, so the topic is not offered;
	// Offered: the topic's best question, shown on the sheet.
	First, Covered, Done, Offered bool
	Row                           sheetRow // the sheet row, if offered
	tie                           int      // per-student stable tie-break
	order                         int      // catalogue order
}

// scoringWeights returns the configured scoring weights, or the defaults.
func scoringWeights() map[string]float64 {
	if AppConfig != nil && AppConfig.TopicScoring != nil {
		return AppConfig.TopicScoring
	}
	return config.DefaultScoring
}

// sortByScore orders candidates by score, highest first; ties keep the
// catalogue order.
func sortByScore(cs []candidate) {
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].Score > cs[b].Score })
}

// scoreCandidates scores every question of every topic related to the task.
// A topic's status uses the answers in its coverage scope ("per-task": this
// task only, "once": any task); a question's history uses all the student's
// answers. favorites are the teacher's own favorite question refs. Within a
// topic the best-scoring question is offered (ties broken per student,
// stably), unless the topic is covered.
func scoreCandidates(task *config.Task, topics []config.Topic, user *storage.UserData, recent recentAsks, favorites map[string]bool) []candidate {
	weights := scoringWeights()
	lastByRef := map[string]storage.TopicCheck{}
	for _, c := range user.Checks {
		lastByRef[c.Question] = c
	}
	inTask := checksIn(user.Checks, task.ID)

	var all []candidate
	order := 0
	for ti := range topics {
		t := &topics[ti]
		if !t.IsRelated(task.ID) || !t.Active() {
			continue
		}
		scope, scopeName := user.Checks, "ask once: answers in any task"
		if t.Ask == config.AskEachTask {
			scope, scopeName = inTask, "ask each-task: answers in this task"
		}
		v := newTopicView(t, scope)

		topicVals := map[string]float64{}
		row := sheetRow{Topic: topicLabel(t)}
		var why string
		switch v.Status {
		case topicFailed:
			topicVals["recheck"] = 1
			row.Why, row.Note = whyRecheck, v.LastCheck.Result+" "+v.LastCheck.Date
			why = "last answer " + v.LastCheck.Result + " " + v.LastCheck.Date
		case topicUntouched:
			topicVals["new_topic"] = 1
			row.Why, why = whyNew, "no answers"
		default:
			topicVals["covered"] = 1
			why = "covered " + v.LastCheck.Date
		}
		if v.LastCheck != nil && v.LastCheck.TaskID != task.ID && v.LastCheck.TaskTitle != "" {
			row.Note += " in " + v.LastCheck.TaskTitle
			why += " in " + v.LastCheck.TaskTitle
		}
		if v.Status == topicUntouched && t.Ask == config.AskEachTask {
			if other := newTopicView(t, user.Checks); other.LastCheck != nil {
				row.Note = "asked before in " + other.LastCheck.TaskTitle
				why += " (answered before in " + other.LastCheck.TaskTitle + ")"
			}
		}
		bound := "shared: related to " + strconv.Itoa(len(t.RelatedTasks)) + " tasks"
		if t.TaskBound() {
			topicVals["task_bound"] = 1
			bound = "task-bound: asked in each task"
			if t.Ask != config.AskEachTask {
				bound = "task-bound: related to this task only"
			}
		}
		topicComment := "topic (" + scopeName + "): " + why + "; " + bound

		rnd := stableRand(user.ID, t.ID)
		var group []candidate
		for qi := range t.Questions {
			if t.Questions[qi].Skip {
				continue
			}
			ref := t.QuestionRef(qi)
			vals := map[string]float64{}
			for k, x := range topicVals {
				vals[k] = x
			}
			qComment := "question: never asked"
			if last, ok := lastByRef[ref]; !ok {
				vals["never_asked"] = 1
			} else {
				cv := newCheckView(last)
				qComment = "question: last " + last.Result + " " + cv.Date
				if cv.TaskTitle != "" {
					qComment += " in " + cv.TaskTitle
				}
				if last.Result == storage.CheckOK {
					vals["answered_ok_before"] = 1
				} else {
					vals["failed_before"] = 1
				}
			}
			if n := recent.Count[ref]; n > 0 {
				vals["heard_recently"] = float64(n)
				qComment += "; asked " + strconv.Itoa(n) + " other student(s) " + recent.Scope
			}
			if favorites[ref] {
				vals["favorite"] = 1
				qComment += "; your favorite"
			}

			c := candidate{Topic: t, Ref: ref, Text: t.Questions[qi].Text, Covered: v.Covered, Done: v.Status == topicCovered, tie: rnd.Int(), order: order}
			order++
			for _, f := range config.ScoringFeatures {
				c.Values = append(c.Values, vals[f])
				c.Score += vals[f] * weights[f]
			}
			c.Comment = topicComment + "; " + qComment
			c.Row = row
			c.Row.Ref, c.Row.Text, c.Row.Favorite = ref, t.Questions[qi].Text, favorites[ref]
			if n := recent.Count[ref]; n > 0 {
				c.Row.Leak = "asked " + strconv.Itoa(n) + " other student(s) " + recent.Scope
			}
			group = append(group, c)
		}
		sort.SliceStable(group, func(a, b int) bool {
			if group[a].Score != group[b].Score {
				return group[a].Score > group[b].Score
			}
			return group[a].tie < group[b].tie
		})
		group[0].Offered = v.Status != topicCovered
		for i := range group {
			group[i].First = i == 0
		}
		all = append(all, group...)
	}
	return all
}

// buildSheet prepares the exam sheet for the task: every answer that counts
// for it (its own checks, answers to its ask-once topics from other tasks,
// own questions asked in it), then the best-scoring question of every related
// topic that is not covered, sorted by score (see scoreCandidates; favorites
// are the teacher's favorite question refs). nowRef
// selects the question to ask now (default: the first; ownQuestionRef: the
// teacher's own question row); selecting doesn't change the order. The comment lists
// the answers given in this task within commentWindow of now.
func buildSheet(task *config.Task, topics []config.Topic, user *storage.UserData, recent recentAsks, favorites map[string]bool, nowRef string, now time.Time) sheetView {
	sv := sheetView{Task: task}
	related := map[string]*config.Topic{}
	for i := range topics {
		if topics[i].IsRelated(task.ID) {
			related[topics[i].ID] = &topics[i]
		}
	}

	var comment []string
	for i, c := range user.Checks {
		topicTitle := "own question"
		if c.Question != "" {
			t := related[c.Question[:max(strings.LastIndex(c.Question, "."), 0)]]
			// Only answers that count for this task: an each-task topic
			// answered in another task does not.
			if t == nil || (t.Ask == config.AskEachTask && c.TaskID != task.ID) {
				continue
			}
			topicTitle = topicLabel(t)
		} else if c.TaskID != task.ID {
			continue
		}
		v := newCheckView(c)
		meta := v.Date + " @" + c.TeacherName
		if c.TaskID != task.ID && v.TaskTitle != "" {
			meta += " in " + v.TaskTitle
		}
		if c.ChangedAt != nil {
			meta += " · changed by @" + c.ChangedBy + " " + newCheckView(storage.TopicCheck{CreatedAt: *c.ChangedAt}).Date
		}
		sv.Asked = append(sv.Asked, sheetRow{
			N: len(sv.Asked) + 1, Index: i, At: c.CreatedAt.Format(time.RFC3339Nano),
			Ref: c.Question, Text: c.Text, Topic: topicTitle, Result: c.Result, Meta: meta,
		})
		if c.TaskID == task.ID && now.Sub(c.CreatedAt) <= commentWindow {
			comment = append(comment, "- "+resultMarks[c.Result]+" "+c.Text+" — "+resultWords[c.Result])
		}
		switch c.Result {
		case storage.CheckOK:
			sv.OK++
		case storage.CheckPartial:
			sv.Partial++
		default:
			sv.Fail++
		}
	}

	cands := scoreCandidates(task, topics, user, recent, favorites)
	var toAsk []candidate
	for _, c := range cands {
		if c.First {
			sv.TotalTopics++
			if c.Covered {
				sv.Covered++
			}
		}
		if c.Offered {
			toAsk = append(toAsk, c)
		}
	}
	sortByScore(toAsk)
	sv.Comment = strings.Join(comment, "\n")

	sv.ToAsk = len(toAsk)
	sv.OwnSelected = nowRef == ownQuestionRef
	selected := 0
	if sv.OwnSelected {
		selected = -1
	}
	for i := range toAsk {
		if toAsk[i].Row.Ref == nowRef {
			selected = i
		}
	}
	for i, c := range toAsk {
		row := c.Row
		row.N = len(sv.Asked) + i + 1
		row.Selected = i == selected
		sv.ToAskRows = append(sv.ToAskRows, row)
	}
	return sv
}

// PrompterScoringHandler renders the scoring debug page for a student and
// `task`: every candidate question with its feature values, the weights, the
// score, whether the sheet shows it, and how the values were derived.
func PrompterScoringHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	dbUser, err := DB.GetUser(mux.Vars(r)["userID"])
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	task := AppConfig.GetTask(r.URL.Query().Get("task"))
	if task == nil {
		http.Error(w, "Unknown task", http.StatusNotFound)
		return
	}
	weights := scoringWeights()
	recent := recentQuestions(dbUser.ID, task.ID, time.Now())
	cands := scoreCandidates(task, AppConfig.Topics, dbUser, recent, favoriteQuestions(sessionUser.ID))
	sortByScore(cands)

	type column struct {
		Name   string
		Weight string
		Help   string // shown on hover
	}
	type row struct {
		N                                        int
		Text, Topic, Ref, Status, Score, Comment string
		Offered                                  bool
		Cells                                    []string
	}
	num := func(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }
	var cols []column
	for _, f := range config.ScoringFeatures {
		cols = append(cols, column{Name: f, Weight: num(weights[f]), Help: config.ScoringFeatureHelp[f]})
	}
	var rows []row
	for i, c := range cands {
		rw := row{N: i + 1, Text: c.Text, Topic: topicLabel(c.Topic), Ref: c.Ref, Score: num(c.Score), Comment: c.Comment, Offered: c.Offered}
		switch {
		case c.Offered:
			rw.Status = "shown"
		case c.Done:
			rw.Status = "covered"
		default:
			rw.Status = "alternative"
		}
		for fi, f := range config.ScoringFeatures {
			cell := ""
			if v := c.Values[fi]; v != 0 {
				contribution := v * weights[f]
				sign := "+"
				if contribution < 0 {
					sign = ""
				}
				cell = num(v) + " (" + sign + num(contribution) + ")"
			}
			rw.Cells = append(rw.Cells, cell)
		}
		rows = append(rows, rw)
	}

	// The input the scores are computed from.
	now := time.Now()
	var overridden []string
	for _, f := range config.ScoringFeatures {
		if weights[f] != config.DefaultScoring[f] {
			overridden = append(overridden, f+" = "+num(weights[f])+" (default "+num(config.DefaultScoring[f])+")")
		}
	}
	others := "anyone, in the last 24h (no current lesson for this task)"
	if l := recent.Lesson; l != nil {
		others = "this lesson: " + l.DateTime.In(PrimaryLoc).Format("01-02 15:04") + " @" + l.TeacherName +
			", " + strconv.Itoa(len(l.EnrolledTasks)) + " enrolled"
	}
	type heard struct {
		Ref, Text string
		Count     int
	}
	var heardList []heard
	for ref, n := range recent.Count {
		text := ref
		if _, q, ok := AppConfig.LookupQuestion(ref); ok {
			text = q.Text
		}
		heardList = append(heardList, heard{Ref: ref, Text: text, Count: n})
	}
	sort.Slice(heardList, func(a, b int) bool {
		if heardList[a].Count != heardList[b].Count {
			return heardList[a].Count > heardList[b].Count
		}
		return heardList[a].Ref < heardList[b].Ref
	})
	type answer struct {
		Date, Teacher, Task, Ref, Result, Text, Use string
	}
	var answers []answer
	for _, c := range dbUser.Checks {
		v := newCheckView(c)
		a := answer{Date: c.CreatedAt.In(PrimaryLoc).Format("01-02 15:04"), Teacher: c.TeacherName, Task: v.TaskTitle, Ref: c.Question, Result: c.Result, Text: c.Text}
		t, _, ok := AppConfig.LookupQuestion(c.Question)
		switch {
		case c.Question == "":
			a.Ref, a.Use = "own", "own question: not scored"
		case !ok:
			a.Use = "unknown question: ignored"
		case !t.IsRelated(task.ID):
			a.Use = "topic not related to this task: ignored"
		case t.Ask == config.AskEachTask && c.TaskID != task.ID:
			a.Use = "each-task topic: question history only, not topic status"
		default:
			a.Use = "topic status and question history"
		}
		answers = append(answers, a)
	}

	renderPage(w, r, "templates/prompter_scoring.html", struct {
		Username    string
		TaskTitle   string
		Now         string
		RecentScope string
		Others      string
		Since       string
		Students    int
		Overridden  []string
		Heard       []heard
		Answers     []answer
		Columns     []column
		Rows        []row
	}{
		Username: dbUser.Username, TaskTitle: task.Title, Now: now.In(PrimaryLoc).Format("2006-01-02 15:04"),
		RecentScope: recent.Scope, Others: others, Since: recent.Since.In(PrimaryLoc).Format("01-02 15:04"),
		Students: recent.Students, Overridden: overridden, Heard: heardList, Answers: answers,
		Columns: cols, Rows: rows,
	})
}

// recentQuestions counts, per question, how many other students were asked
// it recently: in the student's current lesson for the task — its enrolled
// students, since the lesson's check window opened — or, without a current
// lesson, anyone within leakWindow.
func recentQuestions(studentID storage.UserID, taskID storage.TaskID, now time.Time) recentAsks {
	recent := recentAsks{Count: map[string]int{}}
	count := func(u *storage.UserData, since time.Time) {
		if u.ID == studentID {
			return
		}
		counted := false
		for _, c := range u.Checks {
			if c.Question != "" && !c.CreatedAt.Before(since) {
				recent.Count[c.Question]++
				counted = true
			}
		}
		if counted {
			recent.Students++
		}
	}

	if lesson := currentLesson(studentID, taskID, now); lesson != nil {
		recent.Scope, recent.Lesson = "in this lesson", lesson
		before, _ := AppConfig.GetLessonCheckWindow()
		since := lesson.DateTime.Add(-before)
		recent.Since = since
		seen := map[storage.UserID]bool{}
		for _, e := range append(lesson.EnrolledTasks, lesson.PreviousEnrolledTasks...) {
			if seen[e.StudentID] {
				continue
			}
			seen[e.StudentID] = true
			if u, err := DB.GetUser(e.StudentID); err == nil {
				count(u, since)
			}
		}
		return recent
	}

	recent.Scope, recent.Since = "in 24h", now.Add(-leakWindow)
	users, err := DB.ListUsers()
	if err != nil {
		log.Printf("action=recent_questions error=%v", err)
		return recent
	}
	for _, u := range users {
		count(u, now.Add(-leakWindow))
	}
	return recent
}

// currentLesson returns the lesson the student's latest record for the task
// belongs to, if that lesson's check window is open now.
func currentLesson(studentID storage.UserID, taskID storage.TaskID, now time.Time) *storage.Lesson {
	records, err := DB.ListTaskRecords(studentID, taskID)
	if err != nil {
		return nil
	}
	for _, r := range records {
		if r.LessonID == "" {
			continue
		}
		lesson, err := DB.GetLesson(r.LessonID)
		if err != nil {
			return nil
		}
		before, after := AppConfig.GetLessonCheckWindow()
		if now.Before(lesson.DateTime.Add(-before)) || now.After(lesson.DateTime.Add(after)) {
			return nil
		}
		return lesson
	}
	return nil
}

// PrompterCheckHandler records an answer (ok / partial / fail) to a catalogue
// question (`question` = "<topic-id>.<n>") or to the teacher's own question
// (`custom` text), asked in `task`.
func PrompterCheckHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	userID := mux.Vars(r)["userID"]
	if _, err := DB.GetUser(userID); err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	ref, result, taskID := r.FormValue("question"), r.FormValue("result"), r.FormValue("task")
	if result != storage.CheckOK && result != storage.CheckPartial && result != storage.CheckFail {
		http.Error(w, "Unknown result", http.StatusBadRequest)
		return
	}
	if AppConfig.GetTask(taskID) == nil {
		http.Error(w, "Unknown task", http.StatusBadRequest)
		return
	}
	var text string
	if ref == "" {
		text = strings.TrimSpace(r.FormValue("custom"))
		if text == "" || len(text) > maxCustomQuestionLen {
			http.Error(w, "A custom question needs text", http.StatusBadRequest)
			return
		}
	} else {
		_, question, ok := AppConfig.LookupQuestion(ref)
		if !ok {
			http.Error(w, "Unknown question", http.StatusBadRequest)
			return
		}
		text = question.Text
	}
	check := storage.TopicCheck{
		Question:    ref,
		Text:        text,
		Result:      result,
		TaskID:      taskID,
		TeacherID:   sessionUser.ID,
		TeacherName: sessionUser.Username,
	}
	if err := DB.AddTopicCheck(userID, check); err != nil {
		log.Printf("action=add_topic_check teacher=%s user=%s error=%v", sessionUser.ID, userID, err)
		http.Error(w, "Failed to record check", http.StatusInternalServerError)
		return
	}
	log.Printf("action=add_topic_check teacher=%s user=%s question=%s result=%s", sessionUser.ID, userID, ref, result)
	next := prompterUserURL(userID, taskID)
	if ref == "" {
		next += "&now=" + ownQuestionRef // keep the own-question row open for the next one
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// PrompterCheckChangeHandler corrects the result of an answer already
// recorded: the `index`-th check of the student, created `at`.
func PrompterCheckChangeHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	userID := mux.Vars(r)["userID"]
	index, err := strconv.Atoi(mux.Vars(r)["index"])
	if err != nil {
		http.Error(w, "Bad check index", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	result, taskID := r.FormValue("result"), r.FormValue("task")
	at, err := time.Parse(time.RFC3339Nano, r.FormValue("at"))
	if err != nil || (result != storage.CheckOK && result != storage.CheckPartial && result != storage.CheckFail) {
		http.Error(w, "Bad result or check time", http.StatusBadRequest)
		return
	}
	if err := DB.UpdateTopicCheckResult(userID, index, at, result, sessionUser.Username); err != nil {
		log.Printf("action=change_topic_check teacher=%s user=%s index=%d error=%v", sessionUser.ID, userID, index, err)
		http.Error(w, "Check not found", http.StatusConflict)
		return
	}
	log.Printf("action=change_topic_check teacher=%s user=%s index=%d result=%s", sessionUser.ID, userID, index, result)
	http.Redirect(w, r, prompterUserURL(userID, taskID), http.StatusSeeOther)
}

// PrompterCheckDeleteHandler deletes an answer recorded by mistake: the
// `index`-th check of the student, created `at`.
func PrompterCheckDeleteHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	userID := mux.Vars(r)["userID"]
	index, err := strconv.Atoi(mux.Vars(r)["index"])
	if err != nil {
		http.Error(w, "Bad check index", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	at, err := time.Parse(time.RFC3339Nano, r.FormValue("at"))
	if err != nil {
		http.Error(w, "Bad check time", http.StatusBadRequest)
		return
	}
	deleted, err := DB.DeleteTopicCheck(userID, index, at)
	if err != nil {
		log.Printf("action=delete_topic_check teacher=%s user=%s index=%d error=%v", sessionUser.ID, userID, index, err)
		http.Error(w, "Check not found", http.StatusConflict)
		return
	}
	log.Printf("action=delete_topic_check teacher=%s user=%s index=%d question=%s result=%s by=%s at=%s",
		sessionUser.ID, userID, index, deleted.Question, deleted.Result, deleted.TeacherID, deleted.CreatedAt.Format(time.RFC3339))
	http.Redirect(w, r, prompterUserURL(userID, r.FormValue("task")), http.StatusSeeOther)
}

// favoriteQuestions returns the teacher's favorite question refs.
func favoriteQuestions(teacherID storage.UserID) map[string]bool {
	favorites := map[string]bool{}
	teacher, err := DB.GetUser(teacherID)
	if err != nil {
		return favorites
	}
	for _, ref := range teacher.FavoriteQuestions {
		favorites[ref] = true
	}
	return favorites
}

// FavoriteQuestionHandler marks (`on` = 1) or unmarks a catalog `question`
// as the teacher's favorite and answers with the updated ★ button.
func FavoriteQuestionHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	ref, on := r.FormValue("question"), r.FormValue("on") == "1"
	if _, _, ok := AppConfig.LookupQuestion(ref); !ok {
		http.Error(w, "Unknown question", http.StatusBadRequest)
		return
	}
	if err := DB.SetFavoriteQuestion(sessionUser.ID, ref, on); err != nil {
		log.Printf("action=favorite_question teacher=%s question=%s error=%v", sessionUser.ID, ref, err)
		http.Error(w, "Failed to save the favorite", http.StatusInternalServerError)
		return
	}
	log.Printf("action=favorite_question teacher=%s question=%s on=%v", sessionUser.ID, ref, on)
	renderPartial(w, "favorite_button", struct {
		Ref      string
		Favorite bool
	}{ref, on})
}

func prompterUserURL(userID storage.UserID, taskID string) string {
	u := "/prompter/user/" + url.PathEscape(userID)
	if taskID != "" {
		u += "?task=" + url.QueryEscape(taskID)
	}
	return u
}

func renderPartial(w http.ResponseWriter, name string, data any) {
	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	w.Header().Set("Content-Type", "text/html")
	if err := t.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error (%s): %v", name, err)
	}
}
