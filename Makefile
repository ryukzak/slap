.PHONY: all build test test-unit test-hurl test-hurl-ci run clean format format-go format-templates format-check format-check-go format-check-templates lint lint-go lint-templates install-hooks

GOCMD=go
GOTEST=$(GOCMD) test
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOGET=$(GOCMD) get

MAIN_PACKAGE=.
PROJECT_NAME=slap
BINARY_NAME=$(PROJECT_NAME)

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "unknown")
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-X main.version=$(VERSION)-$(BUILD_TIME)"

all: format lint test

build:
	$(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME) -v $(MAIN_PACKAGE)

test: test-unit

test-unit:
	$(GOTEST) -v ./src/...

# Run Hurl integration tests against a running server.
# Usage: make test-hurl [SERVER=http://localhost:8080] [TEACHER_ID=123]
SERVER ?= http://localhost:8080
TEACHER_ID ?= 123
HURL_VARS = --variable base_url=$(SERVER) --variable teacher_id=$(TEACHER_ID)

test-hurl:
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)0 \
		tests/task-submit-flow.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)1 \
		tests/teacher-review-flow.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)2 \
		tests/lesson-queue-flow.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)3 \
		tests/lesson-registration-rules.hurl
	hurl --test $(HURL_VARS) \
		--variable student_a_id=student_a_$$(date +%s)4 \
		--variable student_b_id=student_b_$$(date +%s)5 \
		tests/access-control.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)14 \
		tests/reset-request-flow.hurl
	hurl --test $(HURL_VARS) \
		tests/csrf-protection.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)10 \
		tests/ui/user-list-student-row.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)11 \
		tests/ui/task-registered-lesson-info.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)12 \
		tests/ui/dashboard-role-sections.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)13 \
		tests/ui/task-markdown-rendering.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)23 \
		tests/ui/task-queue-position.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)15 \
		tests/ui/lesson-student-queue-visibility.hurl
	hurl --test $(HURL_VARS) \
		tests/ui/lesson-preview-unauthenticated.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)19 \
		tests/ui/reregistration-after-revoke.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)20 \
		tests/ui/submit-collapses-pending.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)21 \
		tests/ui/teacher-note.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)22 \
		tests/ui/score-rules-debug.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)24 \
		tests/ui/user-list-note-column.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=student_$$(date +%s)25 \
		tests/ui/lesson-waiting-period.hurl
	hurl --test $(HURL_VARS) \
		tests/ui/header-slap-name.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)26 \
		tests/ui/lesson-capacity-edit.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)27 \
		tests/ui/task-tags.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)28 \
		tests/ui/lesson-tags-allowlist.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)29 \
		tests/ui/lesson-visible-task-peer-excerpt.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)30 \
		tests/ui/tags-browse-page.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)31 \
		tests/ui/task-preview-own-topic.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)32 \
		tests/ui/dashboard-lesson-queue-display.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)33 \
		tests/ui/lesson-sort-modes.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)69 \
		tests/ui/lesson-record-sort-date.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)34 \
		tests/ui/tag-detail-filters.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)35 \
		tests/ui/lesson-review-timestamp.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)36 \
		tests/ui/lesson-open-all-button.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)37 \
		tests/ui/lesson-teacher-summary.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)38 \
		tests/ui/teachers-score-log.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)39 \
		tests/ui/tag-detail-queued-filter.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)40 \
		tests/ui/tag-detail-reviewed-excerpt.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)41 \
		tests/ui/user-task-timeline.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)42 \
		tests/ui/course-activity-heatmap.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)43 \
		tests/ui/lesson-calendar-ics.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)44 \
		tests/ui/lesson-summary-refresh.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)45 \
		tests/ui/lesson-check-outside.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)46 \
		tests/ui/lesson-datetime-edit.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)47 \
		tests/ui/task-variant-display.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)48 \
		tests/ui/users-csv-last-interaction.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)49 \
		tests/ui/users-csv-report-token.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)50 \
		tests/ui/score-rule-task-order.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)51 \
		tests/ui/teacher-checked-tasks.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)52 \
		tests/ui/teacher-task-access.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)53 \
		tests/ui/header-prompt.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)54 \
		tests/ui/lesson-activity-log.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)55 \
		tests/ui/task-journal-lesson-link.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)56 \
		tests/ui/error-feedback.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)57 \
		tests/ui/task-page-section-order.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)58 \
		tests/ui/dashboard-queued-lesson.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)59 \
		tests/ui/signin-next-redirect.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)60 \
		tests/ui/header-nav.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)70 \
		tests/ui/header-paths.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)61 \
		tests/ui/lesson-record-score.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)62 \
		tests/ui/one-line-previews.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)63 \
		tests/ui/task-journal-fold.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)64 \
		tests/ui/lesson-journal-fold.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)65 \
		tests/ui/question-stats-access.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)66 \
		tests/ui/submissions-page.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)67 \
		tests/ui/session-cookie-cross-site-link.hurl
	hurl --test $(HURL_VARS) \
		--variable student_id=$$(date +%s)68 \
		tests/ui/review-numbered-list-not-score.hurl

# Build, start server with a temp DB, run Hurl tests, stop server.
# Usage: make test-hurl-ci [TEST_PORT=18080] [TEACHER_ID=123]
TEST_PORT ?= 18080

test-hurl-ci:
	./tests/run-hurl.sh $(TEST_PORT) $(TEACHER_ID)

run:
	$(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME) -v $(MAIN_PACKAGE)
	./$(BINARY_NAME)

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)

format: format-go format-templates

format-go:
	gofmt -w .

format-templates:
	djlint templates --reformat

format-check: format-check-go format-check-templates

format-check-go:
	@if [ -n "$$(gofmt -l .)" ]; then \
		echo "Go files need formatting. Run 'make format-go'"; \
		gofmt -d .; \
		exit 1; \
	fi

format-check-templates:
	djlint templates --check

lint: lint-go lint-templates

lint-go:
	golangci-lint run

lint-templates:
	djlint templates --lint

install-hooks:
	@printf '#!/bin/sh\nmake format-check lint-templates\n' > .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "pre-commit hook installed"
