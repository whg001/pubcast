package bilibili

import "testing"

func TestResolveSubmitAPI(t *testing.T) {
	cases := map[string]string{
		"":     "auto",
		"auto": "auto",
		"web":  "web",
		"WEB":  "web",
		"app":  "app",
		"APP":  "app",
		"foo":  "auto",
	}
	for in, want := range cases {
		if got := resolveSubmitAPI(in); got != want {
			t.Fatalf("resolveSubmitAPI(%q) = %q, want %q", in, got, want)
		}
	}
}
