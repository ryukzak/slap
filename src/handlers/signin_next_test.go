package handlers

import "testing"

func TestLocalPath(t *testing.T) {
	cases := map[string]string{
		"/lesson/lesson:123:abc":         "/lesson/lesson:123:abc",
		"/user/42/task/task1?x=1#rec-2":  "/user/42/task/task1?x=1#rec-2",
		"":                               "",
		"lesson/1":                       "",
		"//evil.example/phish":           "",
		"/\\evil.example":                "",
		"https://evil.example/":          "",
		"/\t/evil.example":               "",
		"/\n/evil.example":               "",
		"javascript:alert(1)":            "",
		"/%2F%2Fevil.example (encoded)":  "/%2F%2Fevil.example (encoded)",
		"\\\\evil.example":               "",
		"/ok/but/with spaces and a path": "/ok/but/with spaces and a path",
	}
	for in, want := range cases {
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}
