# Lesson Activity Log Test
# The lesson page shows teachers a collapsible "// activity" log of student
# events on the lesson sorted by time: register, drop, and check. Student A
# registers task1, drops it, re-registers, and gets checked; student B
# registers task2. The log lists these in order; students never see it.
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)54 \
#   tests/ui/lesson-activity-log.hurl

# Step 1: Sign in as teacher, create a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_a_password=ActivityAPass123!
variable: student_a_username=ActivityAlice
variable: student_b_password=ActivityBPass123!
variable: student_b_username=ActivityBob
variable: student_b_id={{student_id}}1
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
time: 18:00
description: Activity log test lesson

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

# Step 2: No activity yet, so no log
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body not contains "// activity"

GET {{base_url}}/logout
HTTP 303

# Step 3: Student A registers task1, drops it, and registers again
POST {{base_url}}/signup
[FormParams]
id: {{student_id}}
password: {{student_a_password}}
username: {{student_a_username}}

HTTP 303
[Captures]
student_a_token: cookie "user_data"

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_a_token}}
[FormParams]
content: Activity submission

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_a_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

POST {{base_url}}/api/lesson/{{lesson_id}}/unregister
Cookie: user_data={{student_a_token}}
[FormParams]
taskID: task1

HTTP *

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_a_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

GET {{base_url}}/logout
HTTP 303

# Step 4: Student B registers task2
POST {{base_url}}/signup
[FormParams]
id: {{student_b_id}}
password: {{student_b_password}}
username: {{student_b_username}}

HTTP 303
[Captures]
student_b_token: cookie "user_data"

POST {{base_url}}/user/{{student_b_id}}/task/task2/journal
Cookie: user_data={{student_b_token}}
[FormParams]
content: Activity queued submission

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_id}}/register
Cookie: user_data={{student_b_token}}
[FormParams]
taskRecordID: task2
studentID: {{student_b_id}}

HTTP 200

# Step 5: Student never sees the activity log
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{student_b_token}}

HTTP 200
[Asserts]
body not contains "// activity"

GET {{base_url}}/logout
HTTP 303

# Step 6: Teacher checks student A's task1 in the lesson and tags it
# #approve, then a follow-up review removes the tag again
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
lesson_id: {{lesson_id}}
content: 5 good work \#approve

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
lesson_id: {{lesson_id}}
content: 4 on second look -\#approve

HTTP 303

# Step 7: Teacher sees all events in time order. The first check keeps the
# #approve tag it had at that moment; the second check shows none.
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "// activity (6)"
body matches "(?s)class=\"lesson-activity.*>register<.*Lab 1.*@ActivityAlice.*>drop<.*Lab 1.*@ActivityAlice.*>register<.*Lab 1.*@ActivityAlice.*>register<.*Lab 2.*@ActivityBob.*>check<.*Lab 1.*@ActivityAlice.*by @Test Teacher</span>\\s*<a [^>]*>#approve</a>\\s*</li>.*>check<.*Lab 1.*@ActivityAlice.*by @Test Teacher</span>\\s*</li>"

GET {{base_url}}/logout
HTTP 303
