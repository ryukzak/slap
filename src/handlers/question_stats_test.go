package handlers

import (
	"testing"
	"time"

	"github.com/ryukzak/slap/src/config"
	"github.com/ryukzak/slap/src/storage"
)

func TestBuildQuestionStats(t *testing.T) {
	PrimaryLoc = time.UTC
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	shared := *testTopic("io", 2)
	shared.Group, shared.Ask, shared.RelatedTasks = "Tools", config.AskOnce, []storage.TaskID{"a", "b"}
	code := *testTopic("code", 1)
	code.Group, code.Ask, code.RelatedTasks = "Code", config.AskEachTask, []storage.TaskID{"a", "b"}
	topics := []config.Topic{shared, code}

	at := func(c storage.TopicCheck, task storage.TaskID, teacher string) storage.TopicCheck {
		c.TaskID, c.TeacherID, c.TeacherName = task, teacher, teacher
		return c
	}
	users := []*storage.UserData{
		{ID: "s1", Username: "Ann", Checks: []storage.TopicCheck{
			at(check("io.1", storage.CheckOK, now.Add(-48*time.Hour)), "a", "T1"),
			at(check("io.2", storage.CheckFail, now), "b", "T2"), // re-check after OK
			at(check("code.1", storage.CheckOK, now), "a", "T1"),
			at(check("", storage.CheckPartial, now), "a", "T1"), // own question
		}},
		{ID: "s2", Username: "Bob", Checks: []storage.TopicCheck{
			at(check("io.1", storage.CheckOK, now.Add(-24*time.Hour)), "a", "T1"),
			at(check("code.1", storage.CheckPartial, now), "b", "T2"),
			at(check("gone.1", storage.CheckOK, now), "a", "T2"), // no longer in the catalog
		}},
		{ID: "s3", Username: "Cid"}, // never asked
	}

	v := buildQuestionStats(topics, users, nil)

	if v.Total.Asked != 7 || v.Total.OK != 4 || v.Total.Partial != 2 || v.Total.Fail != 1 {
		t.Errorf("total = %+v", v.Total)
	}
	if v.Students != 2 || v.Unknown != 1 || len(v.Own) != 1 || v.Own[0].Student != "Ann" {
		t.Errorf("students=%d unknown=%d own=%+v", v.Students, v.Unknown, v.Own)
	}
	if len(v.Categories) != 2 || v.Categories[0].Name != "Tools" || v.Categories[1].Name != "Code" {
		t.Fatalf("categories = %+v", v.Categories)
	}

	io := v.Categories[0].Topics[0]
	if io.Asked != 3 || io.Students != 2 || io.Covered != 1 || io.Recheck != 1 {
		t.Errorf("io topic = asked %d students %d covered %d re-check %d", io.Asked, io.Students, io.Covered, io.Recheck)
	}
	q1, q2 := io.Questions[0], io.Questions[1]
	if q1.Asked != 2 || q1.OK != 2 || q1.Students != 2 || q1.OKPercent() != "100%" || q1.Last != "12-16" {
		t.Errorf("io.1 = %+v ok%%=%s", q1, q1.OKPercent())
	}
	if q2.Asked != 1 || q2.Fail != 1 || q2.OKPercent() != "0%" {
		t.Errorf("io.2 = %+v", q2)
	}

	// each-task: counted per student and task (Ann in a, Bob in b).
	c := v.Categories[1].Topics[0]
	if c.Students != 2 || c.Covered != 1 || c.Recheck != 1 {
		t.Errorf("code topic = students %d covered %d re-check %d", c.Students, c.Covered, c.Recheck)
	}

	if len(v.Teachers) != 2 || v.Teachers[0].Name != "T1" || v.Teachers[0].Asked != 4 || v.Teachers[0].Students != 2 {
		t.Errorf("teachers = %+v", v.Teachers)
	}
}
