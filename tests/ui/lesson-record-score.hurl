# Lesson Record Score Test
# A lesson queue row shows the student's current score for the task (the
# latest teacher review with a score), so a teacher sees at a glance whether
# the work was accepted. Only teachers and the row's own student see it.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/lesson-record-score.hurl

# Step 1: Sign in as teacher (signed up by earlier tests)
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_b_id={{student_id}}0
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Step 2: Teacher creates a lesson
POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
[Options]
location: true
[FormParams]
date: 2099-09-09
time: 09:00
description: Lesson record score test

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

# Step 3: Two students sign up, submit task1 and queue it
POST {{base_url}}/signup
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: Score Row Student A

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/signup
[FormParams]
id: {{student_b_id}}
password: {{student_password}}
username: Score Row Student B

HTTP 303
[Captures]
student_b_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Score row submission A

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

POST {{base_url}}/user/{{student_b_id}}/task/task1/journal
Cookie: user_data={{student_b_token}}
[FormParams]
content: Score row submission B

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_b_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_b_id}}

HTTP 200

# Step 4: No score yet: no score label on the rows
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body not contains "lesson-record-score"

# Step 5: Teacher checks student A from the lesson page with a score
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
HX-Request: true
[FormParams]
content: 7 solid work
lesson_id: {{lesson_id}}

HTTP 204

# Step 6: The teacher sees the score on A's row
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "(?s)lesson-record-score[^>]*>\\s*score:\\s*<span[^>]*>7</span>"

# Step 7: Student A sees their own score
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "lesson-record-score"

# Step 8: Student B does not see A's score
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{student_b_token}}

HTTP 200
[Asserts]
body not contains "lesson-record-score"
