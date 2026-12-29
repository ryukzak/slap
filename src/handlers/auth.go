package handlers

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/ryukzak/slap/src/analytics"
	"github.com/ryukzak/slap/src/auth"
	"github.com/ryukzak/slap/src/storage"
	passwordvalidator "github.com/wagslane/go-password-validator"
	bcrypto "golang.org/x/crypto/bcrypt"
)

const minEntropyBits = 70
const bcryptCost = 12

var numericIDRegexp = regexp.MustCompile(`^\d+$`)

// SecureCookies controls whether the auth cookie is set with Secure flag.
// Set to true in production (HTTPS). Configurable via SLAP_SECURE_COOKIES env var.
var SecureCookies bool

// setAuthCookie sets the session cookie to live exactly as long as the JWT
// it carries, so a cookie never outlives (or expires before) its token.
// SameSite=Lax, not Strict: a link from another site (e.g. GitHub) must open
// the page signed in.
func setAuthCookie(w http.ResponseWriter, tokenString string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "user_data",
		Value:    tokenString,
		Path:     "/",
		MaxAge:   int(JwtAuth.TokenDuration.Seconds()),
		HttpOnly: true,
		Secure:   SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func optionalUserSession(r *http.Request) *auth.UserClaims {
	cookie, err := r.Cookie("user_data")
	if err != nil {
		return nil
	}

	userClaim, err := JwtAuth.ExtractUserInfoWithRoles(cookie.Value)
	if err != nil {
		return nil
	}

	// A password change or reset bumps the stored version, ending every
	// session issued before it.
	dbUser, err := DB.GetUser(userClaim.ID)
	if err != nil || dbUser.TokenVersion != userClaim.TokenVersion {
		return nil
	}

	// Teacher status is determined by config, not the token, so config
	// changes apply to existing sessions immediately.
	userClaim.IsTeacher = AppConfig.IsTeacher(userClaim.ID)
	return userClaim
}

func userSession(w http.ResponseWriter, r *http.Request) *auth.UserClaims {
	user := optionalUserSession(r)
	if user == nil {
		renderAuthRequired(w, r)
	}
	return user
}

func teacherSession(w http.ResponseWriter, r *http.Request) *auth.UserClaims {
	userClaim := userSession(w, r)
	if userClaim == nil {
		return nil
	}
	if !userClaim.IsTeacher {
		httpError(w, r, "Only teachers can do that", http.StatusForbidden)
		return nil
	}
	return userClaim
}

func studentSession(w http.ResponseWriter, r *http.Request) *auth.UserClaims {
	userClaim := userSession(w, r)
	if userClaim == nil {
		return nil
	}
	if !userClaim.IsStudent {
		httpError(w, r, "Only students can do that", http.StatusForbidden)
		return nil
	}
	return userClaim
}

func renderAuthPageWithError(w http.ResponseWriter, r *http.Request, errorMsg string) {
	renderAuthPage(w, r, errorMsg, "")
}

// renderAuthPage renders the sign-in/sign-up page. Both forms carry the
// request's next (the page to return to), so a failed attempt keeps it.
func renderAuthPage(w http.ResponseWriter, r *http.Request, errorMsg, resetUserID string) {
	data := struct {
		Error       string
		ResetUserID string
		Next        string
	}{
		Error:       errorMsg,
		ResetUserID: resetUserID,
		Next:        localPath(r.FormValue("next")),
	}
	renderPage(w, r, "templates/auth.html", data)
}

// localPath returns next when it is a path on this site (e.g. "/lesson/x"),
// and "" otherwise, so a crafted ?next= cannot send a user to another site.
func localPath(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.Contains(next, `\`) || strings.IndexFunc(next, unicode.IsControl) >= 0 {
		return ""
	}
	if u, err := url.Parse(next); err != nil || u.Scheme != "" || u.Host != "" {
		return ""
	}
	return next
}

// afterSignin is where a successful sign-in or sign-up lands: the page the
// user came from (the form's next), else their dashboard.
func afterSignin(r *http.Request, userID storage.UserID) string {
	if next := localPath(r.FormValue("next")); next != "" {
		return next
	}
	return "/user/" + userID
}

func SignupHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		renderAuthPageWithError(w, r, "Failed to parse form")
		return
	}

	id := r.FormValue("id")
	password := r.FormValue("password")
	username := r.FormValue("username")

	if id == "" || password == "" || username == "" {
		renderAuthPageWithError(w, r, "All fields are required")
		return
	}

	if !numericIDRegexp.MatchString(id) {
		renderAuthPageWithError(w, r, "ID must contain digits only")
		return
	}

	if err := passwordvalidator.Validate(password, minEntropyBits); err != nil {
		renderAuthPageWithError(w, r, fmt.Sprintf("Password error: %v", err))
		return
	}

	_, err := DB.GetUser(id)
	if err == nil {
		renderAuthPageWithError(w, r, "User already exists")
		return
	}

	passwordHash, err := bcrypto.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		renderAuthPageWithError(w, r, "Error generating password hash")
		return
	}

	// All signups create students; teacher status is determined by config
	isTeacher := AppConfig.IsTeacher(id)
	tokenString, err := JwtAuth.GenerateToken(username, id, true, isTeacher, 0)
	if err != nil {
		renderAuthPageWithError(w, r, "Error generating token")
		return
	}

	userData := &storage.UserData{
		ID:           id,
		Username:     username,
		PasswordHash: passwordHash,
		IsStudent:    true,
		IsTeacher:    isTeacher,
		UserGroup:    "student",
	}

	if err := DB.SaveUser(userData); err != nil {
		renderAuthPageWithError(w, r, "Error creating user")
		log.Printf("Error saving user: %v", err)
		return
	}

	log.Printf("action=signup user=%s", id)
	analytics.Identify(id, username)
	analytics.Track(id, "sign_up", map[string]any{"is_teacher": isTeacher})
	setAuthCookie(w, tokenString)
	redirectTo(w, r, afterSignin(r, id))
}

func SigninHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		renderAuthPageWithError(w, r, "Failed to parse form")
		return
	}

	id := r.FormValue("id")
	password := r.FormValue("password")

	if id == "" || password == "" {
		renderAuthPageWithError(w, r, "ID and password are required")
		return
	}

	if signinLimiter.isLocked(id) {
		renderAuthPageWithError(w, r, "Too many failed attempts. Try again later.")
		return
	}

	user, err := DB.GetUser(id)
	if err != nil {
		signinLimiter.recordFailure(id)
		renderAuthPageWithError(w, r, "Invalid ID or password")
		return
	}

	if err := bcrypto.CompareHashAndPassword(user.PasswordHash, []byte(password)); err != nil {
		signinLimiter.recordFailure(id)
		renderAuthPage(w, r, "Invalid ID or password", id)
		return
	}

	signinLimiter.reset(id)

	// Teacher status is determined by config, not stored value
	isTeacher := AppConfig.IsTeacher(user.ID)
	if user.IsTeacher != isTeacher {
		if err := DB.UpdateIsTeacher(user.ID, isTeacher); err != nil {
			log.Printf("action=signin user=%s error syncing teacher status: %v", user.ID, err)
		}
	}
	tokenString, err := JwtAuth.GenerateToken(user.Username, user.ID, true, isTeacher, user.TokenVersion)
	if err != nil {
		renderAuthPageWithError(w, r, "Error generating token")
		return
	}

	log.Printf("action=signin user=%s", user.ID)
	analytics.Identify(user.ID, user.Username)
	analytics.Track(user.ID, "sign_in", map[string]any{"is_teacher": isTeacher})
	setAuthCookie(w, tokenString)
	redirectTo(w, r, afterSignin(r, user.ID))
}

// redirectTo performs a full-page redirect. For HTMX requests it uses HX-Redirect
// so the browser URL changes; for plain requests it uses 303 See Other.
func redirectTo(w http.ResponseWriter, r *http.Request, url string) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusOK)
	} else {
		http.Redirect(w, r, url, http.StatusSeeOther)
	}
}

// TokenHandler shows the current user's JWT token (requires authentication).
// Useful for API access.
func TokenHandler(w http.ResponseWriter, r *http.Request) {
	claims := userSession(w, r)
	if claims == nil {
		return
	}

	cookie, err := r.Cookie("user_data")
	if err != nil {
		renderAuthPageWithError(w, r, "No active session")
		return
	}

	data := struct {
		Token     string
		Link      string
		Username  string
		ID        storage.UserID
		IsStudent bool
		IsTeacher bool
	}{
		Token:     cookie.Value,
		Link:      "/user/" + claims.ID,
		Username:  claims.Username,
		ID:        claims.ID,
		IsStudent: claims.IsStudent,
		IsTeacher: claims.IsTeacher,
	}

	renderPage(w, r, "templates/token.html", data)
}

func SetCookieHandler(w http.ResponseWriter, r *http.Request) {
	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		renderAuthPageWithError(w, r, "Token is required")
		return
	}

	claims, err := JwtAuth.ValidateToken(tokenString)
	if err != nil {
		renderAuthPageWithError(w, r, "Invalid or expired token")
		return
	}

	setAuthCookie(w, tokenString)
	http.Redirect(w, r, "/user/"+claims.ID, http.StatusSeeOther)
}

func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "user_data",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func getUserClaim(w http.ResponseWriter, r *http.Request) *auth.UserClaims {
	cookie, err := r.Cookie("user_data")
	if err != nil {
		renderAuthRequired(w, r)
		return nil
	}

	userClaim, err := JwtAuth.ExtractUserInfoWithRoles(cookie.Value)
	if err != nil {
		invalidateCookie(w)
		return nil
	}
	return userClaim
}

func invalidateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "user_data",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Now().Add(-1 * time.Hour),
		HttpOnly: true,
		Secure:   SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
}
