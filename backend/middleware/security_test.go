package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

func TestCORSMiddlewareWildcardDoesNotSetCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORSMiddleware(&config.Config{AllowedOrigins: []string{"*"}}))
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://attacker.example")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("expected wildcard origin '*', got %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Errorf("wildcard CORS must not emit Access-Control-Allow-Credentials, got %q", w.Header().Get("Access-Control-Allow-Credentials"))
	}
}

func TestAuthMiddlewareEnforcesInitialPasswordChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{JWTSecret: "test_secret_key_for_unit_tests_32chars"}

	token, err := utils.GenerateToken(&models.User{
		ID:                "u-1",
		Email:             "guru@smk.sch.id",
		Name:              "Guru Test",
		Role:              models.RoleGuru,
		IsInitialPassword: true,
	}, cfg.JWTSecret, 1)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}

	r := gin.New()
	r.Use(AuthMiddleware(cfg))
	r.GET("/api/v1/students", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/api/v1/auth/me", func(c *gin.Context) { c.Status(http.StatusOK) })

	// Accessing non-auth endpoint with initial password must return 403
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/students", nil)
	req1.Header.Set("Authorization", "Bearer "+token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusForbidden {
		t.Errorf("expected 403 for initial password user on /students, got %d", w1.Code)
	}

	// Accessing /auth/me must still be allowed (200)
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Errorf("expected 200 for initial password user on /auth/me, got %d", w2.Code)
	}
}

func TestIPRateLimiterConcurrentSafety(t *testing.T) {
	limiter := NewIPRateLimiter(rate.Limit(1000), 1000)
	var wg sync.WaitGroup
	for g := 0; g < 20; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				ip := "192.168.1.10"
				if i%3 == 0 {
					ip = "192.168.1.20"
				}
				l := limiter.getLimiter(ip)
				_ = l.Allow()
			}
		}(g)
	}
	wg.Wait()
}
