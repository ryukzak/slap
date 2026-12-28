package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

// Question statistics (/questions, teacher-only): every catalog
// question with how often it was asked and how it was answered, across all
// students; per topic, how many students cover it; per teacher, their answer
// counts; and the teachers' own questions.

// resultCounts counts answers by result.
type resultCounts struct {
	Asked, OK, Partial, Fail int
}

func (c *resultCounts) add(result string) {
	c.Asked++
	switch result {
	case storage.CheckOK:
		c.OK++
	case storage.CheckPartial:
		c.Partial++
	case storage.CheckFail:
		c.Fail++
	}
}

// OKPercent is the share of OK answers, "" when nothing was asked.
func (c resultCounts) OKPercent() string {
	if c.Asked == 0 {
		return ""
	}
	return strconv.Itoa(c.OK*100/c.Asked) + "%"
}

type questionStat struct {
	Ref, Text string
	Skip      bool
	Favorite  bool // the viewing teacher's ★
	resultCounts
	Students int    // students asked the question
	Last     string // date of the latest answer, e.g. "12-17"
}

type topicStat struct {
	Topic  *config.Topic
	Active bool
	resultCounts
	// Students asked any question of the topic; for an each-task topic,
	// student-task pairs. Covered / Recheck split them by the topic status.
	Students, Covered, Recheck int
	Questions                  []questionStat
}

type categoryStat struct {
	Name, Ask, Tasks string
	Topics           []topicStat
}

type teacherStat struct {
	Name string
	resultCounts
	Students int
}

type ownQuestionStat struct {
	Date, Teacher, Student, StudentID, Task, Result, Text string
	at                                                    time.Time
}

type questionStatsView struct {
	Total      resultCounts
	Students   int // students with at least one answer
	Unknown    int // answers to questions no longer in the catalog
	Categories []categoryStat
	Teachers   []teacherStat
	Own        []ownQuestionStat
}

func taskTitleOf(id storage.TaskID) string {
	if AppConfig != nil {
		if t := AppConfig.GetTask(id); t != nil {
			return t.Title
		}
	}
	return id
}

// buildQuestionStats counts the answers of all users; favorites are the
// viewing teacher's favorite question refs.
func buildQuestionStats(topics []config.Topic, users []*storage.UserData, favorites map[string]bool) questionStatsView {
	var v questionStatsView
	loc := PrimaryLoc
	if loc == nil {
		loc = time.UTC
	}
	day := func(t time.Time) string { return t.In(loc).Format("01-02") }

	type questionAcc struct {
		resultCounts
		students map[storage.UserID]bool
		last     time.Time
	}
	refs := map[string]*questionAcc{}
	for i := range topics {
		for qi := range topics[i].Questions {
			refs[topics[i].QuestionRef(qi)] = &questionAcc{students: map[storage.UserID]bool{}}
		}
	}
	type teacherAcc struct {
		teacherStat
		students map[storage.UserID]bool
	}
	teachers := map[storage.UserID]*teacherAcc{}

	for _, u := range users {
		if len(u.Checks) > 0 {
			v.Students++
		}
		for _, c := range u.Checks {
			v.Total.add(c.Result)
			t := teachers[c.TeacherID]
			if t == nil {
				t = &teacherAcc{students: map[storage.UserID]bool{}}
				teachers[c.TeacherID] = t
			}
			t.Name = c.TeacherName
			t.add(c.Result)
			t.students[u.ID] = true

			if c.Question == "" {
				v.Own = append(v.Own, ownQuestionStat{
					Date: day(c.CreatedAt), Teacher: c.TeacherName, Student: u.Username, StudentID: u.ID,
					Task: shortTitle(taskTitleOf(c.TaskID)), Result: c.Result, Text: c.Text, at: c.CreatedAt,
				})
				continue
			}
			q := refs[c.Question]
			if q == nil {
				v.Unknown++
				continue
			}
			q.add(c.Result)
			q.students[u.ID] = true
			if c.CreatedAt.After(q.last) {
				q.last = c.CreatedAt
			}
		}
	}

	for i := range topics {
		t := &topics[i]
		ts := topicStat{Topic: t, Active: t.Active()}
		for qi, q := range t.Questions {
			ref := t.QuestionRef(qi)
			acc := refs[ref]
			qs := questionStat{Ref: ref, Text: q.Text, Skip: q.Skip, Favorite: favorites[ref], resultCounts: acc.resultCounts, Students: len(acc.students)}
			if !acc.last.IsZero() {
				qs.Last = day(acc.last)
			}
			ts.Asked += acc.Asked
			ts.OK += acc.OK
			ts.Partial += acc.Partial
			ts.Fail += acc.Fail
			ts.Questions = append(ts.Questions, qs)
		}
		count := func(checks []storage.TopicCheck) {
			tv := newTopicView(t, checks)
			if tv.Last == nil {
				return
			}
			ts.Students++
			switch tv.Status {
			case topicCovered:
				ts.Covered++
			case topicFailed:
				ts.Recheck++
			}
		}
		for _, u := range users {
			if t.Ask == config.AskEachTask {
				for _, task := range t.RelatedTasks {
					count(checksIn(u.Checks, task))
				}
			} else {
				count(u.Checks)
			}
		}

		// Topics of one category are consecutive in the catalog.
		var tasks []string
		for _, id := range t.RelatedTasks {
			tasks = append(tasks, shortTitle(taskTitleOf(id)))
		}
		name, taskList := t.Group, strings.Join(tasks, ", ")
		if n := len(v.Categories); n == 0 || v.Categories[n-1].Name != name || v.Categories[n-1].Tasks != taskList {
			v.Categories = append(v.Categories, categoryStat{Name: name, Ask: t.Ask, Tasks: taskList})
		}
		last := &v.Categories[len(v.Categories)-1]
		last.Topics = append(last.Topics, ts)
	}

	for _, t := range teachers {
		t.Students = len(t.students)
		v.Teachers = append(v.Teachers, t.teacherStat)
	}
	sort.Slice(v.Teachers, func(a, b int) bool {
		if v.Teachers[a].Asked != v.Teachers[b].Asked {
			return v.Teachers[a].Asked > v.Teachers[b].Asked
		}
		return v.Teachers[a].Name < v.Teachers[b].Name
	})

	sort.SliceStable(v.Own, func(a, b int) bool { return v.Own[a].at.After(v.Own[b].at) })
	return v
}

// QuestionStatsHandler renders the question statistics page.
func QuestionStatsHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	users, err := DB.ListUsers()
	if err != nil {
		httpError(w, r, "Failed to list users", http.StatusInternalServerError)
		return
	}
	renderPage(w, r, "templates/questions.html", buildQuestionStats(AppConfig.Topics, users, favoriteQuestions(sessionUser.ID)))
}
