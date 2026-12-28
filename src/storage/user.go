package storage

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	bolt "go.etcd.io/bbolt"
)

type UserID = string

// UserNote is a single teacher note about a user. Notes are append-only and
// shared between teachers.
type UserNote struct {
	Content    string    `json:"content"`
	AuthorID   UserID    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// TopicCheck is one answer to a topic question, recorded by a teacher.
// Checks are shared between teachers; one recorded by mistake can be deleted.
type TopicCheck struct {
	// Question is "<topic-id>.<n>", or "" for a teacher's own question; Text
	// is a snapshot of the question, so the history stays readable after the
	// bank is edited.
	Question    string    `json:"question"`
	Text        string    `json:"text"`
	Result      string    `json:"result"` // CheckOK, CheckPartial or CheckFail
	TaskID      TaskID    `json:"task_id,omitempty"`
	TeacherID   UserID    `json:"teacher_id"`
	TeacherName string    `json:"teacher_name"`
	CreatedAt   time.Time `json:"created_at"`
	// ChangedBy / ChangedAt are set when a teacher later corrects Result.
	ChangedBy string     `json:"changed_by,omitempty"`
	ChangedAt *time.Time `json:"changed_at,omitempty"`
}

const (
	CheckOK      = "ok"
	CheckPartial = "partial"
	CheckFail    = "fail"
)

type UserData struct {
	ID            UserID `json:"id"`
	PasswordHash  []byte
	Username      string                  `json:"username"`
	UserGroup     string                  `json:"user_group"`
	CreatedAt     time.Time               `json:"created_at"`
	IsStudent     bool                    `json:"is_student"`
	IsTeacher     bool                    `json:"is_teacher"`
	LessonIDs     []LessonID              `json:"lesson_ids"`
	Journals      map[TaskID][]TaskRecord `json:"journals"`
	Notes         []UserNote              `json:"notes,omitempty"`
	Checks        []TopicCheck            `json:"checks,omitempty"`
	ResetToken    string                  `json:"reset_token,omitempty"`
	ResetTokenExp time.Time               `json:"reset_token_exp,omitempty"`
	// TokenVersion is copied into every session token; UpdatePassword bumps
	// it, ending every session issued before.
	TokenVersion int `json:"token_version,omitempty"`
	// FavoriteQuestions are a teacher's own favorite catalog questions
	// ("<topic-id>.<n>"): the prompter offers them first.
	FavoriteQuestions []string `json:"favorite_questions,omitempty"`
}

func (d *DB) SaveUser(userData *UserData) error {
	if userData.ID == "" {
		return fmt.Errorf("user ID cannot be empty")
	}

	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)

		// Check if user exists
		existingData := b.Get([]byte(userData.ID))
		if existingData != nil {
			// User exists, only update username if needed
			var existingUser UserData
			if err := json.Unmarshal(existingData, &existingUser); err != nil {
				return fmt.Errorf("could not unmarshal existing user data: %w", err)
			}

			// Update username if different
			changed := false
			if existingUser.Username != userData.Username {
				existingUser.Username = userData.Username
				changed = true
			}

			// Update role flags if different
			if existingUser.IsStudent != userData.IsStudent {
				existingUser.IsStudent = userData.IsStudent
				changed = true
			}
			if existingUser.IsTeacher != userData.IsTeacher {
				existingUser.IsTeacher = userData.IsTeacher
				changed = true
			}

			if existingUser.UserGroup != userData.UserGroup && userData.UserGroup != "" {
				existingUser.UserGroup = userData.UserGroup
				changed = true
			}

			if len(userData.PasswordHash) > 0 {
				existingUser.PasswordHash = userData.PasswordHash
				changed = true
			}

			// Preserve existing journals if not updating them
			if len(userData.Journals) > 0 {
				existingUser.Journals = userData.Journals
				changed = true
			}

			// Preserve existing lesson IDs if not updating them
			if len(userData.LessonIDs) > 0 {
				existingUser.LessonIDs = userData.LessonIDs
				changed = true
			}

			// If nothing changed, return early
			if !changed {
				return nil
			}

			buf, err := json.Marshal(existingUser)
			if err != nil {
				return fmt.Errorf("could not marshal user data: %w", err)
			}

			return b.Put([]byte(userData.ID), buf)
		}

		// New user, set creation time
		now := time.Now()
		if userData.CreatedAt.IsZero() {
			userData.CreatedAt = now
		}

		// Initialize journals if nil
		if userData.Journals == nil {
			userData.Journals = make(map[TaskID][]TaskRecord)
		}

		// Initialize lesson IDs if nil
		if userData.LessonIDs == nil {
			userData.LessonIDs = []LessonID{}
		}

		if err := appendToIndex(b, "users", userData.ID); err != nil {
			return err
		}

		buf, err := json.Marshal(userData)
		if err != nil {
			return fmt.Errorf("could not marshal user data: %w", err)
		}

		return b.Put([]byte(userData.ID), buf)
	})
}

