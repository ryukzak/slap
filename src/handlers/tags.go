package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sort"

	"github.com/gorilla/mux"
	"github.com/ryukzak/slap/src/auth"
	"github.com/ryukzak/slap/src/storage"
	"github.com/ryukzak/slap/src/util"
)

// TagCount is a tag name with how many student+task pairs currently carry it.
type TagCount struct {
	Name  string
	Count int
}

// TagRow is one student+task pair currently carrying a given tag.
type TagRow struct {
	StudentID   string
	StudentName string
	TaskID      storage.TaskID
	TaskTitle   string
	Excerpt     string
	Status      storage.TaskRecordType
	// LessonID is the lesson this student+task pair is currently queued in,
	// set only when Status is "register".
	LessonID storage.LessonID
	// Score is the current numeric score for this student+task pair (the
	// leading number of the most recent teacher record that has one), or ""
	// if it has never been scored.
	Score string
	// N is the row's number over all shown rows, across groups.
	N int
}

// TagGroup is the shown rows of one status and one task on the tag detail
// page.
type TagGroup struct {
	Status    string // Queued, Pending, Checked or Dropped
	TaskTitle string
	Rows      []TagRow
}

// tagStatuses are the status groups of the tag detail page, in display order.
var tagStatuses = []string{"Queued", "Pending", "Checked", "Dropped"}

// tagStatusRank is the index in tagStatuses of a row's latest record type.
func tagStatusRank(t storage.TaskRecordType) int {
	switch t {
	case storage.RegisterRecord:
		return 0
	case storage.ReviewedRecord:
		return 2
	case storage.RevokeRecord:
		return 3
	}
	return 1
}

// TagFilterOption is one choice in a filter row of the tag detail page.
type TagFilterOption struct {
	Label  string
	Href   string
	Active bool
}

// TagFilter narrows the tag detail page by score ("any", "scored",
// "unscored") and by status ("any", "queued"). Each filter row is pick-one;
// a missing or unknown query value means "any".
type TagFilter struct {
	Score  string
	Status string

	ScoreOptions  []TagFilterOption
	StatusOptions []TagFilterOption
}

func parseTagFilter(r *http.Request) TagFilter {
	q := r.URL.Query()
	score := q.Get("score")
	if score != "scored" && score != "unscored" {
		score = "any"
	}
	status := q.Get("status")
	if status != "queued" {
		status = "any"
	}

	href := func(sc, st string) string {
		return fmt.Sprintf("?score=%s&status=%s", sc, st)
	}

	f := TagFilter{Score: score, Status: status}
	for _, o := range [][2]string{{"any", "any"}, {"scored", "scored"}, {"unscored", "no score"}} {
		f.ScoreOptions = append(f.ScoreOptions,
			TagFilterOption{Label: o[1], Href: href(o[0], status), Active: o[0] == score})
	}
	for _, o := range [][2]string{{"any", "any"}, {"queued", "queued"}} {
		f.StatusOptions = append(f.StatusOptions,
			TagFilterOption{Label: o[1], Href: href(score, o[0]), Active: o[0] == status})
	}
	return f
}

// Allows reports whether a row passes this filter.
func (f TagFilter) Allows(hasScore, queued bool) bool {
	switch {
	case f.Score == "scored" && !hasScore, f.Score == "unscored" && hasScore:
		return false
	case f.Status == "queued" && !queued:
		return false
	}
	return true
}

// latestScore returns the current numeric score for a newest-first record
// history: the leading number of the most recent teacher review that has one,
// or "" if none does. Mirrors the score shown on the task page.
func latestScore(records []storage.TaskRecord) string {
	for _, r := range records {
		if r.Type != storage.ReviewedRecord || r.AuthorID == r.StudentID {
			continue
		}
		if s := util.ExtractScore(r.Content); s != "" {
			return s
		}
	}
	return ""
}

// reviewedExcerpt returns the student's own submission that the most recent
// teacher-authored record actually responded to, walking newest-first
// records. This matters because a student sometimes resubmits placeholder
// content (e.g. "just for registration") purely to satisfy the state
// machine for re-registering into a lesson, without changing their real
// topic; picking the latest own record blindly would then surface that
// placeholder instead of the topic a teacher actually reviewed. Falls back
// to the latest own record when the task has never been reviewed, or to the
// newest record of any kind if the student has no own record at all.
func reviewedExcerpt(records []storage.TaskRecord) storage.TaskRecord {
	for i, r := range records {
		if r.AuthorID == r.StudentID {
			continue
		}
		for _, later := range records[i+1:] {
			if later.AuthorID == later.StudentID {
				return later
			}
		}
		break
	}
	if own := storage.LatestOwnRecord(records); own != nil {
		return *own
	}
	return records[0]
}

// canViewTagRow reports whether viewer may see a student+task pair on the
// tag browser: teachers see everything, a student always sees their own
// rows, and otherwise the task must be marked peer-visible (config.Task.Visible)
// — the same rule that gates content excerpts on the shared lesson page.
func canViewTagRow(viewer *auth.UserClaims, studentID string, taskID storage.TaskID) bool {
	if viewer.IsTeacher || viewer.ID == studentID {
		return true
	}
	task := AppConfig.GetTask(taskID)
	return task != nil && task.Visible
}

