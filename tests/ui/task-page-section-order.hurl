# Task Page Section Order Test
# The task page reads top to bottom in the order a student works:
#   // description → // variant → // submit → // register → // journal
# The description is open while the journal is empty (first visit) and
# collapsed once there are records, so the growing journal never pushes
# // register down.
#
# Prerequisites: server running with default config (teachers: [{id: "123"}]).
# Run: hurl --test \
#   --variable base_url=http://localhost:8080 \
#   --variable student_id=$(date +%s) \
#   --variable teacher_id=123 \
#   tests/ui/task-page-section-order.hurl

# Step 1: Sign up a student
POST {{base_url}}/signup
[Options]
variable: student_password=StudentPass123!
variable: student_username=Section Order Student
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: {{student_username}}

HTTP 303
[Captures]
student_token: cookie "user_data"

GET {{base_url}}/logout
HTTP 303

# Step 2: No records yet: the description comes first and is open
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)// description.*// submit.*// journal"
body matches "<details class=\"group task-description\"\\s+open>"

# Step 3: Student submits a solution
POST {{base_url}}/user/{{student_id}}/task/task1/journal
Cookie: user_data={{student_token}}
[FormParams]
content: Section order submission

HTTP 303

# Step 4: With a record, // register sits right under // submit, above the
# journal, and the description is collapsed
GET {{base_url}}/user/{{student_id}}/task/task1
Cookie: user_data={{student_token}}

HTTP 200
[Asserts]
body matches "(?s)// description.*// submit.*// register.*// journal"
body contains "<details class=\"group task-description\">"
body not matches "<details class=\"group task-description\"\\s+open>"
