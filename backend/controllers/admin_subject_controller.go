package controllers

import (
	"errors"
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
// MANAJEMEN MATA PELAJARAN (SUBJECT)
// -------------------------------------------------------------

type CreateSubjectInput struct {
	Nama     string `json:"nama" binding:"required"`
	Kelompok string `json:"kelompok"` // A, B, C, Mulok, dll
}

func (ctrl *AdminMasterController) CreateSubject(c *gin.Context) {
	var input CreateSubjectInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama mata pelajaran wajib diisi"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	now := time.Now()
	cleanName := strings.TrimSpace(input.Nama)
	kelompok := strings.TrimSpace(input.Kelompok)
	if kelompok == "" {
		var firstGroup models.SubjectGroup
		if err := db.Order("urutan ASC, kode ASC").First(&firstGroup).Error; err == nil && firstGroup.Kode != "" {
			kelompok = firstGroup.Kode
		} else {
			kelompok = "B"
		}
	}

	var subject models.Subject
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "subjects:order:"+strings.ToLower(kelompok)); err != nil {
			return err
		}

		var maxUrutan int
		if err := tx.Model(&models.Subject{}).Where("LOWER(kelompok) = LOWER(?)", kelompok).Select("COALESCE(MAX(urutan), 0)").Scan(&maxUrutan).Error; err != nil {
			return err
		}

		// Generate collision-free ID (uses UUID suffix when slug already exists)
		slug := strings.ToLower(strings.ReplaceAll(cleanName, " ", "-"))
		subjectID := fmt.Sprintf("sub-%s", slug)
		if len(subjectID) > 54 {
			subjectID = subjectID[:54]
		}

		var existing int64
		if err := tx.Model(&models.Subject{}).Where("id = ?", subjectID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			subjectID = fmt.Sprintf("%s-%s", subjectID, uuid.NewString()[:8])
		}

		subject = models.Subject{
			ID:               subjectID,
			Nama:             cleanName,
			Kelompok:         kelompok,
			Urutan:           maxUrutan + 1,
			IsManualOverride: true,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		return tx.Create(&subject).Error
	})
	if err != nil {
		if utils.IsUniqueViolation(err) {
			c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "Mata pelajaran dengan ID tersebut sudah ada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambahkan mata pelajaran: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Mata pelajaran baru berhasil ditambahkan secara manual",
		"subject": subject,
	})
}

type UpdateSubjectInput struct {
	Nama     string `json:"nama" binding:"required"`
	Kelompok string `json:"kelompok"`
}

func (ctrl *AdminMasterController) UpdateSubject(c *gin.Context) {
	subjectID := c.Param("id")
	var input UpdateSubjectInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama mata pelajaran wajib diisi"})
		return
	}

	updates := map[string]interface{}{
		"nama":               strings.TrimSpace(input.Nama),
		"is_manual_override": true,
		"updated_at":         time.Now(),
	}
	if strings.TrimSpace(input.Kelompok) != "" {
		updates["kelompok"] = strings.TrimSpace(input.Kelompok)
	}

	db := config.DB.WithContext(c.Request.Context())
	res := db.Model(&models.Subject{}).Where("id = ?", subjectID).Updates(updates)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui mata pelajaran: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Mata pelajaran tidak ditemukan"})
		return
	}

	var subject models.Subject
	_ = db.First(&subject, "id = ?", subjectID).Error

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Mata pelajaran berhasil diperbarui",
		"subject": subject,
	})
}

func (ctrl *AdminMasterController) DeleteSubject(c *gin.Context) {
	subjectID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	errNotFound := errors.New("subject_not_found")
	errHasGrades := errors.New("subject_has_grades")

	// Atomic check-and-delete inside a single transaction with row lock on subject
	err := db.Transaction(func(tx *gorm.DB) error {
		var subject models.Subject
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&subject, "id = ?", subjectID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}

		var hasGrade int
		if err := tx.Raw("SELECT 1 FROM grades WHERE subject_id = ? LIMIT 1", subjectID).Scan(&hasGrade).Error; err != nil {
			return err
		}
		if hasGrade == 1 {
			return errHasGrades
		}

		if err := tx.Where("subject_id = ?", subjectID).Delete(&models.TeachingAssignment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("subject_id = ?", subjectID).Delete(&models.LearningObjective{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Subject{}, "id = ?", subjectID).Error
	})
	if err != nil {
		if errors.Is(err, errNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Mata pelajaran tidak ditemukan"})
			return
		}
		if errors.Is(err, errHasGrades) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Mata pelajaran ini sudah memiliki riwayat nilai siswa. Penghapusan ditolak demi integritas rapor.",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus mata pelajaran: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Mata pelajaran berhasil dihapus",
	})
}

