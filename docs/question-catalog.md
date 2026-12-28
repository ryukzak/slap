# Question catalog and the prompter's exam sheet

Status: **prototype** (branch `competence-flat-topics`, local).

## Goal

Lab work is examined over multiple attempts, often by different teachers. Each
teacher used to decide on the spot what to ask, and nothing recorded which
topics a student had already answered: some topics were asked again and
again, others never.

The prompter (the teacher's private window, kept off the shared screen) now
shows every teacher the same picture of the student and a prepared list of
questions for the task being defended. Answers are recorded once and shared
between teachers and attempts.

## 1. Catalog

The questions live in a teacher-only YAML file, set by `catalog_file` in the
slap config (like `variants_file`). Example: [`conf/catalog.yaml`](../conf/catalog.yaml).
The real Lab 3 catalog covers every question of csa-rolling `lab3-task.md`
and stays out of the public repo.

```yaml
catalog:
  <category> @ <tasks>:     # ac:2026-2:acc32, ac:2026-2:{acc32,m68k} or {ac:…,ac:…}
    ask: once | each-task   # required
    <topic>:
      id: <latin-id>        # required, unique
      skip: true            # optional: retire the topic
      questions:
        - text: <question>  # at least one; quote it if it contains ": "
          skip: true        # optional: retire the question
```

- **Category** — topics for the same tasks, asked the same way. The key is
  the name shown in the prompter, then ` @ ` and the tasks: a task ID, or
  several in braces with a common prefix (`ac:2026-2:{acc32,m68k}`) or as
  full IDs (`{ac:2026-2:acc32,ac:2026-2:m68k}`).
- **ask** — `once`: a topic answered OK in one of the category's tasks is
  done in all of them (shared knowledge: tooling, ISA families);
  `each-task`: asked again in each task (the student's own code or
  architecture).
- **Topic** — a unit of coverage: interchangeable questions about one thing.
  One OK answer to any of them covers the topic.
- **id** — names the topic in recorded answers: a question is `<id>.<n>`
  (n from 1). Rewording a question is safe; only append new questions, never
  reorder or delete them once answers exist.
- **skip** — retires a topic or a question without deleting it, so
  references stay valid. A skipped question is never offered; a skipped
  topic (or one whose questions are all skipped) is not offered or counted,
  and a task left without active topics drops out of the task strip.
  Answers given earlier stay in the history and still count.
- **scoring** (optional, top level) — overrides the weights of section 4.

The depth is fixed and every key is checked when slap starts: an unknown
key or level, an unknown task, a category without `ask` or topics, a topic
without `id` or questions, a duplicate `id`, or a question that is not
`- text: …` stops the server with an error naming the line.

## 2. Answers

Each answer is a `TopicCheck` appended to the student's record (the same
pattern as teacher notes):

```
TopicCheck {question: "<id>.<n>" | "" (own question), text (snapshot),
            result: ok | partial | fail, task, teacher, time,
            changed_by?, changed_at?}
```

- `text` keeps the question as asked, so history stays readable after the
  catalog changes.
- A teacher's **own question** (not from the catalog) has an empty
  `question`; it belongs to its task and does not count towards topics.
- A wrong result is **corrected in place** (`changed_by` / `changed_at` are
  set); an answer recorded by mistake is **deleted**. Both are refused if the
  record changed meanwhile.

## 3. Coverage

Derived from the answers, never stored. For a topic and a student — counting
answers in this task for `ask: each-task`, in any of the category's tasks for
`ask: once`:

- **covered** — an OK answer, and no fail or partial answer after it;
- **re-check** — the latest answer is fail or partial;
- **new** — no answers yet.

Covered topics are not offered again.

## 4. Picking questions

Every question of every topic related to the task gets a score,
`score = Σ value × weight`; the sheet shows the best question of each
uncovered topic, sorted by score (ties: file order).

