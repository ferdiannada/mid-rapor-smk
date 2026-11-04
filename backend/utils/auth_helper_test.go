package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/models"
)

func TestAuthHelper_AdminAccess(t *testing.T) {
	t.Run("Admin is allowed in VerifyWaliKelasOrAdmin", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleAdmin))

		allowed := VerifyWaliKelasOrAdmin(nil, c, "any-rombel-id")
		if !allowed {
			t.Errorf("expected admin to be allowed")
		}
	})

	t.Run("Admin is rejected in VerifyWaliKelasOnly", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleAdmin))

		allowed := VerifyWaliKelasOnly(nil, c, "any-rombel-id")
		if allowed {
			t.Errorf("expected admin to be forbidden in WaliKelasOnly")
		}
		if w.Code != http.StatusForbidden {
			t.Errorf("expected status 403, got %d", w.Code)
		}
	})

	t.Run("Admin is allowed in VerifyRombelReportAccess", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleAdmin))

		allowed := VerifyRombelReportAccess(nil, c, "any-rombel-id")
		if !allowed {
			t.Errorf("expected admin to have report access")
		}
	})

	t.Run("Admin is allowed in VerifyStudentReportAccess", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleAdmin))

		allowed := VerifyStudentReportAccess(nil, c, "any-student-id")
		if !allowed {
			t.Errorf("expected admin to have student report access")
		}
	})

	t.Run("Admin is allowed in VerifyGradeAccess", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleAdmin))

		allowed := VerifyGradeAccess(nil, c, "any-rombel-id", "any-subject-id")
		if !allowed {
			t.Errorf("expected admin to have grade access")
		}
	})
}

func TestAuthHelper_MissingSession(t *testing.T) {
	t.Run("Non-admin without user_id is unauthorized in VerifyWaliKelasOrAdmin", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleGuru))

		allowed := VerifyWaliKelasOrAdmin(nil, c, "rombel-1")
		if allowed {
			t.Errorf("expected unauthenticated guru to be rejected")
		}
		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", w.Code)
		}
	})

	t.Run("Non-admin without user_id is unauthorized in VerifyWaliKelasOnly", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleGuru))

		allowed := VerifyWaliKelasOnly(nil, c, "rombel-1")
		if allowed {
			t.Errorf("expected unauthenticated guru to be rejected")
		}
		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", w.Code)
		}
	})

	t.Run("Non-admin without user_id is unauthorized in VerifyRombelReportAccess", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_role", string(models.RoleGuru))

		allowed := VerifyRombelReportAccess(nil, c, "rombel-1")
		if allowed {
			t.Errorf("expected unauthenticated guru to be rejected")
		}
		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", w.Code)
		}
	})
}
