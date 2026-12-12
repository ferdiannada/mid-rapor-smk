package controllers

import (
	"context"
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
	"rapor-smk-backend/utils"
)

type SemesterController struct{}

func NewSemesterController() *SemesterController {
	return &SemesterController{}
}

func (ctrl *SemesterController) ListSemesters(c *gin.Context) {
	semesters, _, err := utils.CacheGetOrLoadCtx(c.Request.Context(), utils.CacheKeySemestersList, 5*time.Minute, func(ctx context.Context) ([]models.Semester, error) {
		loadDB := config.DB.WithContext(ctx)
		var list []models.Semester
		if err := loadDB.Order("created_at DESC").Find(&list).Error; err != nil {
			return nil, err
		}
		return list, nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil daftar semester",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"semesters": semesters,
	})
}

type CreateSemesterInput struct {
	TahunAjaran string `json:"tahun_ajaran" binding:"required"`
	Semester    int    `json:"semester" binding:"required"`
	JenisRapor  string `json:"jenis_rapor"`
	IsActive    bool   `json:"is_active"`
}

func (ctrl *SemesterController) CreateSemester(c *gin.Context) {
	var input CreateSemesterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Tahun ajaran dan semester (1/2) wajib diisi",
		})
		return
	}

	jenisRapor := input.JenisRapor
	if jenisRapor == "" {
		jenisRapor = "mid"
	}

	db := config.DB.WithContext(c.Request.Context())
	newSemester := models.Semester{
		ID:          uuid.NewString(),
		TahunAjaran: strings.TrimSpace(input.TahunAjaran),
		Semester:    input.Semester,
		JenisRapor:  jenisRapor,
		IsActive:    input.IsActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		// Serialize semester activation/creation to prevent partial unique index race (SQLSTATE 23505)
		if err := utils.AcquireAdvisoryXactLock(tx, "semester:active"); err != nil {
			return err
		}
		if input.IsActive {
			if err := tx.Model(&models.Semester{}).Where("is_active = ?", true).Update("is_active", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&newSemester).Error
	})

	if err != nil {
		if utils.IsUniqueViolation(err) {
			c.JSON(http.StatusConflict, gin.H{
				"status":  "error",
				"message": "Semester untuk tahun ajaran, semester, dan jenis rapor tersebut sudah terdaftar",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal membuat semester baru",
		})
		return
	}

	utils.InvalidateSemesterCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  "Semester berhasil dibuat",
		"semester": newSemester,
	})
}

func (ctrl *SemesterController) ActivateSemester(c *gin.Context) {
	semesterID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var sem models.Semester
	errNotFound := errors.New("semester_not_found")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "semester:active"); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&sem, "id = ?", semesterID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}
		if err := tx.Model(&models.Semester{}).Where("is_active = ? AND id != ?", true, semesterID).Update("is_active", false).Error; err != nil {
			return err
		}
		res := tx.Model(&models.Semester{}).Where("id = ?", semesterID).Updates(map[string]interface{}{
			"is_active":  true,
			"updated_at": time.Now(),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNotFound
		}
		return nil
	})

	if err != nil {
		if errors.Is(err, errNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"status":  "error",
				"message": "Data semester tidak ditemukan",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengaktifkan semester",
		})
		return
	}

	utils.InvalidateSemesterCaches()
	sem.IsActive = true

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  fmt.Sprintf("Periode %s Semester %d (%s) - %s berhasil diaktifkan", sem.TahunAjaran, sem.Semester, sem.SemesterLabel(), sem.EventLabel()),
		"semester": sem,
	})
}

func (ctrl *SemesterController) DeleteSemester(c *gin.Context) {
	semesterID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	errNotFound := errors.New("semester_not_found")
	errActive := errors.New("semester_is_active")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "semester:active"); err != nil {
			return err
		}
		var target models.Semester
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&target, "id = ?", semesterID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}
		if target.IsActive {
			return errActive
		}
		return tx.Delete(&models.Semester{}, "id = ?", semesterID).Error
	})

	if err != nil {
		if errors.Is(err, errNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"status":  "error",
				"message": "Data semester tidak ditemukan",
			})
			return
		}
		if errors.Is(err, errActive) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Semester yang sedang aktif tidak dapat dihapus. Silakan aktifkan semester lain terlebih dahulu.",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal menghapus semester",
		})
		return
	}

	utils.InvalidateSemesterCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Semester berhasil dihapus",
	})
}
