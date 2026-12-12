package controllers

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"rapor-smk-backend/config"
	"rapor-smk-backend/middleware"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

// -------------------------------------------------------------
// MANAJEMEN GURU & PTK
// -------------------------------------------------------------

type TeacherListItem struct {
	models.User
	AssignmentCount int64           `json:"assignment_count"`
	WaliRombel      *models.Rombel  `json:"wali_rombel,omitempty"`
	WaliRombels     []models.Rombel `json:"wali_rombels,omitempty"`
}

func (ctrl *AdminMasterController) GetTeachers(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	pag := utils.ParsePagination(c)

	userQuery := db.Model(&models.User{})
	var total int64
	if pag.Enabled {
		if err := userQuery.Count(&total).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghitung data guru"})
			return
		}
		userQuery = userQuery.Limit(pag.Limit).Offset(pag.Offset)
	}

	var users []models.User
	if err := userQuery.Order("role ASC, name ASC").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat data guru"})
		return
	}

	// Ambil seluruh rombel dan hitung jumlah siswa aktif per rombel
	var rombels []models.Rombel
	db.Find(&rombels)

	type RombelCount struct {
		RombelID string `gorm:"column:rombel_id"`
		Count    int64  `gorm:"column:count"`
	}
	var studentCounts []RombelCount
	db.Model(&models.Student{}).
		Select("rombel_id, count(*) as count").
		Where("is_active = ?", true).
		Group("rombel_id").
		Scan(&studentCounts)

	studentCountMap := make(map[string]int64, len(studentCounts))
	for _, sc := range studentCounts {
		studentCountMap[sc.RombelID] = sc.Count
	}

	for i := range rombels {
		rombels[i].StudentCount = studentCountMap[rombels[i].ID]
	}

	// Kelompokkan rombel berdasarkan wali_kelas_id
	teacherRombelsMap := make(map[string][]models.Rombel)
	for _, r := range rombels {
		if r.WaliKelasID != "" {
			teacherRombelsMap[r.WaliKelasID] = append(teacherRombelsMap[r.WaliKelasID], r)
		}
	}

	// Filter dan urutkan rombel untuk tiap guru:
	// Jika seorang guru mengampu wali kelas lebih dari 1 kelas (>= 2),
	// hilangkan kelas yang siswanya 0 jika ada kelas yang memiliki siswa > 0.
	waliMap := make(map[string]*models.Rombel)
	waliListMap := make(map[string][]models.Rombel)

	for teacherID, rList := range teacherRombelsMap {
		filteredList := rList
		if len(rList) > 1 {
			var withStudents []models.Rombel
			for _, r := range rList {
				if r.StudentCount > 0 {
					withStudents = append(withStudents, r)
				}
			}
			if len(withStudents) > 0 {
				filteredList = withStudents
			}
		}

		// Urutkan berdasarkan siswa terbanyak (StudentCount DESC), lalu Nama ASC
		sort.Slice(filteredList, func(i, j int) bool {
			if filteredList[i].StudentCount != filteredList[j].StudentCount {
				return filteredList[i].StudentCount > filteredList[j].StudentCount
			}
			return filteredList[i].Name < filteredList[j].Name
		})

		if len(filteredList) > 0 {
			primary := filteredList[0]
			waliMap[teacherID] = &primary
			waliListMap[teacherID] = filteredList
		}
	}

	// Bulk count assignments
	type AssignCount struct {
		GuruID string `gorm:"column:guru_id"`
		Count  int64  `gorm:"column:count"`
	}
	var counts []AssignCount
	db.Model(&models.TeachingAssignment{}).Select("guru_id, count(*) as count").Group("guru_id").Scan(&counts)
	countMap := make(map[string]int64, len(counts))
	for _, ac := range counts {
		countMap[ac.GuruID] = ac.Count
	}

	var results []TeacherListItem
	for _, u := range users {
		item := TeacherListItem{
			User:            u,
			AssignmentCount: countMap[u.ID],
			WaliRombel:      waliMap[u.ID],
			WaliRombels:     waliListMap[u.ID],
		}
		results = append(results, item)
	}

	resp := gin.H{
		"status":   "success",
		"teachers": results,
		"count":    len(results),
	}
	if pag.Enabled {
		resp["pagination"] = utils.BuildPaginationMeta(pag, total)
	}
	c.JSON(http.StatusOK, resp)
}

