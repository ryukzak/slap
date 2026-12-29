package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"slices"

	"github.com/gorilla/mux"
	"github.com/ryukzak/slap/src/analytics"
	"github.com/ryukzak/slap/src/storage"
	"github.com/ryukzak/slap/src/util"
)

func CreateLessonHandler(w http.ResponseWriter, r *http.Request) {
	userClaim := teacherSession(w, r)
	if userClaim == nil {
		return
	}

	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Failed to parse form", http.StatusBadRequest)
		return
	}
	dateStr := r.FormValue("date")
	timeStr := r.FormValue("time")
	description := r.FormValue("description")
	capacityStr := strings.TrimSpace(r.FormValue("capacity"))
	if dateStr == "" || timeStr == "" || description == "" {
		httpError(w, r, "Date, time and description are required", http.StatusBadRequest)
		return
	}

	datetime, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, PrimaryLoc)
	if err != nil {
		httpError(w, r, "Invalid date/time format", http.StatusBadRequest)
		return
	}

	capacity := 0
	if capacityStr != "" {
		capacity, err = strconv.Atoi(capacityStr)
		if err != nil || capacity <= 0 {
			httpError(w, r, "Capacity must be a positive number", http.StatusBadRequest)
			return
		}
	}

	lesson := &storage.Lesson{
		TeacherID:   userClaim.ID,
		DateTime:    datetime,
		TeacherName: userClaim.Username,
		Description: description,
		Capacity:    capacity,
	}

	err = DB.AddLesson(lesson)
	if err != nil {
		log.Printf("action=add_lesson user=%s error=%v", userClaim.ID, err)
		httpError(w, r, "Error creating lesson", http.StatusInternalServerError)
		return
	}

	log.Printf("action=add_lesson user=%s lesson=%s datetime=%s", userClaim.ID, lesson.ID, lesson.DateTime.Format("2006-01-02T15:04"))
	analytics.Track(userClaim.ID, "lesson_created", map[string]any{"lesson_id": lesson.ID})
	http.Redirect(w, r, "/lesson/"+string(lesson.ID), http.StatusSeeOther)
}

// TaskRecordWithInfo wraps a TaskRecord with additional task metadata.
type TaskRecordWithInfo struct {
	storage.TaskRecord
	TaskTitle       string
	TaskDescription string
	PreviousRecords []storage.TaskRecord
	ReviewRecords   []storage.TaskRecord
	// Journal is the student's full task journal, oldest first, with runs of
	// their own submit/register/drop records folded.
	Journal        []journalEntry
	JournalSummary string
	Notes          []storage.UserNote
	// Tags are this record's active tags allow-listed for lesson-page display
	// (see config.Task.IsAllowedTag).
	Tags []storage.Tag
	// Variant is the student's assigned variant for the task from the
	// config's variants file, or "" when none is assigned.
	Variant string
	// TaskVisible mirrors config.Task.Visible: when true, non-owner students
	// viewing this lesson see a content excerpt instead of the "hidden" notice.
	TaskVisible bool
	// Score is the student's current score for the task: the latest teacher
	// review with a score, as on the dashboard; "" when none.
	Score string
}

// lessonTags returns the active tags for a student/task pair, filtered to the
// task's lesson-page allow-list.
func lessonTags(studentID, taskID string) []storage.Tag {
	tags, err := DB.TaskTags(studentID, taskID)
	if err != nil {
		log.Printf("Error computing tags for student %s task %s: %v", studentID, taskID, err)
		return nil
	}
	task := AppConfig.GetTask(storage.TaskID(taskID))
	if task == nil {
		return nil
	}
	var allowed []storage.Tag
	for _, t := range tags {
		if task.IsAllowedTag(t.Name) {
			allowed = append(allowed, t)
		}
	}
	return allowed
}

// lessonRecordsData is the data passed to the lesson_task_records partial.
type lessonRecordsData struct {
	LessonID         string
	TaskRecords      []TaskRecordWithInfo
	ShowRevoked      bool
	TotalRecords     int
	SessionIsTeacher bool
	SessionUserID    string
	SortMode         SortMode
	Capacity         int
	ShowCutoff       bool
}

