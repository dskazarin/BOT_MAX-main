package main

// encounters_crud_write_http_test.go — TECH.04b: HTTP-тесты
// handleEncounterCreate / handleEncounterUpdate /
// handleEncounterFinish / handleEncounterDelete (+ audit).
//
// Переиспользует хелперы из encounters_http_test.go и
// encounters_crud_http_test.go (encHTTPSetup, encSeedPatient,
// encHTTPGet, encHTTPDo, encSeedEncounter, encSeedForeignDoctor,
// encCleanupEncounter, e2eLogin, e2eDo).

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// encAuditCount — число записей audit_log по action и entity_id.
func encAuditCount(t *testing.T, action, entityID string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM audit_log WHERE action = ? AND entity_id = ?`,
		action, entityID,
	).Scan(&n); err != nil {
		t.Fatalf("audit count(%s,%s): %v", action, entityID, err)
	}
	return n
}

// --- handleEncounterCreate ---

func TestEncounterCreate_InvalidJSON(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access, "{not-json")
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterCreate_PatientIDRequired(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access, `{}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
	if !strings.Contains(body, "patient_id required") {
		t.Errorf("body missing 'patient_id required': %s", body)
	}
}

func TestEncounterCreate_PatientNotFound(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access,
		`{"patient_id":"P-NOPE-WRITE"}`)
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterCreate_BadKind(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-CREATE-BADKIND", "DOC-001", "")
	t.Cleanup(func() { db.Exec(`DELETE FROM patients WHERE id = ?`, "P-CREATE-BADKIND") })

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access,
		`{"patient_id":"P-CREATE-BADKIND","kind":"xyz"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterCreate_DoctorForcedOwn(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-CREATE-DOCFORCE", "DOC-001", "")
	t.Cleanup(func() { db.Exec(`DELETE FROM patients WHERE id = ?`, "P-CREATE-DOCFORCE") })

	// Doctor шлёт чужой doctor_id — хендлер принудительно ставит свой.
	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access,
		`{"patient_id":"P-CREATE-DOCFORCE","doctor_id":"DOC-OTHER","kind":"consultation"}`)
	if status != http.StatusCreated {
		t.Fatalf("status=%d, want 201, body=%s", status, body)
	}
	var out struct {
		ID       string `json:"id"`
		DoctorID string `json:"doctor_id"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM encounters WHERE id = ?`, out.ID) })
	if out.DoctorID != "DOC-001" {
		t.Errorf("doctor_id=%q, want DOC-001 (forced own)", out.DoctorID)
	}
}

func TestEncounterCreate_AdminSetsDoctor(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-CREATE-ADMINSET", "DOC-001", "CL-1")
	t.Cleanup(func() { db.Exec(`DELETE FROM patients WHERE id = ?`, "P-CREATE-ADMINSET") })

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access,
		`{"patient_id":"P-CREATE-ADMINSET","doctor_id":"DOC-OTHER","kind":"consultation"}`)
	if status != http.StatusCreated {
		t.Fatalf("status=%d, want 201, body=%s", status, body)
	}
	var out struct {
		ID       string `json:"id"`
		DoctorID string `json:"doctor_id"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM encounters WHERE id = ?`, out.ID) })
	if out.DoctorID != "DOC-OTHER" {
		t.Errorf("doctor_id=%q, want DOC-OTHER (admin sets)", out.DoctorID)
	}
}

func TestEncounterCreate_Success(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-CREATE-OK", "DOC-001", "")
	t.Cleanup(func() { db.Exec(`DELETE FROM patients WHERE id = ?`, "P-CREATE-OK") })

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters", access,
		`{"patient_id":"P-CREATE-OK","kind":"consultation","title":"created"}`)
	if status != http.StatusCreated {
		t.Fatalf("status=%d, want 201, body=%s", status, body)
	}
	var out struct {
		ID        string `json:"id"`
		PatientID string `json:"patient_id"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM encounters WHERE id = ?`, out.ID) })
	if out.ID == "" {
		t.Errorf("id пуст, body=%s", body)
	}
	if out.PatientID != "P-CREATE-OK" {
		t.Errorf("patient_id=%q, want P-CREATE-OK", out.PatientID)
	}
	if out.Status != "draft" {
		t.Errorf("status=%q, want draft", out.Status)
	}
	if n := encAuditCount(t, "encounter.created", out.ID); n != 1 {
		t.Errorf("audit encounter.created = %d, want 1", n)
	}
}

// --- handleEncounterUpdate ---

func TestEncounterUpdate_InvalidJSON(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-UPD-BADJSON", "DOC-001", "")
	encID := encSeedEncounter(t, "P-UPD-BADJSON", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-UPD-BADJSON")

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access, "{not-json")
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

func TestEncounterUpdate_FinishedForbidden(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-UPD-FIN", "DOC-001", "")
	encID := encSeedEncounter(t, "P-UPD-FIN", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-UPD-FIN")
	if err := finishEncounter(db, encID); err != nil {
		t.Fatalf("finishEncounter: %v", err)
	}

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access,
		`{"title":"new"}`)
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 (finished), body=%s", status, body)
	}
	if !strings.Contains(body, "finished") {
		t.Errorf("body missing 'finished': %s", body)
	}
}

func TestEncounterUpdate_InvalidStatus_400(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-UPD-BADSTATUS", "DOC-001", "")
	encID := encSeedEncounter(t, "P-UPD-BADSTATUS", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-UPD-BADSTATUS")

	status, body := encHTTPDo(t, srv, http.MethodPatch, "/api/encounters/"+encID, access,
		`{"status":"bogus"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400, body=%s", status, body)
	}
}

