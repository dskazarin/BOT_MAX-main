package main

// cookies_test.go — TECH.06: юнит-тесты setPatientCookies/clearPatientCookies.
//
// Проверяет Set-Cookie: Name/Value/Path/MaxAge/HttpOnly/SameSite/Secure;
// currentEnv == nil -> без cookie; пустые access/refresh -> только непустой.

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// withCookieEnv — временно ставит currentEnv с CookieSecure.
func withCookieEnv(t *testing.T, secure bool) {
	t.Helper()
	prev := currentEnv
	t.Cleanup(func() { currentEnv = prev })
	currentEnv = &Env{Name: "dev", CookieSecure: secure, JWTSecret: "cookies-test-secret-32-bytes!!"}
}

func TestSetPatientCookies_NilEnv(t *testing.T) {
	prev := currentEnv
	t.Cleanup(func() { currentEnv = prev })
	currentEnv = nil

	rec := httptest.NewRecorder()
	setPatientCookies(rec, "acc", "ref")
	if len(rec.Result().Cookies()) != 0 {
		t.Errorf("currentEnv=nil: got %d cookies, want 0", len(rec.Result().Cookies()))
	}
}

func TestSetPatientCookies_Both(t *testing.T) {
	withCookieEnv(t, false)
	rec := httptest.NewRecorder()
	setPatientCookies(rec, "acc-token", "ref-token")

	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("got %d cookies, want 2", len(cookies))
	}
	var gotAccess, gotRefresh *http.Cookie
	for _, c := range cookies {
		switch c.Name {
		case cookieNamePatientAccess:
			gotAccess = c
		case cookieNamePatientRefresh:
			gotRefresh = c
		}
	}
	if gotAccess == nil || gotRefresh == nil {
		t.Fatalf("missing access/refresh cookie: %+v", cookies)
	}
	if gotAccess.Value != "acc-token" {
		t.Errorf("access value=%q, want acc-token", gotAccess.Value)
	}
	if gotAccess.Path != cookiePathPatientAccess {
		t.Errorf("access path=%q, want %q", gotAccess.Path, cookiePathPatientAccess)
	}
	if gotAccess.MaxAge != int(AccessTTL.Seconds()) {
		t.Errorf("access maxage=%d, want %d", gotAccess.MaxAge, int(AccessTTL.Seconds()))
	}
	if !gotAccess.HttpOnly {
		t.Errorf("access HttpOnly=false, want true")
	}
	if gotAccess.SameSite != http.SameSiteStrictMode {
		t.Errorf("access SameSite=%v, want Strict", gotAccess.SameSite)
	}
	if gotAccess.Secure {
		t.Errorf("access Secure=true, want false (CookieSecure=false)")
	}
	if gotRefresh.Value != "ref-token" {
		t.Errorf("refresh value=%q, want ref-token", gotRefresh.Value)
	}
	if gotRefresh.MaxAge != int(RefreshTTL.Seconds()) {
		t.Errorf("refresh maxage=%d, want %d", gotRefresh.MaxAge, int(RefreshTTL.Seconds()))
	}
}

func TestSetPatientCookies_Secure(t *testing.T) {
	withCookieEnv(t, true)
	rec := httptest.NewRecorder()
	setPatientCookies(rec, "acc", "ref")

	for _, c := range rec.Result().Cookies() {
		if !c.Secure {
			t.Errorf("cookie %q Secure=false, want true (CookieSecure=true)", c.Name)
		}
	}
}

func TestSetPatientCookies_OnlyAccess(t *testing.T) {
	withCookieEnv(t, false)
	rec := httptest.NewRecorder()
	setPatientCookies(rec, "acc-token", "")

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1 (только access)", len(cookies))
	}
	if cookies[0].Name != cookieNamePatientAccess {
		t.Errorf("cookie name=%q, want %q", cookies[0].Name, cookieNamePatientAccess)
	}
}

func TestClearPatientCookies(t *testing.T) {
	rec := httptest.NewRecorder()
	clearPatientCookies(rec)

	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("got %d cookies, want 2", len(cookies))
	}
	for _, c := range cookies {
		if c.MaxAge != -1 {
			t.Errorf("cookie %q MaxAge=%d, want -1", c.Name, c.MaxAge)
		}
		if c.Value != "" {
			t.Errorf("cookie %q Value=%q, want empty", c.Name, c.Value)
		}
		if !c.HttpOnly {
			t.Errorf("cookie %q HttpOnly=false, want true", c.Name)
		}
	}
}