func shouldShowCapacityCutoff(lesson *storage.Lesson, records []TaskRecordWithInfo, showRevoked bool) bool {
	return lesson.Capacity > 0 &&
		!showRevoked &&
		len(records) > lesson.Capacity
}

// LessonScoreBucket is one row of a lesson's score histogram: how many
// reviewed tasks received a given numeric score.
type LessonScoreBucket struct {
	Score int
	Count int
}

// LessonStats summarizes how a lesson finished: how many registrations ended
// up checked, are still queued, or were dropped, plus the score distribution
// of the checked ones. Unlike the per-user score stats on the users page, a
// score of 0 counts here — a lesson summary should show zero-scored work
// rather than hide it.
type LessonStats struct {
	Checked int
	Queued  int
	Dropped int
	// CheckedElsewhere counts registrations whose check was taken outside this
	// lesson: the teacher dropped the registration and reviewed the task from
	// the task page, so the work is done but this lesson neither held the
	// student in its queue nor did the checking. Kept apart from both Checked
	// and Dropped, which would otherwise credit the lesson with someone else's
	// check or report a withdrawal that never happened.
	CheckedElsewhere int
	UnscoredChecked  int
	Scores           *ScoreStats
	ScoreBreakdown   []LessonScoreBucket
	// CheckTimingByTeacher breaks down first/last check date and avg check
	// interval per reviewing teacher (sorted by name), since a lesson with
	// multiple reviewers makes a single combined timing line meaningless —
	// it would mix unrelated people's independent review sessions.
	CheckTimingByTeacher []LessonTeacherCheckStats
}

// LessonTeacherCheckStats is one teacher's share of a lesson's checks: how
// many they did, when their first and last happened, the trimmed-mean time
// between their own consecutive checks, and how long after the lesson
// started they kept checking.
type LessonTeacherCheckStats struct {
	TeacherName        string
	Checked            int
	FirstCheckAt       time.Time
	LastCheckAt        time.Time
	AvgCheckInterval   time.Duration
	CheckIntervalCount int
	// Duration is this teacher's LastCheckAt minus the lesson's scheduled
	// start time — how long checking stretched past the start of the lesson.
	Duration time.Duration
}

// checkIntervalTrim is the fraction of the smallest and largest gaps between
// checks discarded from each end before averaging.
const checkIntervalTrim = 0.05

// trimmedMeanDuration returns the mean of gaps after dropping the smallest
// and largest trimFraction of values from each end (no trimming if that
// would leave nothing).
func trimmedMeanDuration(gaps []time.Duration, trimFraction float64) time.Duration {
	if len(gaps) == 0 {
		return 0
	}
	sorted := slices.Clone(gaps)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	trim := int(float64(len(sorted)) * trimFraction)
	if trim*2 >= len(sorted) {
		trim = 0
	}
	sorted = sorted[trim : len(sorted)-trim]

	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	return sum / time.Duration(len(sorted))
}

