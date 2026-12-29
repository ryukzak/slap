# Features

Statuses used below: `submit` (Pending), `register` (Queued), `review` (teacher feedback), `revoke` (Dropped).

## Accounts

- **Sign up**: ID (unique, e.g. student number), display name, password (strength-checked; the rule is shown under every new-password field). Always gets the student role.
- **Teachers**: an ID listed in `teachers` also gets the teacher role. A teacher is also a student. Roles are re-evaluated from config on every sign-in.
- **Sign in** (and sign up) returns to the page the user came from via `?next=` (the public lesson preview, an "authentication required" page), else leads to the user's dashboard; only local paths are followed. A teacher's dashboard also manages lessons.
- Changing or resetting a password signs out every other session.
- A link to a SLAP page from another site (e.g. GitHub) opens it signed in.

## Student: tasks

1. Open a task from the profile, read the description, submit a solution or progress note → `submit` record. Records are appended to the task history. The task page follows the order of work: `// description` (open until the first record; after that, students find it at the bottom of the page, teachers collapsed at the top), `// variant`, `// submit`, `// register`, `// journal`.
2. Teacher reviews show inline under the submission they answer. A compact count by status sits next to the task status (e.g. `p:2 f:1 c:1`). Runs of the student's own submit/register/drop records (no teacher record in between) fold under the newest one into `[+] N earlier records (p:… q:… d:…)`; expanded, each text shows only where it changed.
3. **Variant**: if `variants_file` assigns one, the task page shows `// variant` (right under `// description`) to the student and teachers; the lesson page shows it in the student's queue-row details. No variant → nothing shown.
4. **Profile `// your tasks`** shows per task: score, number of real teacher reviews (by someone other than the student), and an activity timeline — one dot per record, colored by type. Hover shows time, action, author, and an excerpt for submits only (never review text). One scale is shown above the list: the student's own activity range, or `course_start`–`course_end` for every student when set. A Queued task also shows its lesson (linked) and the queue position ("#N of M in queue").
5. **Profile `// lessons`** marks the lessons the student has tasks queued for: `[queued: <task titles>]`.
6. **Profile `// score rules`** shows each rule: its tasks and listed tasks, each with how the rule dates it (`· first score`, or `· last score` with `checked_at: last_score`), condition (dates, `grace Nh`, `unscored penalized`), status and effect. Statuses: `active` (can still change), `no score yet` (would apply, but no task of the rule is scored yet), `applied`, `not applied`. `[debug]` shows the reasoning.

## Teacher: check a task outside a lesson

1. Open a student's task page, read the history, write a review → `review` record.
2. A review starting with a number followed by a space, a line break or the end of the text sets the task score (`8 good`, `-1`); a numbered list (`1. fix`, `1) fix`) or `0x00` does not. Multiple reviews are shown joined by a separator.
3. If the student's latest record was `register`, it becomes reviewed.
4. If the task isn't in the teacher's `teachers[].tasks`, the review form is hidden and reviews are rejected; students can't register the task to that teacher's lessons. The list is shown in `// checks tasks` on the teacher's profile.

## Lessons and the queue

1. **Create**: date, time, capacity, Markdown description. The form remembers the last 5 descriptions with their start time (browser storage), pre-fills the latest, and offers them as `recent:` presets labelled by first line and time (same text at another time is a separate preset), plus `[default]` (`default_lesson_description`).
2. **Edit** (lesson owner): date/time (registrations kept; an extended deadline stays, otherwise registration closes at the new start), description, capacity (`0` = unlimited; extra enrollments stay below the cutoff).
3. **Register**: before the lesson starts (or the extended deadline), only with an existing `submit` record, one registration per task per lesson.
   - Waiting period: after a teacher review the task can't be re-registered for `waiting_period_hours` (default 24, `0` off). The task page shows the remaining time; lessons show `[not yet]`.
   - Registration beyond capacity is allowed; those students sit below the cutoff and move up when someone withdraws.
   - Updating the task after registering revokes the registration.
   - In the task page journal, Queued and Dropped entries link to their lesson (`lesson: <date> @teacher`).
   - A queued student sees "#N of M in queue" (by submit time, revoked excluded). Own rows on the lesson page have a blue border.
   - Revoke (manual or automatic) keeps the dropped attempt in history and re-creates a pending record with the original submit time, so the student keeps their queue place and needn't resubmit.
