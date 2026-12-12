package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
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

	db := config.DB.WithContext(c.Request.Context())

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

	utils.InvalidateStudentCaches()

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

	updates := map[string]interface{}{
		"is_manual_override": true,
		"updated_at":         time.Now(),
	}
	if strings.TrimSpace(input.Name) != "" {
		updates["name"] = strings.TrimSpace(input.Name)
	}
	if input.Nisn != "" {
		updates["nisn"] = strings.TrimSpace(input.Nisn)
	}
	if input.Nis != "" {
		updates["nis"] = strings.TrimSpace(input.Nis)
	}
	if input.JenisKelamin != "" {
		updates["jenis_kelamin"] = input.JenisKelamin
	}
	if input.TempatLahir != "" {
		updates["tempat_lahir"] = strings.TrimSpace(input.TempatLahir)
	}
	if input.TanggalLahir != "" {
		updates["tanggal_lahir"] = strings.TrimSpace(input.TanggalLahir)
	}
	if input.IsActive != nil {
		updates["is_active"] = *input.IsActive
	}

	db := config.DB.WithContext(c.Request.Context())
	res := db.Model(&models.Student{}).Where("id = ?", studentID).Updates(updates)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan perubahan siswa: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
		return
	}

	var student models.Student
	_ = db.First(&student, "id = ?", studentID).Error

	utils.InvalidateStudentCaches()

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

	db := config.DB.WithContext(c.Request.Context())
	var student models.Student
	var targetRombel models.Rombel
	var activeSemID string

	errNotFoundStudent := errors.New("student_not_found")
	errNotFoundRombel := errors.New("rombel_not_found")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&student, "id = ?", studentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFoundStudent
			}
			return err
		}

		if err := tx.First(&targetRombel, "id = ?", input.TargetRombelID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFoundRombel
			}
			return err
		}

		now := time.Now()
		if err := tx.Model(&models.Student{}).Where("id = ?", studentID).Updates(map[string]interface{}{
			"rombel_id":          input.TargetRombelID,
			"is_manual_override": true,
			"updated_at":         now,
		}).Error; err != nil {
			return err
		}
		student.RombelID = input.TargetRombelID
		student.IsManualOverride = true
		student.UpdatedAt = now

		// Keep active-semester assessments aligned with the student's new rombel
		// so batch grade/attendance/wali-note upserts and report exports stay consistent.
		if sem, semErr := services.ResolveSemester(tx, ""); semErr == nil && sem != nil {
			activeSemID = sem.ID
			if err := tx.Model(&models.Grade{}).
				Where("student_id = ? AND semester_id = ?", studentID, sem.ID).
				Updates(map[string]interface{}{"rombel_id": input.TargetRombelID, "updated_at": now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Attendance{}).
				Where("student_id = ? AND semester_id = ?", studentID, sem.ID).
				Updates(map[string]interface{}{"rombel_id": input.TargetRombelID, "updated_at": now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.WaliKelasNote{}).
				Where("student_id = ? AND semester_id = ?", studentID, sem.ID).
				Updates(map[string]interface{}{"rombel_id": input.TargetRombelID, "updated_at": now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Extracurricular{}).
				Where("student_id = ? AND semester_id = ?", studentID, sem.ID).
				Updates(map[string]interface{}{"rombel_id": input.TargetRombelID, "updated_at": now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.PklGrade{}).
				Where("student_id = ? AND semester_id = ?", studentID, sem.ID).
				Updates(map[string]interface{}{"rombel_id": input.TargetRombelID, "updated_at": now}).Error; err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, errNotFoundStudent) {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
			return
		}
		if errors.Is(err, errNotFoundRombel) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Rombel tujuan tidak ditemukan"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memindahkan rombel siswa: " + err.Error()})
		return
	}

	utils.InvalidateStudentCaches()
	if activeSemID != "" {
		utils.InvalidateGradeCaches(activeSemID)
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
	db := config.DB.WithContext(c.Request.Context())

	if !force {
		// Soft delete: targeted update prevents overwriting concurrent edits or resurrecting deleted rows
		res := db.Model(&models.Student{}).Where("id = ?", studentID).Updates(map[string]interface{}{
			"is_active":          false,
			"is_manual_override": true,
			"updated_at":         time.Now(),
		})
		if res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menonaktifkan siswa: " + res.Error.Error()})
			return
		}
		if res.RowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
			return
		}

		utils.InvalidateStudentCaches()

		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "Peserta didik berhasil dinonaktifkan (soft delete). Riwayat nilai tetap aman.",
		})
		return
	}

	// Hard delete inside transaction with row lock on student so concurrent grade saves cannot be silently cascaded
	errNotFound := errors.New("student_not_found")
	errHasGrades := errors.New("student_has_grades")

	err := db.Transaction(func(tx *gorm.DB) error {
		var student models.Student
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&student, "id = ?", studentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}

		var hasGrade int
		if err := tx.Raw("SELECT 1 FROM grades WHERE student_id = ? LIMIT 1", studentID).Scan(&hasGrade).Error; err != nil {
			return err
		}
		if hasGrade == 1 {
			return errHasGrades
		}

		var hasPklGrade int
		if err := tx.Raw("SELECT 1 FROM pkl_grades WHERE student_id = ? LIMIT 1", studentID).Scan(&hasPklGrade).Error; err != nil {
			return err
		}
		if hasPklGrade == 1 {
			return errHasGrades
		}

		return tx.Delete(&models.Student{}, "id = ?", studentID).Error
	})
	if err != nil {
		if errors.Is(err, errNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Peserta didik tidak ditemukan"})
			return
		}
		if errors.Is(err, errHasGrades) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Peserta didik sudah memiliki riwayat nilai rapor. Penghapusan permanen ditolak demi keamanan data integritas rapor.",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus siswa permanen: " + err.Error()})
		return
	}

	utils.InvalidateStudentCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Peserta didik berhasil dihapus secara permanen",
	})
}
