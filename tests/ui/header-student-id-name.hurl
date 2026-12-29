# Header Student ID and Name Test
# The prompt names a student as `<id>@'<name>'`:
#   profile: teacher@slap:/<id>@'<name>' #       plain text, to select and copy
#   task:    teacher@slap:/<id>@'<name>'/<task-id> #   <id>@'<name>' links to the profile
# The student's own pages keep `~`.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)70 \
#   tests/ui/header-student-id-name.hurl

# Step 1: Student signs up and submits task1
POST {{base_url}}/signup
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Header Student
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
content: Header test submission

HTTP 303

GET {{base_url}}/logout
HTTP 303

# Step 2: Teacher on the student's profile: `/<id>@'<name>'`, not a link
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "<span class=\"text-blue-300\">/</span>\\s*<span class=\"text-blue-300 whitespace-nowrap\">{{student_id}}@'Header Student'</span>"
body not matches "<a[^>]*>{{student_id}}@'"
body not contains "/@Header Student"

# Step 3: Teacher on the student's task: `/<id>@'<name>'` links to the
# profile, then `/<task-id>`
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body matches "<a [^>]*href=\"/user/{{student_id}}\">{{student_id}}@'Header Student'</a>"
body contains "<span class=\"text-blue-300\">/task1</span>"
body not contains "/@Header Student"
body not contains "/task:&nbsp;"

GET {{base_url}}/logout
HTTP 303

# Step 4: The student's own task page keeps `~`
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "href=\"/user/{{student_id}}\">~</a>"
body contains "<span class=\"text-blue-300\">/task1</span>"
body not contains "{{student_id}}@'"
