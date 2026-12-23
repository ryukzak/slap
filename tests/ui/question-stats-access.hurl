# Question Statistics Access Test
# /questions (question statistics across all students) is for teachers only
# and linked from the teacher nav as [questions].
#
# Prerequisites: server running against a fresh DB with default config
#   (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable teacher_id=123 \
#   --variable student_id=$(date +%s)65 \
#   tests/ui/question-stats-access.hurl

# Step 1: A student is refused
POST {{base_url}}/signup
[Options]
variable: teacher_password=TeacherPass123!
variable: student_password=QuestionStatsPass123!
variable: student_username=QuestionStatsStudent
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

GET {{base_url}}/questions
Cookie: user_data={{student_token}}

HTTP 403

# Step 2: A teacher sees the page, with [questions] as the current nav entry
POST {{base_url}}/signin
[FormParams]
id: {{teacher_id}}
password: {{teacher_password}}

HTTP 303
[Captures]
teacher_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

GET {{base_url}}/questions
Cookie: user_data={{teacher_token}}

HTTP 200
[Asserts]
body contains "<span class=\"text-blue-300\">/questions</span>"
body contains "<span class=\"slap-nav-current text-gray-200\">[questions]</span>"
body contains "No question catalog"
body contains "keep off the shared screen"
