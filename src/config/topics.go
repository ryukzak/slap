package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/ryukzak/slap/src/storage"
	"gopkg.in/yaml.v3"
)

// Ask says where a topic counts as covered for a student.
const (
	// AskOnce: a topic answered OK in one of the category's tasks is done in
	// all of them (shared knowledge: tooling, ISA families).
	AskOnce = "once"
	// AskEachTask: the topic is asked again in each task (about the
	// student's own code or architecture).
	AskEachTask = "each-task"
)

// ScoringFeatures are the features the prompter scores each candidate
// question by; a question's score is the sum of feature value × weight.
var ScoringFeatures = []string{
	"recheck",            // 1: the topic's latest answer was fail or partial
	"new_topic",          // 1: no answers yet (in this task, for each-task topics)
	"covered",            // 1: covered — never shown, listed for debugging
	"task_bound",         // 1: asked in each task, or in one task only
	"never_asked",        // 1: this question was never asked to the student
	"answered_ok_before", // 1: last answer to this question was OK
	"failed_before",      // 1: last answer to this question was fail or partial
	"heard_recently",     // number of other students asked it in this lesson (or 24h)
	"favorite",           // 1: the teacher marked this question as a favorite
}

// ScoringFeatureHelp explains each feature on the prompter's scoring page.
var ScoringFeatureHelp = map[string]string{
	"recheck":            "1 if the topic's latest answer was \"no answer\" or \"partly\": the topic needs a re-check. Counts answers in this task for ask: each-task topics, in any task for ask: once.",
	"new_topic":          "1 if the topic has no answers yet (in this task for ask: each-task topics, in any task for ask: once).",
	"covered":            "1 if the topic is covered: an OK answer and nothing failed after it. A covered topic is never shown on the sheet.",
	"task_bound":         "1 if the topic is about this task itself: ask: each-task, or the category has this task only. Puts the ISA, variant and solution before shared topics (tooling, ISA families).",
	"never_asked":        "1 if this question was never asked to the student, in any task. Prefers a question the student has not had.",
	"answered_ok_before": "1 if the student's last answer to this question was OK, in any task. Pushes an already answered question down.",
	"failed_before":      "1 if the student's last answer to this question was \"no answer\" or \"partly\". A re-check prefers another question of the topic.",
	"heard_recently":     "How many other students got this question in this lesson (or in the last 24 hours without a current lesson): they may have heard it.",
	"favorite":           "1 if you marked this question with ★ (each teacher has their own favorites): offered before the other questions of its topic.",
}

// DefaultScoring orders re-check → new topic, task-bound topics first within
// each, then prefers the teacher's favorites and questions new to the student
// and not heard by others in the room.
var DefaultScoring = map[string]float64{
	"recheck":            100,
	"new_topic":          40,
	"covered":            -100,
	"task_bound":         20,
	"never_asked":        5,
	"answered_ok_before": -10,
	"failed_before":      -3,
	"heard_recently":     -15,
	"favorite":           10,
}

// Topic is a unit of student coverage: interchangeable questions about one
// thing; one OK answer to any of them covers the topic. Teacher-only.
type Topic struct {
	ID    string
	Title string
	// Group is the name of the category the topic is defined in.
	Group        string
	RelatedTasks []storage.TaskID
	// Ask is AskOnce or AskEachTask.
	Ask       string
	Questions []Question
	// Skip retires the topic: it stays in the file (answers keep their
	// references) but is no longer offered or counted.
	Skip bool
}

// Question is referenced by position as "<topic-id>.<n>", n from 1, so new
// questions must only be appended; to retire one, set Skip instead of
// deleting it.
type Question struct {
	Text string
	Skip bool
}

// Active reports whether the topic is offered: not skipped and with at least
// one question that is not skipped.
func (t *Topic) Active() bool {
	if t.Skip {
		return false
	}
	for _, q := range t.Questions {
		if !q.Skip {
			return true
		}
	}
	return false
}

// QuestionRef returns the "<topic-id>.<n>" reference of the i-th (0-based)
// question.
func (t *Topic) QuestionRef(i int) string {
	return t.ID + "." + strconv.Itoa(i+1)
}

// IsRelated reports whether the topic is checked as part of the task.
func (t *Topic) IsRelated(taskID storage.TaskID) bool {
	for _, id := range t.RelatedTasks {
		if id == taskID {
			return true
		}
	}
	return false
}

// TaskBound reports whether the topic is about the task itself (asked in each
// task, or in one task only) rather than shared knowledge.
func (t *Topic) TaskBound() bool {
	return t.Ask == AskEachTask || len(t.RelatedTasks) == 1
}

