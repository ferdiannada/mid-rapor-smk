package utils

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsUniqueViolation(t *testing.T) {
	if IsUniqueViolation(nil) {
		t.Fatal("nil error should not be unique violation")
	}
	if !IsUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("PgError 23505 should be detected as unique violation")
	}
	if !IsUniqueViolation(errors.New("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)")) {
		t.Fatal("wrapped SQLSTATE 23505 string should be detected")
	}
	if IsUniqueViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("PgError 23503 should not be detected as unique violation")
	}
}

func TestIsForeignKeyViolation(t *testing.T) {
	if IsForeignKeyViolation(nil) {
		t.Fatal("nil error should not be FK violation")
	}
	if !IsForeignKeyViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("PgError 23503 should be detected as FK violation")
	}
	if !IsForeignKeyViolation(errors.New("insert or update violates foreign key constraint (SQLSTATE 23503)")) {
		t.Fatal("wrapped FK error string should be detected")
	}
	if IsForeignKeyViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("PgError 23505 should not be detected as FK violation")
	}
}

func TestNullableString(t *testing.T) {
	if NullableString("") != nil {
		t.Fatal("empty string must return nil")
	}
	if NullableString("   \t\n ") != nil {
		t.Fatal("whitespace-only string must return nil")
	}
	if got := NullableString("  19850101  "); got != "19850101" {
		t.Fatalf("expected trimmed string '19850101', got %v", got)
	}
}
