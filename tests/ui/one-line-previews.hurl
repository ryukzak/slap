# One-line Previews Test
# One-line previews (lesson lists, task rows) read as text, not raw Markdown:
#   1. Heading markers (#, ##) are dropped and blank lines skipped, so a
#      lesson reads "Consultation ↵ Questions…", not "## Consultation ↵ ↵ …".
#   2. On a dashboard task row the preview names its author only when that
#      is not the student (a teacher's record), not the student's own name.
#   3. The tag page says which filters are applied.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/one-line-previews.hurl

# Step 1: Teacher creates a lesson with a Markdown description
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Preview Line Student
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# (a raw url-encoded body: form values can't carry "#" or newlines)
POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
Content-Type: application/x-www-form-urlencoded
`date=2099-07-07&time=07:00&description=%23%23%20Preview%20heading%20{{student_id}}%0A%0ASecond%20line%20of%20the%20agenda`

HTTP 303

# Step 2: A student submits task1 with a Markdown heading; the teacher writes
# the first record on task2
POST {{base_url}}/signup
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
Content-Type: application/x-www-form-urlencoded
`content=%23%20Own%20topic%20{{student_id}}%0A%0ADetails`

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task2/journal
Cookie: user_data={{teacher_token}}
[FormParams]
content: Teacher note on task2 {{student_id}}

HTTP 303

# Step 3: The dashboard shows clean previews
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "Preview heading {{student_id}} ↵ Second line of the agenda"
body not contains "## Preview heading {{student_id}}"
body contains "Own topic {{student_id}}"
body not contains "# Own topic {{student_id}}"
body not contains "{{student_username}}:"
body matches "(?s)[^@]Test Teacher:\\s*Teacher note on task2 {{student_id}}"

# Step 4: The tag page says which filters are applied
GET {{base_url}}/tags/nosuchtag{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)tag-filter-summary[^>]*>\\s*showing: scored and unscored"

GET {{base_url}}/tags/nosuchtag{{student_id}}?scored=true&unscored=false&queued=true
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)tag-filter-summary[^>]*>\\s*showing: scored only · queued only"

GET {{base_url}}/tags/nosuchtag{{student_id}}?scored=false&unscored=false&queued=false
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)tag-filter-summary[^>]*>\\s*showing: nothing"
