package handlers

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ryukzak/slap/src/auth"
	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

// User represents the user data structure
type User struct {
	Username         string
	ID               storage.UserID // profile user's ID
	SessionUserID    storage.UserID // logged-in user's ID
	SessionIsTeacher bool
	IsStudent        bool
	IsTeacher        bool
	RegisterMode     bool
	Tasks            []config.Task
	TaskStatuses     map[storage.TaskID]storage.TaskRecordType
	// TaskPreview holds the record whose content best represents each task's
	// topic for a one-line preview: the student's own latest record when one
	// exists, falling back to the newest record of any author otherwise.
	TaskPreview   map[storage.TaskID]*storage.TaskRecord
	TaskTags      map[storage.TaskID][]storage.Tag
	TaskSummaries map[storage.TaskID]TaskSummary
	// TimelineStart and TimelineEnd are the shared scale used by every
	// task's activity timeline on this page (see computeTimelineScale):
	// nil when there is nothing to plot (no events, no configured course
	// bounds).
	TimelineStart            *time.Time
	TimelineEnd              *time.Time
	Lessons                  []*storage.Lesson
	ShowPastLessons          bool
	Now                      time.Time
	DefaultDateTime          time.Time
	TZName                   string
	DefaultLessonDescription string
	ScoreRules               []ScoreRuleWithStatus
	TotalEffect              int
	TaskTitles               map[storage.TaskID]string
	// LastScoreTasks marks tasks with checked_at: last_score.
	LastScoreTasks map[storage.TaskID]bool
	Notes          []storage.UserNote
	// CheckedTasks lists the reviews left by this profile's teacher, newest
	// first, narrowed to CheckedTask unless it is empty; empty unless a
	// teacher views a teacher.
	CheckedTasks []CheckedTaskEntry
	CheckedTask  storage.TaskID
	// CheckableTasks is this profile's teacher's task white list; nil when
	// they check every task or a non-teacher views the page.
	CheckableTasks []config.Task
	// TaskQueue tells, for each task queued to a lesson, which lesson and
	// the student's place in its queue; QueuedLessons lists, per lesson, the
	// titles of the student's tasks queued there.
	TaskQueue     map[storage.TaskID]*TaskQueueInfo
	QueuedLessons map[storage.LessonID][]string
}

// TaskQueueInfo is where a queued task waits: its lesson and the student's
// place in that lesson's queue (Position 0 when unknown).
type TaskQueueInfo struct {
	Lesson   *storage.Lesson
	Position int
	Total    int
}

var JwtAuth *auth.JWTConfig
var Templates *template.Template
var BaseTemplates *template.Template
var DB *storage.DB
var AppConfig *config.Config
var Version string
var StartTime time.Time
var PrimaryLoc *time.Location
var PrimaryTZName string

// renderAuthRequired asks the user to sign in. For a page (a plain GET) the
// [sign in] link returns there afterwards.
func renderAuthRequired(w http.ResponseWriter, r *http.Request) {
	signinURL := "/"
	if r.Method == http.MethodGet && r.Header.Get("HX-Request") != "true" {
		signinURL = "/?next=" + url.QueryEscape(r.URL.RequestURI())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	renderPage(w, r, "templates/auth_required.html", struct{ SigninURL string }{signinURL})
}

// httpError reports a failed request to the user. An htmx request gets the
// bare message, which the page shows in its #request-error toast; any other
// request gets the message on a regular page, with the header and nav.
func httpError(w http.ResponseWriter, r *http.Request, msg string, code int) {
	if r.Header.Get("HX-Request") == "true" {
		http.Error(w, msg, code)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	renderPage(w, r, "templates/error.html", struct {
		Status  int
		Message string
	}{
		Status:  code,
		Message: msg,
	})
}

// Nav is the header nav of a signed-in user: the same role-based links on
// every page, with the current page shown as text instead of a link.
type Nav struct {
	UserID storage.UserID
	Links  []NavLink
}

// NavLink is one nav entry: a link, or (Prompter) the [teachers' room]
// button that opens the prompter window.
type NavLink struct {
	Label    string
	Href     string
	Prompter bool
	Current  bool
}

// NoSessionNav is the layout's sessionNav until renderPage binds it to the
// request: no nav.
func NoSessionNav() *Nav { return nil }

func sessionNav(r *http.Request) *Nav {
	user := optionalUserSession(r)
	if user == nil {
		return nil
	}
	home := "/user/" + user.ID
	link := func(label, href string) NavLink {
		return NavLink{Label: label, Href: href, Current: r.URL.Path == href}
	}
	links := []NavLink{link("dashboard", home)}
	if user.IsTeacher {
		links = append(links,
			link("students", "/users"),
			link("teachers", "/teachers"),
			link("questions", "/questions"),
			link("submissions", "/submissions"),
			NavLink{Prompter: true})
	}
	links = append(links,
		link("tags", "/tags"),
		link("settings", home+"/settings"),
		link("logout", "/logout"))
	return &Nav{UserID: user.ID, Links: links}
}

func renderPage(w http.ResponseWriter, r *http.Request, pageFile string, data any) {
	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	nav := sessionNav(r)
	t.Funcs(template.FuncMap{"sessionNav": func() *Nav { return nav }})
	t, err = t.ParseFiles(pageFile)
	if err != nil {
		http.Error(w, "Failed to parse template", http.StatusInternalServerError)
		log.Printf("Template parse error (%s): %v", pageFile, err)
		return
	}
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error (%s): %v", pageFile, err)
	}
}

func UserLineHandler(w http.ResponseWriter, r *http.Request) {
	// Signed-out pages (sign-in, lesson preview) load the user line too: with
	// no session cookie the line is empty. An error here would pop the
	// request-error toast on every signed-out page.
	if _, err := r.Cookie("user_data"); err != nil {
		return
	}
	userClaim := getUserClaim(w, r)
	if userClaim == nil {
		return
	}

	dbUser, err := DB.GetUser(userClaim.ID)
	if err != nil {
		http.Error(w, "Failed to get user", http.StatusInternalServerError)
		return
	}
	if dbUser.TokenVersion != userClaim.TokenVersion {
		invalidateCookie(w)
		return
	}

	var roleList []string
	if AppConfig.IsTeacher(dbUser.ID) {
		roleList = append(roleList, "teacher")
	}
	if dbUser.IsStudent {
		roleList = append(roleList, "student")
	}
	roles := strings.Join(roleList, ", ")

	t, err := BaseTemplates.Clone()
	if err != nil {
		http.Error(w, "Failed to clone template", http.StatusInternalServerError)
		log.Printf("Template clone error: %v", err)
		return
	}
	if err := t.ExecuteTemplate(w, "user_line.html", struct {
		Username  string
		ID        storage.UserID
		Roles     string
		IsTeacher bool
	}{
		Username:  dbUser.Username,
		ID:        dbUser.ID,
		Roles:     roles,
		IsTeacher: AppConfig.IsTeacher(dbUser.ID),
	}); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		log.Printf("Template execution error: %v", err)
	}
}
