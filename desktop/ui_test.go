package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestUIRequiresTokenAndHost(t *testing.T) {
	d := t.TempDir()
	s, _ := loadStore(d)
	n := newNode(s, "/nonexistent/monerod", d+"/m.log")
	u, err := newUI(n, s, func() {})
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + u.addr
	do := func(method, path, tok, host string) int {
		req, _ := http.NewRequest(method, base+path, strings.NewReader("{}"))
		if tok != "" {
			req.Header.Set("X-Token", tok)
		}
		if host != "" {
			req.Host = host
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := do("GET", "/api/status", "", ""); c != 401 {
		t.Errorf("no token: got %d", c)
	}
	if c := do("GET", "/api/status", u.token, "evil.example:80"); c != 403 {
		t.Errorf("bad host: got %d", c)
	}
	if c := do("GET", "/api/status", u.token, ""); c != 200 {
		t.Errorf("good: got %d", c)
	}
	if c := do("POST", "/api/consent", u.token, ""); c != 200 || !s.Get().Consented {
		t.Errorf("consent: got %d", c)
	}
	// A consent choice is applied; start_with_os is left out so the test
	// doesn't touch the real login items.
	req, _ := http.NewRequest("POST", base+"/api/consent", strings.NewReader(`{"allow_incoming":false}`))
	req.Header.Set("X-Token", u.token)
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 || s.Get().AllowIncoming {
		t.Errorf("consent choices not applied")
	}
	if c := do("GET", "/", "", ""); c != 200 {
		t.Errorf("index: got %d", c)
	}
}