func (d *DB) ListUsers() ([]*UserData, error) {
	var users []*UserData
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		ids, err := getIndex(b, "users")
		if err != nil {
			return err
		}
		for _, id := range ids {
			user, err := getValue[UserData](b, id)
			if err != nil {
				return err
			}
			users = append(users, user)
		}
		return nil
	})
	return users, err
}

func (d *DB) SetResetToken(userID, token string, exp time.Time) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		user.ResetToken = token
		user.ResetTokenExp = exp
		return setValue(b, userID, *user)
	})
}

// UpdatePassword sets a new password hash and bumps the token version, ending
// every session issued before. Returns the new token version.
func (d *DB) UpdatePassword(userID string, passwordHash []byte) (int, error) {
	var version int
	err := d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		user.PasswordHash = passwordHash
		user.ResetToken = ""
		user.ResetTokenExp = time.Time{}
		user.TokenVersion++
		version = user.TokenVersion
		return setValue(b, userID, *user)
	})
	return version, err
}

func (d *DB) UpdateIsTeacher(userID UserID, isTeacher bool) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		user.IsTeacher = isTeacher
		return setValue(b, userID, *user)
	})
}

func (d *DB) UpdateUsername(userID, username string) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		user.Username = username
		return setValue(b, userID, *user)
	})
}

// AddUserNote appends a teacher note to a user's note list.
func (d *DB) AddUserNote(userID string, note UserNote) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		if note.CreatedAt.IsZero() {
			note.CreatedAt = time.Now()
		}
		user.Notes = append(user.Notes, note)
		return setValue(b, userID, *user)
	})
}

func (d *DB) GetUser(id string) (*UserData, error) {
	if id == "" {
		return nil, fmt.Errorf("user ID cannot be empty")
	}

	var userData UserData
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		data := b.Get([]byte(id))
		if data == nil {
			return fmt.Errorf("user not found")
		}

		return json.Unmarshal(data, &userData)
	})

	if err != nil {
		return nil, err
	}

	return &userData, nil
}

// AddTopicCheck appends a topic check to a user's check log.
func (d *DB) AddTopicCheck(userID string, check TopicCheck) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		if check.CreatedAt.IsZero() {
			check.CreatedAt = time.Now()
		}
		user.Checks = append(user.Checks, check)
		return setValue(b, userID, *user)
	})
}

// UpdateTopicCheckResult corrects the result of the user's index-th check.
// createdAt must match the check's CreatedAt, so a stale page can't change a
// different check.
func (d *DB) UpdateTopicCheckResult(userID string, index int, createdAt time.Time, result, changedBy string) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		if index < 0 || index >= len(user.Checks) || !user.Checks[index].CreatedAt.Equal(createdAt) {
			return fmt.Errorf("check not found")
		}
		now := time.Now()
		c := &user.Checks[index]
		c.Result, c.ChangedBy, c.ChangedAt = result, changedBy, &now
		return setValue(b, userID, *user)
	})
}

// DeleteTopicCheck removes the user's index-th check, recorded by mistake,
// and returns it. createdAt must match the check's CreatedAt, so a stale page
// can't delete a different check.
func (d *DB) DeleteTopicCheck(userID string, index int, createdAt time.Time) (TopicCheck, error) {
	var deleted TopicCheck
	err := d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		if index < 0 || index >= len(user.Checks) || !user.Checks[index].CreatedAt.Equal(createdAt) {
			return fmt.Errorf("check not found")
		}
		deleted = user.Checks[index]
		user.Checks = append(user.Checks[:index], user.Checks[index+1:]...)
		return setValue(b, userID, *user)
	})
	return deleted, err
}

// SetFavoriteQuestion adds (on) or removes a question ref in the user's
// favorites; adding one already there changes nothing.
func (d *DB) SetFavoriteQuestion(userID, ref string, on bool) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		user, err := getValue[UserData](b, userID)
		if err != nil {
			return err
		}
		if slices.Contains(user.FavoriteQuestions, ref) == on {
			return nil
		}
		if on {
			user.FavoriteQuestions = append(user.FavoriteQuestions, ref)
		} else {
			user.FavoriteQuestions = slices.DeleteFunc(user.FavoriteQuestions, func(f string) bool { return f == ref })
		}
		return setValue(b, userID, *user)
	})
}