| feature | value | weight |
|---|---|---|
| `recheck` | the topic needs a re-check | 100 |
| `new_topic` | the topic has no answers yet | 40 |
| `covered` | the topic is covered (never shown) | −100 |
| `task_bound` | `ask: each-task`, or one task only | 20 |
| `never_asked` | the student never had this question | 5 |
| `answered_ok_before` | the student answered it OK before | −10 |
| `failed_before` | the student failed it before | −3 |
| `heard_recently` | other students got it in this lesson (each) | −15 |
| `favorite` | the teacher marked it with ★ | 10 |

So the list goes re-check → new, task-specific topics before shared ones,
and inside a topic the teacher's favorite, a question the student has not
had — in any task — and the room has not just heard. Favorites are per
teacher (`favorite_questions` in the teacher's record), toggled by ☆ / ★ in
the prompter and on `/questions`. `heard_recently` counts the answers of the
students enrolled in the lesson the task is queued for, since its check
window opened; without a current lesson, anyone's in the last 24 hours.

`[scoring]` in the prompter opens a debug page: the input (weights, other
students' recent questions, this student's answers and what each is used
for) and a table of every candidate question with its features, weights,
score and an explanation.

### Later: student models

The answer log is all a model needs, so these can be evaluated offline on a
semester of data (replay the log, predict each result, compare by Brier
score) before replacing the weights:

- **Elo / 1-parameter IRT** — `P(ok) = σ(θ[student, topic] − b[question] −
  t[teacher])`, updated after each answer. Gives question difficulty and
  teacher strictness as byproducts; needs ~20–30 answers per question.
- **A calibrated classifier (Jev-like)** — asked per candidate "will the
  student answer this correctly?" with the student's history as context.
  Uses the question text, no cold start; but the catalog and history leave
  the server, and the result is not explainable.

## 5. Prompter

```
// student: @Name · group
// teacher notes (2)                 ← first: they may change what to ask
// tasks · 7 · 3 passed · 1 queued · 3 not started
[acc32 passed 10 ✓5] [f32a passed 6] [m68k queued ✓1 ✗1] …   ← tasks with topics only
Lab 3. m68k
asked 2 (✓1 ~0 ✗1) · to ask 12 · topics covered 1/15
// asked
 1 ✗ Как работают постинкремент…   Режимы адресации · 12-10 @T     ✓ ~ ✗
 2 ✓ Что такое MMIO…               Ввод-вывод · 12-08 @T in acc32   ✓ ~ ✗
// to ask — sorted by score [scoring]
 – · your own question…
 3 → Чем move.l отличается от movea.l?        ← selected: details + buttons
     re-check · CISC (m68k) · Режимы адресации · fail 12-10
     [✓ answered] [~ partly] [✗ no answer]
 4 · Что дают link и unlk?
 …
// suggested comment · today's answers in this task
- ✗ Как работают постинкремент… — no answer
[copy] [insert into review]
```

- **Task strip** — tasks that have topics, with status, score and answers
  given in each; a click switches the sheet to that task. The shared window
  sets the student and task in focus (task page, lesson record).
- **Asked** — answers that bear on this task (topics from any task, own
  questions of this task), with where and by whom; `✓ ~ ✗` corrects one,
  `[delete]` removes one recorded by mistake.
- **To ask** — one row per uncovered topic in score order; a tap opens a row
  in place, in the browser (the order never changes), a second tap closes
  it; ☆ / ★ marks the question as the teacher's favorite. The own-question
  row opens a text box with the same buttons and stays open for the next
  one.
- **Suggested comment** — today's answers in this task as
  `- question — answered / partly answered / no answer`, rebuilt after every
  click. `[insert into review]` sends it over the BroadcastChannel into the
  open review of this student and task (task page or lesson record) and
  confirms; the feedback is for the student anyway, so it may be on screen.

## 6. Open questions

- **Reordering.** References are positional (`<id>.<n>`). A startup warning
  when an answer's text no longer matches its question would catch a
  reordered catalog.
- **Validity of OK.** Forever, or only within a semester?
- **Conditional topics.** Scheme complications and some ISA-specific
  questions apply only to some variants; filter by the student's variant?
- **Student view.** Show students their topic coverage (never the
  questions)? Motivating, but hints at what will be asked.
- **Reporting.** Coverage in `/users` and the CSV; a score rule such as "all
  topics of category X covered".