// BulkUpdateSubjectKelompokInput represents payload for bulk assigning subject groups
type BulkUpdateSubjectKelompokInput struct {
	SubjectIDs []string `json:"subject_ids" binding:"required"`
	Kelompok   string   `json:"kelompok" binding:"required"`
}

func (ctrl *AdminMasterController) BulkUpdateSubjectKelompok(c *gin.Context) {
	var input BulkUpdateSubjectKelompokInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Daftar ID mata pelajaran dan kelompok tujuan wajib diisi"})
		return
	}

	if len(input.SubjectIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Pilih setidaknya satu mata pelajaran"})
		return
	}

	targetKelompok := strings.TrimSpace(input.Kelompok)
	if targetKelompok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama kelompok tujuan tidak boleh kosong"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	result := db.Model(&models.Subject{}).
		Where("id IN ?", input.SubjectIDs).
		Updates(map[string]interface{}{
			"kelompok":           targetKelompok,
			"is_manual_override": true,
			"updated_at":         time.Now(),
		})

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui kelompok mata pelajaran: " + result.Error.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":          "success",
		"message":         fmt.Sprintf("%d mata pelajaran berhasil dipindahkan ke Kelompok %s", result.RowsAffected, targetKelompok),
		"updated_count":   result.RowsAffected,
		"target_kelompok": targetKelompok,
	})
}

// ReorderSubjectItem represents single subject order payload
type ReorderSubjectItem struct {
	ID       string  `json:"id" binding:"required"`
	Urutan   int     `json:"urutan"`
	Kelompok *string `json:"kelompok"`
}

type ReorderSubjectsInput struct {
	Orders []ReorderSubjectItem `json:"orders" binding:"required"`
}

func (ctrl *AdminMasterController) ReorderSubjects(c *gin.Context) {
	var input ReorderSubjectsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data urutan mata pelajaran tidak valid"})
		return
	}

	if len(input.Orders) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Daftar urutan mata pelajaran kosong"})
		return
	}

	// Deduplicate by ID (last-wins) and sort IDs deterministically to prevent deadlocks (SQLSTATE 40P01)
	dedupOrders := make(map[string]ReorderSubjectItem, len(input.Orders))
	for _, item := range input.Orders {
		dedupOrders[item.ID] = item
	}
	sortedIDs := make([]string, 0, len(dedupOrders))
	for id := range dedupOrders {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	db := config.DB.WithContext(c.Request.Context())
	if err := db.Transaction(func(tx *gorm.DB) error {
		// Lock target rows in primary-key order before bulk UPDATE
		var lockedIDs []string
		if err := tx.Model(&models.Subject{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id IN ?", sortedIDs).
			Order("id ASC").
			Pluck("id", &lockedIDs).Error; err != nil {
			return err
		}

		// Chunk VALUES updates safely (<= 500 items per statement, well below PG's 65,535 bind parameter limit)
		const chunkSize = 500
		for start := 0; start < len(sortedIDs); start += chunkSize {
			end := start + chunkSize
			if end > len(sortedIDs) {
				end = len(sortedIDs)
			}
			chunk := sortedIDs[start:end]
			valParts := make([]string, 0, len(chunk))
			args := make([]interface{}, 0, len(chunk)*3)
			for _, id := range chunk {
				item := dedupOrders[id]
				valParts = append(valParts, "(?::varchar, ?::int, ?::varchar)")
				var kelompokVal interface{}
				if item.Kelompok != nil && strings.TrimSpace(*item.Kelompok) != "" {
					kelompokVal = strings.TrimSpace(*item.Kelompok)
				}
				args = append(args, item.ID, item.Urutan, kelompokVal)
			}

			query := fmt.Sprintf(`
				UPDATE subjects AS s
				SET urutan = v.urutan,
				    kelompok = COALESCE(v.kelompok, s.kelompok),
				    is_manual_override = CASE WHEN v.kelompok IS NOT NULL THEN true ELSE s.is_manual_override END,
				    updated_at = NOW()
				FROM (VALUES %s) AS v(id, urutan, kelompok)
				WHERE s.id = v.id
			`, strings.Join(valParts, ", "))

			if err := tx.Exec(query, args...).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan urutan mata pelajaran: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil memperbarui urutan %d mata pelajaran", len(sortedIDs)),
	})
}
