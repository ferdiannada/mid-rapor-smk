package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
)

// -------------------------------------------------------------
// MANAJEMEN PESERTA DIDIK (SISWA)
// -------------------------------------------------------------

type CreateStudentInput struct {
	Name         string `json:"name" binding:"required"`
	Nisn         string `json:"nisn"`
	Nis          string `json:"nis"`
	RombelID     string `json:"rombel_id" binding:"required"`
	JenisKelamin string `json:"jenis_kelamin"` // L / P
	TempatLahir  string `json:"tempat_lahir"`
	TanggalLahir string `json:"tanggal_lahir"` // YYYY-MM-DD
}

func (ctrl *AdminMasterController) CreateStudent(c *gin.Context) {
	var input CreateStudentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nama siswa dan Rombel (kelas) wajib diisi",
		})
		return
	}

	db := config.DB

	// Pastikan rombel ada
	var rombel models.Rombel
	if err := db.First(&rombel, "id = ?", input.RombelID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Rombongan belajar tidak ditemukan",
		})
		return
	}

	now := time.Now()
	student := models.Student{
		ID:               uuid.NewString(),
		Name:             strings.TrimSpace(input.Name),
		Nisn:             strings.TrimSpace(input.Nisn),
		Nis:              strings.TrimSpace(input.Nis),
		RombelID:         input.RombelID,
		JenisKelamin:     input.JenisKelamin,
		TempatLahir:      strings.TrimSpace(input.TempatLahir),
		TanggalLahir:     strings.TrimSpace(input.TanggalLahir),
		IsManualOverride: true,
		IsActive:         true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := db.Create(&student).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal menambahkan peserta didik: " + err.Error(),
		})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:rombels", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Peserta didik berhasil ditambahkan secara manual",
		"student": student,
	})
}

type UpdateStudentInput struct {
	Name         string `json:"name"`
	Nisn         string `json:"nisn"`
	Nis          string `json:"nis"`
	JenisKelamin string `json:"jenis_kelamin"`
	TempatLahir  string `json:"tempat_lahir"`
	TanggalLahir string `json:"tanggal_lahir"`
	IsActive     *bool  `json:"is_active"`
}

func (ctrl *AdminMasterController) UpdateStudent(c *gin.Context) {
	studentID := c.Param("id")
	var input UpdateStudentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid"})
		return
	}

	db := config.DB
	var student models.Student
	if err := db.First(&student, "id = ?", studentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
		return
	}

	if strings.TrimSpace(input.Name) != "" {
		student.Name = strings.TrimSpace(input.Name)
	}
	if input.Nisn != "" {
		student.Nisn = strings.TrimSpace(input.Nisn)
	}
	if input.Nis != "" {
		student.Nis = strings.TrimSpace(input.Nis)
	}
	if input.JenisKelamin != "" {
		student.JenisKelamin = input.JenisKelamin
	}
	if input.TempatLahir != "" {
		student.TempatLahir = strings.TrimSpace(input.TempatLahir)
	}
	if input.TanggalLahir != "" {
		student.TanggalLahir = strings.TrimSpace(input.TanggalLahir)
	}
	if input.IsActive != nil {
		student.IsActive = *input.IsActive
	}

	student.IsManualOverride = true
	student.UpdatedAt = time.Now()

	if err := db.Save(&student).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan perubahan siswa: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:rombels", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data peserta didik berhasil diperbarui",
		"student": student,
	})
}

type TransferStudentInput struct {
	TargetRombelID string `json:"target_rombel_id" binding:"required"`
}

func (ctrl *AdminMasterController) TransferStudentRombel(c *gin.Context) {
	studentID := c.Param("id")
	var input TransferStudentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Rombel tujuan wajib dipilih"})
		return
	}

	db := config.DB
	var student models.Student
	if err := db.First(&student, "id = ?", studentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
		return
	}

	var targetRombel models.Rombel
	if err := db.First(&targetRombel, "id = ?", input.TargetRombelID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Rombel tujuan tidak ditemukan"})
		return
	}

	student.RombelID = input.TargetRombelID
	student.IsManualOverride = true
	student.UpdatedAt = time.Now()

	if err := db.Save(&student).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memindahkan rombel siswa: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:rombels", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"message":       fmt.Sprintf("Siswa '%s' berhasil dipindahkan ke kelas %s", student.Name, targetRombel.Name),
		"student":       student,
		"target_rombel": targetRombel,
	})
}

func (ctrl *AdminMasterController) DeleteStudent(c *gin.Context) {
	studentID := c.Param("id")
	force := c.Query("force") == "true"
	db := config.DB

	var student models.Student
	if err := db.First(&student, "id = ?", studentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
		return
	}

	if !force {
		// Soft delete: toggle is_active = false
		student.IsActive = false
		student.IsManualOverride = true
		student.UpdatedAt = time.Now()
		if err := db.Save(&student).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menonaktifkan siswa: " + err.Error()})
			return
		}

		if config.RDB != nil {
			_ = config.RDB.Del(config.RedisCtx, "master:rombels", "dashboard:stats").Err()
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "Peserta didik berhasil dinonaktifkan (soft delete). Riwayat nilai tetap aman.",
		})
		return
	}

	// Hard delete verification
	var gradeCount int64
	db.Model(&models.Grade{}).Where("student_id = ?", studentID).Count(&gradeCount)
	if gradeCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Peserta didik sudah memiliki riwayat nilai rapor. Penghapusan permanen ditolak demi keamanan data integritas rapor.",
		})
		return
	}

	if err := db.Delete(&student).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus siswa permanen: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:rombels", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Peserta didik berhasil dihapus secara permanen",
	})
}
