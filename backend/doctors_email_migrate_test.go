package main

import "testing"

func TestMigrateDoctorsEmailLower_Normalizes(t *testing.T) {
	db := newFileTestDB(t)
	if _, err := db.Exec(`INSERT INTO doctors (id, clinic_id, email, password_hash, name, specialty, role, created, active)
		VALUES ('D1', NULL, 'D1@Test.Local', 'x', 'D1', 'lor', 'doctor', datetime('now'), 1)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := migrateDoctorsEmailLower(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM doctors WHERE id='D1'`).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "d1@test.local" {
		t.Fatalf("email = %q, want d1@test.local", email)
	}
}

func TestMigrateDoctorsEmailLower_Idempotent(t *testing.T) {
	db := newFileTestDB(t)
	if _, err := db.Exec(`INSERT INTO doctors (id, clinic_id, email, password_hash, name, specialty, role, created, active)
		VALUES ('D1', NULL, 'd1@test.local', 'x', 'D1', 'lor', 'doctor', datetime('now'), 1)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := migrateDoctorsEmailLower(db); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := migrateDoctorsEmailLower(db); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM doctors WHERE email='d1@test.local'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}
}

func TestMigrateDoctorsEmailLower_DuplicatesBlocked(t *testing.T) {
	db := newFileTestDB(t)
	if _, err := db.Exec(`INSERT INTO doctors (id, clinic_id, email, password_hash, name, specialty, role, created, active)
		VALUES ('D1', NULL, 'A@x.local', 'x', 'D1', 'lor', 'doctor', datetime('now'), 1),
		       ('D2', NULL, 'a@x.local', 'x', 'D2', 'lor', 'doctor', datetime('now'), 1)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	err := migrateDoctorsEmailLower(db)
	if err == nil {
		t.Fatal("expected error on duplicates, got nil")
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM doctors WHERE id='D1'`).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "A@x.local" {
		t.Fatalf("D1 email changed to %q, want A@x.local (data must be untouched)", email)
	}
}
