package storage

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	bolt "go.etcd.io/bbolt"
)

type LessonID = string

type Lesson struct {
	ID                    UserID         `json:"id"`
	TeacherID             UserID         `json:"teacher_id"`
	DateTime              time.Time      `json:"datetime"`
	EnrolledTasks         []EnrolledTask `json:"submissions"`
	PreviousEnrolledTasks []EnrolledTask `json:"previous_submissions"`

	TeacherName          string     `json:"teacher_name"`
	Description          string     `json:"description"`
	RegistrationDeadline *time.Time `json:"registration_deadline,omitempty"`
	Capacity             int        `json:"capacity,omitempty"`
}

// IsRegistrationOpen returns true if students can still register.
// If RegistrationDeadline is set, it uses that; otherwise registration is
// open until the lesson starts.
func (l Lesson) IsRegistrationOpen() bool {
	if l.RegistrationDeadline != nil {
		return time.Now().Before(*l.RegistrationDeadline)
	}
	return l.DateTime.After(time.Now())
}

type EnrolledTask struct {
	TaskRecordID string         `json:"journal_entry_id"`
	StudentID    string         `json:"user_id"`
	TaskID       string         `json:"task_id"`
	Excerpt      string         `json:"description"`
	Status       TaskRecordType `json:"status"`
	SubmitAt     time.Time      `json:"submit_at"`
}

// UnmarshalJSON normalizes the Status field so old on-disk values like
// "revoked" and "review" are mapped to their canonical forms on every read.
func (e *EnrolledTask) UnmarshalJSON(data []byte) error {
	type raw EnrolledTask // break recursion
	var r raw
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*e = EnrolledTask(r)
	e.Status = normalizeType(e.Status)
	return nil
}

func (l *Lesson) RegisteredCount() int {
	count := 0
	for _, t := range l.EnrolledTasks {
		if t.Status == RegisterRecord || t.Status == ReviewedRecord {
			count++
		}
	}
	return count
}

func (l *Lesson) ReviewedCount() int {
	count := 0
	for _, t := range l.EnrolledTasks {
		if t.Status == ReviewedRecord {
			count++
		}
	}
	return count
}

func (l *Lesson) RevokedCount() int {
	count := 0
	for _, t := range l.PreviousEnrolledTasks {
		if t.Status == RevokeRecord {
			count++
		}
	}
	return count
}

const lessonsKey = "lessons"

func sortLessonsByDate(entries []*Lesson) {
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].DateTime.After(entries[j].DateTime)
	})
}

func (d *DB) ListLessons() ([]*Lesson, error) {
	var lessons []*Lesson
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)

		index, err := getIndex(b, lessonsKey)
		if err != nil {
			return err
		}

		for _, key := range index {
			data := b.Get([]byte(key))
			if data == nil {
				return fmt.Errorf("could not find lesson data for key %s", key)
			}
			var lesson Lesson
			if err := json.Unmarshal(data, &lesson); err != nil {
				return fmt.Errorf("could not unmarshal lesson data: %w", err)
			}
			lessons = append(lessons, &lesson)
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	sortLessonsByDate(lessons)
	return lessons, nil
}

func (d *DB) GetLesson(lessonID LessonID) (*Lesson, error) {
	if lessonID == "" {
		return nil, fmt.Errorf("lesson ID cannot be empty")
	}

	var result Lesson
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}
		result = *lesson
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (d *DB) AddLesson(lesson *Lesson) error {
	if lesson.TeacherID == "" || lesson.TeacherName == "" || lesson.DateTime.IsZero() {
		return fmt.Errorf("incorrect lesson")
	}

	lesson.ID = "lesson:" + lesson.TeacherID + ":" + uuid.New().String()
	lesson.EnrolledTasks = []EnrolledTask{}

	teacherLessonsKey := "teacher:" + lesson.TeacherID + ":lessons"

	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)

		if err := appendToIndex(b, teacherLessonsKey, lesson.ID); err != nil {
			return err
		}
		if err := appendToIndex(b, lessonsKey, lesson.ID); err != nil {
			return err
		}

		buf, err := json.Marshal(lesson)
		if err != nil {
			return fmt.Errorf("could not marshal lesson data: %w", err)
		}
		return b.Put([]byte(lesson.ID), buf)
	})
}

