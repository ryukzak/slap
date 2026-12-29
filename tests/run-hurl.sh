#!/usr/bin/env bash
# Run all Hurl integration tests against a fresh server instance.
# Builds the binary, starts the server with a temp DB, runs all test files,
# then stops the server. Exits with the test status code.
#
# Usage: ./tests/run-hurl.sh [port] [teacher_id]
#   port       - port to run the test server on (default: 18080)
#   teacher_id - teacher ID matching the server config (default: 123)
#
# Example: ./tests/run-hurl.sh 19090 456

set -euo pipefail

PORT=${1:-18080}
TEACHER_ID=${2:-123}
BINARY=./slap
TEST_DB=tmp/test-slap.db
BASE_URL="http://localhost:${PORT}"

# Build
echo "Building..."
go build -o "$BINARY" .

# Prepare temp DB directory
mkdir -p tmp
rm -f "$TEST_DB"

# Kill any process already on the port
lsof -ti :"$PORT" | xargs kill -9 2>/dev/null || true

# Start server with isolated test DB
SLAP_DB="$TEST_DB" SLAP_JWT_SECRET="test-secret-for-ci-only-0123456789" "$BINARY" -port "$PORT" &
SERVER_PID=$!
echo "Server started (PID $SERVER_PID) on port $PORT"

# Wait for server to be ready
echo "Waiting for server..."
for _ in $(seq 1 20); do
    curl -sf "$BASE_URL/" > /dev/null 2>&1 && break
    sleep 0.5
done

HURL_VARS=(
    --variable "base_url=$BASE_URL"
    --variable "teacher_id=$TEACHER_ID"
)

TIMESTAMP=$(date +%s)
STATUS=0

run_test() {
    local file=$1
    shift
    hurl --test "${HURL_VARS[@]}" "$@" "$file" || STATUS=$?
}

run_test tests/task-submit-flow.hurl \
    --variable "student_id=${TIMESTAMP}0"

run_test tests/teacher-review-flow.hurl \
    --variable "student_id=${TIMESTAMP}1"

run_test tests/lesson-queue-flow.hurl \
    --variable "student_id=${TIMESTAMP}2"

run_test tests/lesson-registration-rules.hurl \
    --variable "student_id=${TIMESTAMP}3"

run_test tests/access-control.hurl \
    --variable "student_a_id=${TIMESTAMP}4" \
    --variable "student_b_id=${TIMESTAMP}5"

run_test tests/settings-flow.hurl \
    --variable "student_id=${TIMESTAMP}6" \
    --variable "other_student_id=${TIMESTAMP}9"

run_test tests/password-reset-flow.hurl \
    --variable "student_id=${TIMESTAMP}7" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/lesson-cascade-delete.hurl \
    --variable "student_id=${TIMESTAMP}8"

run_test tests/reset-request-flow.hurl \
    --variable "student_id=${TIMESTAMP}14" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/csrf-protection.hurl

run_test tests/score-rules.hurl \
    --variable "student_id=${TIMESTAMP}16"

run_test tests/ui/user-list-student-row.hurl \
    --variable "student_id=${TIMESTAMP}10"

run_test tests/ui/task-registered-lesson-info.hurl \
    --variable "student_id=${TIMESTAMP}11"

run_test tests/ui/dashboard-role-sections.hurl \
    --variable "student_id=${TIMESTAMP}12"

run_test tests/ui/task-markdown-rendering.hurl \
    --variable "student_id=${TIMESTAMP}13"

run_test tests/ui/task-queue-position.hurl \
    --variable "student_id=${TIMESTAMP}23"

run_test tests/ui/lesson-student-queue-visibility.hurl \
    --variable "student_id=${TIMESTAMP}15"

run_test tests/ui/score-rules-student-visibility.hurl \
    --variable "student_id=${TIMESTAMP}17" \
    --variable "teacher_id=${TEACHER_ID}"

run_test tests/ui/users-total-effect-column.hurl \
    --variable "student_id=${TIMESTAMP}18" \
    --variable "teacher_id=${TEACHER_ID}"

run_test tests/ui/lesson-preview-unauthenticated.hurl

run_test tests/ui/reregistration-after-revoke.hurl \
    --variable "student_id=${TIMESTAMP}19"

run_test tests/ui/submit-collapses-pending.hurl \
    --variable "student_id=${TIMESTAMP}20"

