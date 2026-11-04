package utils

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

// VerifyWaliKelasOrAdmin memeriksa apakah user adalah Admin ATAU Wali Kelas dari rombel target
func VerifyWaliKelasOrAdmin(db *gorm.DB, c *gin.Context, rombelID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}
	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}
	var count int64
	db.Model(&models.Rombel{}).Where("id = ? AND wali_kelas_id = ?", rombelID, userID).Count(&count)
	if count == 0 {
		Forbidden(c, "Akses ditolak: Anda bukan wali kelas dari rombongan belajar ini")
		return false
	}
	return true
}

// VerifyWaliKelasOnly memeriksa apakah user secara mutlak adalah Wali Kelas (menolak admin untuk entri tertentu)
func VerifyWaliKelasOnly(db *gorm.DB, c *gin.Context, rombelID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		Forbidden(c, "Akses ditolak: Pengelolaan presensi dan catatan kelas hanya dapat dilakukan oleh Wali Kelas")
		return false
	}
	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}
	var count int64
	db.Model(&models.Rombel{}).Where("id = ? AND wali_kelas_id = ?", rombelID, userID).Count(&count)
	if count == 0 {
		Forbidden(c, "Akses ditolak: Anda bukan wali kelas dari rombongan belajar ini")
		return false
	}
	return true
}

// VerifyRombelReportAccess memeriksa apakah user berhak mengakses laporan rombel (Admin / Wali Kelas / Guru Pengampu rombel)
func VerifyRombelReportAccess(db *gorm.DB, c *gin.Context, rombelID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}
	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	// 1. Wali kelas rombel
	var rombelCount int64
	db.Model(&models.Rombel{}).Where("id = ? AND wali_kelas_id = ?", rombelID, userID).Count(&rombelCount)
	if rombelCount > 0 {
		return true
	}

	// 2. Guru pengampu di rombel
	var assignCount int64
	db.Model(&models.TeachingAssignment{}).Where("rombel_id = ? AND guru_id = ?", rombelID, userID).Count(&assignCount)
	if assignCount > 0 {
		return true
	}

	Forbidden(c, "Akses ditolak: Anda bukan Wali Kelas atau Guru yang mengajar di rombel ini")
	return false
}

// VerifyStudentReportAccess memeriksa apakah user berhak mengakses rapor siswa tertentu
func VerifyStudentReportAccess(db *gorm.DB, c *gin.Context, studentID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}

	var student models.Student
	if err := db.Select("id, rombel_id").Where("id = ?", studentID).First(&student).Error; err != nil {
		NotFound(c, "Peserta didik tidak ditemukan")
		return false
	}

	return VerifyRombelReportAccess(db, c, student.RombelID)
}

// VerifyGradeAccess memeriksa apakah user berhak mengelola atau melihat nilai rombel & mapel
func VerifyGradeAccess(db *gorm.DB, c *gin.Context, rombelID string, subjectID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}

	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	// Guru pengampu (subject, rombel)
	var isAssigned int64
	db.Model(&models.TeachingAssignment{}).Where("guru_id = ? AND subject_id = ? AND rombel_id = ?", userID, subjectID, rombelID).Count(&isAssigned)
	if isAssigned > 0 {
		return true
	}

	// Atau wali kelas rombel
	var isWali int64
	db.Model(&models.Rombel{}).Where("id = ? AND wali_kelas_id = ?", rombelID, userID).Count(&isWali)
	if isWali > 0 {
		return true
	}

	Forbidden(c, "Akses ditolak: Anda tidak memiliki hak akses melihat nilai kelas/mapel ini")
	return false
}
