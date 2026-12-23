# Lesson Journal Fold Test
# In a lesson record's // full journal (teacher view, oldest first), a run of
# the student's own submit/register/drop records shows its newest record,
# with the older ones folded right above it under "[+] N earlier records".
# Inside the fold a record's text is shown only where it changed.
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)64 \
#   tests/ui/lesson-journal-fold.hurl

# Step 1: Teacher creates a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=LessonFoldPass123!
variable: student_username=LessonFoldStudent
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
date: 2099-12-28
time: 10:00
description: Lesson journal fold

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: Student submits (#1), registers (#2), drops (#3), registers again (#4)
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
[FormParams]
content: Lesson fold submission

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

POST {{base_url}}/api/lesson/{{lesson_id}}/unregister
Cookie: user_data={{student_token}}
[FormParams]
taskID: task1

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

# Step 3: The teacher's full journal shows #4 with #1–#3 folded above it
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "// full journal"
body contains "3 earlier records (p:1 q:1 d:1)"
xpath "count(//details[contains(@class,'journal-fold')])" == 1
xpath "count(//details[contains(@class,'journal-fold')]//li)" == 3
# oldest first: #1 at the top of the fold, the fold right before #4
xpath "normalize-space((//details[contains(@class,'journal-fold')]//li)[1]//span[1])" == "#1"
xpath "normalize-space(//li[details[contains(@class,'journal-fold')]]/following-sibling::li[1]//span[1])" == "#4"
# the text is shown once in the fold, at the submit
xpath "count(//details[contains(@class,'journal-fold')]//li/div[contains(@class,'markdown')])" == 1
