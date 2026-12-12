package controllers

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/middleware"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type AuthController struct {
	cfg *config.Config
}

func NewAuthController(cfg *config.Config) *AuthController {
	return &AuthController{cfg: cfg}
}

type LoginInput struct {
	Identifier string `json:"identifier" binding:"required"` // NIP / NIK / Email
	Password   string `json:"password" binding:"required"`
}

func (ctrl *AuthController) Login(c *gin.Context) {
	var input LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "NIP/NIK/Email dan Kata Sandi wajib diisi",
		})
		return
	}

	identifier := strings.TrimSpace(input.Identifier)
	db := config.DB.WithContext(c.Request.Context())

	var user models.User
	err := db.Where("LOWER(email) = LOWER(?) OR nip_nik = ?", identifier, identifier).First(&user).Error
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  "error",
			"message": "Akun tidak ditemukan atau NIP/NIK/Email salah",
		})
		return
	}

	// Reject deactivated accounts before running expensive bcrypt comparison to prevent CPU waste.
	// Tradeoff: this endpoint already distinguishes unknown identifier vs wrong password in responses.
	if !user.IsActive {
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  "error",
			"message": "Akun Anda telah dinonaktifkan oleh Administrator",
		})
		return
	}

	// Verify password under global CPU-bounded bcrypt semaphore
	if err := utils.BcryptCompare(c.Request.Context(), []byte(user.PasswordHash), []byte(input.Password)); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":  "error",
				"message": "Server sedang sibuk memproses permintaan login, silakan coba lagi",
			})
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  "error",
			"message": "Kata sandi yang Anda masukkan salah",
		})
		return
	}

	// Generate JWT
	token, err := utils.GenerateToken(&user, ctrl.cfg.JWTSecret, ctrl.cfg.JWTExpiryHours)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal membuat sesi login",
		})
		return
	}

	// Check if this user is a wali kelas, K3, or PKL pembimbing
	allWaliRombels := getAllWaliRombels(db, user.ID)
	var rombelPerwalian *models.Rombel
	if len(allWaliRombels) > 0 {
		rombelPerwalian = &allWaliRombels[0]
	}
	k3Assignments := utils.GetUserK3Assignments(db, user.ID)
	activeSem, _ := services.ResolveSemester(db, "")
	activeSemID := ""
	if activeSem != nil {
		activeSemID = activeSem.ID
	}
	isPklPembimbing := utils.IsUserPklPembimbing(db, user.ID, activeSemID)

	c.JSON(http.StatusOK, gin.H{
		"status":          "success",
		"message":         "Login berhasil",
		"token":           token,
		"active_semester": activeSem,
		"user": gin.H{
			"id":                  user.ID,
			"name":                user.Name,
			"email":               user.Email,
			"role":                user.Role,
			"nip_nik":             user.NipNik,
			"phone":               user.Phone,
			"is_initial_password": user.IsInitialPassword,
			"wali_kelas_rombel":   rombelPerwalian,
			"wali_kelas_rombels":  allWaliRombels,
			"k3_assignments":      k3Assignments,
			"is_k3":               len(k3Assignments) > 0,
			"is_pkl_pembimbing":   isPklPembimbing,
		},
	})
}

type ChangePasswordInput struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

func (ctrl *AuthController) ChangePassword(c *gin.Context) {
	var input ChangePasswordInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Kata sandi baru minimal harus terdiri dari 6 karakter",
		})
		return
	}

	userID, _ := c.Get("user_id")
	userIDStr, ok := userID.(string)
	if !ok || userIDStr == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var user models.User
	if err := db.First(&user, "id = ?", userIDStr).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Pengguna tidak ditemukan"})
		return
	}

	// Strict check: if not initial password, old_password is REQUIRED and must match
	if !user.IsInitialPassword {
		if input.OldPassword == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Kata sandi lama wajib diisi",
			})
			return
		}
		if err := utils.BcryptCompare(c.Request.Context(), []byte(user.PasswordHash), []byte(input.OldPassword)); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				c.JSON(http.StatusServiceUnavailable, gin.H{
					"status":  "error",
					"message": "Server sedang sibuk memproses perubahan kata sandi, silakan coba lagi",
				})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Kata sandi lama yang Anda masukkan tidak sesuai",
			})
			return
		}
	}

	// Hash new password under global CPU-bounded bcrypt semaphore
	newHash, err := utils.BcryptHash(c.Request.Context(), []byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengenkripsi kata sandi baru",
		})
		return
	}

	// Targeted update scoped by is_active = true prevents reactivating a concurrently deactivated user
	// or clobbering concurrent role/profile updates made during the bcrypt hashing window.
	res := db.Model(&models.User{}).
		Where("id = ? AND is_active = ?", user.ID, true).
		Updates(map[string]interface{}{
			"password_hash":       string(newHash),
			"is_initial_password": false,
			"updated_at":          time.Now(),
		})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memperbarui kata sandi di database",
		})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"status":  "error",
			"message": "Akun Anda telah dinonaktifkan atau tidak ditemukan.",
		})
		return
	}

	middleware.InvalidateUserAuthCache(user.ID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Kata sandi berhasil diperbarui. Silakan gunakan kata sandi baru untuk login berikutnya.",
	})
}