type CreateTeacherInput struct {
	Name     string `json:"name" binding:"required"`
	NipNik   string `json:"nip_nik"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Role     string `json:"role"` // guru / admin
	Password string `json:"password"`
}

func (ctrl *AdminMasterController) CreateTeacher(c *gin.Context) {
	var input CreateTeacherInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama guru wajib diisi"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	nipNik := strings.TrimSpace(input.NipNik)
	email := strings.TrimSpace(input.Email)
	name := strings.TrimSpace(input.Name)

	if email == "" {
		cleanName := strings.ToLower(strings.ReplaceAll(name, " ", "."))
		email = fmt.Sprintf("%s@smk.sch.id", cleanName)
	}

	// Check duplicates
	if nipNik != "" {
		var existingNip int64
		db.Model(&models.User{}).Where("nip_nik = ?", nipNik).Count(&existingNip)
		if existingNip > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "NIP/NIK sudah terdaftar pada guru lain"})
			return
		}
	}

	var existingEmail int64
	db.Model(&models.User{}).Where("LOWER(email) = LOWER(?)", email).Count(&existingEmail)
	if existingEmail > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Email sudah digunakan oleh akun lain"})
		return
	}

	rawPassword := input.Password
	if rawPassword == "" {
		if nipNik != "" {
			rawPassword = nipNik
		} else {
			rawPassword = "guru" + strings.ToLower(strings.ReplaceAll(name, " ", ""))
		}
	}

	hash, err := utils.BcryptHash(c.Request.Context(), []byte(rawPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengenkripsi kata sandi"})
		return
	}

	role := models.RoleGuru
	if input.Role == string(models.RoleAdmin) {
		role = models.RoleAdmin
	}

	now := time.Now()
	user := models.User{
		ID:                uuid.NewString(),
		Name:              name,
		Email:             email,
		PasswordHash:      string(hash),
		Role:              role,
		NipNik:            nipNik,
		Phone:             strings.TrimSpace(input.Phone),
		IsInitialPassword: true,
		IsManualOverride:  true,
		IsActive:          true,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	var createErr error
	if nipNik == "" {
		createErr = db.Omit("nip_nik").Create(&user).Error
	} else {
		createErr = db.Create(&user).Error
	}
	if createErr != nil {
		if utils.IsUniqueViolation(createErr) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Email atau NIP/NIK sudah digunakan oleh akun lain"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambahkan guru: " + createErr.Error()})
		return
	}

	utils.InvalidateTeacherCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  "Guru baru berhasil ditambahkan secara manual",
		"teacher":  user,
		"password": rawPassword,
	})
}

type UpdateTeacherInput struct {
	Name     string `json:"name"`
	NipNik   string `json:"nip_nik"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
	IsActive *bool  `json:"is_active"`
}

