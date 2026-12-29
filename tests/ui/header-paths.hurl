# Header Paths Test
# The prompt path says whose page it is:
#   `~`      the viewer's own page:    teacher@slap:~/2099-12-31_17:00 #
#   `~<id>`  someone else's page, with their name in grey at the end:
#            teacher@slap:~<id>/task1 (score: N) <name> #
#   `/x`     a shared page:            teacher@slap:/students #
# Pieces are ids, not titles; a title or a full date shows on hover. Every
# piece but the last links to its page (when the viewer may open it), the
# last is the current page as plain text. Tab titles name the student.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)70 \
#   tests/ui/header-paths.hurl

# Step 1: Student signs up and submits task1; teacher creates a lesson
POST {{base_url}}/signup
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Header Student
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}

HTTP 303
[Captures]
student_token: cookie "user_data"

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Header test submission

HTTP 303

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
[Options]
location: true
[FormParams]
date: 2099-12-31
time: 17:00
description: Header paths lesson

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: Teacher's own dashboard is just `~`, the current page: plain text
GET {{base_url}}/user/{{teacher_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">~</span>"
body not contains ">/dashboard</span>"
body not matches ">~</a>"

# Step 3: Student's profile: `~<id>` as plain text to select and copy, then
# the name; the tab title is the name
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300 whitespace-nowrap\">~{{student_id}}</span>"
body contains "<span class=\"text-gray-500 pl-2 whitespace-nowrap\">Header Student</span>"
body not matches "<a[^>]*>~{{student_id}}</a>"
body not contains "/@Header Student"
body contains "<title>Header Student</title>"

# Step 4: Student's task: `~<id>` links to the profile, `/<task-id>` shows
# the task title on hover, the name comes last; the tab title is name · task
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "<a [^>]*href=\"/user/{{student_id}}\">~{{student_id}}</a>"
body matches "<span class=\"text-blue-300\"\\s+title=\"Lab 1\">/task1</span>"
body contains "<span class=\"text-gray-500 pl-2 whitespace-nowrap\">Header Student</span>"
body not contains "/task:&nbsp;"
body contains "<title>Header Student · Lab 1</title>"

# Step 5: Teacher resetting the student's password: `~<id>/reset`, then the name
GET {{base_url}}/user/{{student_id}}/reset
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "<a [^>]*href=\"/user/{{student_id}}\">~{{student_id}}</a>"
body contains "<span class=\"text-blue-300\">/reset</span>"
body contains "<span class=\"text-gray-500 pl-2 whitespace-nowrap\">Header Student</span>"
body not contains "/@Header Student"

# Step 6: Teacher's own lesson: `~` links home, the date is short, the full
# date shows on hover, no name
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "href=\"/user/{{teacher_id}}\">~</a>"
body matches "<span class=\"text-blue-300\"\\s+title=\"Thu[^\"]*31.12.2099[^\"]*\">/2099-12-31_17:00</span>"
body not contains "/lesson:&nbsp;"
body not contains "text-gray-500 pl-2 whitespace-nowrap"

# Step 7: Shared pages have no `~`
GET {{base_url}}/users
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/students</span>"
body not matches ">~</a>"

GET {{base_url}}/teachers
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/teachers</span>"
body not matches ">~</a>"

GET {{base_url}}/tags
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/tags</span>"
body not matches ">~</a>"

GET {{base_url}}/submissions
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/submissions</span>"
body not matches ">~</a>"

# Step 8: A tag and a task under a shared page are ids too
GET {{base_url}}/tags/headertag
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "href=\"/tags\">/tags</a>"
body contains "<span class=\"text-blue-300\">/headertag</span>"
body not contains "/tag:&nbsp;"
body not matches ">~</a>"

GET {{base_url}}/submissions?task=task1
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "href=\"/submissions\">/submissions</a>"
body matches "<span class=\"text-blue-300\"\\s+title=\"Lab 1\">/task1</span>"
body not matches ">~</a>"

GET {{base_url}}/logout
HTTP 303

# Step 9: The student's own task keeps `~`, without the name
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "href=\"/user/{{student_id}}\">~</a>"
body matches "<span class=\"text-blue-300\"\\s+title=\"Lab 1\">/task1</span>"
body not contains "~{{student_id}}"
body not contains "text-gray-500 pl-2 whitespace-nowrap"

# Step 10: The student on the teacher's lesson: `~<teacher-id>` as plain text
# (students cannot open teacher profiles), then the teacher's name
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300 whitespace-nowrap\">~{{teacher_id}}</span>"
body matches "<span class=\"text-gray-500 pl-2 whitespace-nowrap\">[^<]+</span>"
body not contains "href=\"/user/{{teacher_id}}\""
body not contains "/@"

GET {{base_url}}/logout
HTTP 303

# Step 11: Signed out, the lesson preview reads the same
GET {{base_url}}/lesson/{{lesson_id}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300 whitespace-nowrap\">~{{teacher_id}}</span>"
body matches ">/2099-12-31_17:00</span>"
body not contains "/lesson:&nbsp;"
