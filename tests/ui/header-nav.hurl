# Header Nav Test
# Every signed-in page carries the same nav, by role, with the current page
# shown as plain text instead of a link:
#   teachers: [dashboard] [students] [teachers] [questions] [submissions] [teachers' room] [tags] [settings] [logout]
#   students: [dashboard] [tags] [settings] [logout]
# Page actions ([delete], [reset password], [back]) come before it. In the
# prompt, `~` links to the user's dashboard and `~<id>` to that profile
# (when the viewer may open it); see header-paths.hurl.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/header-nav.hurl

# Step 1: Sign in as teacher, create a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Header Nav Student
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
[Options]
location: true
[FormParams]
date: 2099-08-08
time: 08:00
description: Header nav test

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

# Step 2: Teacher on /users: full nav, [students] is the current page
GET {{base_url}}/users
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "href=\"/user/{{teacher_id}}\">[dashboard]</a>"
body contains "<span class=\"slap-nav-current text-gray-200\">[students]</span>"
body contains "href=\"/teachers\">[teachers]</a>"
body contains "href=\"/questions\">[questions]</a>"
body contains "href=\"/submissions\">[submissions]</a>"
body contains "[teachers' room]"
body contains "href=\"/tags\">[tags]</a>"
body contains "href=\"/user/{{teacher_id}}/settings\">[settings]</a>"
body contains "href=\"/logout\">[logout]</a>"
body matches "(?s)\\[dashboard\\].*\\[students\\].*\\[teachers\\].*\\[questions\\].*\\[submissions\\].*\\[teachers' room\\].*\\[tags\\].*\\[settings\\].*\\[logout\\]"

# Step 3: Teacher on their lesson: the same nav after the [delete] action,
# and `~` links home
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "href=\"/users\">[students]</a>"
body matches "(?s)\\[delete\\].*\\[dashboard\\].*\\[logout\\]"
body matches "<a class=\"text-blue-300 hover:text-white\"\\s+href=\"/user/{{teacher_id}}\">~</a>"

# Step 4: Teacher dashboard: [dashboard] is the current page
GET {{base_url}}/user/{{teacher_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"slap-nav-current text-gray-200\">[dashboard]</span>"

# Step 5: Student pages: student nav only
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

GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "href=\"/user/{{student_id}}\">[dashboard]</a>"
body contains "href=\"/tags\">[tags]</a>"
body contains "href=\"/user/{{student_id}}/settings\">[settings]</a>"
body contains "href=\"/logout\">[logout]</a>"
body not contains "[students]"
body not contains "[teachers]"
body not contains "[questions]"
body not contains "[submissions]"
body not contains "[teachers' room]"

# The student's own dashboard: `~` is the current page, plain text
GET {{base_url}}/user/{{student_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">~</span>"

# On a teacher's lesson the student sees `~<teacher-id>` as plain text: students
# cannot open teacher profiles
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body not contains "href=\"/user/{{teacher_id}}\""

# Step 6: Signed out: no nav
GET {{base_url}}/lesson/{{lesson_id}}

HTTP 200
[Asserts]
body not contains "[dashboard]"
body not contains "[logout]"
