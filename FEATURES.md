# Use Case: student registration

1. Student opens the signup page and fills in:
   - ID (unique identifier, e.g. student number)
   - Username (display name)
   - Password
2. System checks that the ID is not already taken.
3. System validates password strength.
4. Account is created. Student is always assigned the student role.
5. Student is redirected to their dashboard.

# Use Case: teacher registration

Same as student registration, except:
- The teacher's ID must be listed in the server configuration beforehand.
- If the ID matches the config list, the account is assigned the teacher role in addition to student.
- A teacher is also a student and can submit tasks themselves.

Note: role assignment happens at signup and is re-evaluated from config on every sign-in. Changing the config list affects roles on the next login.

# Use Case: sign in

1. User opens the sign-in page and enters their ID and password.
2. System validates credentials.
3. User is redirected to their dashboard. The teacher dashboard includes a section for scheduling and managing lessons.

Note: changing or resetting a password signs the account out of every session started before it; the session that changed the password stays signed in.

# Use Case: student submits a task

1. Student opens their profile page and selects a task.
2. Student reads the task description.
3. Student writes their solution or progress note in the text field and submits.
   - This creates a task record with status `submit`.
   - A student can add multiple records over time; each is appended to the task history.
4. Student can view the full history of their records on the task page.
   - Records with status `review` are teacher feedback entries, shown inline below the submission they belong to.
   - A compact summary of record counts by status is shown next to the task status (e.g. `p:2 f:1 c:1`).

# Use Case: student sees their task variant

1. The teacher assigns variants in a `;`-separated CSV (`id;<task-id>;...` header, one row per
   student) and points `variants_file` in the config at it.
2. On the task page, a student with an assigned variant sees a `// variant` section between
   `// register` and `// description`. Teachers see the same section on that student's task page.
3. On the lesson page, the variant is shown in the expanded details of the student's queue row,
   under the submitted/registered times — to teachers and to the student themselves only.
4. A task with no variant for the student (empty cell or no row) shows nothing.

# Use Case: student task overview

1. On a student's profile page, the "// your tasks" list shows, per task, in
   its title line: the current score (if assigned) and a count of how many
   times a teacher has actually left feedback (a `review` record authored by
   someone other than the student — not administrative register/revoke
   actions, and not a record merely typed `review` by legacy/imported data
   the student authored themselves).
2. Each task also shows a time-scaled activity timeline: one dot per record
   (submit/register/revoke/review), colored by type, positioned along a
   shared time axis so positions are directly comparable across a student's
   own tasks. Hovering a dot shows the exact date/time, the action, and its
   author — a submit's dot additionally shows a short content excerpt, but a
   teacher's review content never appears in a tooltip, mirroring the rule
   that a teacher's remark never becomes the task-list preview text (see the
   task tags use case below).
3. The timeline's shared scale is shown once above the task list, not
   repeated per task. By default it spans that student's own
   earliest-to-latest task activity. When `course_start` and `course_end`
   are both set in the config, every student's timeline instead uses that
   same fixed window, so positions become directly comparable across
   students (e.g. "this student registered in week 2 of the course").

# Use Case: teacher checks a student task (outside of a lesson)

1. Teacher opens a student's task page (via the student's profile).
2. Teacher reads the full history of the student's records.
3. Teacher writes feedback in the review field and submits.
   - This creates a new record with status `review` authored by the teacher.
   - If the student's latest record had status `register`, it is automatically transitioned to `reviewed`.
   - If the review text starts with a number, it is extracted as the score for that task.
4. Student sees the teacher feedback on their task page, shown inline below their submission.
5. Teacher can submit multiple feedback entries; all are shown concatenated with a separator.
6. If the task is not in the teacher's `tasks` white list (in `teachers`), the feedback form is hidden and a review is rejected. Students can't
   register such a task to that teacher's lessons: those lessons are left out of the register list.
   Teachers see the white list in the `// checks tasks` section of a teacher's profile page.

# Use Case: teacher prepares queue for the lesson