// computeLessonStats aggregates a lesson's registrations, regardless of the
// showRevoked/sort display filters, so the summary always reflects the
// lesson's full history. lessonStart is the lesson's scheduled DateTime, used
// to compute each teacher's check Duration.
func computeLessonStats(records []TaskRecordWithInfo, lessonStart time.Time) LessonStats {
	var stats LessonStats
	scoreCounts := map[int]int{}
	var vals []int
	checkTimesByTeacher := map[string][]time.Time{}

	for _, r := range records {
		switch r.Type {
		case storage.RegisterRecord:
			stats.Queued++
		case storage.RevokeRecord:
			stats.Dropped++
		case storage.CheckedElsewhereRecord:
			stats.CheckedElsewhere++
		case storage.ReviewedRecord:
			stats.Checked++
			// r.CreatedAt is the underlying registration record's timestamp, not
			// when the review happened (see storage.ListLessonTaskRecords) — the
			// actual review record, with its own CreatedAt and AuthorName, is
			// ReviewRecords[0].
			score := ""
			if len(r.ReviewRecords) > 0 {
				rev := r.ReviewRecords[0]
				checkTimesByTeacher[rev.AuthorName] = append(checkTimesByTeacher[rev.AuthorName], rev.CreatedAt)
				score = util.ExtractScore(rev.Content)
			} else {
				checkTimesByTeacher[r.AuthorName] = append(checkTimesByTeacher[r.AuthorName], r.CreatedAt)
			}
			v, err := strconv.Atoi(score)
			if score == "" || err != nil {
				stats.UnscoredChecked++
				continue
			}
			vals = append(vals, v)
			scoreCounts[v]++
		}
	}

	if len(vals) > 0 {
		sort.Ints(vals)
		sum := 0
		for _, v := range vals {
			sum += v
		}
		n := len(vals)
		var median float64
		if n%2 == 0 {
			median = float64(vals[n/2-1]+vals[n/2]) / 2
		} else {
			median = float64(vals[n/2])
		}
		stats.Scores = &ScoreStats{
			Min:    vals[0],
			Avg:    float64(sum) / float64(n),
			Median: median,
			Max:    vals[n-1],
		}

		scores := make([]int, 0, len(scoreCounts))
		for s := range scoreCounts {
			scores = append(scores, s)
		}
		sort.Ints(scores)
		for _, s := range scores {
			stats.ScoreBreakdown = append(stats.ScoreBreakdown, LessonScoreBucket{Score: s, Count: scoreCounts[s]})
		}
	}

	teacherNames := make([]string, 0, len(checkTimesByTeacher))
	for name := range checkTimesByTeacher {
		teacherNames = append(teacherNames, name)
	}
	sort.Strings(teacherNames)
	for _, name := range teacherNames {
		times := checkTimesByTeacher[name]
		sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })

		ts := LessonTeacherCheckStats{
			TeacherName:  name,
			Checked:      len(times),
			FirstCheckAt: times[0],
			LastCheckAt:  times[len(times)-1],
		}
		if !lessonStart.IsZero() {
			ts.Duration = ts.LastCheckAt.Sub(lessonStart)
		}
		if len(times) > 1 {
			gaps := make([]time.Duration, 0, len(times)-1)
			for i := 1; i < len(times); i++ {
				gaps = append(gaps, times[i].Sub(times[i-1]))
			}
			ts.AvgCheckInterval = trimmedMeanDuration(gaps, checkIntervalTrim)
			ts.CheckIntervalCount = len(gaps)
		}
		stats.CheckTimingByTeacher = append(stats.CheckTimingByTeacher, ts)
	}

	return stats
}

