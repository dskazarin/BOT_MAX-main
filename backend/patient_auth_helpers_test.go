package main

// patient_auth_helpers_test.go — TECH.05b: юнит-тесты хелперов patient_auth.
//
// Переиспользует setupPatientAuthDB / withPatientAuthEnv / seedPatientAccount
// из patient_auth_http_test.go (изолированная newTestDB на тест).
// Тесты прямые (без HTTP): normalizeLogin, nowUTC, withPatientID/FromCtx,
// getPatientAccountByLogin/ByID, touchPatientLastLogin,
// savePatientRefreshJTI/isPatientRefreshRevoked/revokePatientRefreshJTI/
// revokeAllPatientRefresh.

import (
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNormalizeLogin(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"  PATIENT@LOCAL  ", "patient@local"},
		{"Patient@Local", "patient@local"},
		{"patient@local", "patient@local"},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := normalizeLogin(c.in); got != c.want {
			t.Errorf("normalizeLogin(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestNowUTC(t *testing.T) {
	s := nowUTC()
	if s == "" {
		t.Fatal("nowUTC пуст")
	}
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("nowUTC %q не парсится RFC3339: %v", s, err)
	}
	if parsed.Location() != time.UTC {
		t.Errorf("nowUTC location=%v, want UTC", parsed.Location())
	}
}

func TestWithPatientID_RoundTrip(t *testing.T) {
	ctx := withPatientID(context.Background(), "PACC-1")
	r := httptest.NewRequest("GET", "/api/patient/profile", nil).WithContext(ctx)
	if got := patientIDFromCtx(r); got != "PACC-1" {
		t.Errorf("patientIDFromCtx=%q, want PACC-1", got)
	}
}

func TestPatientIDFromCtx_Empty(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/patient/profile", nil)
	if got := patientIDFromCtx(r); got != "" {
		t.Errorf("patientIDFromCtx=%q, want empty", got)
	}
}

func TestGetPatientAccountByLogin(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H1", "PACC-H1", "helper@local", "passh", "active")

	acc, err := getPatientAccountByLogin(db, "helper@local")
	if err != nil {
		t.Fatalf("getPatientAccountByLogin: %v", err)
	}
	if acc == nil || acc.ID != "PACC-H1" {
		t.Errorf("acc=%+v, want ID=PACC-H1", acc)
	}
}

func TestGetPatientAccountByLogin_NotFound(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	_, err := getPatientAccountByLogin(db, "nobody@local")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("err=%v, want sql.ErrNoRows", err)
	}
}

func TestGetPatientAccountByID(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H2", "PACC-H2", "helper2@local", "passh2", "active")

	acc, err := getPatientAccountByID(db, "PACC-H2")
	if err != nil {
		t.Fatalf("getPatientAccountByID: %v", err)
	}
	if acc == nil || acc.ID != "PACC-H2" {
		t.Errorf("acc=%+v, want ID=PACC-H2", acc)
	}
}

func TestGetPatientAccountByID_NotFound(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	_, err := getPatientAccountByID(db, "PACC-NOPE")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("err=%v, want sql.ErrNoRows", err)
	}
}

func TestTouchPatientLastLogin(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H3", "PACC-H3", "helper3@local", "passh3", "active")

	// До вызова last_login NULL.
	var before sql.NullString
	if err := db.QueryRow(`SELECT last_login FROM patient_accounts WHERE id = 'PACC-H3'`).Scan(&before); err != nil {
		t.Fatalf("select last_login before: %v", err)
	}
	if before.Valid {
		t.Fatalf("last_login до вызова = %q, want NULL", before.String)
	}

	if err := touchPatientLastLogin(db, "PACC-H3"); err != nil {
		t.Fatalf("touchPatientLastLogin: %v", err)
	}

	var after sql.NullString
	if err := db.QueryRow(`SELECT last_login FROM patient_accounts WHERE id = 'PACC-H3'`).Scan(&after); err != nil {
		t.Fatalf("select last_login after: %v", err)
	}
	if !after.Valid || after.String == "" {
		t.Errorf("last_login после вызова = %v, want non-empty", after)
	}
}

func TestSavePatientRefreshJTI_ThenActive(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H4", "PACC-H4", "helper4@local", "passh4", "active")

	exp := time.Now().UTC().Add(time.Hour)
	if err := savePatientRefreshJTI(db, "jti-h4", "PACC-H4", exp); err != nil {
		t.Fatalf("savePatientRefreshJTI: %v", err)
	}

	revoked, err := isPatientRefreshRevoked(db, "jti-h4")
	if err != nil {
		t.Fatalf("isPatientRefreshRevoked: %v", err)
	}
	if revoked {
		t.Errorf("revoked=true, want false (свежий jti)")
	}
}

func TestIsPatientRefreshRevoked_UnknownJTI(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)

	// Неизвестный jti → true (защита от подделок; ErrNoRows → revoked).
	revoked, err := isPatientRefreshRevoked(db, "jti-unknown")
	if err != nil {
		t.Fatalf("isPatientRefreshRevoked: %v", err)
	}
	if !revoked {
		t.Errorf("revoked=false, want true (неизвестный jti)")
	}
}

func TestRevokePatientRefreshJTI(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H5", "PACC-H5", "helper5@local", "passh5", "active")

	exp := time.Now().UTC().Add(time.Hour)
	if err := savePatientRefreshJTI(db, "jti-h5", "PACC-H5", exp); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := revokePatientRefreshJTI(db, "jti-h5", ""); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	revoked, err := isPatientRefreshRevoked(db, "jti-h5")
	if err != nil {
		t.Fatalf("isRevoked: %v", err)
	}
	if !revoked {
		t.Errorf("revoked=false, want true после revoke")
	}

	// Идемпотентность: повторный revoke не ошибка.
	if err := revokePatientRefreshJTI(db, "jti-h5", "jti-new"); err != nil {
		t.Errorf("повторный revoke: %v", err)
	}
}

func TestRevokeAllPatientRefresh(t *testing.T) {
	setupPatientAuthDB(t)
	withPatientAuthEnv(t)
	seedPatientAccount(t, "PAT-H6", "PACC-H6", "helper6@local", "passh6", "active")

	exp := time.Now().UTC().Add(time.Hour)
	if err := savePatientRefreshJTI(db, "jti-h6-a", "PACC-H6", exp); err != nil {
		t.Fatalf("save a: %v", err)
	}
	if err := savePatientRefreshJTI(db, "jti-h6-b", "PACC-H6", exp); err != nil {
		t.Fatalf("save b: %v", err)
	}

	n, err := revokeAllPatientRefresh(db, "PACC-H6")
	if err != nil {
		t.Fatalf("revokeAllPatientRefresh: %v", err)
	}
	if n != 2 {
		t.Errorf("revoked=%d, want 2", n)
	}

	// Повторный вызов → 0 (все уже отозваны).
	n, err = revokeAllPatientRefresh(db, "PACC-H6")
	if err != nil {
		t.Fatalf("revokeAllPatientRefresh (2): %v", err)
	}
	if n != 0 {
		t.Errorf("повторный revoked=%d, want 0", n)
	}
}
