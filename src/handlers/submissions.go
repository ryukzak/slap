package handlers

import (
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
	"github.com/ryukzak/slap/src/util"
)

// Scored submissions (/submissions, teacher-only): pick a task, then a
// variant, and read what each scored student submitted for it, one under
// another, to spot copied work.

// noVariant is the variant query value for students with no assigned variant.
const noVariant = "-"

type submissionRow struct {
	N           int
	StudentID   storage.UserID
	StudentName string
	Score       string
	SubmitAt    time.Time
	Content     string
}

// submissionGroup is the rows of one variant; Variant is "" for students with
// no assigned variant. Assigned counts the students who have the variant.
type submissionGroup struct {
	Variant  string
	Assigned int
	Rows     []submissionRow
}

// submissionOption is one choice in the task or variant row; Count is
// "scored/students", e.g. "3/13".
type submissionOption struct {
	Label, Count, Href string
	Active             bool
}

type submissionsView struct {
	Tasks    []submissionOption
	Task     *config.Task
	Variants []submissionOption
	Groups   []submissionGroup
	// Shown is how many rows the variant filter lets through, of Total scored
	// submissions of the task.
	Shown, Total int
}

// scoredSubmission returns, for newest-first records, the score of the latest
// teacher review that has one and the student's own record that review
// responded to. ok is false when the task was never scored.
func scoredSubmission(records []storage.TaskRecord) (score string, submission storage.TaskRecord, ok bool) {
	for i, r := range records {
		if r.Type != storage.ReviewedRecord || r.AuthorID == r.StudentID {
			continue
		}
		s := util.ExtractScore(r.Content)
		if s == "" {
			continue
		}
		for _, older := range records[i+1:] {
			if older.AuthorID == older.StudentID {
				return s, older, true
			}
		}
		break
	}
	return "", storage.TaskRecord{}, false
}

// variantLess orders variants numerically when both are numbers, otherwise as
// text; no variant ("") goes last.
func variantLess(a, b string) bool {
	if a == "" || b == "" {
		return b == "" && a != ""
	}
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		return na < nb
	}
	return a < b
}

func scoredOf(scored, students int) string {
	return strconv.Itoa(scored) + "/" + strconv.Itoa(students)
}

func submissionsHref(taskID storage.TaskID, variant string) string {
	q := url.Values{"task": {taskID}}
	if variant != "" {
		q.Set("variant", variant)
	}
	return "?" + q.Encode()
}

// buildSubmissions lists the scored submissions of taskID, grouped by variant
// and narrowed to variant ("" for all, noVariant for students without one).
// Every choice counts scored submissions out of its students. An unknown
// taskID shows only the task choice.
func buildSubmissions(cfg *config.Config, users []*storage.UserData, userRecords map[storage.UserID]map[storage.TaskID][]storage.TaskRecord, taskID storage.TaskID, variant string) submissionsView {
	var v submissionsView
	for i := range cfg.Tasks {
		t := &cfg.Tasks[i]
		n := 0
		for _, u := range users {
			if _, _, ok := scoredSubmission(userRecords[u.ID][t.ID]); ok {
				n++
			}
		}
		v.Tasks = append(v.Tasks, submissionOption{
			Label:  t.Title,
			Count:  scoredOf(n, len(users)),
			Href:   submissionsHref(t.ID, ""),
			Active: t.ID == taskID,
		})
		if t.ID == taskID {
			v.Task = t
		}
	}
	if v.Task == nil {
		return v
	}

	groups := map[string]*submissionGroup{}
	for _, u := range users {
		vr := cfg.GetVariant(u.ID, taskID)
		g := groups[vr]
		if g == nil {
			g = &submissionGroup{Variant: vr}
			groups[vr] = g
		}
		g.Assigned++
		score, sub, ok := scoredSubmission(userRecords[u.ID][taskID])
		if !ok {
			continue
		}
		v.Total++
		g.Rows = append(g.Rows, submissionRow{
			StudentID: u.ID, StudentName: u.Username, Score: score, SubmitAt: sub.SubmitAt, Content: sub.Content,
		})
	}

	var all []*submissionGroup
	for _, g := range groups {
		all = append(all, g)
	}
	sort.Slice(all, func(a, b int) bool { return variantLess(all[a].Variant, all[b].Variant) })

	v.Variants = append(v.Variants, submissionOption{
		Label: "all", Count: scoredOf(v.Total, len(users)), Href: submissionsHref(taskID, ""), Active: variant == "",
	})
	for _, g := range all {
		key, label := g.Variant, g.Variant
		if key == "" {
			key, label = noVariant, "no variant"
		}
		v.Variants = append(v.Variants, submissionOption{
			Label:  label,
			Count:  scoredOf(len(g.Rows), g.Assigned),
			Href:   submissionsHref(taskID, key),
			Active: key == variant,
		})
		if len(g.Rows) == 0 || variant != "" && key != variant {
			continue
		}
		// Oldest submission first: the original usually comes before copies.
		sort.SliceStable(g.Rows, func(a, b int) bool {
			if !g.Rows[a].SubmitAt.Equal(g.Rows[b].SubmitAt) {
				return g.Rows[a].SubmitAt.Before(g.Rows[b].SubmitAt)
			}
			return g.Rows[a].StudentName < g.Rows[b].StudentName
		})
		for i := range g.Rows {
			v.Shown++
			g.Rows[i].N = v.Shown
		}
		v.Groups = append(v.Groups, *g)
	}
	return v
}

// SubmissionsHandler renders the scored submissions page.
func SubmissionsHandler(w http.ResponseWriter, r *http.Request) {
	if teacherSession(w, r) == nil {
		return
	}
	users, err := DB.ListUsers()
	if err != nil {
		httpError(w, r, "Failed to list users", http.StatusInternalServerError)
		return
	}
	var students []*storage.UserData
	userRecords := map[storage.UserID]map[storage.TaskID][]storage.TaskRecord{}
	for _, u := range users {
		// Teachers are left out, as in the /users stats: they would inflate
		// the student counts.
		if !u.IsStudent || u.IsTeacher || AppConfig.IsTeacher(u.ID) {
			continue
		}
		records, err := DB.GetAllTaskRecordsForUser(u.ID)
		if err != nil {
			log.Printf("Error fetching records for user %s: %v", u.ID, err)
			continue
		}
		students = append(students, u)
		userRecords[u.ID] = records
	}
	q := r.URL.Query()
	renderPage(w, r, "templates/submissions.html",
		buildSubmissions(AppConfig, students, userRecords, q.Get("task"), q.Get("variant")))
}