func buildLessonRecords(lesson *storage.Lesson, showRevoked bool, sortMode SortMode) ([]TaskRecordWithInfo, int, LessonStats, error) {
	taskRecords, err := DB.ListLessonTaskRecords(lesson)
	if err != nil {
		return nil, 0, LessonStats{}, err
	}

	previousTaskRecords, err := DB.ListLessonPreviousTaskRecords(lesson)
	if err != nil {
		return nil, 0, LessonStats{}, err
	}

	// Reviewed previous records go inside the current enrollment's accordion.
	// Revoked previous records are merged into the main list.
	reviewedByKey := map[string][]storage.TaskRecord{}
	for _, pr := range previousTaskRecords {
		if pr.Type == storage.ReviewedRecord {
			key := pr.StudentID + ":" + pr.TaskID
			reviewedByKey[key] = append(reviewedByKey[key], *pr)
		}
	}

	// Cache student notes so each student is looked up at most once.
	noteCache := map[string][]storage.UserNote{}
	getNotes := func(studentID string) []storage.UserNote {
		notes, ok := noteCache[studentID]
		if !ok {
			if u, err := DB.GetUser(studentID); err == nil {
				notes = u.Notes
			}
			noteCache[studentID] = notes
		}
		return notes
	}

	allRecords := []TaskRecordWithInfo{}
	for _, taskRecord := range taskRecords {
		task := AppConfig.GetTask(taskRecord.TaskID)
		taskTitle := ""
		taskDescription := ""
		if task != nil {
			taskTitle = task.Title
			taskDescription = task.Description
		}
		key := taskRecord.StudentID + ":" + taskRecord.TaskID

		var reviewRecords []storage.TaskRecord
		allForTask, err := DB.ListTaskRecords(taskRecord.StudentID, taskRecord.TaskID)
		if err != nil {
			allForTask = nil
		}
		if taskRecord.Type == storage.ReviewedRecord && allForTask != nil {
			// allForTask is newest-first. Find this taskRecord's index, then
			// collect consecutive review records immediately before it (newer
			// records) — those are the reviews belonging to this enrollment.
			for i, r := range allForTask {
				if r.ID == taskRecord.ID {
					for j := i - 1; j >= 0; j-- {
						if allForTask[j].Type == storage.ReviewedRecord {
							reviewRecords = append(reviewRecords, allForTask[j])
						} else {
							break
						}
					}
					break
				}
			}
		}

		// Build journal summary: count records by author name.
		authorCounts := map[string]int{}
		var authorOrder []string
		for _, r := range allForTask {
			if authorCounts[r.AuthorName] == 0 {
				authorOrder = append(authorOrder, r.AuthorName)
			}
			authorCounts[r.AuthorName]++
		}
		var summaryParts []string
		for _, name := range authorOrder {
			summaryParts = append(summaryParts, fmt.Sprintf("@%s:%d", name, authorCounts[name]))
		}

		allRecords = append(allRecords, TaskRecordWithInfo{
			TaskRecord:      *taskRecord,
			TaskTitle:       taskTitle,
			TaskDescription: taskDescription,
			PreviousRecords: reviewedByKey[key],
			ReviewRecords:   reviewRecords,
			Journal:         oldestFirst(foldJournal(allForTask, nil)),
			JournalSummary:  strings.Join(summaryParts, " "),
			Score:           buildTaskSummary(allForTask).Score,
			Notes:           getNotes(taskRecord.StudentID),
			Tags:            lessonTags(taskRecord.StudentID, taskRecord.TaskID),
			Variant:         AppConfig.GetVariant(taskRecord.StudentID, taskRecord.TaskID),
			TaskVisible:     task != nil && task.Visible,
		})
	}
	for _, pr := range previousTaskRecords {
		if pr.Type != storage.RevokeRecord && pr.Type != storage.CheckedElsewhereRecord {
			continue
		}
		task := AppConfig.GetTask(pr.TaskID)
		taskTitle := ""
		if task != nil {
			taskTitle = task.Title
		}
		allRecords = append(allRecords, TaskRecordWithInfo{
			TaskRecord:  *pr,
			TaskTitle:   taskTitle,
			Notes:       getNotes(pr.StudentID),
			Tags:        lessonTags(pr.StudentID, pr.TaskID),
			Variant:     AppConfig.GetVariant(pr.StudentID, pr.TaskID),
			TaskVisible: task != nil && task.Visible,
		})
	}

	sort.Slice(allRecords, func(i, j int) bool {
		return submitAtOrCreated(allRecords[i]).Before(submitAtOrCreated(allRecords[j]))
	})

	stats := computeLessonStats(allRecords, lesson.DateTime)

	totalRecords := len(allRecords)
	var visible []TaskRecordWithInfo
	for _, r := range allRecords {
		// Both a drop and a check taken elsewhere leave the lesson's queue, so
		// they are hidden together behind showRevoked.
		if showRevoked || (r.Type != storage.RevokeRecord && r.Type != storage.CheckedElsewhereRecord) {
			visible = append(visible, r)
		}
	}

	switch sortMode {
	case SortByRegisterOrd:
		// CreatedAt on a register/revoke record is when that action happened —
		// true per-lesson registration order, distinct from SubmitAt (submit
		// order, used by everything else including task-mix/student-mix).
		sort.SliceStable(visible, func(i, j int) bool {
			return visible[i].CreatedAt.Before(visible[j].CreatedAt)
		})
	case SortByTaskMix:
		visible = util.InterleaveByKey(visible, func(r TaskRecordWithInfo) string { return string(r.TaskID) })
	case SortByStudentMix:
		visible = util.InterleaveByKey(visible, func(r TaskRecordWithInfo) string { return r.StudentID })
	}

	return visible, totalRecords, stats, nil
}

