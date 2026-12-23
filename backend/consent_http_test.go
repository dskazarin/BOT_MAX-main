package main

// consent_http_test.go — TECH.06: HTTP-тесты consent-слоя.
//
// Покрывает диспетчеры и list (не покрытые consent_test.go):
//   - handleConsents (GET -> list, прочие методы -> 405)
//   - handleConsentByID (роутинг: /request, /{id}/approve|deny|revoke, 404)
//   - roleOf (patient/doctor/anonymous)
//   - handleConsentsList (patient/doctor -> 200, anonymous -> 401)
//   - listConsentsForDoctor / listConsentsForPatient / queryConsents
//
// Стиль — прямой вызов хендлеров с ролью в контексте (как consent_test.go).
// setupConsentDB переиспользуется из consent_test.go (newTestDB + cleanup).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// reqConsentList — GET /api/consents с ролью в контексте.
func reqConsentList(role, id string) *http.Request {
	var ctx context.Context
	switch role {
	case "patient":
		ctx = withPatientID(context.Background(), id)
	case "doctor":
		ctx = withDoctorID(context.Background(), id, RoleDoctor)
	default:
		ctx = context.Background()
	}
	return httptest.NewRequest(http.MethodGet, "/api/consents", nil).WithContext(ctx)
}

// doConsent — вызов хендлера с готовым *http.Request.
func doConsent(t *testing.T, h http.HandlerFunc, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, r)
	return rec
}

// seedConsent — прямая вставка consent в БД (для list/query тестов).
func seedConsent(t *testing.T, id, patientID, doctorID, scope, status string) {
	t.Helper()
	// FK: consents.patient_id -> patients(id), consents.doctor_id -> doctors(id).
	if _, err := db.Exec(
		`INSERT OR IGNORE INTO patients (id, name, created) VALUES (?, 'Patient', datetime('now'))`,
		patientID,
	); err != nil {
		t.Fatalf("seed patient %s: %v", patientID, err)
	}
	if _, err := db.Exec(
		`INSERT OR IGNORE INTO doctors (id, clinic_id, email, password_hash, name, specialty, role, created, active)
		 VALUES (?, NULL, ?, 'x', 'Doc', 'lor', 'doctor', datetime('now'), 1)`,
		doctorID, doctorID+"@test.local",
	); err != nil {
		t.Fatalf("seed doctor %s: %v", doctorID, err)
	}
	if _, err := db.Exec(
		`INSERT INTO consents (id, patient_id, doctor_id, scope, status, requested_at)
		 VALUES (?, ?, ?, ?, ?, datetime('now'))`,
		id, patientID, doctorID, scope, status,
	); err != nil {
		t.Fatalf("insert consent %s: %v", id, err)
	}
}

// --- handleConsents (диспетчер /api/consents) ---

func TestHandleConsents_MethodNotAllowed(t *testing.T) {
	setupConsentDB(t)
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		r := httptest.NewRequest(m, "/api/consents", nil)
		rec := doConsent(t, handleConsents, r)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status=%d, want 405, body=%s", m, rec.Code, rec.Body.String())
		}
	}
}

func TestHandleConsents_GetDelegatesToList(t *testing.T) {
	setupConsentDB(t)
	// anonymous → handleConsentsList вернёт 401.
	r := httptest.NewRequest(http.MethodGet, "/api/consents", nil)
	rec := doConsent(t, handleConsents, r)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401 (delegated to list), body=%s", rec.Code, rec.Body.String())
	}
}

// --- handleConsentByID (диспетчер /api/consents/{id}/{action}) ---