func (d *DB) DeleteLesson(lessonID LessonID, teacherID UserID) error {
	if lessonID == "" {
		return fmt.Errorf("lesson ID cannot be empty")
	}

	teacherLessonsKey := "teacher:" + teacherID + ":lessons"

	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)

		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}

		// Append a RevokeRecord for each currently-registered enrollment so
		// students can re-register to another lesson without resubmitting.
		for _, enrolled := range lesson.EnrolledTasks {
			if enrolled.Status != RegisterRecord {
				continue
			}
			regRecord, err := readRecordRaw(b, enrolled.TaskRecordID)
			if err != nil {
				continue // best-effort; skip on error
			}
			revokeRecord := TaskRecord{
				TaskID:     enrolled.TaskID,
				StudentID:  enrolled.StudentID,
				AuthorID:   enrolled.StudentID,
				AuthorName: regRecord.AuthorName,
				Type:       RevokeRecord,
				LessonID:   lessonID,
				CreatedAt:  time.Now(),
				SubmitAt:   regRecord.SubmitAt,
				Counter:    regRecord.Counter + 1,
				Content:    regRecord.Content,
			}
			_ = appendRecordInTx(b, &revokeRecord) // best-effort
		}

		if err := removeFromIndex(b, lessonsKey, lessonID); err != nil {
			return err
		}
		if err := removeFromIndex(b, teacherLessonsKey, lessonID); err != nil {
			return err
		}
		return b.Delete([]byte(lessonID))
	})
}

func (d *DB) UpdateLessonDescription(lessonID LessonID, description string) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}
		lesson.Description = description
		return setValue(b, lessonID, *lesson)
	})
}

// SetLessonCapacity sets the lesson's capacity. A capacity of 0 means unlimited.
func (d *DB) SetLessonCapacity(lessonID LessonID, capacity int) error {
	if capacity < 0 {
		return fmt.Errorf("capacity cannot be negative")
	}
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}
		lesson.Capacity = capacity
		return setValue(b, lessonID, *lesson)
	})
}

func (d *DB) SetLessonDateTime(lessonID LessonID, datetime time.Time) error {
	if datetime.IsZero() {
		return fmt.Errorf("lesson datetime cannot be empty")
	}
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}
		lesson.DateTime = datetime
		return setValue(b, lessonID, *lesson)
	})
}

func (d *DB) SetLessonDeadline(lessonID LessonID, deadline time.Time) error {
	return d.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		lesson, err := getValue[Lesson](b, lessonID)
		if err != nil {
			return err
		}
		lesson.RegistrationDeadline = &deadline
		return setValue(b, lessonID, *lesson)
	})
}