4. **Run the lesson**: open the queue, review tasks one by one. Reviews are timestamped. Each row shows the student's current score for the task (the latest teacher review with a score), to teachers and to that student only. Controls: `[revoke all]`, `[show all]` (revoked and checked-outside rows), `[open all]`, and `sort:` `[submit-ord]` (queue order) / `[task-mix]` / `[student-mix]` (alternate tasks / students) / `[register-ord]` (registration time); hover a sort mode for its meaning. A record's `// full journal` (teachers) folds runs of student records the same way, oldest first, with the fold right above the record it leads to.
5. **Lesson summary** (teacher only, full width, live-updated after each review):
   - counts: checked / queued / dropped / checked outside;
   - score distribution of checked records (min/avg/median/max + per-score table, 0 included — unlike `/users`, which excludes 0);
   - one row per reviewing teacher: checked count, first and last check time, average gap between their checks (≥2 checks, 5% trimmed each side, else "—"), duration = last check − lesson start.
6. **Checks outside the lesson**: a check counts for the lesson only if made from the lesson page, or from the task page by the lesson's own teacher within `lesson_check_window_before_hours`/`_after_hours` of the start (default 1h/6h). Otherwise the registration is first dropped (recorded as removed by the teacher), then the review is added. The summary counts it as "checked outside"; the row is under `[show all]` labelled "Checked outside". While queued, the task page tells the teacher which kind their check would be.
7. **Activity log** (teacher only, collapsed, at the end of the page): every register, drop and check on the lesson in time order, with task, student, and the teacher when a teacher did it. Check rows show the task's lesson-page tags as they were right after that check.

## Lesson page visibility

- Students see only their own records; teachers see all.
- `visible: true` tasks: students also see an excerpt and tags of others' submissions. Full content, reviews and notes stay with the author and teachers.
- **Public preview** (signed out): teacher, date/time, enrolled count, registration status, description, `[sign in]` (returns to the lesson). Works as a messenger link preview. No records or controls.
- **`[add to calendar]`** serves `/lesson/{id}/calendar.ics`: title `<instance> · @<teacher> · <first description line>` (leading `#` stripped), end = start + `lesson_duration_minutes`, Markdown description prefixed with the time (e.g. `18:00 MSK`), link back. Times are pinned to `SLAP_TZ` with a `VTIMEZONE`. Stable UID per lesson, so re-adding updates the event.

## Teacher dashboard (`/users`)

1. **Activity** — 3 weeks (2 past, 1 future): reviews per past day; future lessons with registered/reviewed counts.
2. **Course activity** — heatmap, one row per task, one cell per week over the course (`course_start`/`course_end`, or the full record range). Glyph density `░▒▓█` encodes volume relative to the busiest cell, with a "less (1) … more (N)" legend. Hover shows the breakdown by record type.
3. **Statistics** — per task, each student in one bucket: Checked (reviewed), Queued (registered for a lesson not yet passed), otherwise Pending (including stale registrations); plus no submission. Scores as min/avg/median/max.
4. **Students table** — per-task cells: score, status badge, compact summary (`p:2 q:1 c:1`). Clicking a row shows that student's notes in the teachers' room; the `notes: N` label also opens it.
5. **`[download csv]`** — last column `Last Interaction`: latest submission or check (not registrations/revokes), `YYYY-MM-DD HH:MM` in `SLAP_TZ`, empty if none. With `report_token`, `/users/csv` is also available via `Authorization: Bearer <token>`.

## Teacher directory (`/teachers`)

- Per teacher: lessons, reviews, currently queued, last/next lesson date; sortable by lessons or reviews.
- **Score log**: newest-first table of every review that set a score (0 included): time with seconds, teacher, student, task, score — all linked. `[10] [100] [500]` toggles the size (default 10).

## Question statistics (`/questions`)

- Teacher only, `[questions]` in the nav; needs `catalog_file`. Lists question texts and student answers, so keep it off a shared screen.
- One table in catalog order (category → topic → question): times asked, `✓ ~ ✗`, ok %, students, date last asked. `skip` questions and topics are greyed out; never-asked questions show `–`. ☆ / ★ next to a ref toggles the teacher's favorite (see the prompter).
- Topic rows add covered (an OK answer with no later fail or partial) and re-check (the latest answer is a fail or partial); `ask: each-task` topics count per student and task.
- **// teachers**: answers recorded per teacher, with `✓ ~ ✗`, ok % and students. **// own questions**: teachers' own questions (not in the catalog), newest first, with teacher, student, task and result.
- The summary line also counts answers to questions no longer in the catalog.

## Scored submissions (`/submissions`)

