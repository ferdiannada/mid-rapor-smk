package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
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

	db := config.DB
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

	var maxUrutan int
	db.Model(&models.Subject{}).Where("LOWER(kelompok) = LOWER(?)", kelompok).Select("COALESCE(MAX(urutan), 0)").Scan(&maxUrutan)

	// Generate clean ID
	slug := strings.ToLower(strings.ReplaceAll(cleanName, " ", "-"))
	subjectID := fmt.Sprintf("sub-%s", slug)

	// Check if already exists
	var existing models.Subject
	if err := db.First(&existing, "id = ?", subjectID).Error; err == nil {
		subjectID = fmt.Sprintf("sub-%s-%d", slug, time.Now().Unix()%1000)
	}

	subject := models.Subject{
		ID:               subjectID,
		Nama:             cleanName,
		Kelompok:         kelompok,
		Urutan:           maxUrutan + 1,
		IsManualOverride: true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := db.Create(&subject).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambahkan mata pelajaran: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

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

	db := config.DB
	var subject models.Subject
	if err := db.First(&subject, "id = ?", subjectID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Mata pelajaran tidak ditemukan"})
		return
	}

	subject.Nama = strings.TrimSpace(input.Nama)
	if strings.TrimSpace(input.Kelompok) != "" {
		subject.Kelompok = strings.TrimSpace(input.Kelompok)
	}
	subject.IsManualOverride = true
	subject.UpdatedAt = time.Now()

	if err := db.Save(&subject).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui mata pelajaran: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Mata pelajaran berhasil diperbarui",
		"subject": subject,
	})
}

func (ctrl *AdminMasterController) DeleteSubject(c *gin.Context) {
	subjectID := c.Param("id")
	db := config.DB

	var subject models.Subject
	if err := db.First(&subject, "id = ?", subjectID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Mata pelajaran tidak ditemukan"})
		return
	}

	// Verify no grades exist
	var gradeCount int64
	db.Model(&models.Grade{}).Where("subject_id = ?", subjectID).Count(&gradeCount)
	if gradeCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Mata pelajaran ini sudah memiliki riwayat nilai siswa. Penghapusan ditolak demi integritas rapor.",
		})
		return
	}

	// Clean up teaching assignments & TPs
	db.Where("subject_id = ?", subjectID).Delete(&models.TeachingAssignment{})
	db.Where("subject_id = ?", subjectID).Delete(&models.LearningObjective{})

	if err := db.Delete(&subject).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus mata pelajaran: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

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

	db := config.DB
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

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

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

	db := config.DB
	tx := db.Begin()

	// Single query batch update untuk PostgreSQL (VALUES syntax)
	valParts := make([]string, 0, len(input.Orders))
	args := make([]interface{}, 0, len(input.Orders)*3)
	for _, item := range input.Orders {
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
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan urutan mata pelajaran: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan transaksi urutan: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil memperbarui urutan %d mata pelajaran", len(input.Orders)),
	})
}
