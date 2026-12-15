package web

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cr4n5/HDU-KillCourse/config"
)

func TestEditorPrivacy(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatal("not loopback")
	}
	var c config.Config
	if err = json.Unmarshal([]byte(config.DefaultConfig), &c); err != nil {
		t.Fatal(err)
	}
	c.Course.Set("(2024-2025-1)-TEST-01", "1")
	c.CasLogin.Username = "student"
	c.CasLogin.Password = "dummy-cas"
	c.NewjwLogin.Password = "dummy-jw"
	c.SmtpEmail.Password = "dummy-smtp"
	c.Cookies.JSESSIONID = "dummy-cookie"
	c.Cookies.Route = "dummy-route"
	host := l.Addr().String()
	h := editor(host, "test", &c, make(chan struct{}))
	for _, tc := range []struct {
		method, path, auth, origin, host string
		status                           int
	}{
		{"GET", "/getConfig", "", "", host, 403},
		{"POST", "/saveConfig", "", "", host, 403},
		{"GET", "/getConfig", "Bearer test", "https://example.invalid", host, 403},
		{"GET", "/getConfig", "Bearer test", "", "example.invalid", 403},
		{"GET", "/getConfig", "Bearer test", "", host, 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		r.Header.Set("Authorization", tc.auth)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "dummy-") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
	v := publicConfig(&c)
	next, err := merge(&c, v)
	if err != nil || next.CasLogin != c.CasLogin || next.NewjwLogin != c.NewjwLogin || next.Cookies != c.Cookies || next.SmtpEmail != c.SmtpEmail {
		t.Fatal("blank values lost", err)
	}
	v.CasLogin.Username = "different"
	v.CasLogin.Password = "new-password"
	v.SmtpEmail.Host = "different.invalid"
	next, err = merge(&c, v)
	if err != nil || next.SmtpEmail.Password != "" || next.Cookies.JSESSIONID != "" {
		t.Fatal("secrets retained after identity change", err)
	}
}