// TagsIndexHandler lists every currently active tag with a count of
// student+task pairs carrying it. Open to any signed-in user; a non-teacher
// only sees counts for their own tasks and peer-visible tasks (see
// canViewTagRow).
func TagsIndexHandler(w http.ResponseWriter, r *http.Request) {
	user := userSession(w, r)
	if user == nil {
		return
	}

	users, err := DB.ListUsers()
	if err != nil {
		log.Printf("Error listing users: %v", err)
		httpError(w, r, "Failed to list users", http.StatusInternalServerError)
		return
	}

	counts := map[string]int{}
	for _, u := range users {
		if !u.IsStudent {
			continue
		}
		allRecords, err := DB.GetAllTaskRecordsForUser(u.ID)
		if err != nil {
			log.Printf("Error fetching records for user %s: %v", u.ID, err)
			continue
		}
		for taskID := range allRecords {
			if !canViewTagRow(user, u.ID, taskID) {
				continue
			}
			tags, err := DB.TaskTags(u.ID, taskID)
			if err != nil {
				log.Printf("Error computing tags for user %s task %s: %v", u.ID, taskID, err)
				continue
			}
			for _, t := range tags {
				counts[t.Name]++
			}
		}
	}

	tagList := make([]TagCount, 0, len(counts))
	for name, count := range counts {
		tagList = append(tagList, TagCount{Name: name, Count: count})
	}
	sort.Slice(tagList, func(i, j int) bool {
		if tagList[i].Count != tagList[j].Count {
			return tagList[i].Count > tagList[j].Count
		}
		return tagList[i].Name < tagList[j].Name
	})

	renderPage(w, r, "templates/tags.html", struct {
		SessionUserID    string
		SessionIsTeacher bool
		Tags             []TagCount
	}{
		SessionUserID:    user.ID,
		SessionIsTeacher: user.IsTeacher,
		Tags:             tagList,
	})
}

// TagDetailHandler lists every student+task pair currently carrying the given
// tag. Open to any signed-in user; a non-teacher only sees their own rows and
// rows for peer-visible tasks (see canViewTagRow) — this is what lets a
// teacher, or a student self-checking for duplicate topics, browse who else
// carries a tag.
func TagDetailHandler(w http.ResponseWriter, r *http.Request) {
	user := userSession(w, r)
	if user == nil {
		return
	}

	tagName := mux.Vars(r)["tag"]
	filter := parseTagFilter(r)

	users, err := DB.ListUsers()
	if err != nil {
		log.Printf("Error listing users: %v", err)
		httpError(w, r, "Failed to list users", http.StatusInternalServerError)
		return
	}

	var rows []TagRow
	totalRows := 0
	for _, u := range users {
		if !u.IsStudent {
			continue
		}
		allRecords, err := DB.GetAllTaskRecordsForUser(u.ID)
		if err != nil {
			log.Printf("Error fetching records for user %s: %v", u.ID, err)
			continue
		}
		for taskID, records := range allRecords {
			if len(records) == 0 {
				continue
			}
			if !canViewTagRow(user, u.ID, taskID) {
				continue
			}
			tags, err := DB.TaskTags(u.ID, taskID)
			if err != nil {
				log.Printf("Error computing tags for user %s task %s: %v", u.ID, taskID, err)
				continue
			}
			hasTag := false
			for _, t := range tags {
				if t.Name == tagName {
					hasTag = true
					break
				}
			}
			if !hasTag {
				continue
			}

			taskTitle := string(taskID)
			if task := AppConfig.GetTask(taskID); task != nil {
				taskTitle = task.Title
			}

			score := latestScore(records)

			totalRows++
			if !filter.Allows(score != "", records[0].Type == storage.RegisterRecord) {
				continue
			}

			excerpt := reviewedExcerpt(records)

			rows = append(rows, TagRow{
				StudentID:   u.ID,
				StudentName: u.Username,
				TaskID:      taskID,
				TaskTitle:   taskTitle,
				Excerpt:     excerpt.Content,
				Status:      records[0].Type,
				LessonID:    records[0].LessonID,
				Score:       score,
			})
		}
	}

	sort.Slice(rows, func(i, j int) bool {
		ri, rj := tagStatusRank(rows[i].Status), tagStatusRank(rows[j].Status)
		if ri != rj {
			return ri < rj
		}
		if rows[i].TaskTitle != rows[j].TaskTitle {
			return rows[i].TaskTitle < rows[j].TaskTitle
		}
		return rows[i].StudentName < rows[j].StudentName
	})

	var groups []TagGroup
	for i, row := range rows {
		row.N = i + 1
		status := tagStatuses[tagStatusRank(row.Status)]
		if n := len(groups); n == 0 || groups[n-1].Status != status || groups[n-1].TaskTitle != row.TaskTitle {
			groups = append(groups, TagGroup{Status: status, TaskTitle: row.TaskTitle})
		}
		g := &groups[len(groups)-1]
		g.Rows = append(g.Rows, row)
	}

	renderPage(w, r, "templates/tag_detail.html", struct {
		SessionUserID string
		TagName       string
		Groups        []TagGroup
		ShownRows     int
		TotalRows     int
		Filter        TagFilter
	}{
		SessionUserID: user.ID,
		TagName:       tagName,
		Groups:        groups,
		ShownRows:     len(rows),
		TotalRows:     totalRows,
		Filter:        filter,
	})
}
