# slap

[![CI](https://github.com/ryukzak/slap/actions/workflows/ci.yml/badge.svg)](https://github.com/ryukzak/slap/actions/workflows/ci.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/ryukzak/slap)](https://hub.docker.com/r/ryukzak/slap)
[![Docker Image Version](https://img.shields.io/docker/v/ryukzak/slap?label=docker)](https://hub.docker.com/r/ryukzak/slap)

Student Lesson & Attempts Platform: a lightweight queue and task tracker for university courses with several teachers.

- **Students** submit task solutions, register for lessons, and defend their work in a queue.
- **Teachers** schedule lessons, review the queue one by one, leave feedback and scores, and track progress on `/users` (activity timeline, course heatmap, per-task stats, students table, CSV export), `/teachers` (per-teacher stats, score log) and `/submissions` (scored work per task and variant, to spot copies).

Embedded BoltDB (no external database), JWT auth, Markdown everywhere, self-hosted static assets.

> **Status:** under active development, but already used in production: courses of about 300 students, for two semesters so far. Expect config and UI changes between releases.

## Quick Start

```sh
docker compose up                                      # http://localhost:8080
make build && ./slap                                   # local build
SLAP_JWT_SECRET=$(openssl rand -hex 32) go run main.go # no build
```

Images on [Docker Hub](https://hub.docker.com/r/ryukzak/slap): `ryukzak/slap:X.Y.Z` for [releases](https://github.com/ryukzak/slap/releases), `latest` for the current master.

## Configuration

Config file: `conf/config.yaml` (override with `-config` or `SLAP_CONF`). See it for a full example, including `score_rules`.

```yaml
name: "csa.2026.2"
teachers:
  - id: "123"
  - id: "456"
    tasks: ["task1", "task2"]
default_lesson_description: |
  ## Agenda
variants_file: assigned-vars.csv
report_token: "<output of: openssl rand -hex 32>"
tasks:
  - id: "task1"
    title: "Lab 1"
    description: |
      # Task description (Markdown)
    visible: true
    tags: ["approve"]
```

| Key | Default | Meaning |
|-----|---------|---------|
| `name` | `slap` | Instance name in the page header, to tell courses apart. |
| `teachers[].id` | — | Users signing up with this ID get the teacher role (re-checked on every sign-in). |
| `teachers[].tasks` | all tasks | Tasks this teacher may check. Outside the list they can't review, and students can't register the task to their lessons. |
| `tasks[].visible` | `false` | Students see an excerpt and tags of other students' submissions on a shared lesson page (to spot duplicate topics). |
| `tasks[].tags` | — | Tags shown on the lesson page for this task. Other tags still work, just only on the task page. |
| `tasks[].waiting_period_hours` | `24` | Hours after a teacher review before the task can be registered again; `0` disables. |
| `tasks[].checked_at` | `first_score` | Which scored review dates the task for score rules: `first_score` or `last_score` (when the first score isn't final). |
| `variants_file` | — | `;`-separated CSV: header `id;<task-id>;...`, rows `<student-id>;<variant>;...`. Path relative to the config; read at startup. |
| `catalog_file` | — | Teacher-only question catalog for the prompter: categories of topics and questions per task (format: `conf/catalog.yaml`, design: `docs/question-catalog.md`). Path relative to the config; checked at startup. |
| `report_token` | — | ≥32 chars. Lets scripts fetch `/users/csv` with `Authorization: Bearer <token>`. Exposes all scores — keep it secret. |
| `default_lesson_description` | — | Preset for the "add lesson" form (the browser also remembers the last 5 used). |
| `course_start` / `course_end` | activity range | Fixed time window for student timelines and the course heatmap. |
| `token_duration_hours` | `24` | Session lifetime. |
| `lesson_duration_minutes` | `90` | Event length in the lesson `.ics` file. |
| `lesson_check_window_before_hours` / `_after_hours` | `1` / `6` | Window around a lesson start in which a task-page check by the lesson's teacher still counts for the lesson. `0`/`0` = only lesson-page checks count. |
| `score_rules` | — | Bonus/penalty rules (`task_ids`, `condition` with optional `grace_hours`, `effect`, `penalize_unscored`), see `conf/config.yaml`. |

Tags: a teacher adds `#tag` / removes `-#tag` in a review text; `#tag` in a student's submission is just text.

### Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SLAP_JWT_SECRET` | **required** | ≥32 chars, e.g. `openssl rand -hex 32`. Changing it signs everyone out. |
| `SLAP_PORT` | `8080` | HTTP port (also `-port`). |
| `SLAP_CONF` | `conf/config.yaml` | Config path (also `-config`). |
| `SLAP_DB` | `tmp/slap.db` | BoltDB file. |
| `SLAP_TZ` | `Europe/Moscow` | Primary display timezone. |
| `SLAP_SECURE_COOKIES` | `false` | `true` for HTTPS. |
| `SLAP_POSTHOG_KEY` | built-in | PostHog API key. |
| `SLAP_POSTHOG_HOST` | `https://eu.i.posthog.com` | PostHog host. |

### Syncing the report to Google Sheets

`/users/csv` has one row per student: ID, name, score per task, bonus/penalty total, `Last Interaction` (latest submission or check, in `SLAP_TZ`). SLAP must be reachable from the internet.

1. Set `report_token`, restart, check: `curl -H "Authorization: Bearer $TOKEN" https://slap.example.com/users/csv`
2. Create a Google Sheet with a `Students` tab. It is overwritten on every run — keep your own data on other tabs (`XLOOKUP` by ID).
3. **Extensions → Apps Script**, paste:
   ```js
   function syncSlapReport() {
     const props = PropertiesService.getScriptProperties();
     const resp = UrlFetchApp.fetch(props.getProperty('SLAP_URL') + '/users/csv', {
       headers: { Authorization: 'Bearer ' + props.getProperty('SLAP_REPORT_TOKEN') },
       followRedirects: false,
       muteHttpExceptions: true,
     });
     if (resp.getResponseCode() !== 200) {
       throw new Error('SLAP returned ' + resp.getResponseCode());
     }
     const rows = Utilities.parseCsv(resp.getContentText());
     const sheet = SpreadsheetApp.getActive().getSheetByName('Students');
     sheet.clearContents();
     sheet.getRange(1, 1, rows.length, rows[0].length).setValues(rows);
     sheet.getRange(1, rows[0].length + 2).setValue('synced ' + new Date().toISOString());
   }
   ```
4. **Project Settings → Script Properties**: add `SLAP_URL` (no trailing slash) and `SLAP_REPORT_TOKEN` (kept out of the code, but sheet editors can see it).
5. **Run** once and grant permissions. No Cloud project needed — the script runs as you.
6. **Triggers**: `syncSlapReport`, time-driven, e.g. hourly. Failures are emailed to you.

## Documentation

- [GUIDE.md](GUIDE.md) — user guide for students and teachers (Russian)
- [FEATURES.md](FEATURES.md) — use cases and requirements
- [CONTRIBUTE.md](CONTRIBUTE.md) — contribution rules

## Development

```sh
make format        # gofmt + djlint
make lint          # golangci-lint + djlint --lint
make test          # unit tests
make test-hurl-ci  # integration tests (build, run hurl, tear down)
```

```
conf/        config.yaml
src/
  analytics/ PostHog + logging
  auth/      JWT
  config/    YAML config
  handlers/  HTTP handlers
  storage/   BoltDB
  util/      template helpers
static/      CSS, JS, images
templates/   Go html/template
tests/       hurl tests
```