func TestHandleConsentByID_EmptyID(t *testing.T) {
	setupConsentDB(t)
	r := httptest.NewRequest(http.MethodPost, "/api/consents/", nil)
	rec := doConsent(t, handleConsentByID, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleConsentByID_UnknownAction(t *testing.T) {
	setupConsentDB(t)
	r := httptest.NewRequest(http.MethodPost, "/api/consents/CONS-1/unknown", nil)
	rec := doConsent(t, handleConsentByID, r)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleConsentByID_ExtraSegments(t *testing.T) {
	setupConsentDB(t)
	r := httptest.NewRequest(http.MethodPost, "/api/consents/CONS-1/approve/extra", nil)
	rec := doConsent(t, handleConsentByID, r)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleConsentByID_IDWithoutAction(t *testing.T) {
	setupConsentDB(t)
	// /api/consents/{id} без action (len==1, id != request) → 404.
	r := httptest.NewRequest(http.MethodPost, "/api/consents/CONS-1", nil)
	rec := doConsent(t, handleConsentByID, r)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleConsentByID_RequestDelegates(t *testing.T) {
	setupConsentDB(t)
	// /api/consents/request → handleConsentRequest; без doctorID → 403.
	r := httptest.NewRequest(http.MethodPost, "/api/consents/request", nil)
	rec := doConsent(t, handleConsentByID, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 (delegated to request), body=%s", rec.Code, rec.Body.String())
	}
}

// --- roleOf ---

func TestRoleOf(t *testing.T) {
	cases := []struct {
		name string
		r    *http.Request
		want string
	}{
		{"patient", httptest.NewRequest("GET", "/", nil).WithContext(withPatientID(context.Background(), "PACC-1")), "patient"},
		{"doctor", httptest.NewRequest("GET", "/", nil).WithContext(withDoctorID(context.Background(), "DOC-1", RoleDoctor)), "doctor"},
		{"anonymous", httptest.NewRequest("GET", "/", nil), "anonymous"},
	}
	for _, c := range cases {
		if got := roleOf(c.r); got != c.want {
			t.Errorf("%s: roleOf=%q, want %q", c.name, got, c.want)
		}
	}
}

// --- handleConsentsList ---

func TestHandleConsentsList_Anonymous_401(t *testing.T) {
	setupConsentDB(t)
	r := reqConsentList("anonymous", "")
	rec := doConsent(t, handleConsentsList, r)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleConsentsList_Doctor_200(t *testing.T) {
	setupConsentDB(t)
	seedConsent(t, "CONS-D1", "PAT-1", "DOC-1", "vitals_read", "approved")

	r := reqConsentList("doctor", "DOC-1")
	rec := doConsent(t, handleConsentsList, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("json: %v, body=%s", err, rec.Body.String())
	}
	if len(list) != 1 {
		t.Errorf("len=%d, want 1, body=%s", len(list), rec.Body.String())
	}
}

func TestHandleConsentsList_Patient_200(t *testing.T) {
	setupConsentDB(t)
	// patient_accounts: PACC-1 -> PAT-1 (resolvePatientIDForSelf).
	seedPatientWithAccount(t, "PAT-1", "PACC-1")
	seedConsent(t, "CONS-P1", "PAT-1", "DOC-1", "vitals_read", "pending")

	r := reqConsentList("patient", "PACC-1")
	rec := doConsent(t, handleConsentsList, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("json: %v, body=%s", err, rec.Body.String())
	}
	if len(list) != 1 {
		t.Errorf("len=%d, want 1, body=%s", len(list), rec.Body.String())
	}
}

// --- listConsentsForDoctor / listConsentsForPatient / queryConsents ---

func TestListConsentsForDoctor(t *testing.T) {
	setupConsentDB(t)
	seedConsent(t, "CONS-LD1", "PAT-1", "DOC-1", "vitals_read", "approved")
	seedConsent(t, "CONS-LD2", "PAT-2", "DOC-1", "symptoms_read", "pending")
	seedConsent(t, "CONS-LD3", "PAT-3", "DOC-2", "vitals_read", "approved")

	list, err := listConsentsForDoctor(db, "DOC-1")
	if err != nil {
		t.Fatalf("listConsentsForDoctor: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("len=%d, want 2", len(list))
	}
}

func TestListConsentsForPatient(t *testing.T) {
	setupConsentDB(t)
	seedConsent(t, "CONS-LP1", "PAT-1", "DOC-1", "vitals_read", "approved")
	seedConsent(t, "CONS-LP2", "PAT-1", "DOC-2", "symptoms_read", "pending")
	seedConsent(t, "CONS-LP3", "PAT-2", "DOC-1", "vitals_read", "approved")

	list, err := listConsentsForPatient(db, "PAT-1")
	if err != nil {
		t.Fatalf("listConsentsForPatient: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("len=%d, want 2", len(list))
	}
}

func TestQueryConsents(t *testing.T) {
	setupConsentDB(t)
	seedConsent(t, "CONS-Q1", "PAT-1", "DOC-1", "vitals_read", "approved")

	// queryConsents — обёртка над db.Query(query, arg): query = полный SELECT
	// с одним ? (колонки в порядке rows.Scan).
	q := `SELECT id, patient_id, doctor_id, scope, status,
	             requested_at, approved_at, revoked_at, expires_at
	      FROM consents WHERE patient_id = ?`
	list, err := queryConsents(db, q, "PAT-1")
	if err != nil {
		t.Fatalf("queryConsents: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("len=%d, want 1", len(list))
	}
}
