# Score Rule: checked_after_task ("Lab 2 before Labs 3-4" from the default config).
#
# Receives base_url, teacher_id, student_id from the runner.

# Student signs up.
POST {{base_url}}/signup
[Options]
variable: student_password=StudentPass123!
variable: teacher_password=TeacherPass123!
variable: student_username=TaskOrder Student
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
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

# Nothing checked yet: active.
GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[6].rule" == "Lab 2 before Labs 3-4"
jsonpath "$.rules[6].condition_kind" == "after_task"
jsonpath "$.rules[6].after_tasks" count == 2
jsonpath "$.rules[6].status" == "active"

# Lab 3 reviewed without a score (a topic approval): not checked yet.
POST {{base_url}}/user/{{student_id}}/task/task3/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Lab 3 submission

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task3/journal
Cookie: user_data={{teacher_token}}
[FormParams]
role: review
content: topic approved, present it next week

HTTP 303

GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[6].after_tasks[0].task_id" == "task3"
jsonpath "$.rules[6].after_tasks[0].checked_at" == null
jsonpath "$.rules[6].after_tasks[0].state" == "not scored (Checked)"
jsonpath "$.rules[6].status" == "active"

# Lab 3 scored before Lab 2: Lab 2 has no score yet, so the penalty waits.
POST {{base_url}}/user/{{student_id}}/task/task3/journal
Cookie: user_data={{teacher_token}}
[FormParams]
role: review
content: 8 - Good

HTTP 303

GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[6].after_tasks[0].state" == "first score"
jsonpath "$.rules[6].status" == "unscored"
jsonpath "$.rules[6].unscored" == true
jsonpath "$.rules[6].applied_effect" == 0

# Lab 2 scored after Lab 3: applied.
POST {{base_url}}/user/{{student_id}}/task/task2/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Lab 2 submission

HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task2/journal
Cookie: user_data={{teacher_token}}
[FormParams]
role: review
content: 9 - Good

HTTP 303

GET {{base_url}}/user/{{student_id}}/score-debug
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
jsonpath "$.rules[6].status" == "applied"
jsonpath "$.rules[6].applied_effect" == -4

# Profile shows the compared tasks.
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "Lab 2 before Labs 3-4"
xpath "string(//tr[td[contains(., 'Lab 2 before Labs 3-4')]]/td[3])" contains "after"
xpath "string(//tr[td[contains(., 'Lab 2 before Labs 3-4')]]/td[3])" contains "Lab 3"
xpath "string(//tr[td[contains(., 'Lab 2 before Labs 3-4')]]/td[3])" contains "Lab 4"
