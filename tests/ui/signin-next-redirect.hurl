# Sign-in Return Test
# Signing in from a page returns to that page instead of the dashboard:
#   1. The public lesson preview's [sign in] carries ?next=/lesson/<id>.
#   2. The sign-in and sign-up forms keep `next`; success redirects there.
#   3. The "authentication required" page links back via ?next=.
#   4. Only local paths are followed: anything else falls back to the
#      dashboard (no open redirect).
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/signin-next-redirect.hurl

# Step 1: Teacher creates a lesson
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Next Redirect Student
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
date: 2099-10-10
time: 12:00
description: Sign-in return test

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

GET {{base_url}}/logout
HTTP 303

# Step 2: The public preview links to sign-in with the lesson as next
GET {{base_url}}/lesson/{{lesson_id}}

HTTP 200
[Asserts]
body contains "/?next=/lesson/"

# Step 3: The sign-in page keeps next in both forms
GET {{base_url}}/?next=/lesson/{{lesson_id}}

HTTP 200
[Asserts]
body contains "name=\"next\" value=\"/lesson/{{lesson_id}}\""

# Step 4: Signing in returns to the lesson
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}
next: /lesson/{{lesson_id}}

HTTP 303
[Asserts]
header "Location" == "/lesson/{{lesson_id}}"

GET {{base_url}}/logout
HTTP 303

# Step 5: Signing up returns to the lesson too
POST {{base_url}}/signup
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}
next: /lesson/{{lesson_id}}

HTTP 303
[Asserts]
header "Location" == "/lesson/{{lesson_id}}"
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Step 6: A signed-in visit to /?next= goes straight there
GET {{base_url}}/?next=/lesson/{{lesson_id}}
Cookie: user_data={{student_token}}

HTTP 303
[Asserts]
header "Location" == "/lesson/{{lesson_id}}"

# Step 7: Non-local targets fall back to the dashboard
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}
next: //evil.example/phish

HTTP 303
[Asserts]
header "Location" == "/user/{{teacher_id}}"

GET {{base_url}}/logout
HTTP 303

POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}
next: https://evil.example/phish

HTTP 303
[Asserts]
header "Location" == "/user/{{teacher_id}}"

GET {{base_url}}/logout
HTTP 303

# Step 8: The "authentication required" page links back to where it was
GET {{base_url}}/user/{{student_id}}/task/task1

HTTP 401
[Asserts]
body contains "/?next=%2Fuser%2F{{student_id}}%2Ftask%2Ftask1"
