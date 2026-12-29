# UI Test: Session survives a link from another site
# A link to a slap page from another site (e.g. GitHub) must open the page
# signed in. A SameSite=Strict session cookie is not sent on such a
# navigation, so the page showed the sign-in prompt while the header (loaded
# by a same-site htmx request) still showed the user's name. The session
# cookie must be SameSite=Lax.
#
# Receives base_url, teacher_id, student_id from the runner.

# Sign up sets the session cookie.
POST {{base_url}}/signup
[Options]
variable: student_password=StudentPass123!
[FormParams]
id: {{student_id}}
password: {{student_password}}
username: Cross Site Link Student

HTTP 303
[Asserts]
cookie "user_data[SameSite]" == "Lax"
cookie "user_data[HttpOnly]" exists

GET {{base_url}}/logout
HTTP 303

# Sign in sets the session cookie too.
POST {{base_url}}/signin
[FormParams]
id: {{student_id}}
password: {{student_password}}

HTTP 303
[Asserts]
cookie "user_data[SameSite]" == "Lax"
cookie "user_data[HttpOnly]" exists
