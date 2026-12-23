package main

// patient_auth_http_test.go — TECH.05a: HTTP-тесты patient_auth —
// handlePatientLogin, handlePatientRefresh, handlePatientLogout,
// handlePatientDevHash, patientAuthMiddleware, patientAuthWhitelist,
// extractPatientAccessToken.
//
// Подход: прямой вызов хендлеров через httptest.NewRecorder (как в
// patient_profile_auth_test.go / patient_vitals_test.go), т.к. e2eSetup
// не регистрирует registerPatientAuthRoutes и не сидит пациента.
// БД — изолированная newTestDB на тест (подмена пакетной db + cleanup).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// setupPatientAuthDB — изолированная :memory: БД на тест (подмена db).
func setupPatientAuthDB(t *testing.T) {
	t.Helper()
	saved := db
	db = newTestDB(t)
	t.Cleanup(func() { db = saved })
}

// withPatientAuthEnv — временно ставит currentEnv с JWTSecret (для токенов).
func withPatientAuthEnv(t *testing.T) {
	t.Helper()
	prev := currentEnv
	t.Cleanup(func() { currentEnv = prev })
	currentEnv = &Env{Name: "dev", JWTSecret: "test-patient-auth-jwt-secret-32b!!"}
}

// seedPatientAccount — patients + patient_accounts с bcrypt-хэшем (для логина).
func seedPatientAccount(t *testing.T, patientID, accountID, login, password, status string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO patients (id, name, created) VALUES (?, ?, datetime('now'))`,
		patientID, "Test Patient",
	); err != nil {
		t.Fatalf("insert patient %s: %v", patientID, err)
	}
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO patient_accounts (id, patient_id, login, password_hash, status, created, updated)
		 VALUES (?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		accountID, patientID, login, hash, status,
	); err != nil {
		t.Fatalf("insert patient_account %s: %v", accountID, err)
	}
}

// doPatientAuth — прямой вызов хендлера с методом/путём/телом.
func doPatientAuth(t *testing.T, h http.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	h(rec, r)
	return rec
}

// --- handlePatientLogin ---

func TestPatientLogin_MethodNotAllowed(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientLogin, http.MethodGet, "/api/patient-auth/login", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogin_InvalidJSON(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login", "{not-json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogin_EmptyFields(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "login and password required") {
		t.Errorf("body missing 'login and password required': %s", rec.Body.String())
	}
}

func TestPatientLogin_InvalidCreds(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-L1", "PACC-L1", "patient1@local", "pass1", "active")

	// Неверный пароль.
	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patient1@local","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	// Несуществующий login.
	rec = doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"nobody@local","password":"pass1"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no such login: status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogin_NormalizeLogin(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-N1", "PACC-N1", "patientn@local", "passn", "active")

	// Логин с пробелами и верхним регистром → normalizeLogin → success.
	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"  PATIENTN@LOCAL  ","password":"passn"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogin_NotActive(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-B1", "PACC-B1", "blocked@local", "passb", "blocked")

	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"blocked@local","password":"passb"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogin_Success(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-S1", "PACC-S1", "patients@local", "passs", "active")

	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patients@local","password":"passs"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		Patient      struct {
			ID    string `json:"id"`
			Login string `json:"login"`
		} `json:"patient"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json: %v, body=%s", err, rec.Body.String())
	}
	if resp.AccessToken == "" || resp.RefreshToken == "" {
		t.Errorf("пустые токены: %+v", resp)
	}
	if resp.Patient.ID != "PACC-S1" {
		t.Errorf("patient.id=%q, want PACC-S1", resp.Patient.ID)
	}
	if resp.Patient.Login != "patients@local" {
		t.Errorf("patient.login=%q, want patients@local", resp.Patient.Login)
	}

	// Cookies botmax_pat_access / botmax_pat_refresh в Set-Cookie.
	var hasAccess, hasRefresh bool
	for _, c := range rec.Result().Cookies() {
		switch c.Name {
		case cookieNamePatientAccess:
			hasAccess = true
		case cookieNamePatientRefresh:
			hasRefresh = true
		}
	}
	if !hasAccess || !hasRefresh {
		t.Errorf("Set-Cookie: access=%v refresh=%v, want both", hasAccess, hasRefresh)
	}
}

// --- handlePatientRefresh ---

func TestPatientRefresh_MethodNotAllowed(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientRefresh, http.MethodGet, "/api/patient-auth/refresh", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientRefresh_NoToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh", `{}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientRefresh_InvalidToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh",
		`{"refreshToken":"garbage"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientRefresh_Replay(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-R1", "PACC-R1", "patientr@local", "passr", "active")

	// Логин → получаем refresh1.
	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patientr@local","password":"passr"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: status=%d, body=%s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)

	// Refresh1 → rotation (refresh2), refresh1 отозван.
	rec = doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh",
		`{"refreshToken":"`+loginResp.RefreshToken+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh1: status=%d, body=%s", rec.Code, rec.Body.String())
	}

	// Повторный refresh1 → replay → 401.
	rec = doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh",
		`{"refreshToken":"`+loginResp.RefreshToken+`"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replay: status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientRefresh_Success(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-R2", "PACC-R2", "patientr2@local", "passr2", "active")

	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patientr2@local","password":"passr2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: status=%d, body=%s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)

	rec = doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh",
		`{"refreshToken":"`+loginResp.RefreshToken+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: status=%d, body=%s", rec.Code, rec.Body.String())
	}
	var refreshResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refreshResp); err != nil {
		t.Fatalf("json: %v", err)
	}
	if refreshResp.RefreshToken == "" || refreshResp.RefreshToken == loginResp.RefreshToken {
		t.Errorf("refresh не ротирован: old=%q new=%q", loginResp.RefreshToken, refreshResp.RefreshToken)
	}
}