run_test tests/ui/teacher-note.hurl \
    --variable "student_id=${TIMESTAMP}21" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/score-rules-debug.hurl \
    --variable "student_id=${TIMESTAMP}22" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/user-list-note-column.hurl \
    --variable "student_id=${TIMESTAMP}24" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-waiting-period.hurl \
    --variable "student_id=${TIMESTAMP}25" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/header-slap-name.hurl \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-capacity-edit.hurl \
    --variable "student_id=${TIMESTAMP}26" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-tags.hurl \
    --variable "student_id=${TIMESTAMP}27" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-tags-allowlist.hurl \
    --variable "student_id=${TIMESTAMP}28" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-visible-task-peer-excerpt.hurl \
    --variable "student_id=${TIMESTAMP}29" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/tags-browse-page.hurl \
    --variable "student_id=${TIMESTAMP}30" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-preview-own-topic.hurl \
    --variable "student_id=${TIMESTAMP}31" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/dashboard-lesson-queue-display.hurl \
    --variable "student_id=${TIMESTAMP}32" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-sort-modes.hurl \
    --variable "student_id=${TIMESTAMP}33" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-record-sort-date.hurl \
    --variable "student_id=${TIMESTAMP}69" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/tag-detail-filters.hurl \
    --variable "student_id=${TIMESTAMP}34" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-review-timestamp.hurl \
    --variable "student_id=${TIMESTAMP}35" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-open-all-button.hurl \
    --variable "student_id=${TIMESTAMP}36" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-teacher-summary.hurl \
    --variable "student_id=${TIMESTAMP}37" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/teachers-score-log.hurl \
    --variable "student_id=${TIMESTAMP}38" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/tag-detail-queued-filter.hurl \
    --variable "student_id=${TIMESTAMP}39" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/tag-detail-reviewed-excerpt.hurl \
    --variable "student_id=${TIMESTAMP}40" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/user-task-timeline.hurl \
    --variable "student_id=${TIMESTAMP}41" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/course-activity-heatmap.hurl \
    --variable "student_id=${TIMESTAMP}42" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-calendar-ics.hurl \
    --variable "student_id=${TIMESTAMP}43" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-summary-refresh.hurl \
    --variable "student_id=${TIMESTAMP}44" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-check-outside.hurl \
    --variable "student_id=${TIMESTAMP}45" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-datetime-edit.hurl \
    --variable "student_id=${TIMESTAMP}46" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-variant-display.hurl \
    --variable "student_id=${TIMESTAMP}47" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/users-csv-last-interaction.hurl \
    --variable "student_id=${TIMESTAMP}48" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/users-csv-report-token.hurl \
    --variable "student_id=${TIMESTAMP}49" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/score-rule-task-order.hurl \
    --variable "student_id=${TIMESTAMP}50" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/teacher-checked-tasks.hurl \
    --variable "student_id=${TIMESTAMP}51" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/teacher-task-access.hurl \
    --variable "student_id=${TIMESTAMP}52"

run_test tests/ui/header-prompt.hurl \
    --variable "student_id=${TIMESTAMP}53" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-activity-log.hurl \
    --variable "student_id=${TIMESTAMP}54" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-journal-lesson-link.hurl \
    --variable "student_id=${TIMESTAMP}55" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/error-feedback.hurl \
    --variable "student_id=${TIMESTAMP}56" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-page-section-order.hurl \
    --variable "student_id=${TIMESTAMP}57" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/dashboard-queued-lesson.hurl \
    --variable "student_id=${TIMESTAMP}58" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/signin-next-redirect.hurl \
    --variable "student_id=${TIMESTAMP}59" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/header-nav.hurl \
    --variable "student_id=${TIMESTAMP}60" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/header-paths.hurl \
    --variable "student_id=${TIMESTAMP}70" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-record-score.hurl \
    --variable "student_id=${TIMESTAMP}61" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/one-line-previews.hurl \
    --variable "student_id=${TIMESTAMP}62" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/task-journal-fold.hurl \
    --variable "student_id=${TIMESTAMP}63" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/lesson-journal-fold.hurl \
    --variable "student_id=${TIMESTAMP}64" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/question-stats-access.hurl \
    --variable "student_id=${TIMESTAMP}65" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/submissions-page.hurl \
    --variable "student_id=${TIMESTAMP}66" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/session-cookie-cross-site-link.hurl \
    --variable "student_id=${TIMESTAMP}67" \
    --variable "teacher_id=$TEACHER_ID"

run_test tests/ui/review-numbered-list-not-score.hurl \
    --variable "student_id=${TIMESTAMP}68" \
    --variable "teacher_id=$TEACHER_ID"

# Stop server
kill "$SERVER_PID" 2>/dev/null
rm -f "$TEST_DB"

if [ "$STATUS" -eq 0 ]; then
    echo "All Hurl tests passed."
else
    echo "Some Hurl tests failed."
fi

exit "$STATUS"
