package controllers

import (
	"fmt"
	"net/http"
	"sort"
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

// -------------------------------------------------------------
// MANAJEMEN PENUGASAN MENGAJAR
// -------------------------------------------------------------

type CreateTeachingAssignmentInput struct {
	GuruID       string   `json:"guru_id" binding:"required"`
	SubjectID    string   `json:"subject_id" binding:"required"`
	RombelID     string   `json:"rombel_id"`
	RombelIDs    []string `json:"rombel_ids"`
	JamPerMinggu int      `json:"jam_per_minggu"`
}

func (ctrl *AdminMasterController) CreateTeachingAssignment(c *gin.Context) {
	var input CreateTeachingAssignmentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Guru dan Mata Pelajaran wajib dipilih"})
		return
	}

	targetRombelIDs := make([]string, 0)
	seen := make(map[string]bool)

	if trimmed := strings.TrimSpace(input.RombelID); trimmed != "" && !seen[trimmed] {
		targetRombelIDs = append(targetRombelIDs, trimmed)
		seen[trimmed] = true
	}
	for _, rid := range input.RombelIDs {
		if trimmed := strings.TrimSpace(rid); trimmed != "" && !seen[trimmed] {
			targetRombelIDs = append(targetRombelIDs, trimmed)
			seen[trimmed] = true
		}
	}

	if len(targetRombelIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Minimal pilih satu rombongan belajar (kelas)"})
		return
	}

	sort.Strings(targetRombelIDs)

	db := config.DB.WithContext(c.Request.Context())
	now := time.Now()

	var createdAssignments []models.TeachingAssignment
	var skippedCount int

	err := db.Transaction(func(tx *gorm.DB) error {
		lockKey := fmt.Sprintf("ta:%s:%s", input.GuruID, input.SubjectID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return err
		}

		// Bulk check existing assignments for this (guru, subject) across all target rombels in 1 single query
		var existingList []models.TeachingAssignment
		if err := tx.Where("guru_id = ? AND subject_id = ? AND rombel_id IN ?", input.GuruID, input.SubjectID, targetRombelIDs).
			Find(&existingList).Error; err != nil {
			return err
		}

		existingMap := make(map[string]bool, len(existingList))
		for _, ex := range existingList {
			existingMap[ex.RombelID] = true
		}

		for _, rombelID := range targetRombelIDs {
			if existingMap[rombelID] {
				skippedCount++
				continue
			}

			assign := models.TeachingAssignment{
				ID:               uuid.NewString(),
				GuruID:           input.GuruID,
				SubjectID:        input.SubjectID,
				RombelID:         rombelID,
				JamPerMinggu:     input.JamPerMinggu,
				IsManualOverride: true,
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			createdAssignments = append(createdAssignments, assign)
		}

		if len(createdAssignments) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(createdAssignments, 100).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		if utils.IsForeignKeyViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Guru, mata pelajaran, atau rombel tidak ditemukan"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat penugasan mengajar: " + err.Error()})
		return
	}

	if len(createdAssignments) == 0 && skippedCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Semua kelas yang dipilih sudah memiliki penugasan untuk guru dan mata pelajaran ini",
		})
		return
	}

	utils.InvalidateAssignmentCaches()

	var msg string
	if len(createdAssignments) == 1 && skippedCount == 0 {
		msg = "Penugasan mengajar berhasil ditambahkan secara manual"
	} else if skippedCount > 0 {
		msg = fmt.Sprintf("%d penugasan mengajar berhasil ditambahkan (%d kelas dilewati karena sudah ada)", len(createdAssignments), skippedCount)
	} else {
		msg = fmt.Sprintf("%d penugasan mengajar berhasil ditambahkan", len(createdAssignments))
	}

	var firstAssign *models.TeachingAssignment
	if len(createdAssignments) > 0 {
		firstAssign = &createdAssignments[0]
	}

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"message":       msg,
		"assignment":    firstAssign,
		"assignments":   createdAssignments,
		"created_count": len(createdAssignments),
		"skipped_count": skippedCount,
	})
}

func (ctrl *AdminMasterController) DeleteTeachingAssignment(c *gin.Context) {
	assignID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	if err := db.Delete(&models.TeachingAssignment{}, "id = ?", assignID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus penugasan mengajar: " + err.Error()})
		return
	}

	utils.InvalidateAssignmentCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Penugasan mengajar berhasil dihapus",
	})
}
