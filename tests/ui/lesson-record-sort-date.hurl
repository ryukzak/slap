# Lesson Record Sort Date Test
# The date in the corner of each lesson record row is the date the list is
# sorted by: the submit time for submit-ord, task-mix and student-mix, the
# registration time for register-ord. Its title names which one it is.
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)69 \
#   tests/ui/lesson-record-sort-date.hurl

# Step 1: Sign in as teacher, create a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=SortDateStudent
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
description: Sort date test lesson

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: Student submits task1 and registers it to the lesson
POST {{base_url}}/signup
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
content: Sort date submission

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

GET {{base_url}}/logout
HTTP 303

# Step 3: Default order (submit-ord) shows the submit time
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches /class="lesson-record-date[^"]*"\s+title="submitted"/
body not matches /class="lesson-record-date[^"]*"\s+title="registered"/

# Step 4: task-mix and student-mix are also by submit time
GET {{base_url}}/lesson/{{lesson_id}}/records?sort=task-mix
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches /class="lesson-record-date[^"]*"\s+title="submitted"/

GET {{base_url}}/lesson/{{lesson_id}}/records?sort=student-mix
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches /class="lesson-record-date[^"]*"\s+title="submitted"/

# Step 5: register-ord shows the registration time, on the page and in the
# partial the sort links reload
GET {{base_url}}/lesson/{{lesson_id}}?sort=register-ord
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches /class="lesson-record-date[^"]*"\s+title="registered"/
body not matches /class="lesson-record-date[^"]*"\s+title="submitted"/

GET {{base_url}}/lesson/{{lesson_id}}/records?sort=register-ord
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches /class="lesson-record-date[^"]*"\s+title="registered"/