// GetTopic returns the topic by ID, or nil.
func (c *Config) GetTopic(id string) *Topic {
	for i := range c.Topics {
		if c.Topics[i].ID == id {
			return &c.Topics[i]
		}
	}
	return nil
}

// LookupQuestion resolves a "<topic-id>.<n>" reference.
func (c *Config) LookupQuestion(ref string) (*Topic, *Question, bool) {
	dot := strings.LastIndex(ref, ".")
	if dot < 0 {
		return nil, nil, false
	}
	topic := c.GetTopic(ref[:dot])
	n, err := strconv.Atoi(ref[dot+1:])
	if topic == nil || err != nil || n < 1 || n > len(topic.Questions) {
		return nil, nil, false
	}
	return topic, &topic.Questions[n-1], true
}

func loadTopics(path string, taskExists map[storage.TaskID]bool) ([]Topic, map[string]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("error reading catalog file: %w", err)
	}
	return parseTopics(data, taskExists)
}

// parseTopics reads the question catalog. The depth is fixed and every key
// is a human name:
//
//	catalog:
//	  <category> @ <tasks>:     tasks: ac:2026-2:acc32, ac:2026-2:{acc32,m68k},
//	    ask: once | each-task          or {ac:2026-2:acc32,ac:2026-2:m68k}
//	    <topic>:
//	      id: <latin-id>
//	      skip: true                     optional: retire the topic
//	      questions:
//	        - text: <question>
//	          skip: true                 optional: retire the question
//
// An optional top-level `scoring:` overrides DefaultScoring weights. Any
// other key, level or value is an error naming its line.
func parseTopics(data []byte, taskExists map[storage.TaskID]bool) ([]Topic, map[string]float64, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, fmt.Errorf("error parsing catalog file: %w", err)
	}
	scoring := map[string]float64{}
	for k, w := range DefaultScoring {
		scoring[k] = w
	}
	if root.Kind == 0 {
		return nil, scoring, nil
	}
	doc := root.Content[0]
	if doc.Kind != yaml.MappingNode {
		return nil, nil, catalogErr(doc, "the file must be a block of keys (catalog:)")
	}

	var catalog *yaml.Node
	for i := 0; i+1 < len(doc.Content); i += 2 {
		key, val := doc.Content[i], doc.Content[i+1]
		switch key.Value {
		case "catalog":
			catalog = val
		case "scoring":
			var weights map[string]float64
			if err := val.Decode(&weights); err != nil {
				return nil, nil, catalogErr(val, "scoring: %v", err)
			}
			for k, w := range weights {
				if _, ok := DefaultScoring[k]; !ok {
					return nil, nil, catalogErr(val, "unknown scoring feature %q (known: %s)", k, strings.Join(ScoringFeatures, ", "))
				}
				scoring[k] = w
			}
		default:
			return nil, nil, catalogErr(key, "unknown key %q (known: catalog, scoring)", key.Value)
		}
	}
	if catalog == nil {
		return nil, scoring, nil
	}
	if catalog.Kind != yaml.MappingNode {
		return nil, nil, catalogErr(catalog, "catalog must be a block of categories")
	}

	var topics []Topic
	seen := map[string]bool{}
	for i := 0; i+1 < len(catalog.Content); i += 2 {
		key, val := catalog.Content[i], catalog.Content[i+1]
		name, tasks, err := parseCategoryKey(key, taskExists)
		if err != nil {
			return nil, nil, err
		}
		if val.Kind != yaml.MappingNode {
			return nil, nil, catalogErr(key, "category %q must be a block of keys", name)
		}

		ask := ""
		var block []Topic
		for j := 0; j+1 < len(val.Content); j += 2 {
			k, v := val.Content[j], val.Content[j+1]
			if k.Value == "ask" {
				if v.Value != AskOnce && v.Value != AskEachTask {
					return nil, nil, catalogErr(v, "category %q: ask must be %q or %q", name, AskOnce, AskEachTask)
				}
				ask = v.Value
				continue
			}
			t, err := parseTopic(k, v, name, tasks)
			if err != nil {
				return nil, nil, err
			}
			if seen[t.ID] {
				return nil, nil, catalogErr(k, "topic id %q is used more than once", t.ID)
			}
			seen[t.ID] = true
			block = append(block, t)
		}
		switch {
		case ask == "":
			return nil, nil, catalogErr(key, "category %q has no ask (once or each-task)", name)
		case len(block) == 0:
			return nil, nil, catalogErr(key, "category %q has no topics", name)
		}
		for _, t := range block {
			t.Ask = ask
			topics = append(topics, t)
		}
	}
	return topics, scoring, nil
}