- Teacher only, `[submissions]` in the nav. Helps spot copied work: pick a task, then a variant, and read what each scored student submitted, one under another.
- Choices are aligned grids, filled column by column: `task:` lists every task by id; `variant:` (variants from `variants_file`) lists `all` (default, grouped by variant), each variant, `no variant`. Each choice has `scored/students` right-aligned, e.g. `acc32-harv[-dcache] 3/13`: 3 of the 13 students with that variant are scored, so a variant where checking lags behind stands out.
- Each entry: student, submission time, score, `[task]`, and the full submission text (Markdown). Oldest submission first within a variant.
- The submission shown is the one the latest scored teacher review answered — not a later resubmission or an unscored remark.

## Prompter: notes and questions

- Notes and question sheets are never shown on regular pages (only the `[questions]` statistics page lists questions), so slap can be screen-shared. They live in `/prompter`, a separate window opened by `[teachers' room]` in the header.
- The prompter follows the student and task in focus in other slap windows of the same browser (profile, task page, expanded lesson record).
- **Teacher notes** come first: all notes (author, time) plus an add form. Append-only, shared among all teachers, invisible to students. With no prompter open, the profile and lesson records show `[teacher notes (N): open prompter]` (count only); `/users` shows `notes: N`.
- **Questions** (with `catalog_file`): a strip of the student's tasks that have questions (status, score, answers given), then a sheet for the task in focus:
  - **asked** — answers that count for this task, with teacher, date and the task they were given in; `✓ ~ ✗` corrects one in place, `[delete]` removes one recorded by mistake;
  - **to ask** — one question per uncovered topic, sorted by score: re-checks first, task-specific before shared topics, the teacher's favorites, questions the student has not had and the room has not just heard; a tap opens a row in place without reloading and a second tap closes it, `[✓ answered] [~ partly] [✗ no answer]` record the answer; a first row takes the teacher's own question;
  - **favorites** — ☆ / ★ on a question (in the sheet and on `/questions`) marks it as the teacher's own favorite: it is offered before the other questions of its topic and its topic moves up;
  - **suggested comment** — today's answers in this task, `[copy]` or `[insert into review]` (into the open review of that student and task in the shared window).
- One OK answer covers a topic; `ask: once` topics count across tasks, `ask: each-task` ones per task. Answers are shared among teachers and attempts.
- `[scoring]` opens a debug page: the inputs and every candidate question with its features, weights, score and explanation; hovering a column header explains what it means.

## Tags

- Only teachers tag: `#tag` in a review adds, `-#tag` removes. Tags are derived from the whole history, so a tag stays until removed. `#tag` in a student submission is plain text.
- Task page and `// your tasks` show all active tags. The lesson page shows only tags in that task's `tags` list, so a tag can be used freely and "promoted" later.
- Task preview text (dashboard, tag browser) is the submission the latest teacher review answered — not a later placeholder resubmission or a tag-only remark.
- One-line previews (task rows, lesson lists, tag rows) drop Markdown heading markers (`#`, `##`) and blank lines; a dashboard task row names the preview's author only when it is not the student (a teacher's record).
- **`/tags`**: every active tag with a count of student+task pairs. **`/tags/{tag}`**: those pairs, grouped by status (Queued, Pending, Checked, Dropped), then task, and numbered over the visible rows, each with `[task]` and, if queued, `[lesson]`. Two pick-one filter rows: `score: [any] [scored] [no score]` and `status: [any] [queued]`; the selected option shows as plain text, and non-matching rows are removed, not dimmed. Students see their own rows plus rows of `visible: true` tasks; hidden rows are excluded from counts too.

## General

- Teachers see all profiles, tasks and statuses; students see their own submissions plus lessons and schedules.
- All multiline fields support Markdown.
- A failed action says why: in-page actions (`[register]`, `[submit review]`, `[delete]`) show the reason in a toast and keep what was typed; form submissions show it on an error page with the usual header and `[back]`.
- Every page header shows the instance `name` (default `slap`).
- Every signed-in page has the same header nav: `[dashboard]`, `[tags]`, `[settings]`, `[logout]`, plus `[students]`, `[teachers]`, `[questions]`, `[submissions]`, `[teachers' room]` for teachers. The current page shows as plain text; page actions (`[delete]`, `[reset password]`, `[back]`) come first. In the prompt, `user@slap-name` links to the dashboard, and the path says whose page it is: `~` your own (your dashboard is just `~`), `~<id>` someone else's with their name in grey at the end (a student's profile and tasks, another teacher's lesson), `/x` a shared page (`/students`, `/tags/<tag>`, `/submissions/<task-id>`). Pieces are ids: the task title or the full lesson date shows on hover. Every piece but the last links to its page when the viewer may open it, so `~<id>` on a profile is plain text to select and copy. Browser tabs carry the student's name (`name · task` on a task page).
- Status colors are the same on every page: Pending blue, Queued yellow, Checked green, Dropped red, Checked outside teal.
- `/tags` pages are open to any signed-in user.
