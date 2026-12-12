package middleware

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/models"
)

func TestInvalidateUserAuthCache_BumpsVersionAndEvicts(t *testing.T) {
	ClearUserAuthCacheForTests()

	userID := "user-123"
	userAuthCacheMu.Lock()
	userAuthCache[userID] = cachedUserAuthState{
		ID:        userID,
		Role:      models.RoleGuru,
		IsActive:  true,
		ExpiresAt: time.Now().Add(time.Minute),
	}
	userAuthCacheMu.Unlock()

	vBefore := currentUserAuthVersion(userID)
	InvalidateUserAuthCache(userID)
	vAfter := currentUserAuthVersion(userID)

	if vAfter <= vBefore {
		t.Fatalf("expected version to increase on invalidation: before=%d after=%d", vBefore, vAfter)
	}

	userAuthCacheMu.RLock()
	_, exists := userAuthCache[userID]
	userAuthCacheMu.RUnlock()
	if exists {
		t.Fatal("expected user entry to be evicted from local auth cache")
	}
}

func TestGetAuthenticatedUserFromContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	if _, ok := GetAuthenticatedUser(c); ok {
		t.Fatal("expected false when auth_user is absent")
	}

	expected := models.User{
		ID:       "guru-1",
		Name:     "Budi Santoso",
		Email:    "budi@smk.sch.id",
		Role:     models.RoleGuru,
		IsActive: true,
	}
	c.Set(ctxAuthUserKey, expected)

	got, ok := GetAuthenticatedUser(c)
	if !ok || got == nil || got.ID != expected.ID || got.Name != expected.Name {
		t.Fatalf("unexpected authenticated user from context: got=%+v ok=%v", got, ok)
	}
}
