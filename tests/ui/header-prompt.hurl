# Header Prompt Test
# The header renders a shell-like prompt `user@slap-name:~/page$`.
# The user part is loaded from /parts/user-line: the username (not the
# role), a `#` prompt char for teachers and `$` for students, and the
# roles on the build-info line.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/header-prompt.hurl

# Step 1: Sign in as teacher
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Prompt Student
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Step 2: Dashboard page shows the path segment in the prompt
GET {{base_url}}/user/{{teacher_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "class=\"slap-prompt"
body contains "<span class=\"text-blue-300\">~</span>"
body not contains "hidden sm:inline\">·</span>"

# Step 3: Teacher user line: username, `#` prompt char, roles
GET {{base_url}}/parts/user-line
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "</span><span class=\"text-gray-500\">@</span>"
body contains "hx-swap-oob=\"true\">#</span>"
body contains "roles: teacher"
body not contains "teacher:"

# Step 4: Sign up a student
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

# Step 5: Student user line: username, `$` prompt char, roles
GET {{base_url}}/parts/user-line
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains ">{{student_username}}</span><span class=\"text-gray-500\">@</span>"
body contains "hx-swap-oob=\"true\">$</span>"
body contains "roles: student"

GET {{base_url}}/logout
HTTP 303
