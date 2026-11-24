package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestM5DocsCLIOptIn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		want  string
	}{
		{name: "disabled by default", want: "docs.fetch is disabled"},
		{name: "allowlist does not permit other hosts", flags: []string{"--docs-host", "docs.example.com", "--docs-host", "api.example.com"}, want: "requires an allowlisted HTTPS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cli := newCLI(t)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				if strings.Contains(body, `"call_id":"docs-1","output"`) || strings.Contains(body, tc.want) {
					if !strings.Contains(body, tc.want) {
						t.Errorf("missing refusal: %s", body)
					}
					answer(w, "refusal observed", nil)
					return
				}
				if got := strings.Contains(body, `"name":"docs_fetch"`); got != (len(tc.flags) > 0) {
					t.Errorf("docs catalog visibility = %v", got)
				}
				complete(w, []obj{toolCall("docs-1", "docs_fetch", `{"url":"https://unreviewed.example.com/api"}`)}, nil)
			}))
			defer s.Close()
			args := append([]string{"run", "--non-interactive"}, tc.flags...)
			out, err := cli.cmd(s.URL, append(args, "Read the docs")...).CombinedOutput()
			if err != nil || !strings.Contains(string(out), "refusal observed") {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