func (ctrl *AdminMasterController) UpdateTeacher(c *gin.Context) {
	teacherID := c.Param("id")
	var input UpdateTeacherInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var user models.User
	if err := db.First(&user, "id = ?", teacherID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data guru tidak ditemukan"})
		return
	}

	currentUserID, _ := c.Get("user_id")
	if currentUserID == teacherID {
		if input.IsActive != nil && !*input.IsActive {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Anda tidak dapat menonaktifkan akun sendiri"})
			return
		}
		if input.Role != "" && input.Role != string(models.RoleAdmin) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Anda tidak dapat menurunkan peran admin milik sendiri"})
			return
		}
	}

	updates := map[string]interface{}{
		"is_manual_override": true,
		"updated_at":         time.Now(),
	}

	if strings.TrimSpace(input.Name) != "" {
		updates["name"] = strings.TrimSpace(input.Name)
	}
	if strings.TrimSpace(input.NipNik) != "" {
		newNip := strings.TrimSpace(input.NipNik)
		if newNip != user.NipNik {
			var dupNip int64
			db.Model(&models.User{}).Where("id != ? AND nip_nik = ?", user.ID, newNip).Count(&dupNip)
			if dupNip > 0 {
				c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "NIP/NIK sudah digunakan oleh akun lain"})
				return
			}
			updates["nip_nik"] = newNip
		}
	}
	if strings.TrimSpace(input.Email) != "" {
		newEmail := strings.TrimSpace(input.Email)
		if !strings.EqualFold(newEmail, user.Email) {
			var dupEmail int64
			db.Model(&models.User{}).Where("id != ? AND LOWER(email) = LOWER(?)", user.ID, newEmail).Count(&dupEmail)
			if dupEmail > 0 {
				c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Email sudah digunakan oleh akun lain"})
				return
			}
			updates["email"] = newEmail
		}
	}
	if input.Phone != "" {
		updates["phone"] = strings.TrimSpace(input.Phone)
	}
	if input.Role != "" {
		if input.Role == string(models.RoleAdmin) {
			updates["role"] = models.RoleAdmin
		} else {
			updates["role"] = models.RoleGuru
		}
	}
	if input.IsActive != nil {
		updates["is_active"] = *input.IsActive
	}

	// Targeted update never overwrites password_hash or is_initial_password from concurrent ChangePassword/Reset
	res := db.Model(&models.User{}).Where("id = ?", teacherID).Updates(updates)
	if res.Error != nil {
		if utils.IsUniqueViolation(res.Error) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Email atau NIP/NIK sudah digunakan oleh akun lain"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan perubahan guru: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data guru tidak ditemukan"})
		return
	}

	_ = db.First(&user, "id = ?", teacherID).Error

	middleware.InvalidateUserAuthCache(teacherID)
	utils.InvalidateTeacherCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data guru berhasil diperbarui",
		"teacher": user,
	})
}

type ResetPasswordInput struct {
	NewPassword string `json:"new_password"`
}

func (ctrl *AdminMasterController) ResetTeacherPassword(c *gin.Context) {
	teacherID := c.Param("id")
	var input ResetPasswordInput
	_ = c.ShouldBindJSON(&input)

	db := config.DB.WithContext(c.Request.Context())
	var user models.User
	if err := db.Select("id, name, nip_nik").First(&user, "id = ?", teacherID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data guru tidak ditemukan"})
		return
	}

	newPass := strings.TrimSpace(input.NewPassword)
	if newPass == "" {
		if user.NipNik != "" {
			newPass = user.NipNik
		} else {
			newPass = "guru123"
		}
	}

	hash, err := utils.BcryptHash(c.Request.Context(), []byte(newPass), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengenkripsi kata sandi"})
		return
	}

	res := db.Model(&models.User{}).Where("id = ?", teacherID).Updates(map[string]interface{}{
		"password_hash":       string(hash),
		"is_initial_password": true,
		"updated_at":          time.Now(),
	})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mereset kata sandi: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data guru tidak ditemukan"})
		return
	}

	middleware.InvalidateUserAuthCache(teacherID)

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"message":      fmt.Sprintf("Kata sandi akun %s berhasil direset ke: '%s'", user.Name, newPass),
		"new_password": newPass,
	})
}

func (ctrl *AdminMasterController) DeleteTeacher(c *gin.Context) {
	teacherID := c.Param("id")
	currentUserID, _ := c.Get("user_id")

	if currentUserID == teacherID {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Anda tidak dapat menonaktifkan akun sendiri"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	res := db.Model(&models.User{}).Where("id = ?", teacherID).Updates(map[string]interface{}{
		"is_active":          false,
		"is_manual_override": true,
		"updated_at":         time.Now(),
	})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menonaktifkan guru: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data guru tidak ditemukan"})
		return
	}

	middleware.InvalidateUserAuthCache(teacherID)
	utils.InvalidateTeacherCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Akun guru berhasil dinonaktifkan",
	})
}