func (d *DB) ListLessonTaskRecords(lesson *Lesson) ([]*TaskRecord, error) {
	var result []*TaskRecord
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		for _, enrolledTask := range lesson.EnrolledTasks {
			taskRecord, err := readRecordRaw(b, enrolledTask.TaskRecordID)
			if err != nil {
				return err
			}
			// In the immutable model the record at TaskRecordID is a RegisterRecord.
			// Use EnrolledTask.Status as the effective status for lesson display so
			// handlers can detect reviewed/revoked states correctly.
			taskRecord.Type = enrolledTask.Status
			if taskRecord.SubmitAt.IsZero() {
				taskRecord.SubmitAt = enrolledTask.SubmitAt
			}
			result = append(result, taskRecord)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	SortTaskRecordsOldestFirst(result)
	return result, nil
}

func (d *DB) ListLessonPreviousTaskRecords(lesson *Lesson) ([]*TaskRecord, error) {
	var result []*TaskRecord
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		for _, enrolledTask := range lesson.PreviousEnrolledTasks {
			taskRecord, err := readRecordRaw(b, enrolledTask.TaskRecordID)
			if err != nil {
				return err
			}
			// Use EnrolledTask.Status as the effective status so handlers can
			// distinguish reviewed from revoked previous enrollments.
			taskRecord.Type = enrolledTask.Status
			if taskRecord.SubmitAt.IsZero() {
				taskRecord.SubmitAt = enrolledTask.SubmitAt
			}
			// The record at TaskRecordID is the RegisterRecord, always authored by
			// the student, so a revoked enrollment needs its RevokeRecord to say
			// what became of it and who ended it.
			if enrolledTask.Status == RevokeRecord {
				if status, revoke := resolveRevokedEnrollment(b, lesson.ID, enrolledTask); revoke != nil {
					taskRecord.Type = status
					taskRecord.AuthorID = revoke.AuthorID
					taskRecord.AuthorName = revoke.AuthorName
				}
			}
			result = append(result, taskRecord)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	SortTaskRecordsOldestFirst(result)
	return result, nil
}

// resolveRevokedEnrollment reports what actually became of a revoked enrollment,
// plus the RevokeRecord that ended it.
//
// A revoke immediately followed by a review means the work was checked outside
// this lesson (a teacher checking from the task page drops the registration
// first, so the review is never credited to the lesson). A revoke followed by
// anything else — or by nothing — is a genuine drop: the student withdrew, the
// teacher cleared the queue, or the lesson was deleted. The author of the
// revoke alone cannot tell these apart, since clearing a queue is also a
// teacher action.
//
// Returns a nil record when the RevokeRecord cannot be located, leaving the
// caller's status untouched.
func resolveRevokedEnrollment(b *bolt.Bucket, lessonID LessonID, enrolled EnrolledTask) (TaskRecordType, *TaskRecord) {
	keys, err := getIndex(b, "tasks:"+enrolled.StudentID+":"+enrolled.TaskID)
	if err != nil || len(keys) == 0 {
		return RevokeRecord, nil
	}
	records, err := readAndNormalizeRecords(b, keys)
	if err != nil {
		return RevokeRecord, nil
	}

	// records is oldest-first: find this enrollment's RegisterRecord, then the
	// first revoke of it, then whatever came next.
	start := 0
	for i := range records {
		if records[i].ID == enrolled.TaskRecordID {
			start = i + 1
			break
		}
	}
	for i := start; i < len(records); i++ {
		if records[i].Type != RevokeRecord || records[i].LessonID != lessonID {
			continue
		}
		revoke := records[i]
		if i+1 < len(records) && records[i+1].Type == ReviewedRecord {
			return CheckedElsewhereRecord, &revoke
		}
		return RevokeRecord, &revoke
	}
	return RevokeRecord, nil
}

// LessonActivity is one event in a lesson's history: a student registering a
// task, the registration being dropped, or the task being checked.
type LessonActivity struct {
	At          time.Time
	StudentID   string
	StudentName string
	TaskID      string
	Action      TaskRecordType
	// ActorName is whoever performed the action when it was not the student
	// (a teacher dropping or checking the task); empty otherwise.
	ActorName string
	// Tags are the task's active tags right after a check, as they stood at
	// that moment (later reviews don't change them). Empty for other events.
	Tags []Tag
}

// ListLessonActivity returns the lesson's register/drop/check events,
// oldest-first. Register and revoke records carry the lesson ID; a check is
// the teacher review directly following one of this lesson's registrations.
func (d *DB) ListLessonActivity(lesson *Lesson) ([]LessonActivity, error) {
	var result []LessonActivity
	err := d.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(d.bucketName)
		seen := map[string]bool{}
		all := append(append([]EnrolledTask{}, lesson.EnrolledTasks...), lesson.PreviousEnrolledTasks...)
		for _, enrolled := range all {
			key := enrolled.StudentID + ":" + enrolled.TaskID
			if seen[key] {
				continue
			}
			seen[key] = true

			keys, err := getIndex(b, "tasks:"+key)
			if err != nil {
				return err
			}
			records, err := readAndNormalizeRecords(b, keys)
			if err != nil {
				return err
			}

			studentName := ""
			for _, r := range records {
				if r.AuthorID == r.StudentID {
					studentName = r.AuthorName
					break
				}
			}

			inLesson := false
			for i, r := range records {
				event := LessonActivity{At: r.CreatedAt, StudentID: r.StudentID, StudentName: studentName, TaskID: r.TaskID, Action: r.Type}
				if r.AuthorID != r.StudentID {
					event.ActorName = r.AuthorName
				}
				switch {
				case r.Type == RegisterRecord && r.LessonID == lesson.ID:
					inLesson = true
					result = append(result, event)
				case r.Type == RevokeRecord && r.LessonID == lesson.ID:
					inLesson = false
					result = append(result, event)
				case r.Type == ReviewedRecord && inLesson && r.AuthorID != r.StudentID:
					event.Tags = ComputeTags(records[:i+1])
					result = append(result, event)
				default:
					inLesson = false
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].At.Before(result[j].At) })
	return result, nil
}
