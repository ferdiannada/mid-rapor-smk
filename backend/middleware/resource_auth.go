package middleware

import (
	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
	"rapor-smk-backend/utils"
)

// RequireWaliKelasOrAdmin memverifikasi parameter rombel ID agar hanya bisa diakses oleh Admin atau Wali Kelas
func RequireWaliKelasOrAdmin(paramKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rombelID := c.Param(paramKey)
		if !utils.VerifyWaliKelasOrAdmin(config.DB, c, rombelID) {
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
		if !utils.VerifyWaliKelasOnly(config.DB, c, rombelID) {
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
		if !utils.VerifyGradeAccess(config.DB, c, rombelID, subjectID) {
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
		if !utils.VerifyRombelReportAccess(config.DB, c, rombelID) {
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
		if !utils.VerifyStudentReportAccess(config.DB, c, studentID) {
			c.Abort()
			return
		}
		c.Next()
	}
}
