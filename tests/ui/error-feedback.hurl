# Error Feedback Test
# A failed action must tell the user what went wrong:
#   1. A plain form post that fails renders the error inside the regular page
#      layout (header, nav), not a bare text page.
#   2. An htmx request that fails gets the plain message, which the page shows
#      in the #request-error toast (htmx itself leaves the page untouched).
#   3. Every page carries the #request-error toast container.
#   4. Signed-out pages load the header user line without an error, so they
#      never show the toast.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/error-feedback.hurl

# Step 0: Signed out, the header user line is empty, not an error
GET {{base_url}}/parts/user-line

HTTP 200
[Asserts]
body not contains "Authentication required"

# Step 1: Sign in as teacher (signed up by earlier tests)
POST {{base_url}}/signin
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=StudentPass123!
variable: student_username=Error Feedback Student
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Step 2: Teacher creates a lesson
POST {{base_url}}/api/lessons
Cookie: user_data={{teacher_token}}
[Options]
location: true
[FormParams]
date: 2099-12-31
time: 10:00
description: Error feedback test

HTTP 200
[Captures]
lesson_id: url regex "/lesson/([^/?#]+)"

# Step 3: Pages carry the toast container for failed htmx requests
GET {{base_url}}/lesson/{{lesson_id}}
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "id=\"request-error\""

# Step 4: A failed plain form post renders the error inside the page layout
POST {{base_url}}/api/lesson/{{lesson_id}}/capacity
Cookie: user_data={{teacher_token}}
[FormParams]
capacity: -1

HTTP 400
[Asserts]
header "Content-Type" contains "text/html"
body contains "class=\"slap-prompt"
body contains "Capacity must be a non-negative number (0 for unlimited)"
body contains "id=\"request-error\""

# Step 5: The same failure over htmx returns the bare message for the toast
POST {{base_url}}/api/lesson/{{lesson_id}}/capacity
Cookie: user_data={{teacher_token}}
HX-Request: true
[FormParams]
capacity: -1

HTTP 400
[Asserts]
body contains "Capacity must be a non-negative number (0 for unlimited)"
body not contains "slap-prompt"

# Step 6: A student registering to a missing lesson over htmx gets the message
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

POST {{base_url}}/api/lesson/no-such-lesson/register
Cookie: user_data={{student_token}}
HX-Request: true
[FormParams]
taskRecordID: task1
studentID: {{student_id}}

HTTP 404
[Asserts]
body contains "Lesson not found"
body not contains "slap-prompt"

# Step 7: A missing lesson page renders inside the layout
GET {{base_url}}/lesson/no-such-lesson
Cookie: user_data={{student_token}}

HTTP 404
[Asserts]
body contains "class=\"slap-prompt"
body contains "Lesson not found"
