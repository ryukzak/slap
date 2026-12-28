package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupTestDB(t *testing.T) (*DB, string) {
	tempDir, err := os.MkdirTemp("", "slap-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	dbPath := filepath.Join(tempDir, "test.db")
	db, err := NewDB(dbPath, "")
	if err != nil {
		_ = os.RemoveAll(tempDir)
		t.Fatalf("Failed to create test database: %v", err)
	}

	return db, tempDir
}

func cleanupTestDB(db *DB, tempDir string) {
	if db != nil {
		_ = db.Close()
	}
	if tempDir != "" {
		_ = os.RemoveAll(tempDir)
	}
}

func TestSaveAndGetUser(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer cleanupTestDB(db, tempDir)

	user := &UserData{
		ID:       "123",
		Username: "testuser",
	}

	err := db.SaveUser(user)
	if err != nil {
		t.Fatalf("Failed to save user: %v", err)
	}

	retrieved, err := db.GetUser("123")
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}

	if retrieved.ID != user.ID {
		t.Errorf("Expected user ID %s, got %s", user.ID, retrieved.ID)
	}

	if retrieved.Username != user.Username {
		t.Errorf("Expected username %s, got %s", user.Username, retrieved.Username)
	}

	if retrieved.CreatedAt.IsZero() {
		t.Error("Expected CreatedAt to be set")
	}

	// Check that Journals is initialized
	if retrieved.Journals == nil {
		t.Error("Expected Journals to be initialized")
	}

	// Check that LessonIDs is initialized
	if retrieved.LessonIDs == nil {
		t.Error("Expected LessonIDs to be initialized")
	}

	// Check that role flags are preserved
	if retrieved.IsStudent != false {
		t.Error("Expected IsStudent to be false by default")
	}
	if retrieved.IsTeacher != false {
		t.Error("Expected IsTeacher to be false by default")
	}
}

func TestGetNonExistentUser(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer cleanupTestDB(db, tempDir)

	_, err := db.GetUser("nonexistent")
	if err == nil {
		t.Error("Expected error when getting non-existent user")
	}
}

func TestEmptyIDValidation(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer cleanupTestDB(db, tempDir)

	// Test saving with empty ID
	err := db.SaveUser(&UserData{Username: "noID"})
	if err == nil {
		t.Error("Expected error when saving user with empty ID")
	}

	// Test updating an existing user's username
	user := &UserData{
		ID:       "update_test",
		Username: "original_name",
	}
	err = db.SaveUser(user)
	if err != nil {
		t.Fatalf("Failed to save initial user: %v", err)
	}

	// Update username
	updatedUser := &UserData{
		ID:       "update_test",
		Username: "updated_name",
	}
	err = db.SaveUser(updatedUser)
	if err != nil {
		t.Fatalf("Failed to update user: %v", err)
	}

	// Get the user and verify username was updated
	retrieved, err := db.GetUser("update_test")
	if err != nil {
		t.Fatalf("Failed to get updated user: %v", err)
	}
	if retrieved.Username != "updated_name" {
		t.Errorf("Expected username to be updated to %s, got %s",
			"updated_name", retrieved.Username)
	}

	// Test getting with empty ID
	_, err = db.GetUser("")
	if err == nil {
		t.Error("Expected error when getting user with empty ID")
	}
}

func TestUserRoleFlags(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer cleanupTestDB(db, tempDir)

	// Test saving user with role flags
	user := &UserData{
		ID:        "teacher1",
		Username:  "teacheruser",
		IsStudent: false,
		IsTeacher: true,
	}

	err := db.SaveUser(user)
	if err != nil {
		t.Fatalf("Failed to save user: %v", err)
	}

	// Retrieve and verify
	retrieved, err := db.GetUser("teacher1")
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}

	if retrieved.IsStudent != false {
		t.Errorf("Expected IsStudent false, got %v", retrieved.IsStudent)
	}
	if retrieved.IsTeacher != true {
		t.Errorf("Expected IsTeacher true, got %v", retrieved.IsTeacher)
	}

	// Test updating role flags
	user.IsStudent = true
	err = db.SaveUser(user)
	if err != nil {
		t.Fatalf("Failed to update user: %v", err)
	}

	retrieved, err = db.GetUser("teacher1")
	if err != nil {
		t.Fatalf("Failed to get updated user: %v", err)
	}

	if retrieved.IsStudent != true {
		t.Errorf("Expected IsStudent true after update, got %v", retrieved.IsStudent)
	}
	if retrieved.IsTeacher != true {
		t.Errorf("Expected IsTeacher true after update, got %v", retrieved.IsTeacher)
	}
}