// --- handleEncounterFinish ---

func TestEncounterFinish_NotFound(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/ENC-NOPE/finish", access, "")
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterFinish_AdminForbidden(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedPatient(t, "P-FIN-ADMIN", "DOC-001", "CL-1")
	encID := encSeedEncounter(t, "P-FIN-ADMIN", "DOC-001", "CL-1")
	encCleanupEncounter(t, encID, "P-FIN-ADMIN")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/"+encID+"/finish", access, "")
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterFinish_DoctorForeign_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-FIN-FOREIGN", "DOC-OTHER", "")
	encID := encSeedEncounter(t, "P-FIN-FOREIGN", "DOC-OTHER", "")
	encCleanupEncounter(t, encID, "P-FIN-FOREIGN")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/"+encID+"/finish", access, "")
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterFinish_AlreadyFinished_400(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-FIN-TWICE", "DOC-001", "")
	encID := encSeedEncounter(t, "P-FIN-TWICE", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-FIN-TWICE")
	if err := finishEncounter(db, encID); err != nil {
		t.Fatalf("finishEncounter: %v", err)
	}

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/"+encID+"/finish", access, "")
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400 (already finished), body=%s", status, body)
	}
	if !strings.Contains(body, "already finished") {
		t.Errorf("body missing 'already finished': %s", body)
	}
}

func TestEncounterFinish_Success(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-FIN-OK", "DOC-001", "")
	encID := encSeedEncounter(t, "P-FIN-OK", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-FIN-OK")

	status, body := encHTTPDo(t, srv, http.MethodPost, "/api/encounters/"+encID+"/finish", access, "")
	if status != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", status, body)
	}
	var out struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("json: %v, body=%s", err, body)
	}
	if out.Status != "finished" {
		t.Errorf("status=%q, want finished", out.Status)
	}
	if n := encAuditCount(t, "encounter.finished", encID); n != 1 {
		t.Errorf("audit encounter.finished = %d, want 1", n)
	}
}

// --- handleEncounterDelete ---

func TestEncounterDelete_NotFound(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	status, body := encHTTPDo(t, srv, http.MethodDelete, "/api/encounters/ENC-NOPE", access, "")
	if status != http.StatusNotFound {
		t.Fatalf("status=%d, want 404, body=%s", status, body)
	}
}

func TestEncounterDelete_AdminForbidden(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "admin@botmax.local", "admin")

	encSeedPatient(t, "P-DEL-ADMIN", "DOC-001", "CL-1")
	encID := encSeedEncounter(t, "P-DEL-ADMIN", "DOC-001", "CL-1")
	encCleanupEncounter(t, encID, "P-DEL-ADMIN")

	status, body := encHTTPDo(t, srv, http.MethodDelete, "/api/encounters/"+encID, access, "")
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterDelete_DoctorForeign_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedForeignDoctor(t)
	encSeedPatient(t, "P-DEL-FOREIGN", "DOC-OTHER", "")
	encID := encSeedEncounter(t, "P-DEL-FOREIGN", "DOC-OTHER", "")
	encCleanupEncounter(t, encID, "P-DEL-FOREIGN")

	status, body := encHTTPDo(t, srv, http.MethodDelete, "/api/encounters/"+encID, access, "")
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403, body=%s", status, body)
	}
}

func TestEncounterDelete_NotDraft_403(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-DEL-FIN", "DOC-001", "")
	encID := encSeedEncounter(t, "P-DEL-FIN", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-DEL-FIN")
	if err := finishEncounter(db, encID); err != nil {
		t.Fatalf("finishEncounter: %v", err)
	}

	status, body := encHTTPDo(t, srv, http.MethodDelete, "/api/encounters/"+encID, access, "")
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 (not draft), body=%s", status, body)
	}
	if !strings.Contains(body, "draft") {
		t.Errorf("body missing 'draft': %s", body)
	}
}

func TestEncounterDelete_Success(t *testing.T) {
	srv := encHTTPSetup(t)
	access, _, _ := e2eLogin(t, srv, "doctor@local", "doctor@local")

	encSeedPatient(t, "P-DEL-OK", "DOC-001", "")
	encID := encSeedEncounter(t, "P-DEL-OK", "DOC-001", "")
	encCleanupEncounter(t, encID, "P-DEL-OK")

	status, body := encHTTPDo(t, srv, http.MethodDelete, "/api/encounters/"+encID, access, "")
	if status != http.StatusNoContent {
		t.Fatalf("status=%d, want 204, body=%s", status, body)
	}
	if n := encAuditCount(t, "encounter.deleted", encID); n != 1 {
		t.Errorf("audit encounter.deleted = %d, want 1", n)
	}
}
