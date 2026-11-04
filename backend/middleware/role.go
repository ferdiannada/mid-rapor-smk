package middleware

import (
	"github.com/gin-gonic/gin"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

func RoleMiddleware(allowedRoles ...models.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleVal, exists := c.Get("role")
		if !exists {
			utils.Forbidden(c, "Role pengguna tidak terdefinisi.")
			return
		}

		userRole, ok := roleVal.(models.UserRole)
		if !ok {
			// In case it was stored as string
			if strVal, isStr := roleVal.(string); isStr {
				userRole = models.UserRole(strVal)
			}
		}

		allowed := false
		for _, role := range allowedRoles {
			if userRole == role {
				allowed = true
				break
			}
		}

		if !allowed {
			utils.Forbidden(c, "Akses ditolak. Anda tidak memiliki izin untuk mengakses resource ini.")
			return
		}

		c.Next()
	}
}
