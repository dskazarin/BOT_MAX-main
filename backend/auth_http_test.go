package main

// auth_http_test.go — TECH.07a: HTTP-тесты auth-хендлеров + soft-mode
// ветки authMiddleware/resolveDoctorID.
//
// Покрывает непокрытые ветки (триаж 0-60%):
//   - handleChangePassword: 405/401/400 invalid json/400 пустые/400 too short
//   - handleAuthRefresh: 405/400 нет токена/401 invalid/401 replay/
//     401 doctor not found/401 doctor not active/200 success
//   - handlePasswordResetConfirm: 405/400 invalid json/400 пустые
//   - authMiddleware (soft-mode): whitelist, consent-dual, без токена,
//     невалидный токен, валидный токен
//   - resolveDoctorID: ctx есть -> (id,true); ctx нет + soft-mode -> (stub,true)
//
// Enforce-ветки (401 без/невалидный токен; resolveDoctorID enforce) —
// НЕ покрываемы: authEnforceOnce (sync.Once) защёлкнут на false из
// TestAuthMiddleware_PutsActorInCtx (setupImpersonationEnv). См. TECH.07b.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// setupAuthDB — изолированная :memory: БД на тест (подмена db).
func setupAuthDB(t *testing.T) {
	t.Helper()
	saved := db
	db = newTestDB(t)
	t.Cleanup(func() { db = saved })
}

// withAuthEnv — currentEnv с JWTSecret (soft-mode, AuthEnforce=false).
// Внимание: authEnforceOnce уже защёлкнут на false (см. шапку файла).
func withAuthEnv(t *testing.T) {
	t.Helper()
	prev := currentEnv
	t.Cleanup(func() { currentEnv = prev })
	currentEnv = &Env{
		Name:         "dev",
		IsProd:       false,
		JWTSecret:    "test-auth-jwt-secret-32-bytes-min!!",
		AuthEnforce:  false,
		CookieSecure: false,
	}
}

// doAuth — прямой вызов хендлера.
func doAuth(t *testing.T, h http.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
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

// --- handleChangePassword ---

func TestChangePassword_MethodNotAllowed(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handleChangePassword, http.MethodGet, "/api/auth/change-password", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangePassword_NoDoctorID_401(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	// Без withDoctorID в контексте.
	rec := doAuth(t, handleChangePassword, http.MethodPost, "/api/auth/change-password",
		`{"old_password":"old","new_password":"newpass123"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangePassword_InvalidJSON_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")
	ctx := withDoctorID(context.Background(), "DOC-1", RoleDoctor)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/change-password", strings.NewReader("{not-json")).WithContext(ctx)
	rec := httptest.NewRecorder()
	handleChangePassword(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangePassword_EmptyFields_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")
	ctx := withDoctorID(context.Background(), "DOC-1", RoleDoctor)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/change-password", strings.NewReader(`{}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	handleChangePassword(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "old_password and new_password required") {
		t.Errorf("body missing required: %s", rec.Body.String())
	}
}

func TestChangePassword_TooShort_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")
	ctx := withDoctorID(context.Background(), "DOC-1", RoleDoctor)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/change-password",
		strings.NewReader(`{"old_password":"old","new_password":"short"}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	handleChangePassword(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "password too short") {
		t.Errorf("body missing 'password too short': %s", rec.Body.String())
	}
}

// --- handleAuthRefresh ---

func TestAuthRefresh_MethodNotAllowed(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handleAuthRefresh, http.MethodGet, "/api/auth/refresh", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRefresh_NoToken_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "refreshToken required") {
		t.Errorf("body missing 'refreshToken required': %s", rec.Body.String())
	}
}

func TestAuthRefresh_InvalidToken_401(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh",
		`{"refreshToken":"garbage"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRefresh_Replay_401(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")

	refresh, jti, exp, err := IssueRefreshToken("DOC-1", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}
	if err := SaveRefreshJTI(db, jti, "DOC-1", exp); err != nil {
		t.Fatalf("SaveRefreshJTI: %v", err)
	}

	// Первый refresh — успешен (ротация).
	rec := doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh",
		`{"refreshToken":"`+refresh+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh1: status=%d, body=%s", rec.Code, rec.Body.String())
	}

	// Повторный refresh с тем же токеном — replay → 401.
	rec = doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh",
		`{"refreshToken":"`+refresh+`"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replay: status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

// TestAuthRefresh_DoctorNotFound_401 — НЕ покрываемо через HTTP:
// refresh_tokens.doctor_id -> doctors(id) FK не даёт сохранить JTI
// для несуществующего доктора (SaveRefreshJTI падает по FK).
// Ветка getDoctorByID -> sql.ErrNoRows в handleAuthRefresh остаётся
// непокрытой (мелкая; отмечено в TECH.07b-примечании).

func TestAuthRefresh_DoctorNotActive_401(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")
	if _, err := db.Exec(`UPDATE doctors SET active = 0 WHERE id = 'DOC-1'`); err != nil {
		t.Fatalf("deactivate DOC-1: %v", err)
	}

	refresh, jti, exp, err := IssueRefreshToken("DOC-1", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}
	if err := SaveRefreshJTI(db, jti, "DOC-1", exp); err != nil {
		t.Fatalf("SaveRefreshJTI: %v", err)
	}

	rec := doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh",
		`{"refreshToken":"`+refresh+`"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRefresh_Success_200(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")

	refresh, jti, exp, err := IssueRefreshToken("DOC-1", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueRefreshToken: %v", err)
	}
	if err := SaveRefreshJTI(db, jti, "DOC-1", exp); err != nil {
		t.Fatalf("SaveRefreshJTI: %v", err)
	}

	rec := doAuth(t, handleAuthRefresh, http.MethodPost, "/api/auth/refresh",
		`{"refreshToken":"`+refresh+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json: %v, body=%s", err, rec.Body.String())
	}
	if resp.AccessToken == "" || resp.RefreshToken == "" {
		t.Errorf("пустые токены: %+v", resp)
	}
	if resp.RefreshToken == refresh {
		t.Errorf("refresh не ротирован")
	}
}

// --- handlePasswordResetConfirm ---

func TestPasswordResetConfirm_MethodNotAllowed(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handlePasswordResetConfirm, http.MethodGet, "/api/auth/password-reset/confirm", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPasswordResetConfirm_InvalidJSON_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handlePasswordResetConfirm, http.MethodPost, "/api/auth/password-reset/confirm", "{not-json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
}

func TestPasswordResetConfirm_EmptyFields_400(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	rec := doAuth(t, handlePasswordResetConfirm, http.MethodPost, "/api/auth/password-reset/confirm", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "token and new_password required") {
		t.Errorf("body missing required: %s", rec.Body.String())
	}
}

// --- authMiddleware (soft-mode) ---

// doMiddleware — прогон через authMiddleware с заданным путём и опциями.
func doMiddleware(t *testing.T, path, bearer, patientCookie string) (int, string, string, Role) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	if patientCookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieNamePatientAccess, Value: patientCookie})
	}
	var gotDocID string
	var gotRole Role
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotDocID = doctorIDFromCtx(r)
		gotRole, _ = doctorRoleFromCtx(r)
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	authMiddleware(next).ServeHTTP(rec, r)
	return rec.Code, rec.Body.String(), gotDocID, gotRole
}

func TestAuthMiddleware_Whitelist_PassesWithoutToken(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	code, _, _, _ := doMiddleware(t, "/api/health", "", "")
	if code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (whitelist), body=%s", code, "")
	}
}

func TestAuthMiddleware_SoftMode_NoToken_Passes(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	// authEnforceOnce защёлкнут на false → soft-mode → без токена пропускает.
	code, body, gotDocID, _ := doMiddleware(t, "/api/patients", "", "")
	if code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (soft-mode), body=%s", code, body)
	}
	if gotDocID != "" {
		t.Errorf("doctorID=%q, want empty (без токена)", gotDocID)
	}
}