// --- handlePatientLogout ---

func TestPatientLogout_MethodNotAllowed(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientLogout, http.MethodGet, "/api/patient-auth/logout", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientLogout_NoToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientLogout, http.MethodPost, "/api/patient-auth/logout", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Errorf("body missing ok:true: %s", rec.Body.String())
	}
}

func TestPatientLogout_WithToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-LO1", "PACC-LO1", "patientlo@local", "passlo", "active")

	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patientlo@local","password":"passlo"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: status=%d, body=%s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)

	rec = doPatientAuth(t, handlePatientLogout, http.MethodPost, "/api/patient-auth/logout",
		`{"refreshToken":"`+loginResp.RefreshToken+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: status=%d, body=%s", rec.Code, rec.Body.String())
	}

	// После logout refresh отозван → refresh даёт 401.
	rec = doPatientAuth(t, handlePatientRefresh, http.MethodPost, "/api/patient-auth/refresh",
		`{"refreshToken":"`+loginResp.RefreshToken+`"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

// --- handlePatientDevHash ---

func TestPatientDevHash_Dev(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientDevHash, http.MethodPost, "/api/patient-auth/dev-hash",
		`{"password":"secret"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if !strings.HasPrefix(out.Hash, "$2") {
		t.Errorf("hash=%q, want bcrypt ($2...)", out.Hash)
	}
}

func TestPatientDevHash_ProdNotFound(t *testing.T) {
	setupPatientAuthDB(t)
	prev := currentEnv
	t.Cleanup(func() { currentEnv = prev })
	currentEnv = &Env{Name: "prod", IsProd: true, JWTSecret: "prod-secret-32-bytes-min-abcdefgh"}

	rec := doPatientAuth(t, handlePatientDevHash, http.MethodPost, "/api/patient-auth/dev-hash",
		`{"password":"secret"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404 (prod), body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientDevHash_MethodNotAllowed(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientDevHash, http.MethodGet, "/api/patient-auth/dev-hash", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientDevHash_EmptyPassword(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientAuth(t, handlePatientDevHash, http.MethodPost, "/api/patient-auth/dev-hash",
		`{"password":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
}

// --- patientAuthMiddleware ---

func doPatientMiddleware(t *testing.T, cookieValue string, next http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/patient/profile", nil)
	if cookieValue != "" {
		r.AddCookie(&http.Cookie{Name: cookieNamePatientAccess, Value: cookieValue})
	}
	rec := httptest.NewRecorder()
	patientAuthMiddleware(next).ServeHTTP(rec, r)
	return rec
}

func TestPatientAuthMiddleware_NoToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientMiddleware(t, "", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "authorization required") {
		t.Errorf("body missing 'authorization required': %s", rec.Body.String())
	}
}

func TestPatientAuthMiddleware_InvalidToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	rec := doPatientMiddleware(t, "garbage", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid token") {
		t.Errorf("body missing 'invalid token': %s", rec.Body.String())
	}
}

func TestPatientAuthMiddleware_WrongRole(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	// Doctor access-токен в patient-cookie → 401 (роль не patient).
	docToken, err := IssueAccessToken("DOC-001", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueAccessToken doctor: %v", err)
	}
	rec := doPatientMiddleware(t, docToken, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPatientAuthMiddleware_ValidToken(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-MW2", "PACC-MW2", "patientmw@local", "passmw", "active")

	rec := doPatientAuth(t, handlePatientLogin, http.MethodPost, "/api/patient-auth/login",
		`{"login":"patientmw@local","password":"passmw"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: status=%d, body=%s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		AccessToken string `json:"accessToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)

	var gotPatientID string
	rec = doPatientMiddleware(t, loginResp.AccessToken, func(w http.ResponseWriter, r *http.Request) {
		gotPatientID = patientIDFromCtx(r)
		w.WriteHeader(http.StatusOK)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if gotPatientID != "PACC-MW2" {
		t.Errorf("patientIDFromCtx=%q, want PACC-MW2", gotPatientID)
	}
}

// --- patientAuthWhitelist / extractPatientAccessToken ---

func TestPatientAuthWhitelist(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/api/patient-auth/login", true},
		{"/api/patient-auth/refresh", true},
		{"/api/patient-auth/logout", true},
		{"/api/patient/profile", false},
		{"/api/patient/vitals", false},
		{"/api/patient-auth/dev-hash", false}, // не в whitelist (dev-hash — отдельный)
	}
	for _, c := range cases {
		if got := patientAuthWhitelist(c.path); got != c.want {
			t.Errorf("patientAuthWhitelist(%q)=%v, want %v", c.path, got, c.want)
		}
	}
}

func TestExtractPatientAccessToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/patient/profile", nil)
	if got := extractPatientAccessToken(r); got != "" {
		t.Errorf("no cookie: got %q, want empty", got)
	}
	r.AddCookie(&http.Cookie{Name: cookieNamePatientAccess, Value: "tok-123"})
	if got := extractPatientAccessToken(r); got != "tok-123" {
		t.Errorf("with cookie: got %q, want tok-123", got)
	}
}
