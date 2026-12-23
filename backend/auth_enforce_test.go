package main

// auth_enforce_test.go — TECH.07b: enforce-ветки authMiddleware/resolveDoctorID.
//
// Сброс/подмена authEnforceVal в тестах — легитимный приём: тесты в том же
// пакете main, что и auth.go, поэтому пакетные переменные доступны.
// setAuthEnforce ставит currentEnv.AuthEnforce, защёлкивает authEnforceOnce
// (пустой func, без перечитывания env) и выставляет authEnforceVal=enforce;
// t.Cleanup возвращает soft-mode (authEnforceVal=prevVal).
//
// Покрывает:
//   - authMiddleware enforce: без токена -> 401 "authorization required"
//   - authMiddleware enforce: невалидный токен -> 401 "invalid token"
//   - resolveDoctorID enforce: ctx нет -> ("", false)

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// setAuthEnforce — временно включает/выключает enforce.
func setAuthEnforce(t *testing.T, enforce bool) {
	t.Helper()
	prev := currentEnv
	prevVal := authEnforceVal
	t.Cleanup(func() {
		currentEnv = prev
		authEnforceVal = prevVal
	})
	currentEnv = &Env{
		Name:         "dev",
		IsProd:       false,
		JWTSecret:    "test-auth-enforce-jwt-secret-32b!!",
		AuthEnforce:  enforce,
		CookieSecure: false,
	}
	// Защёлкнуть Once (если ещё не) пустой функцией — без перечитывания env.
	authEnforceOnce.Do(func() {})
	authEnforceVal = enforce
}

func TestAuthMiddleware_Enforce_NoToken_401(t *testing.T) {
	setupAuthDB(t)
	setAuthEnforce(t, true)

	r := httptest.NewRequest(http.MethodGet, "/api/patients", nil)
	rec := httptest.NewRecorder()
	authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, r)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "authorization required") {
		t.Errorf("body missing 'authorization required': %s", rec.Body.String())
	}
}

func TestAuthMiddleware_Enforce_InvalidToken_401(t *testing.T) {
	setupAuthDB(t)
	setAuthEnforce(t, true)

	r := httptest.NewRequest(http.MethodGet, "/api/patients", nil)
	r.Header.Set("Authorization", "Bearer garbage")
	rec := httptest.NewRecorder()
	authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, r)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid token") {
		t.Errorf("body missing 'invalid token': %s", rec.Body.String())
	}
}

func TestResolveDoctorID_Enforce_NoCtx_False(t *testing.T) {
	setupAuthDB(t)
	setAuthEnforce(t, true)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	id, ok := resolveDoctorID(r)
	if ok || id != "" {
		t.Errorf("resolveDoctorID = (%q,%v), want (\"\",false) в enforce", id, ok)
	}
}