func TestAuthMiddleware_SoftMode_InvalidToken_Passes(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	code, body, gotDocID, _ := doMiddleware(t, "/api/patients", "garbage", "")
	if code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (soft-mode), body=%s", code, body)
	}
	if gotDocID != "" {
		t.Errorf("doctorID=%q, want empty (невалидный токен)", gotDocID)
	}
}

func TestAuthMiddleware_ValidToken_SetsCtx(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")

	tok, err := IssueAccessToken("DOC-1", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	code, body, gotDocID, gotRole := doMiddleware(t, "/api/patients", tok, "")
	if code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", code, body)
	}
	if gotDocID != "DOC-1" {
		t.Errorf("doctorID=%q, want DOC-1", gotDocID)
	}
	if gotRole != RoleDoctor {
		t.Errorf("role=%q, want doctor", gotRole)
	}
}

func TestAuthMiddleware_ConsentDual_PatientToken(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedPatientWithAccount(t, "PAT-1", "PACC-1")

	// Patient access-токен (RolePatient, sub=PACC-1) в cookie botmax_pat_access.
	ptok, err := IssueAccessToken("PACC-1", RolePatient)
	if err != nil {
		t.Fatalf("IssueAccessToken patient: %v", err)
	}
	var gotPatientID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPatientID = patientIDFromCtx(r)
		w.WriteHeader(http.StatusOK)
	})
	r := httptest.NewRequest(http.MethodGet, "/api/consents", nil)
	r.AddCookie(&http.Cookie{Name: cookieNamePatientAccess, Value: ptok})
	rec := httptest.NewRecorder()
	authMiddleware(next).ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if gotPatientID != "PACC-1" {
		t.Errorf("patientID=%q, want PACC-1", gotPatientID)
	}
}

func TestAuthMiddleware_ConsentDual_DoctorToken(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	seedDoctorForRefresh(t, db, "DOC-1")

	dtok, err := IssueAccessToken("DOC-1", RoleDoctor)
	if err != nil {
		t.Fatalf("IssueAccessToken doctor: %v", err)
	}
	code, body, gotDocID, _ := doMiddleware(t, "/api/consents", dtok, "")
	if code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", code, body)
	}
	if gotDocID != "DOC-1" {
		t.Errorf("doctorID=%q, want DOC-1", gotDocID)
	}
}

// --- resolveDoctorID (soft-mode) ---

func TestResolveDoctorID_FromCtx(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil).
		WithContext(withDoctorID(context.Background(), "DOC-1", RoleDoctor))
	id, ok := resolveDoctorID(r)
	if !ok || id != "DOC-1" {
		t.Errorf("resolveDoctorID = (%q,%v), want (DOC-1,true)", id, ok)
	}
}

func TestResolveDoctorID_SoftMode_Stub(t *testing.T) {
	setupAuthDB(t)
	withAuthEnv(t)
	// Без ctx + soft-mode (authEnforceOnce=false) → stubDoctorID, true.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	id, ok := resolveDoctorID(r)
	if !ok || id != stubDoctorID {
		t.Errorf("resolveDoctorID = (%q,%v), want (%s,true)", id, ok, stubDoctorID)
	}
}