// LessonActivityWithInfo is a lesson activity event with its task title.
type LessonActivityWithInfo struct {
	storage.LessonActivity
	TaskTitle string
}

// buildLessonActivity returns the lesson's activity log for teachers, or nil
// for anyone else.
func buildLessonActivity(lesson *storage.Lesson, isTeacher bool) []LessonActivityWithInfo {
	if !isTeacher {
		return nil
	}
	events, err := DB.ListLessonActivity(lesson)
	if err != nil {
		log.Printf("Error fetching activity for lesson %s: %v", lesson.ID, err)
		return nil
	}
	result := make([]LessonActivityWithInfo, 0, len(events))
	for _, e := range events {
		title := e.TaskID
		var tags []storage.Tag
		if task := AppConfig.GetTask(e.TaskID); task != nil {
			title = task.Title
			for _, t := range e.Tags {
				if task.IsAllowedTag(t.Name) {
					tags = append(tags, t)
				}
			}
		}
		e.Tags = tags
		result = append(result, LessonActivityWithInfo{LessonActivity: e, TaskTitle: title})
	}
	return result
}

func LessonDetailHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	lessonID := vars["lessonID"]

	user := optionalUserSession(r)

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		log.Printf("Error fetching lesson: %v", err)
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}

	if user == nil {
		renderPage(w, r, "templates/lesson_preview.html", struct {
			Lesson          *storage.Lesson
			LessonLocalTime time.Time
		}{
			Lesson:          lesson,
			LessonLocalTime: lesson.DateTime.In(PrimaryLoc),
		})
		return
	}

	showRevoked := r.URL.Query().Get("showRevoked") == "true"
	sortMode := ParseSortMode(r.URL.Query().Get("sort"))

	visibleTaskRecords, totalRecords, stats, err := buildLessonRecords(lesson, showRevoked, sortMode)
	if err != nil {
		log.Printf("Error fetching task records for lesson %s: %v", lesson.ID, err)
		httpError(w, r, "Error fetching task records", http.StatusInternalServerError)
		return
	}

	renderPage(w, r, "templates/lesson.html", struct {
		Lesson           *storage.Lesson
		LessonID         string
		TeacherID        string
		SessionUserID    string
		SessionIsTeacher bool
		TaskRecords      []TaskRecordWithInfo
		ShowRevoked      bool
		TotalRecords     int
		DefaultDateTime  time.Time
		LessonLocalTime  time.Time
		TZName           string
		SortMode         SortMode
		Capacity         int
		ShowCutoff       bool
		Stats            LessonStats
		Activity         []LessonActivityWithInfo
	}{
		Lesson:           lesson,
		LessonID:         lesson.ID,
		TeacherID:        lesson.TeacherID,
		SessionUserID:    user.ID,
		SessionIsTeacher: user.IsTeacher,
		TaskRecords:      visibleTaskRecords,
		ShowRevoked:      showRevoked,
		TotalRecords:     totalRecords,
		DefaultDateTime:  time.Now().In(PrimaryLoc).Add(15 * time.Minute),
		LessonLocalTime:  lesson.DateTime.In(PrimaryLoc),
		TZName:           PrimaryTZName,
		SortMode:         sortMode,
		Capacity:         lesson.Capacity,
		ShowCutoff:       shouldShowCapacityCutoff(lesson, visibleTaskRecords, showRevoked),
		Stats:            stats,
		Activity:         buildLessonActivity(lesson, user.IsTeacher),
	})
}

func LessonTaskRecordsPartialHandler(w http.ResponseWriter, r *http.Request) {
	user := userSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	showRevoked := r.URL.Query().Get("showRevoked") == "true"
	sortMode := ParseSortMode(r.URL.Query().Get("sort"))

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		log.Printf("Error fetching lesson: %v", err)
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}

	visibleTaskRecords, totalRecords, _, err := buildLessonRecords(lesson, showRevoked, sortMode)
	if err != nil {
		log.Printf("Error fetching task records for lesson %s: %v", lesson.ID, err)
		httpError(w, r, "Error fetching task records", http.StatusInternalServerError)
		return
	}

	data := lessonRecordsData{
		LessonID:         lesson.ID,
		TaskRecords:      visibleTaskRecords,
		ShowRevoked:      showRevoked,
		TotalRecords:     totalRecords,
		SessionIsTeacher: user.IsTeacher,
		SessionUserID:    user.ID,
		SortMode:         sortMode,
		Capacity:         lesson.Capacity,
		ShowCutoff:       shouldShowCapacityCutoff(lesson, visibleTaskRecords, showRevoked),
	}

	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	w.Header().Set("Content-Type", "text/html")
	if err := t.ExecuteTemplate(w, "lesson_task_records.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error: %v", err)
	}
}