func TestUpdatePasswordBumpsTokenVersion(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer cleanupTestDB(db, tempDir)

	if err := db.SaveUser(&UserData{ID: "1", Username: "User", IsStudent: true}); err != nil {
		t.Fatal(err)
	}

	version, err := db.UpdatePassword("1", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	if version != 1 {
		t.Errorf("UpdatePassword() version = %d, want 1", version)
	}

	user, err := db.GetUser("1")
	if err != nil {
		t.Fatal(err)
	}
	if user.TokenVersion != 1 {
		t.Errorf("stored TokenVersion = %d, want 1", user.TokenVersion)
	}
}

func TestUpdateTopicCheckResult(t *testing.T) {
	db, _ := setupTestDB(t)
	if err := db.SaveUser(&UserData{ID: "s1", Username: "s"}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if err := db.AddTopicCheck("s1", TopicCheck{Question: "a.1", Result: CheckFail, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateTopicCheckResult("s1", 0, at.Add(time.Second), CheckOK, "T"); err == nil {
		t.Error("stale created_at accepted")
	}
	if err := db.UpdateTopicCheckResult("s1", 1, at, CheckOK, "T"); err == nil {
		t.Error("out-of-range index accepted")
	}
	if err := db.UpdateTopicCheckResult("s1", 0, at, CheckOK, "T"); err != nil {
		t.Fatal(err)
	}
	u, err := db.GetUser("s1")
	if err != nil {
		t.Fatal(err)
	}
	if c := u.Checks[0]; c.Result != CheckOK || c.ChangedBy != "T" || c.ChangedAt == nil || len(u.Checks) != 1 {
		t.Errorf("check after change = %+v", c)
	}
}

func TestDeleteTopicCheck(t *testing.T) {
	db, _ := setupTestDB(t)
	if err := db.SaveUser(&UserData{ID: "s1", Username: "s"}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, ref := range []string{"a.1", "a.2", "a.3"} {
		if err := db.AddTopicCheck("s1", TopicCheck{Question: ref, Result: CheckOK, CreatedAt: at.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.DeleteTopicCheck("s1", 1, at); err == nil {
		t.Error("stale created_at accepted")
	}
	if _, err := db.DeleteTopicCheck("s1", 3, at); err == nil {
		t.Error("out-of-range index accepted")
	}
	deleted, err := db.DeleteTopicCheck("s1", 1, at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Question != "a.2" {
		t.Errorf("deleted = %+v, want a.2", deleted)
	}
	u, err := db.GetUser("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Checks) != 2 || u.Checks[0].Question != "a.1" || u.Checks[1].Question != "a.3" {
		t.Errorf("checks after delete = %+v", u.Checks)
	}
}

func TestSetFavoriteQuestion(t *testing.T) {
	db, _ := setupTestDB(t)
	if err := db.SaveUser(&UserData{ID: "t1", Username: "t", IsTeacher: true}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		ref  string
		on   bool
		want []string
	}{
		{"a.1", true, []string{"a.1"}},
		{"b.2", true, []string{"a.1", "b.2"}},
		{"a.1", true, []string{"a.1", "b.2"}}, // a repeated tap adds nothing
		{"a.1", false, []string{"b.2"}},
		{"c.1", false, []string{"b.2"}},
	} {
		if err := db.SetFavoriteQuestion("t1", step.ref, step.on); err != nil {
			t.Fatal(err)
		}
		u, err := db.GetUser("t1")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(u.FavoriteQuestions, ",") != strings.Join(step.want, ",") {
			t.Errorf("after %s=%v: favorites = %v, want %v", step.ref, step.on, u.FavoriteQuestions, step.want)
		}
	}
	if err := db.SetFavoriteQuestion("nobody", "a.1", true); err == nil {
		t.Error("unknown user accepted")
	}
}
