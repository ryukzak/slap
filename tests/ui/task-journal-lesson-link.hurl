# Task Journal Lesson Link Test
# On the task page, Queued and Dropped journal entries link to the lesson
# they belong to, labelled with its date and teacher.
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)55 \
#   tests/ui/task-journal-lesson-link.hurl

# Step 1: Sign in as teacher, create a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=JournalLinkPass123!
variable: student_username=JournalLinkStudent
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
date: 2099-12-30
time: 18:00
description: Journal link test lesson

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: Student submits task1, registers, then drops it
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
content: Journal link submission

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

HTTP *

# Step 3: Both the Dropped and the Queued entry link to the lesson
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)journal-lesson-link[^>]*\\s*href=\"/lesson/{{lesson_id}}\">lesson: [^<]*30.12.2099[^<]*@Test Teacher</a>\\s*<span class=\"text-red-400\">Dropped</span>"
body matches "(?s)journal-lesson-link[^>]*\\s*href=\"/lesson/{{lesson_id}}\">lesson: [^<]*30.12.2099[^<]*@Test Teacher</a>\\s*<a class=\"text-yellow-400[^\"]*\"\\s*href=\"/lesson/{{lesson_id}}\">Queued</a>"

GET {{base_url}}/logout
HTTP 303