// LessonStatsPartialHandler re-renders the teacher-only lesson summary panel,
// refreshed on the same "lessonRecordsRefresh" event as the task record list.
func LessonStatsPartialHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		log.Printf("Error fetching lesson: %v", err)
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}

	_, _, stats, err := buildLessonRecords(lesson, true, SortBySubmitOrd)
	if err != nil {
		log.Printf("Error fetching task records for lesson %s: %v", lesson.ID, err)
		httpError(w, r, "Error fetching task records", http.StatusInternalServerError)
		return
	}

	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	w.Header().Set("Content-Type", "text/html")
	if err := t.ExecuteTemplate(w, "lesson_stats.html", struct{ Stats LessonStats }{Stats: stats}); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error: %v", err)
	}
}

func RenderLessonListHandler(w http.ResponseWriter, r *http.Request) {
	userClaim := userSession(w, r)
	if userClaim == nil {
		return
	}

	filter := r.URL.Query().Get("filter")
	filterLessons := filter != "false"

	lessons, err := DB.ListLessons()
	if err != nil {
		log.Printf("Error listing lessons: %v", err)
		httpError(w, r, "Error fetching lessons", http.StatusInternalServerError)
		return
	}

	now := time.Now().In(PrimaryLoc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, PrimaryLoc)

	availableLessons := []*storage.Lesson{}
	for _, lesson := range lessons {
		if !filterLessons || !lesson.DateTime.Before(today) {
			availableLessons = append(availableLessons, lesson)
		}
	}

	w.Header().Set("Content-Type", "text/html")

	registerMode := r.URL.Query().Get("register") == "1"
	var waitingMessage string
	if registerMode {
		taskID := r.URL.Query().Get("task_id")
		checkable := []*storage.Lesson{}
		for _, lesson := range availableLessons {
			if AppConfig.CanCheck(lesson.TeacherID, taskID) {
				checkable = append(checkable, lesson)
			}
		}
		availableLessons = checkable
		studentID := r.URL.Query().Get("student_id")
		if taskID != "" && studentID != "" {
			if task := AppConfig.GetTask(storage.TaskID(taskID)); task != nil {
				if records, err := DB.ListTaskRecords(studentID, taskID); err == nil {
					if remaining := waitingPeriodRemaining(task, records); remaining > 0 {
						waitingMessage = formatWaitingMessage(remaining)
					}
				}
			}
		}
	}

	data := struct {
		Lessons        []*storage.Lesson
		RegisterMode   bool
		WaitingMessage string
		QueuedLessons  map[storage.LessonID][]string
	}{
		Lessons:        availableLessons,
		RegisterMode:   registerMode,
		WaitingMessage: waitingMessage,
	}

	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	if err := t.ExecuteTemplate(w, "lesson_list.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error: %v", err)
	}
}

func ExtendLessonDeadlineHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Failed to parse form", http.StatusBadRequest)
		return
	}

	dateStr := r.FormValue("date")
	timeStr := r.FormValue("time")
	if dateStr == "" || timeStr == "" {
		httpError(w, r, "Date and time are required", http.StatusBadRequest)
		return
	}

	deadline, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, PrimaryLoc)
	if err != nil {
		httpError(w, r, "Invalid date/time format", http.StatusBadRequest)
		return
	}

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if lesson.TeacherID != user.ID {
		httpError(w, r, "Only the lesson's teacher can extend the deadline", http.StatusForbidden)
		return
	}

	if err := DB.SetLessonDeadline(lessonID, deadline); err != nil {
		log.Printf("action=extend_deadline user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to extend deadline", http.StatusInternalServerError)
		return
	}

	log.Printf("action=extend_deadline user=%s lesson=%s deadline=%s", user.ID, lessonID, deadline.Format("2006-01-02T15:04"))
	http.Redirect(w, r, "/lesson/"+lessonID, http.StatusSeeOther)
}

func UpdateLessonDateTimeHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Failed to parse form", http.StatusBadRequest)
		return
	}

	dateStr := r.FormValue("date")
	timeStr := r.FormValue("time")
	if dateStr == "" || timeStr == "" {
		httpError(w, r, "Date and time are required", http.StatusBadRequest)
		return
	}

	datetime, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, PrimaryLoc)
	if err != nil {
		httpError(w, r, "Invalid date/time format", http.StatusBadRequest)
		return
	}

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if lesson.TeacherID != user.ID {
		httpError(w, r, "Only the lesson's teacher can change the date", http.StatusForbidden)
		return
	}

	if err := DB.SetLessonDateTime(lessonID, datetime); err != nil {
		log.Printf("action=update_lesson_datetime user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to update date", http.StatusInternalServerError)
		return
	}

	log.Printf("action=update_lesson_datetime user=%s lesson=%s datetime=%s", user.ID, lessonID, datetime.Format("2006-01-02T15:04"))
	http.Redirect(w, r, "/lesson/"+lessonID, http.StatusSeeOther)
}

func UpdateLessonDescriptionHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Failed to parse form", http.StatusBadRequest)
		return
	}

	description := strings.TrimSpace(r.FormValue("description"))
	if description == "" {
		httpError(w, r, "Description cannot be empty", http.StatusBadRequest)
		return
	}

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if lesson.TeacherID != user.ID {
		httpError(w, r, "Only the lesson's teacher can update the description", http.StatusForbidden)
		return
	}

	if err := DB.UpdateLessonDescription(lessonID, description); err != nil {
		log.Printf("action=update_lesson_description user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to update description", http.StatusInternalServerError)
		return
	}

	log.Printf("action=update_lesson_description user=%s lesson=%s", user.ID, lessonID)
	http.Redirect(w, r, "/lesson/"+lessonID, http.StatusSeeOther)
}

func UpdateLessonCapacityHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Failed to parse form", http.StatusBadRequest)
		return
	}

	// An empty value clears the limit, same as 0.
	capacity := 0
	if capacityStr := strings.TrimSpace(r.FormValue("capacity")); capacityStr != "" {
		parsed, err := strconv.Atoi(capacityStr)
		if err != nil || parsed < 0 {
			httpError(w, r, "Capacity must be a non-negative number (0 for unlimited)", http.StatusBadRequest)
			return
		}
		capacity = parsed
	}

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if lesson.TeacherID != user.ID {
		httpError(w, r, "Only the lesson's teacher can update the capacity", http.StatusForbidden)
		return
	}

	if err := DB.SetLessonCapacity(lessonID, capacity); err != nil {
		log.Printf("action=update_lesson_capacity user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to update capacity", http.StatusInternalServerError)
		return
	}

	log.Printf("action=update_lesson_capacity user=%s lesson=%s capacity=%d", user.ID, lessonID, capacity)
	http.Redirect(w, r, "/lesson/"+lessonID, http.StatusSeeOther)
}

func DeleteLessonHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if lesson.TeacherID != user.ID {
		httpError(w, r, "Only the lesson's teacher can delete it", http.StatusForbidden)
		return
	}

	if err := DB.DeleteLesson(lessonID, user.ID); err != nil {
		log.Printf("action=delete_lesson user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to delete lesson", http.StatusInternalServerError)
		return
	}

	log.Printf("action=delete_lesson user=%s lesson=%s", user.ID, lessonID)
	analytics.Track(user.ID, "lesson_deleted", map[string]any{"lesson_id": lessonID})
	w.WriteHeader(http.StatusOK)
}