var bracesRe = regexp.MustCompile(`^([^{}]*)\{([^{}]*)\}([^{}]*)$`)

// parseCategoryKey splits "<name> @ <tasks>" and expands the tasks: a task
// ID, or several in braces with a common prefix and suffix,
// ac:2026-2:{acc32,m68k} = ac:2026-2:acc32 and ac:2026-2:m68k.
func parseCategoryKey(key *yaml.Node, taskExists map[storage.TaskID]bool) (string, []storage.TaskID, error) {
	name, spec, ok := strings.Cut(key.Value, " @ ")
	name, spec = strings.TrimSpace(name), strings.TrimSpace(spec)
	if !ok || name == "" || spec == "" {
		return "", nil, catalogErr(key, "category %q must be \"<name> @ <tasks>\"", key.Value)
	}
	ids := []string{spec}
	if strings.ContainsAny(spec, "{}") {
		m := bracesRe.FindStringSubmatch(spec)
		if m == nil {
			return "", nil, catalogErr(key, "category %q: tasks take one {…} group, e.g. ac:2026-2:{acc32,m68k}", name)
		}
		ids = nil
		for _, item := range strings.Split(m[2], ",") {
			if item = strings.TrimSpace(item); item != "" {
				ids = append(ids, m[1]+item+m[3])
			}
		}
	}
	var tasks []storage.TaskID
	for _, id := range ids {
		if !taskExists[id] {
			return "", nil, catalogErr(key, "category %q: unknown task %q", name, id)
		}
		tasks = append(tasks, id)
	}
	if len(tasks) == 0 {
		return "", nil, catalogErr(key, "category %q has no tasks", name)
	}
	return name, tasks, nil
}

// parseTopic reads a topic block: `id` and `questions` (a list of `text:`).
func parseTopic(key, val *yaml.Node, category string, tasks []storage.TaskID) (Topic, error) {
	t := Topic{Title: key.Value, Group: category, RelatedTasks: tasks}
	if val.Kind != yaml.MappingNode {
		return t, catalogErr(key, "category %q: %q must be a topic (id, questions) or ask", category, key.Value)
	}
	for i := 0; i+1 < len(val.Content); i += 2 {
		k, v := val.Content[i], val.Content[i+1]
		switch k.Value {
		case "id":
			t.ID = v.Value
		case "skip":
			if err := v.Decode(&t.Skip); err != nil {
				return t, catalogErr(v, "topic %q: skip must be true or false", t.Title)
			}
		case "questions":
			if v.Kind != yaml.SequenceNode {
				return t, catalogErr(v, "topic %q: questions must be a list of \"- text: …\"", t.Title)
			}
			for _, q := range v.Content {
				question, err := parseQuestion(q, t.Title)
				if err != nil {
					return t, err
				}
				t.Questions = append(t.Questions, question)
			}
		default:
			return t, catalogErr(k, "topic %q: unknown key %q (known: id, questions, skip)", t.Title, k.Value)
		}
	}
	switch {
	case t.ID == "":
		return t, catalogErr(key, "topic %q has no id", t.Title)
	case strings.ContainsAny(t.ID, ".,: "):
		return t, catalogErr(key, "topic %q: id %q must not contain '.', ',', ':' or spaces", t.Title, t.ID)
	case len(t.Questions) == 0:
		return t, catalogErr(key, "topic %q has no questions", t.Title)
	}
	return t, nil
}

// parseQuestion reads "- text: …", optionally with "skip: true".
func parseQuestion(q *yaml.Node, topic string) (Question, error) {
	var question Question
	if q.Kind != yaml.MappingNode {
		return question, catalogErr(q, "topic %q: a question must be \"- text: …\" (quote it if it contains \": \")", topic)
	}
	for i := 0; i+1 < len(q.Content); i += 2 {
		k, v := q.Content[i], q.Content[i+1]
		switch k.Value {
		case "text":
			if v.Kind != yaml.ScalarNode {
				return question, catalogErr(v, "topic %q: question text must be one line of text (quote it if it contains \": \")", topic)
			}
			question.Text = strings.TrimSpace(v.Value)
		case "skip":
			if err := v.Decode(&question.Skip); err != nil {
				return question, catalogErr(v, "topic %q: skip must be true or false", topic)
			}
		default:
			return question, catalogErr(k, "topic %q: unknown key %q in a question (known: text, skip)", topic, k.Value)
		}
	}
	if question.Text == "" {
		return question, catalogErr(q, "topic %q: a question has no text", topic)
	}
	return question, nil
}

func catalogErr(n *yaml.Node, format string, args ...any) error {
	return fmt.Errorf("catalog file line %d: %s", n.Line, fmt.Sprintf(format, args...))
}
