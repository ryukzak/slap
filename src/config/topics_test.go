package config

import (
	"strings"
	"testing"

	"github.com/ryukzak/slap/src/storage"
)

var catalogTasks = map[storage.TaskID]bool{
	"ac:2026-2:acc32": true, "ac:2026-2:m68k": true, "ac:2026-2:scheme": true, "other:x": true,
}

func TestParseTopics(t *testing.T) {
	data := `
catalog:
  Ваша программа @ ac:2026-2:{acc32,m68k}:
    ask: each-task
    Алгоритм и код:
      id: impl-algo
      questions:
        - text: "Объясните алгоритм: где читается ввод?"
        - text: Что делает эта инструкция?
  Аккумуляторная ISA (acc32) @ ac:2026-2:acc32:
    ask: once
    Система команд:
      id: acc32
      questions:
        - text: Зачем load_addr и load?
  Смешанная @ {ac:2026-2:scheme,other:x}:
    ask: once
    Тема:
      id: mixed
      questions:
        - text: q
`
	topics, scoring, err := parseTopics([]byte(data), catalogTasks)
	if err != nil {
		t.Fatal(err)
	}
	if scoring["recheck"] != DefaultScoring["recheck"] {
		t.Errorf("default scoring: %v", scoring)
	}
	var got []string
	for _, tp := range topics {
		got = append(got, tp.ID+"|"+tp.Group+"|"+tp.Title+"|"+tp.Ask+"|"+strings.Join(tp.RelatedTasks, ","))
	}
	want := []string{
		"impl-algo|Ваша программа|Алгоритм и код|each-task|ac:2026-2:acc32,ac:2026-2:m68k",
		"acc32|Аккумуляторная ISA (acc32)|Система команд|once|ac:2026-2:acc32",
		"mixed|Смешанная|Тема|once|ac:2026-2:scheme,other:x",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("topics in file order:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if q := topics[0].Questions; len(q) != 2 || q[0].Text != "Объясните алгоритм: где читается ввод?" {
		t.Errorf("questions: %+v", q)
	}
	if !topics[1].TaskBound() || !topics[0].TaskBound() || topics[2].TaskBound() {
		t.Error("task-bound: each-task or one task only")
	}
}

func TestParseTopicsSkip(t *testing.T) {
	data := `
catalog:
  C @ ac:2026-2:acc32:
    ask: once
    Активная:
      id: a
      questions:
        - text: old
          skip: true
        - text: new
    Снятая:
      id: b
      skip: true
      questions:
        - text: q
    Все вопросы сняты:
      id: c
      questions:
        - text: q
          skip: true
`
	topics, _, err := parseTopics([]byte(data), catalogTasks)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := topics[0], topics[1], topics[2]
	if !a.Questions[0].Skip || a.Questions[1].Skip || a.QuestionRef(1) != "a.2" {
		t.Errorf("a skipped question keeps its place: %+v", a.Questions)
	}
	if !a.Active() || b.Active() || c.Active() || !b.Skip {
		t.Errorf("active: a=%v b=%v c=%v", a.Active(), b.Active(), c.Active())
	}
	for name, data := range map[string]string{
		"topic skip not bool":    "catalog:\n  C @ ac:2026-2:acc32:\n    ask: once\n    T:\n      id: t\n      skip: maybe\n      questions:\n        - text: q\n",
		"question skip not bool": "catalog:\n  C @ ac:2026-2:acc32:\n    ask: once\n    T:\n      id: t\n      questions:\n        - text: q\n          skip: maybe\n",
	} {
		if _, _, err := parseTopics([]byte(data), catalogTasks); err == nil || !strings.Contains(err.Error(), "skip must be true or false") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestParseTopicsErrors(t *testing.T) {
	cat := func(body string) string {
		return "catalog:\n  C @ ac:2026-2:acc32:\n    ask: once\n" + body
	}
	topic := "    T:\n      id: t\n      questions:\n        - text: q\n"
	cases := map[string]struct{ data, want string }{
		"no tasks in key":    {"catalog:\n  Просто название:\n    ask: once\n" + topic, "line 2: category \"Просто название\" must be \"<name> @ <tasks>\""},
		"unknown task":       {"catalog:\n  C @ ac:2026-2:m86k:\n    ask: once\n" + topic, "unknown task \"ac:2026-2:m86k\""},
		"unknown task in {}": {"catalog:\n  C @ ac:2026-2:{acc32,m86k}:\n    ask: once\n" + topic, "unknown task \"ac:2026-2:m86k\""},
		"two {} groups":      {"catalog:\n  C @ {ac:2026-2}:{acc32}:\n    ask: once\n" + topic, "one {…} group"},
		"no ask":             {"catalog:\n  C @ ac:2026-2:acc32:\n" + topic, "category \"C\" has no ask"},
		"bad ask":            {"catalog:\n  C @ ac:2026-2:acc32:\n    ask: always\n" + topic, "line 3: category \"C\": ask must be"},
		"empty category":     {cat(""), "category \"C\" has no topics"},
		"topic not a block":  {cat("    T: q\n"), "must be a topic (id, questions) or ask"},
		"no id":              {cat("    T:\n      questions:\n        - text: q\n"), "topic \"T\" has no id"},
		"bad id":             {cat("    T:\n      id: a.b\n      questions:\n        - text: q\n"), "must not contain"},
		"duplicate id":       {cat(topic + "    T2:\n      id: t\n      questions:\n        - text: q\n"), "line 8: topic id \"t\" is used more than once"},
		"no questions":       {cat("    T:\n      id: t\n"), "topic \"T\" has no questions"},
		"question as string": {cat("    T:\n      id: t\n      questions:\n        - q\n"), "line 7: topic \"T\": a question must be \"- text: …\""},
		"hint is gone":       {cat("    T:\n      id: t\n      questions:\n        - text: q\n          hint: h\n"), "unknown key \"hint\" in a question"},
		"unquoted colon":     {cat("    T:\n      id: t\n      questions:\n        - text: Покажите в коде: где цикл?\n"), "line 7"},
		"typo in topic":      {cat("    T:\n      id: t\n      qustions:\n        - text: q\n"), "unknown key \"qustions\""},
		"unknown root key":   {"topics:\n  a: b\n", "unknown key \"topics\""},
		"unknown scoring":    {"scoring: {fun: 1}\n", "unknown scoring feature \"fun\""},
	}
	for name, c := range cases {
		_, _, err := parseTopics([]byte(c.data), catalogTasks)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

func TestParseTopicsScoring(t *testing.T) {
	_, scoring, err := parseTopics([]byte("scoring: {heard_recently: -50}\n"), catalogTasks)
	if err != nil || scoring["heard_recently"] != -50 || scoring["recheck"] != DefaultScoring["recheck"] {
		t.Errorf("override: %v %v", scoring, err)
	}
	if len(ScoringFeatures) != len(DefaultScoring) {
		t.Error("ScoringFeatures and DefaultScoring differ")
	}
	for _, f := range ScoringFeatures {
		if _, ok := DefaultScoring[f]; !ok {
			t.Errorf("no default weight for %s", f)
		}
		if ScoringFeatureHelp[f] == "" {
			t.Errorf("no help text for %s (shown on the scoring page)", f)
		}
	}
}
