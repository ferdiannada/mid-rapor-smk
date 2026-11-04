package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/models"
)

func TestResourceAuthMiddleware_Admin(t *testing.T) {
	t.Run("Admin is allowed in RequireWaliKelasOrAdmin", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, r := gin.CreateTestContext(w)

		r.Use(func(c *gin.Context) {
			c.Set("user_role", string(models.RoleAdmin))
			c.Next()
		})
		r.Use(RequireWaliKelasOrAdmin("rombel_id"))
		r.GET("/test/:rombel_id", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		c.Request = httptest.NewRequest("GET", "/test/rombel-123", nil)
		r.HandleContext(c)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
	})

	t.Run("Admin is rejected in RequireWaliKelasOnly", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, r := gin.CreateTestContext(w)

		r.Use(func(c *gin.Context) {
			c.Set("user_role", string(models.RoleAdmin))
			c.Next()
		})
		r.Use(RequireWaliKelasOnly("rombel_id"))
		r.GET("/test/:rombel_id", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		c.Request = httptest.NewRequest("GET", "/test/rombel-123", nil)
		r.HandleContext(c)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected status 403, got %d", w.Code)
		}
	})
}
