package middleware

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/utils"
)

func requestDB(c *gin.Context) *gorm.DB {
	if config.DB == nil {
		return nil
	}
	return config.DB.WithContext(c.Request.Context())
}

// RequireWaliKelasOrAdmin memverifikasi parameter rombel ID agar hanya bisa diakses oleh Admin atau Wali Kelas
func RequireWaliKelasOrAdmin(paramKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rombelID := c.Param(paramKey)
		if !utils.VerifyWaliKelasOrAdmin(requestDB(c), c, rombelID) {
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireWaliKelasOnly memverifikasi parameter rombel ID agar hanya bisa diakses oleh Wali Kelas (menolak Admin)
func RequireWaliKelasOnly(paramKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rombelID := c.Param(paramKey)
		if !utils.VerifyWaliKelasOnly(requestDB(c), c, rombelID) {
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireGradeAccess memverifikasi hak akses input/lihat nilai pada rombel & mata pelajaran
func RequireGradeAccess(rombelParam, subjectParam string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rombelID := c.Param(rombelParam)
		subjectID := c.Param(subjectParam)
		if !utils.VerifyGradeAccess(requestDB(c), c, rombelID, subjectID) {
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireRombelReportAccess memverifikasi hak cetak rapor pada suatu rombel
func RequireRombelReportAccess(paramKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rombelID := c.Param(paramKey)
		if !utils.VerifyRombelReportAccess(requestDB(c), c, rombelID) {
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireStudentReportAccess memverifikasi hak akses rapor perorangan siswa
func RequireStudentReportAccess(paramKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		studentID := c.Param(paramKey)
		if !utils.VerifyStudentReportAccess(requestDB(c), c, studentID) {
			c.Abort()
			return
		}
		c.Next()
	}
}
