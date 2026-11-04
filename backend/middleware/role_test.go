package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/models"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestRoleMiddleware(t *testing.T) {
	t.Run("Allowed role passes through", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, r := gin.CreateTestContext(w)

		r.Use(func(c *gin.Context) {
			c.Set("role", models.RoleAdmin)
			c.Next()
		})
		r.Use(RoleMiddleware(models.RoleAdmin))
		r.GET("/test", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		c.Request = httptest.NewRequest("GET", "/test", nil)
		r.HandleContext(c)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
	})

	t.Run("Disallowed role gets 403 Forbidden", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, r := gin.CreateTestContext(w)

		r.Use(func(c *gin.Context) {
			c.Set("role", models.RoleGuru)
			c.Next()
		})
		r.Use(RoleMiddleware(models.RoleAdmin))
		r.GET("/test", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		c.Request = httptest.NewRequest("GET", "/test", nil)
		r.HandleContext(c)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected status 403, got %d", w.Code)
		}
	})

	t.Run("Missing role in context gets 403 Forbidden", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, r := gin.CreateTestContext(w)

		r.Use(RoleMiddleware(models.RoleAdmin))
		r.GET("/test", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		c.Request = httptest.NewRequest("GET", "/test", nil)
		r.HandleContext(c)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected status 403, got %d", w.Code)
		}
	})
}
