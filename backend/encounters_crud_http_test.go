package main

// encounters_crud_http_test.go — TECH.04a: HTTP-тесты
// handleEncounterByID (роутинг), handleEncounterPrefill,
// canReadEncounter/canMutateEncounter (через Get/Update), handleEncounterGet.
//
// Переиспользует encHTTPSetup/encSeedPatient/encHTTPGet/e2eLogin/e2eDo
// из encounters_http_test.go и e2e_test.go.
//
// ВАЖНО: БД общая (:memory:, e2eOnce). Каждый тест, создающий данные,
// убирает за собой через t.Cleanup (encCleanupEncounter), чтобы не влиять
// на существующие тесты (напр. TestEncountersHTTP_AdminOwnClinic).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// encHTTPDo — метод + путь + тело + cookie → (status, body).
func encHTTPDo(t *testing.T, srv *httptest.Server, method, path, access, body string) (int, string) {
	t.Helper()
	status, _, respBody := e2eDo(t, srv, e2eReq{
		method: method, url: path, body: body, cookie: access,
	})
	return status, respBody
}

// encSeedEncounter — создаёт encounter через createEncounter и возвращает его id.
func encSeedEncounter(t *testing.T, patientID, doctorID, clinicID string) string {
	t.Helper()
	enc, err := createEncounter(db, CreateEncounterInput{
		PatientID: patientID,
		DoctorID:  doctorID,
		ClinicID:  clinicID,
		Kind:      "consultation",
		Title:     "seed",
	})
	if err != nil {
		t.Fatalf("createEncounter(%s,%s,%s): %v", patientID, doctorID, clinicID, err)
	}
	return enc.ID
}

// encSeedForeignDoctor — заводит врача DOC-OTHER (для FK patients.doctor_id / encounters.doctor_id).
func encSeedForeignDoctor(t *testing.T) {
	t.Helper()
	hash, err := HashPassword("doc-other")
	if err != nil {
		t.Fatalf("hash DOC-OTHER: %v", err)
	}
	_, err = db.Exec(
		`INSERT OR IGNORE INTO doctors (id, clinic_id, email, password_hash, name, specialty, role, created, active)
		 VALUES ('DOC-OTHER', NULL, 'doc-other@local', ?, 'Other Doctor', 'lor', 'doctor', datetime('now'), 1)`,
		hash,
	)
	if err != nil {
		t.Fatalf("insert DOC-OTHER: %v", err)
	}
}

// encCleanupEncounter — удаляет encounter и пациента по завершении теста
// (общая :memory: БД; иначе ломаем TestEncountersHTTP_AdminOwnClinic и др.).
func encCleanupEncounter(t *testing.T, encID, patientID string) {
	t.Helper()
	t.Cleanup(func() {
		if encID != "" {
			db.Exec(`DELETE FROM encounters WHERE id = ?`, encID)
		}
		if patientID != "" {
			db.Exec(`DELETE FROM patients WHERE id = ?`, patientID)
		}
	})
}

// --- handleEncounterByID: роутинг ---

func TestEncounterByID_EmptyID(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPGet(t, srv, "/api/encounters/", access)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterByID_ExtraSegments(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPGet(t, srv, "/api/encounters/ENC-NOPE/foo/bar", access)
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterByID_FinishMethodNotAllowed(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPGet(t, srv, "/api/encounters/ENC-NOPE/finish", access)
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", status, body)
	}
}

func TestEncounterByID_UnknownMethod(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/ENC-NOPE", access, "")
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", status, body)
	}
}

// --- handleEncounterPrefill ---

func TestEncounterPrefill_MethodNotAllowed(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPGet(t, srv, "/api/encounters/prefill", access)
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405, body=%s", status, body)
	}
}