1. Teacher schedules a lesson with a date, time, and student capacity limit.
   - If plans change, the teacher can move the lesson to another date and time using the
     "edit date" form on the lesson page (only the lesson's own teacher sees it). Registrations
     are kept. A registration deadline set via "extend registration" stays as it is; otherwise
     registration closes at the new start time.
2. Teacher adds a short description of the lesson to set student expectations.
   - The "add lesson" form remembers the last 5 descriptions the teacher used, each with its start
     time (in the browser's local storage). It is pre-filled with the latest one and its time, and a
     `recent:` row under the field offers all of them as presets — labelled by their first line and
     time (the same description at another time is a separate preset) — plus `[default]` for
     `default_lesson_description` from the config. Clicking a preset replaces the field content and
     the time.
3. Student registers for the lesson before it starts — registration is blocked once the lesson begins.
   - The student must have an existing `submit` record for the task they want to register.
   - A per-task waiting period applies: a student cannot re-register a task until a configured
     number of hours has passed since their last teacher review of it. Set `waiting_period_hours`
     per task in the config (defaults to 24h; `0` disables the threshold). While the period is
     active, the task page shows the remaining time in the `// register` section and the lesson
     list marks each lesson `[not yet]` instead of offering a register button.
   - Only one registration per task per lesson at a time.
   - If the student updates their task after registering, the registration is automatically revoked.
   - Students can still register after the capacity limit is exceeded; they remain below the cutoff and can move up if someone above withdraws.
   - On the task page, a registered (queued) student sees their position in the queue ("#N of M in queue"), based on submission time and excluding revoked records. On the lesson page, the user's own submissions are highlighted with a blue border to make them easy to spot in the queue.
   - Revoking (manually or automatically) keeps the dropped attempt in the task history and
     re-creates the submission as a fresh pending record carrying the original submit time, so
     the student can register for another lesson without resubmitting and without losing their
     place in the submit-ordered queue.
4. Teacher can extend the registration deadline beyond the lesson start time using the
   "extend registration" form on the lesson page. This allows late registrations after the
   lesson has already started.
5. At lesson start, the teacher opens the lesson queue and reviews submitted tasks one by one:
   - Open the first submitted task.
   - Read the full history of the task (student and teacher entries).
   - Submit feedback via the review form — the student will see it on their task page.
   - Move to the next task from another student.
6. Teacher can see which tasks have been reviewed and which are still pending.
   - Each review shown on the lesson page is timestamped, so the teacher can tell when
     it was placed, not just who placed it.
7. Teacher can bulk-revoke all queued registrations via `[revoke all]`.
8. Teacher can edit the lesson description after creation.
   - The lesson capacity can also be changed after creation via the "edit capacity" form
     (`0` means unlimited). Enrollments above the new capacity are kept below the cutoff.
9. Teacher can toggle `[show history]` to see previously revoked registration attempts.
10. Teacher can expand or collapse all task records with `[open all]`.
11. A teacher-only "lesson summary" panel at the top of the lesson page shows how the
    lesson finished: counts of checked/queued/dropped task records, plus the score
    distribution (min/avg/median/max and a per-score breakdown, as a score/count table)
    of the checked ones. A score of 0 is counted and shown here, unlike the
    min/avg/median/max summary on the students page, which excludes it. Below that, a
    table breaks down check timing per reviewing teacher — one row each, with columns
    for how many they checked, their first and last check time (full date and both
    timezones), the average time between their own checks once they have at least two
    (trimmed by dropping the smallest and largest 5% of the gaps so a couple of outliers
    don't skew it, shown as "—" otherwise), and "duration" — that teacher's last check
    minus the lesson's scheduled start time, i.e. how long after the lesson began they
    kept checking. Keeping each teacher's timing and duration in its own row avoids
    blending independent reviewers' sessions into one meaningless combined number. The
    panel spans the full width of the page (it used to wrap unnecessarily at a fixed
    max-width) and refreshes live alongside the task list whenever a review is
    submitted.
12. A check is only credited to the lesson the task was queued for when the teacher
    reviewed it from the lesson page, or from the task page while their own lesson is
    running (`lesson_check_window_before_hours` / `lesson_check_window_after_hours`
    around the scheduled start, defaulting to 1h before and 6h after). Any other check
    was taken outside the lesson, so the registration is dropped first — recorded as
    removed by the teacher, not withdrawn by the student — and the review is appended
    after it. The lesson then neither holds the student in its queue nor claims the
    check: the summary reports it as "checked outside", kept apart from both "checked"
    (which would credit the lesson, and the lesson teacher's timing row, with someone
    else's work) and "dropped" (which would report a withdrawal that never happened).
    The row itself is held back with the revoked ones behind `[show history]`, where it
    is labelled "Checked outside". While a task is queued, the task page tells a teacher
    which of the two a check left there would be, before they write it.

# Use Case: teacher views student dashboard

1. Teacher navigates to `/users` (the students page).
2. **Activity timeline** — shows a 3-week window (2 weeks past, 1 week future) with:
   - Past days: count of teacher reviews performed that day.
   - Future days: scheduled lessons with registered/reviewed counts.
3. **Course activity heatmap** — a second, separate collapsible section below the activity
   timeline: one row per task, one cell per week, spanning the whole course (not just 3 weeks).
   Each cell renders a Unicode shade block (`░▒▓█`) whose density — not color — encodes that
   week's record volume relative to the page's busiest cell, with a "less (1) ... more (N)"
   legend giving the actual counts the two edge glyphs represent. Record type
   (submit/register/reviewed/revoke) doesn't map to the glyph at all — a week mixing several
   types would otherwise need one arbitrarily "dominant" type to pick a glyph for — so hovering a
   cell shows the exact type breakdown instead. Glyph density was chosen over a color gradient
   after a real-world look at an earlier version found it unclear what a given shade of blue was
   supposed to mean; density reads unambiguously regardless of theme or color perception. The
   heatmap's weekly columns span `course_start`/`course_end` from config when both are set, or
   fall back to the earliest-to-latest task record seen across every student.
4. **Task statistics** — per-task aggregate bars showing status distribution across all students
   (Pending, Queued, Checked, no submission). Each student falls into exactly one bucket per task:
   Checked if a teacher reviewed it, Queued if registered for a lesson that has not passed yet,
   otherwise Pending. A stale registration (registered, lesson day passed, never reviewed) counts
   as Pending, not Queued. Numeric scores are summarised separately as min/avg/median/max.
5. **Students table** — all registered users with per-task columns. Each cell shows:
   - Score (if the teacher started a review with a number) and status badge.
   - Compact status summary (e.g. `p:2 q:1 c:1`).
6. Teacher can download the table as CSV via `[download csv]`. The last column, `Last
   Interaction`, is when the student last submitted work or a teacher last checked it, across all
   tasks (lesson registrations and revokes don't count), as `YYYY-MM-DD HH:MM` in the primary
   timezone; empty if neither ever happened. It shows at a glance which students have gone quiet.
7. When `report_token` is configured, a script can fetch the same CSV (`/users/csv`) without a
   teacher session by sending `Authorization: Bearer <token>`, e.g. to sync it into a Google
   Sheet on a schedule. A missing or wrong token gets no data.

# Use Case: teacher views teacher directory

1. Teacher navigates to `/teachers` (linked from the students page).
2. A table lists every teacher with lesson count, review count, currently-queued count, and
   last/next lesson date, sortable by lessons or reviews.
3. At the bottom of the page, a **score log** shows a compact, reverse-chronological table of
   every teacher review that set a numeric score, across all students and tasks: timestamp
   (with seconds), teacher name (linked to their profile), student name (linked to their
   profile), task name (linked to the task page), and score. A score of 0 is included, not
   filtered out. Defaults to the last 10 entries; a `[10] [100] [500]` toggle switches how
   many are shown.

# Use Case: teacher notes for a student

1. Notes are never shown inline on slap pages, so a teacher can screen-share slap while
   walking through a lesson. They live in the **prompter** (`/prompter`): a separate,
   unshared browser window, opened with `[open prompter]` on the teacher's dashboard.
2. The prompter follows the student currently in focus in the other slap windows of the
   same browser (student profile, task page, or the record expanded on a lesson page) and
   lists every note about that student, each with its author and timestamp, plus a form to
   add a new note.
3. While no prompter is open, the student profile and the lesson records of a student with
   notes show a `[teacher notes (N): open prompter]` button: the note count only, no text.
   The student list (`/users`) marks such students with a `notes: N` label.
4. Notes are append-only and shared: any teacher can add a note, and all teachers see the
   full list.
5. The notes, the hints, and the prompter are visible to teachers only.

# Use Case: lesson preview for unauthenticated users

1. An unauthenticated user opens a lesson page link (e.g. shared via Telegram).
2. The system shows a public preview with: teacher name, date/time, enrolled count, registration status, and the lesson description.
3. A `[sign in]` link is shown so the user can authenticate and register.
4. Telegram (and other messengers) can generate a link preview from the page title and content.
5. No task records, edit controls, or user-specific data are exposed.

# Use Case: add a lesson to a calendar

1. On a lesson page (or its public preview), the user clicks `[add to calendar]` next to the lesson date.
2. The system serves an iCalendar file (`/lesson/{id}/calendar.ics`) with a single event:
   title `<instance name> · @<teacher> · <first line of the description>` (a leading Markdown
   `#` is stripped), start time, end time (start + `lesson_duration_minutes`, default 90), the
   lesson description as raw Markdown and a link back to the lesson page.
3. Times are pinned to the server's primary timezone (`SLAP_TZ`, default `Europe/Moscow`) via
   `TZID` plus a matching `VTIMEZONE` block, and the description starts with the lesson time in
   that zone (e.g. `18:00 MSK`). The calendar app (Apple Calendar on macOS/iOS, Google Calendar,
   Outlook, ...) shows the event in that zone and also converts it to the viewer's local time.
4. The event has a stable UID per lesson, so adding the same lesson again updates the existing
   event instead of creating a duplicate.

# Use Case: task record visibility on lesson page

1. When a student views a lesson page, only their own task records are shown.
2. When a teacher views a lesson page, all task records from all students are shown.

# Use Case: task tags

1. Only a teacher adds a tag, by writing `#tag` anywhere in a review; `-#tag` removes
   it. No separate form — tags are mined from the same review content field. A student
   writing `#tag` in their own submission has no effect (it's just text) — a student
   cannot tag their own or anyone else's work.
   - Tags are derived from a task's full record history, not stored as a separate field:
     a `#tag` written in any past teacher review stays active until a later review
     removes it with `-#tag`.
2. The task page and the student dashboard's `// your tasks` list always show every
   currently active tag, regardless of configuration. The one-line preview text next to
   a task (on the dashboard and in the tag browser below) is the submission the most
   recent teacher review actually responded to — not necessarily the student's latest
   message — so neither a tag-only remark like "approved #approve" nor a later
   placeholder resubmission (e.g. made just to satisfy re-registering into a lesson)
   displaces the student's actual reviewed topic.
3. The lesson page (next to the task title) only shows tags listed in that task's own
   `tags` allow-list in the config — scoped per task, so a tag meant for one task can't
   unexpectedly show up as "allowed" on another task's lesson-page rows. An unlisted tag
   still exists and works — it just isn't surfaced on the lesson page until added to
   that task's list, so tags can be used freely and "promoted" later.
4. A task configured with `visible: true` lets any signed-in student see a short
   content excerpt and tags of another student's submission for that task on a shared
   lesson page — not just the teacher and the author. This is how students can check for
   duplicate topics or groups themselves before the teacher does. Full content, reviews,
   and teacher notes stay restricted to the author and teachers.
5. Any signed-in user has a tag browser: `/tags` lists every currently active tag with a
   count of student+task pairs carrying it; `/tags/{tag}` lists those pairs, numbered
   `#1`, `#2`, ... over whatever is currently visible (not the full unfiltered set), each
   with a `[task]` button to the student's task page and, when the row is currently
   queued into a lesson, a `[lesson]` button next to it linking to that lesson. Tag chips
   elsewhere always link here. A student always sees their own rows; a row for another
   student only appears if its task is configured `visible: true` (the same
   peer-visibility rule as the shared lesson page) — otherwise it's omitted from both the
   count and the detail listing, not just hidden in the UI. The tag detail page doesn't
   repeat the tag itself on each row (every row already carries it) and can be filtered
   by whether it has a score yet (Scored / No score pills) or by whether it's currently
   queued (Queued pill) — a disabled bucket is excluded from the listing entirely, not
   just visually dimmed.

# General requirements

1. Teacher can see all profiles, tasks, and their statuses.
2. Student can see only their own task submissions, and the lesson list and schedules.
3. On lesson pages, students only see their own records; teachers see all records.
4. All multiline text fields should support markdown formatting with rendered output.
5. Teacher has access to a users table (`/users`) showing all registered students with
   per-task columns. Each cell shows the score (if the teacher started the review with a
   number) and a status badge.
6. Every page header shows the instance name from the `name` config field (e.g. `csa.2026.2`,
   `fp.2027`), so several SLAP instances running different courses can be told apart.
   Defaults to `slap` when not configured.
7. The `/tags` and `/tags/{tag}` browse pages are open to any signed-in user (see the
   task tags use case above for the per-row visibility rule that applies to students).
