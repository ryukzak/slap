# Dashboard Queued Lesson Test
# A student's dashboard answers "where and when am I queued?" without
# opening the task:
#   1. A Queued task row links to its lesson and shows the queue position.
#   2. The // lessons list marks the lessons the student is queued for, with
#      the task titles.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/dashboard-queued-lesson.hurl

# Step 1: Sign in as teacher (signed up by earlier tests)
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Dashboard Queue Student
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
date: 2099-11-20
time: 16:00
description: Dashboard queued lesson test

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

# Step 3: Student signs up, submits task1 and queues it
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
content: Dashboard queue submission

HTTP 303

# Not queued yet: no lesson line, no mark in the lessons list
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body not contains "dashboard-task-lesson"
body not contains "lesson-list-queued"

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

# Step 4: The Queued task row links to the lesson with the queue position,
# and the lesson is marked in // lessons
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)dashboard-task-lesson[^>]*\\s*href=\"/lesson/{{lesson_id}}\">lesson: [^<]*20.11.2099[^<]*@"
body contains "#1 of 1 in queue"
body matches "(?s)lesson-list-queued[^>]*>\\s*\\[queued: Lab 1\\]"