func TestEncounterPrefill_InvalidJSON(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/prefill", access, "{not-json")
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterPrefill_PatientIDRequired(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/prefill", access, `{}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterPrefill_PatientNotFound(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/prefill", access,
		`{"patient_id":"P-NOPE-PREFILL"}`)
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterPrefill_FoundFalse(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-PREFILL-NONE", "DOC-001", "")
	t.Cleanup(func() { db.Exec(`DELETE FROM patients WHERE id = ?`, "P-PREFILL-NONE") })

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/prefill", access,
		`{"patient_id":"P-PREFILL-NONE"}`)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
	var out struct {
		Found bool `json:"found"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	if out.Found {
		t.Errorf("found=true, want false, body=%s", body)
	}
}

func TestEncounterPrefill_FoundTrue(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-PREFILL-ONE", "DOC-001", "")
	encID := encSeedEncounter(t, "P-PREFILL-ONE", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-PREFILL-ONE")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/prefill", access,
		`{"patient_id":"P-PREFILL-ONE"}`)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
	var out struct {
		Found       bool   `json:"found"`
		EncounterID string `json:"encounter_id"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	if !out.Found {
		t.Errorf("found=false, want true, body=%s", body)
	}
	if out.EncounterID != encID {
		t.Errorf("encounter_id=%q, want %q", out.EncounterID, encID)
	}
}

// --- handleEncounterGet: 404 / 403 / 200 + RBAC ---

func TestEncounterGet_NotFound(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPGet(t, srv, "/api/encounters/ENC-NOPE", access)
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterGet_DoctorOwn_200(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-GET-OWN", "DOC-001", "")
	encID := encSeedEncounter(t, "P-GET-OWN", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-GET-OWN")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, access)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
	if !strings.Contains(body, encID) {
		t.Errorf("body missing encID %q: %s", encID, body)
	}
}

func TestEncounterGet_DoctorForeign_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-GET-FOREIGN", "DOC-OTHER", "")
	encID := encSeedEncounter(t, "P-GET-FOREIGN", "DOC-OTHER", "")
	encCleanupEncounter(t, encID, "P-GET-FOREIGN")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, access)
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterGet_DoctorForeignSamePatient_200(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-GET-SHARED", "DOC-OTHER", "")
	ownID := encSeedEncounter(t, "P-GET-SHARED", "DOC-001", "")
	foreignID := encSeedEncounter(t, "P-GET-SHARED", "DOC-OTHER", "")
	encCleanupEncounter(t, ownID, "")
	encCleanupEncounter(t, foreignID, "P-GET-SHARED")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+foreignID, access)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
}

func TestEncounterGet_AdminOwnClinic_200(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedPatient(t, "P-GET-ADMIN-OWN", "DOC-001", "CL-1")
	encID := encSeedEncounter(t, "P-GET-ADMIN-OWN", "DOC-001", "CL-1")
	encCleanupEncounter(t, encID, "P-GET-ADMIN-OWN")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, access)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
}

func TestEncounterGet_AdminForeignClinic_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedPatient(t, "P-GET-ADMIN-FOREIGN", "DOC-001", "CL-2")
	encID := encSeedEncounter(t, "P-GET-ADMIN-FOREIGN", "DOC-001", "CL-2")
	encCleanupEncounter(t, encID, "P-GET-ADMIN-FOREIGN")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, access)
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterGet_Superadmin_200(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "superadmin@botmax.local", "superadmin")

	encSeedPatient(t, "P-GET-SUPER", "DOC-001", "CL-2")
	encID := encSeedEncounter(t, "P-GET-SUPER", "DOC-001", "CL-2")
	encCleanupEncounter(t, encID, "P-GET-SUPER")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, access)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
}

func TestEncounterGet_NoAuth_401(t *testing.T) {
	srv := encHTTPSetup(t)
	encSeedPatient(t, "P-GET-NOAUTH", "DOC-001", "")
	encID := encSeedEncounter(t, "P-GET-NOAUTH", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-GET-NOAUTH")

	status, body := encHTTPGet(t, srv, "/api/encounters/"+encID, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401, body=%s", status, body)
	}
}

// --- canMutateEncounter (через PATCH) ---

func TestEncounterUpdate_AdminForbidden_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedPatient(t, "P-UPD-ADMIN", "DOC-001", "CL-1")
	encID := encSeedEncounter(t, "P-UPD-ADMIN", "DOC-001", "CL-1")
	encCleanupEncounter(t, encID, "P-UPD-ADMIN")

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access,
		`{"title":"new"}`)
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 (admin cannot mutate), body=%s", status, body)
	}
}

func TestEncounterUpdate_DoctorForeign_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-UPD-FOREIGN", "DOC-OTHER", "")
	encID := encSeedEncounter(t, "P-UPD-FOREIGN", "DOC-OTHER", "")
	encCleanupEncounter(t, encID, "P-UPD-FOREIGN")

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access,
		`{"title":"new"}`)
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterUpdate_DoctorOwn_200(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-UPD-OWN", "DOC-001", "")
	encID := encSeedEncounter(t, "P-UPD-OWN", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-UPD-OWN")

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access,
		`{"title":"updated title"}`)
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
	if !strings.Contains(body, "updated title") {
		t.Errorf("body missing updated title: %s", body)
	}
}