func RegisterTaskRecordToLessonHandler(w http.ResponseWriter, r *http.Request) {
	user := studentSession(w, r)
	if user == nil {
		return
	}

	vars := mux.Vars(r)
	lessonID := vars["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Error parsing form data", http.StatusBadRequest)
		return
	}
	taskID := r.FormValue("taskRecordID")
	studentID := r.FormValue("studentID")

	if studentID != user.ID {
		httpError(w, r, "Unauthorized: You can only register your own task records", http.StatusForbidden)
		return
	}

	lesson, err := DB.GetLesson(storage.LessonID(lessonID))
	if err != nil {
		httpError(w, r, "Lesson not found", http.StatusNotFound)
		return
	}
	if !AppConfig.CanCheck(lesson.TeacherID, taskID) {
		httpError(w, r, "This lesson's teacher does not check this task", http.StatusForbidden)
		return
	}

	var waitingPeriod time.Duration
	if task := AppConfig.GetTask(storage.TaskID(taskID)); task != nil {
		waitingPeriod = task.GetWaitingPeriod()
	}

	if err := DB.RegisterToLesson(storage.LessonID(lessonID), storage.TaskID(taskID), studentID, waitingPeriod); err != nil {
		log.Printf("action=register_to_lesson user=%s lesson=%s task=%s error=%v", studentID, lessonID, taskID, err)
		httpError(w, r, "Failed to register: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("action=register_to_lesson user=%s lesson=%s task=%s", studentID, lessonID, taskID)
	analytics.Track(studentID, "lesson_registered", map[string]any{"lesson_id": lessonID, "task_id": taskID})
	w.Header().Set("HX-Redirect", "/user/"+studentID+"/task/"+taskID)
}

func UnregisterAllFromLessonHandler(w http.ResponseWriter, r *http.Request) {
	user := teacherSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]

	count, err := DB.UnregisterAllFromLesson(storage.LessonID(lessonID))
	if err != nil {
		log.Printf("action=unregister_all_from_lesson user=%s lesson=%s error=%v", user.ID, lessonID, err)
		httpError(w, r, "Failed to revoke all registrations: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("action=unregister_all_from_lesson user=%s lesson=%s count=%d", user.ID, lessonID, count)
	analytics.Track(user.ID, "lesson_unregistered_all", map[string]any{"lesson_id": lessonID, "count": count})
	http.Redirect(w, r, "/lesson/"+lessonID, http.StatusSeeOther)
}

func UnregisterFromLessonHandler(w http.ResponseWriter, r *http.Request) {
	user := studentSession(w, r)
	if user == nil {
		return
	}

	lessonID := mux.Vars(r)["lessonID"]
	if err := r.ParseForm(); err != nil {
		httpError(w, r, "Error parsing form data", http.StatusBadRequest)
		return
	}
	taskID := r.FormValue("taskID")

	if err := DB.UnregisterFromLesson(storage.LessonID(lessonID), storage.TaskID(taskID), user.ID); err != nil {
		log.Printf("action=unregister_from_lesson user=%s lesson=%s task=%s error=%v", user.ID, lessonID, taskID, err)
		httpError(w, r, "Failed to revoke registration: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("action=unregister_from_lesson user=%s lesson=%s task=%s", user.ID, lessonID, taskID)
	analytics.Track(user.ID, "lesson_unregistered", map[string]any{"lesson_id": lessonID, "task_id": taskID})
	http.Redirect(w, r, "/user/"+user.ID+"/task/"+taskID, http.StatusSeeOther)
}

// oldestFirst reverses a newest-first journal, and the records folded in each
// entry, so that an entry's folded records come right before it.
func oldestFirst(journal []journalEntry) []journalEntry {
	slices.Reverse(journal)
	for i := range journal {
		slices.Reverse(journal[i].Folded)
	}
	return journal
}

// submitAtOrCreated returns the time a record's underlying work was
// submitted (SubmitAt is fixed at the original submission and carried
// unchanged through register/reviewed/revoke), falling back to CreatedAt for
// legacy records that predate SubmitAt. This is submit order, not
// registration order — see SortByRegisterOrd for the latter.
func submitAtOrCreated(r TaskRecordWithInfo) time.Time {
	if !r.SubmitAt.IsZero() {
		return r.SubmitAt
	}
	return r.CreatedAt
}
