# UI Test: A review that starts with a numbered list is not a score
# A score is a number at the very start of a review, followed by a space, a
# line break or the end of the text. "1. fix it" / "1) fix it" (a numbered
# list) and "0x00 ..." are reviews without a score: the task shows no score
# and score rules don't count it as checked.
#
# Receives base_url, teacher_id, student_id from the runner.

# Student signs up and submits Lab 1.
POST {{base_url}}/signup
[Options]
variable: student_password=StudentPass123!
variable: teacher_password=TeacherPass123!
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: Numbered List Student

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Lab 1 submission

HTTP 303

# Teacher signs in.
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Reviews that start with a numbered list or a hex literal: no score.
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
Content-Type: application/x-www-form-urlencoded
`role=review&content=1.%20Move%20data%20to%20the%20start%0A2.%20Explain%20the%20cache`

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
role: review
content: 1) fix the stack 2) add tests

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
role: review
content: 0x00 + magic numbers

HTTP 303

GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body not contains "(score:&nbsp;"

GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[0].rule" == "Lab 1 soft deadline"
jsonpath "$.rules[0].tasks[0].task_id" == "task1"
jsonpath "$.rules[0].tasks[0].checked_at" == null
jsonpath "$.rules[0].tasks[0].state" startsWith "not scored"

# A real score: a number, then a line break.
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
Content-Type: application/x-www-form-urlencoded
`role=review&content=8%0AGood%20work`

HTTP 303

GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "(score:&nbsp;8)"

GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[0].tasks[0].state" == "first score"
