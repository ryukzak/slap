# Task Journal Fold Test
# A run of the student's own submit/register/drop records is shown as its
# newest record, with the older ones folded under "[+] N earlier records".
# Inside the fold, a record's text is shown only where it changed (register
# and drop records copy the submitted text). A teacher's record ends a run.
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)63 \
#   tests/ui/task-journal-fold.hurl

# Step 1: Teacher creates two lessons
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=JournalFoldPass123!
variable: student_username=JournalFoldStudent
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
date: 2099-12-29
time: 10:00
description: Journal fold lesson A

HTTP 200
[Captures]
lesson_a_id: url regex "/lesson/([^/?#]+)"

POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
[Options]
location: true
[FormParams]
date: 2099-12-29
time: 12:00
description: Journal fold lesson B

HTTP 200
[Captures]
lesson_b_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: Student signs up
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

# Step 3: submit (#1), register (#2), drop (#3), register again (#4),
# resubmit (auto-drop #5, submit #6), register (#7)
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Fold first version

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_a_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

POST {{base_url}}/api/lesson/{{lesson_a_id}}/unregister
Cookie: user_data={{student_token}}
[FormParams]
taskID: task1

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_b_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Fold second version

HTTP 303

POST {{base_url}}/api/lesson/{{lesson_a_id}}/register
Cookie: user_data={{student_token}}
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 200

# Step 4: The whole run is one entry: #7 with #1–#6 folded under it
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "6 earlier records (p:2 q:2 d:2)"
xpath "count(//details[contains(@class,'journal-fold')])" == 1
xpath "count(//li[@id='record-7']/details[contains(@class,'journal-fold')]//li)" == 6
xpath "string(//li[@id='record-7']/div[contains(@class,'markdown')])" contains "Fold second version"
# Folded text appears only where it changed: the two submits
xpath "count(//details[contains(@class,'journal-fold')]//li/div[contains(@class,'markdown')])" == 2
xpath "string(//li[@id='record-6']/div[contains(@class,'markdown')])" contains "Fold second version"
xpath "string(//li[@id='record-1']/div[contains(@class,'markdown')])" contains "Fold first version"
xpath "count(//li[@id='record-5']/div[contains(@class,'markdown')])" == 0

# Step 5: Teacher checks the task in its lesson (#8)
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
content: 5 ok
lesson_id: {{lesson_a_id}}

HTTP 303

# Step 6: Student submits a new version (#9)
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Fold third version

HTTP 303

# Step 7: The teacher's check ends the run: #9 starts a new one with nothing
# folded, and the earlier fold is unchanged
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
xpath "count(//details[contains(@class,'journal-fold')])" == 1
xpath "count(//li[@id='record-9']/details)" == 0
xpath "count(//li[@id='record-8']/details)" == 0
xpath "count(//li[@id='record-7']/details[contains(@class,'journal-fold')]//li)" == 6
