package handlers

import (
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/ryukzak/slap/src/storage"
)

// PrompterHandler renders the prompter: a teacher's private window, kept off
// the shared screen, that the other slap windows fill over a BroadcastChannel
// with the teacher notes of the student currently in focus.
func PrompterHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}
	renderPage(w, r, "templates/prompter.html", struct {
		SessionUserID string
	}{
		SessionUserID: sessionUser.ID,
	})
}

// PrompterNotesPartialHandler renders, for the prompter, a student's task
// strip, the exam sheet for `task` (answers so far, then the questions to
// ask; `now` picks the current one), and teacher notes with a form to add
// one.
func PrompterNotesPartialHandler(w http.ResponseWriter, r *http.Request) {
	sessionUser := teacherSession(w, r)
	if sessionUser == nil {
		return
	}

	dbUser, err := DB.GetUser(mux.Vars(r)["userID"])
	if err != nil {
		httpError(w, r, "User not found", http.StatusNotFound)
		return
	}

	q := r.URL.Query()
	taskID := q.Get("task")
	records := make(map[storage.TaskID][]storage.TaskRecord)
	for _, task := range AppConfig.Tasks {
		recs, err := DB.ListTaskRecords(dbUser.ID, task.ID)
		if err != nil {
			log.Printf("action=prompter_sheet user=%s task=%s error=%v", dbUser.ID, task.ID, err)
			continue
		}
		records[task.ID] = recs
	}

	var sheet *sheetView
	if task := AppConfig.GetTask(taskID); task != nil && hasTopics(AppConfig.Topics, task.ID) {
		sv := buildSheet(task, AppConfig.Topics, dbUser, recentQuestions(dbUser.ID, task.ID, time.Now()), favoriteQuestions(sessionUser.ID), q.Get("now"), time.Now())
		sheet = &sv
	}

	renderPartial(w, "prompter_notes.html", struct {
		ID         storage.UserID
		Username   string
		UserGroup  string
		Notes      []storage.UserNote
		TaskID     string
		HasCatalog bool // without catalog_file the prompter shows notes only
		Strip      taskStripView
		Sheet      *sheetView
	}{
		ID:         dbUser.ID,
		Username:   dbUser.Username,
		UserGroup:  dbUser.UserGroup,
		Notes:      dbUser.Notes,
		TaskID:     taskID,
		HasCatalog: len(AppConfig.Topics) > 0,
		Strip:      buildTaskStrip(AppConfig.Tasks, AppConfig.Topics, records, dbUser.Checks, taskID),
		Sheet:      sheet,
	})
}