func (ctrl *AuthController) GetMe(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userIDStr, ok := userID.(string)
	if !ok || userIDStr == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var user models.User
	// Reuse live user snapshot loaded by AuthMiddleware to avoid a redundant users-table round-trip
	if authUser, hasAuthUser := middleware.GetAuthenticatedUser(c); hasAuthUser && authUser.ID == userIDStr {
		user = *authUser
	} else {
		if err := db.Select("id, name, email, role, nip_nik, phone, dapodik_id, is_active, is_initial_password").
			First(&user, "id = ?", userIDStr).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Pengguna tidak ditemukan"})
			return
		}
	}

	allWaliRombels := getAllWaliRombels(db, user.ID)
	var rombelPerwalian *models.Rombel
	if len(allWaliRombels) > 0 {
		rombelPerwalian = &allWaliRombels[0]
	}
	k3Assignments := utils.GetUserK3Assignments(db, user.ID)
	activeSem, _ := services.ResolveSemester(db, "")
	activeSemID := ""
	if activeSem != nil {
		activeSemID = activeSem.ID
	}
	isPklPembimbing := utils.IsUserPklPembimbing(db, user.ID, activeSemID)

	c.JSON(http.StatusOK, gin.H{
		"status":          "success",
		"active_semester": activeSem,
		"user": gin.H{
			"id":                  user.ID,
			"name":                user.Name,
			"email":               user.Email,
			"role":                user.Role,
			"nip_nik":             user.NipNik,
			"phone":               user.Phone,
			"dapodik_id":          user.DapodikID,
			"is_initial_password": user.IsInitialPassword,
			"wali_kelas_rombel":   rombelPerwalian,
			"wali_kelas_rombels":  allWaliRombels,
			"k3_assignments":      k3Assignments,
			"is_k3":               len(k3Assignments) > 0,
			"is_pkl_pembimbing":   isPklPembimbing,
		},
	})
}

// getAllWaliRombels returns all homerooms assigned to the teacher, ordered by student count DESC then name ASC.
func getAllWaliRombels(db *gorm.DB, userID string) []models.Rombel {
	if db == nil {
		db = config.DB
	}
	if db == nil {
		return []models.Rombel{}
	}

	var rombels []models.Rombel
	if err := db.Where("wali_kelas_id = ?", userID).Find(&rombels).Error; err != nil || len(rombels) == 0 {
		return []models.Rombel{}
	}

	type RCount struct {
		RombelID string `gorm:"column:rombel_id"`
		Count    int64  `gorm:"column:count"`
	}
	var rCounts []RCount
	rombelIDs := make([]string, len(rombels))
	for i, rb := range rombels {
		rombelIDs[i] = rb.ID
	}
	db.Model(&models.Student{}).
		Select("rombel_id, count(*) as count").
		Where("rombel_id IN ?", rombelIDs).
		Group("rombel_id").
		Scan(&rCounts)

	countMap := make(map[string]int64, len(rCounts))
	for _, rc := range rCounts {
		countMap[rc.RombelID] = rc.Count
	}

	for i := range rombels {
		rombels[i].StudentCount = countMap[rombels[i].ID]
	}

	sort.Slice(rombels, func(i, j int) bool {
		if rombels[i].StudentCount != rombels[j].StudentCount {
			return rombels[i].StudentCount > rombels[j].StudentCount
		}
		return rombels[i].Name < rombels[j].Name
	})

	return rombels
}

// getActiveWaliRombel returns the primary homeroom for backward compatibility.
func getActiveWaliRombel(db *gorm.DB, userID string) *models.Rombel {
	all := getAllWaliRombels(db, userID)
	if len(all) == 0 {
		return nil
	}
	for _, rb := range all {
		if rb.StudentCount > 0 {
			return &rb
		}
	}
	return &all[0]
}
