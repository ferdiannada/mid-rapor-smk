package utils

import (
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

func isVerifiedInContext(c *gin.Context, key string) bool {
	if c == nil {
		return false
	}
	v, ok := c.Get(key)
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func markVerifiedInContext(c *gin.Context, key string) {
	if c != nil {
		c.Set(key, true)
	}
}

// VerifyWaliKelasOrAdmin memeriksa apakah user adalah Admin ATAU Wali Kelas dari rombel target
func VerifyWaliKelasOrAdmin(db *gorm.DB, c *gin.Context, rombelID string) bool {
	ctxKey := "verified:wali_or_admin:" + rombelID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}
	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var allowed bool
	err := db.Raw("SELECT EXISTS(SELECT 1 FROM rombels WHERE id = ? AND wali_kelas_id = ?)", rombelID, userID).Scan(&allowed).Error
	if err != nil {
		InternalError(c, "Gagal memverifikasi hak akses wali kelas")
		return false
	}
	if !allowed {
		Forbidden(c, "Akses ditolak: Anda bukan wali kelas dari rombongan belajar ini")
		return false
	}
	markVerifiedInContext(c, ctxKey)
	return true
}

// VerifyWaliKelasOnly memeriksa apakah user secara mutlak adalah Wali Kelas (menolak admin untuk entri tertentu)
func VerifyWaliKelasOnly(db *gorm.DB, c *gin.Context, rombelID string) bool {
	ctxKey := "verified:wali_only:" + rombelID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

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

	var allowed bool
	err := db.Raw("SELECT EXISTS(SELECT 1 FROM rombels WHERE id = ? AND wali_kelas_id = ?)", rombelID, userID).Scan(&allowed).Error
	if err != nil {
		InternalError(c, "Gagal memverifikasi hak akses wali kelas")
		return false
	}
	if !allowed {
		Forbidden(c, "Akses ditolak: Anda bukan wali kelas dari rombongan belajar ini")
		return false
	}
	markVerifiedInContext(c, ctxKey)
	return true
}

// VerifyRombelReportAccess memeriksa apakah user berhak mengakses laporan rombel (Admin / Wali Kelas / Guru Pengampu rombel)
func VerifyRombelReportAccess(db *gorm.DB, c *gin.Context, rombelID string) bool {
	ctxKey := "verified:rombel_report:" + rombelID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}
	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var allowed bool
	err := db.Raw(`
		SELECT EXISTS(
			SELECT 1 FROM rombels WHERE id = ? AND wali_kelas_id = ?
			UNION ALL
			SELECT 1 FROM teaching_assignments WHERE rombel_id = ? AND guru_id = ?
		)
	`, rombelID, userID, rombelID, userID).Scan(&allowed).Error
	if err != nil {
		InternalError(c, "Gagal memverifikasi hak akses rapor rombel")
		return false
	}
	if !allowed {
		Forbidden(c, "Akses ditolak: Anda bukan Wali Kelas atau Guru yang mengajar di rombel ini")
		return false
	}
	markVerifiedInContext(c, ctxKey)
	return true
}

// VerifyStudentReportAccess memeriksa apakah user berhak mengakses rapor siswa tertentu
func VerifyStudentReportAccess(db *gorm.DB, c *gin.Context, studentID string) bool {
	ctxKey := "verified:student_report:" + studentID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	var student models.Student
	if err := db.Select("id, rombel_id").Where("id = ?", studentID).First(&student).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "Peserta didik tidak ditemukan")
			return false
		}
		InternalError(c, "Gagal memverifikasi data peserta didik")
		return false
	}

	if c != nil {
		c.Set("verified:student_rombel_id:"+studentID, student.RombelID)
	}
	if !VerifyRombelReportAccess(db, c, student.RombelID) {
		return false
	}
	markVerifiedInContext(c, ctxKey)
	return true
}

// VerifyGradeAccess memeriksa apakah user berhak mengelola atau melihat nilai rombel & mapel
func VerifyGradeAccess(db *gorm.DB, c *gin.Context, rombelID string, subjectID string) bool {
	ctxKey := "verified:grade:" + rombelID + ":" + subjectID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	userID, exists := c.Get("user_id")
	if !exists {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var allowed bool
	err := db.Raw(`
		SELECT EXISTS(
			SELECT 1 FROM teaching_assignments WHERE guru_id = ? AND subject_id = ? AND rombel_id = ?
			UNION ALL
			SELECT 1 FROM rombels WHERE id = ? AND wali_kelas_id = ?
		)
	`, userID, subjectID, rombelID, rombelID, userID).Scan(&allowed).Error
	if err != nil {
		InternalError(c, "Gagal memverifikasi hak akses penilaian")
		return false
	}
	if !allowed {
		Forbidden(c, "Akses ditolak: Anda tidak memiliki hak akses melihat nilai kelas/mapel ini")
		return false
	}
	markVerifiedInContext(c, ctxKey)
	return true
}
