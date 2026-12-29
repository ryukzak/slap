# Scored Submissions Page Test
# /submissions is for teachers only and linked from the teacher nav as
# [submissions]. The teacher picks a task, then a variant, and sees what each
# scored student submitted for it. Variants come from conf/variants.csv:
# student 900002 has variant 3 for task1.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}],
# variants_file: variants.csv).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)66 \
#   tests/ui/submissions-page.hurl

# Step 1: A student without a variant submits task1 and is refused the page
POST {{base_url}}/signup
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=SubmissionsPass123!
variable: variant_student_id=900002
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: Submissions Student {{student_id}}

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Plain solution {{student_id}}

HTTP 303

GET {{base_url}}/submissions
Cookie: user_data={{student_token}}

HTTP 403

# Step 2: The student listed in conf/variants.csv submits task1. The id is
# fixed, so on a reused database the account may already exist.
POST {{base_url}}/signup
[FormParams]
id: {{variant_student_id}}
password: {{student_password}}
username: Variant Three Student

HTTP *

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/signin
[FormParams]
id: {{variant_student_id}}
password: {{student_password}}

HTTP 303
[Captures]
variant_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{variant_student_id}}/task/task1/journal
Cookie: user_data={{variant_token}}
[FormParams]
content: Variant solution {{student_id}}

HTTP 303

# Step 3: The teacher scores both submissions
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
content: 4 ok

HTTP 303

POST {{base_url}}/user/{{variant_student_id}}/task/task1/journal
Cookie: user_data={{teacher_token}}
[FormParams]
content: 6 good

HTTP 303

# Step 4: Without a task chosen, the page lists the tasks
GET {{base_url}}/submissions
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/submissions</span>"
body contains "<span class=\"slap-nav-current text-gray-200\">[submissions]</span>"
# The task grid: task ids, each with scored/students next to it
body matches "href=\"\\?task=task1\">task1</a>\\s*<span class=\"submissions-count text-gray-500\">[1-9][0-9]*/[1-9][0-9]*</span>"
body not contains "Variant solution {{student_id}}"

# Step 5: Task chosen: every scored submission, grouped by variant
GET {{base_url}}/submissions?task=task1
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "<span class=\"text-blue-300\"\\s+title=\"Lab 1\">/task1</span>"
body contains "href=\"?task=task1&amp;variant=-\">no variant</a>"
# 900002 is the only student with variant 3 for task1: scored of students is 1/1
body matches "href=\"\\?task=task1&amp;variant=3\">3</a>\\s*<span class=\"submissions-count text-gray-500\">1/1</span>"
body contains "Variant solution {{student_id}}"
body contains "Plain solution {{student_id}}"
body contains "@Submissions Student {{student_id}}"
body contains "submission-score text-green-300\">6</span>"
body contains "submission-score text-green-300\">4</span>"
body contains "href=\"/user/{{student_id}}/task/task1\">[task]</a>"

# Step 6: Variant chosen: only that variant's submissions
GET {{base_url}}/submissions?task=task1&variant=3
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "Variant solution {{student_id}}"
body not contains "Plain solution {{student_id}}"

GET {{base_url}}/submissions?task=task1&variant=-
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "Plain solution {{student_id}}"
body not contains "Variant solution {{student_id}}"
