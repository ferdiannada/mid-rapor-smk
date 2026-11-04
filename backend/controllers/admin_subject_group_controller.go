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
// MANAJEMEN KELOMPOK MATA PELAJARAN
// -------------------------------------------------------------

type ReorderSubjectGroupItem struct {
	Kode   string `json:"kode" binding:"required"`
	Urutan int    `json:"urutan"`
}

type ReorderSubjectGroupsInput struct {
	Orders []ReorderSubjectGroupItem `json:"orders" binding:"required"`
}

func (ctrl *AdminMasterController) ReorderSubjectGroups(c *gin.Context) {
	var input ReorderSubjectGroupsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data urutan kelompok tidak valid"})
		return
	}

	if len(input.Orders) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Daftar urutan kelompok kosong"})
		return
	}

	db := config.DB
	tx := db.Begin()

	// Single query batch update untuk subject_groups
	valParts := make([]string, 0, len(input.Orders))
	args := make([]interface{}, 0, len(input.Orders)*2)
	for _, item := range input.Orders {
		valParts = append(valParts, "(?::varchar, ?::int)")
		args = append(args, strings.TrimSpace(item.Kode), item.Urutan)
	}

	query := fmt.Sprintf(`
		UPDATE subject_groups AS sg
		SET urutan = v.urutan,
		    updated_at = NOW()
		FROM (VALUES %s) AS v(kode, urutan)
		WHERE LOWER(sg.kode) = LOWER(v.kode)
	`, strings.Join(valParts, ", "))

	if err := tx.Exec(query, args...).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan urutan kelompok: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan transaksi urutan kelompok: " + err.Error()})
		return
	}

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil memperbarui urutan %d kelompok mata pelajaran", len(input.Orders)),
	})
}

// SubjectGroupSummaryItem represents aggregate stats for subject groups
type SubjectGroupSummaryItem struct {
	Kode      string           `json:"kode"`
	Nama      string           `json:"nama"`
	Deskripsi string           `json:"deskripsi"`
	Urutan    int              `json:"urutan"`
	Count     int              `json:"count"`
	Subjects  []models.Subject `json:"subjects"`
}

func (ctrl *AdminMasterController) GetSubjectGroupsSummary(c *gin.Context) {
	db := config.DB

	var dbGroups []models.SubjectGroup
	_ = db.Order("urutan ASC, kode ASC").Find(&dbGroups).Error

	var subjects []models.Subject
	if err := db.Order("kelompok ASC, urutan ASC, nama ASC").Find(&subjects).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat mata pelajaran: " + err.Error()})
		return
	}

	subjectsMap := make(map[string][]models.Subject)
	for _, s := range subjects {
		k := strings.TrimSpace(s.Kelompok)
		if k == "" {
			k = "Lainnya"
		}
		subjectsMap[k] = append(subjectsMap[k], s)
	}

	result := make([]SubjectGroupSummaryItem, 0)
	handledKeys := make(map[string]bool)

	for _, dg := range dbGroups {
		handledKeys[dg.Kode] = true
		subs := subjectsMap[dg.Kode]
		if subs == nil {
			subs = []models.Subject{}
		}
		result = append(result, SubjectGroupSummaryItem{
			Kode:      dg.Kode,
			Nama:      dg.Nama,
			Deskripsi: dg.Deskripsi,
			Urutan:    dg.Urutan,
			Count:     len(subs),
			Subjects:  subs,
		})
	}

	for k, subs := range subjectsMap {
		if !handledKeys[k] {
			nama := "Kelompok " + k
			deskripsi := "Kelompok mata pelajaran kustom."
			if k == "Lainnya" {
				nama = "Belum Dikelompokkan"
				deskripsi = "Mata pelajaran yang belum ditentukan kelompoknya."
			}
			result = append(result, SubjectGroupSummaryItem{
				Kode:      k,
				Nama:      nama,
				Deskripsi: deskripsi,
				Urutan:    len(result) + 1,
				Count:     len(subs),
				Subjects:  subs,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"groups":         result,
		"total_subjects": len(subjects),
	})
}

type CreateSubjectGroupInput struct {
	Kode       string   `json:"kode" binding:"required"`
	Nama       string   `json:"nama" binding:"required"`
	Deskripsi  string   `json:"deskripsi"`
	Urutan     int      `json:"urutan"`
	SubjectIDs []string `json:"subject_ids"`
}

func (ctrl *AdminMasterController) CreateSubjectGroup(c *gin.Context) {
	var input CreateSubjectGroupInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kode dan nama kelompok wajib diisi"})
		return
	}

	kode := strings.TrimSpace(input.Kode)
	nama := strings.TrimSpace(input.Nama)
	if kode == "" || nama == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kode dan nama kelompok tidak boleh kosong"})
		return
	}

	db := config.DB

	var existing models.SubjectGroup
	if err := db.Where("LOWER(kode) = LOWER(?)", kode).First(&existing).Error; err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": fmt.Sprintf("Kelompok dengan kode '%s' sudah terdaftar", kode)})
		return
	}

	urutan := input.Urutan
	if urutan <= 0 {
		var maxUrutan int
		db.Model(&models.SubjectGroup{}).Select("COALESCE(MAX(urutan), 0)").Scan(&maxUrutan)
		urutan = maxUrutan + 1
	}

	group := models.SubjectGroup{
		Kode:      kode,
		Nama:      nama,
		Deskripsi: strings.TrimSpace(input.Deskripsi),
		Urutan:    urutan,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	tx := db.Begin()
	if err := tx.Create(&group).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan kelompok: " + err.Error()})
		return
	}

	if len(input.SubjectIDs) > 0 {
		if err := tx.Model(&models.Subject{}).
			Where("id IN ?", input.SubjectIDs).
			Updates(map[string]interface{}{
				"kelompok":           kode,
				"is_manual_override": true,
				"updated_at":         time.Now(),
			}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menugaskan mapel: " + err.Error()})
			return
		}
	}

	tx.Commit()

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusCreated, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Kelompok '%s' berhasil dibuat", group.Nama),
		"group":   group,
	})
}

type UpdateSubjectGroupInput struct {
	Kode      string `json:"kode"`
	Nama      string `json:"nama" binding:"required"`
	Deskripsi string `json:"deskripsi"`
	Urutan    *int   `json:"urutan"`
}

func (ctrl *AdminMasterController) UpdateSubjectGroup(c *gin.Context) {
	currentKode := strings.TrimSpace(c.Param("kode"))
	if currentKode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kode kelompok target wajib ditentukan"})
		return
	}

	var input UpdateSubjectGroupInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama kelompok wajib diisi"})
		return
	}

	nama := strings.TrimSpace(input.Nama)
	if nama == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama kelompok tidak boleh kosong"})
		return
	}

	db := config.DB

	var group models.SubjectGroup
	if err := db.Where("LOWER(kode) = LOWER(?)", currentKode).First(&group).Error; err != nil {
		group = models.SubjectGroup{
			Kode:      currentKode,
			Nama:      nama,
			Deskripsi: strings.TrimSpace(input.Deskripsi),
			Urutan:    1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		if err := db.Create(&group).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menginisialisasi kelompok: " + err.Error()})
			return
		}
	}

	newKode := strings.TrimSpace(input.Kode)
	if newKode == "" {
		newKode = group.Kode
	}

	urutan := group.Urutan
	if input.Urutan != nil {
		urutan = *input.Urutan
	}

	tx := db.Begin()

	if !strings.EqualFold(newKode, group.Kode) {
		var dupCount int64
		tx.Model(&models.SubjectGroup{}).Where("LOWER(kode) = LOWER(?) AND LOWER(kode) != LOWER(?)", newKode, group.Kode).Count(&dupCount)
		if dupCount > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": fmt.Sprintf("Kode '%s' sudah digunakan oleh kelompok lain", newKode)})
			return
		}

		if err := tx.Model(&models.Subject{}).
			Where("kelompok = ?", group.Kode).
			Updates(map[string]interface{}{
				"kelompok":   newKode,
				"updated_at": time.Now(),
			}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui kelompok pada mata pelajaran: " + err.Error()})
			return
		}

		if err := tx.Exec("UPDATE subject_groups SET kode = ?, nama = ?, deskripsi = ?, urutan = ?, updated_at = ? WHERE kode = ?",
			newKode, nama, strings.TrimSpace(input.Deskripsi), urutan, time.Now(), group.Kode).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui data kelompok: " + err.Error()})
			return
		}
		group.Kode = newKode
	} else {
		if err := tx.Model(&models.SubjectGroup{}).
			Where("kode = ?", group.Kode).
			Updates(map[string]interface{}{
				"nama":       nama,
				"deskripsi":  strings.TrimSpace(input.Deskripsi),
				"urutan":     urutan,
				"updated_at": time.Now(),
			}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui kelompok: " + err.Error()})
			return
		}
	}

	tx.Commit()

	group.Nama = nama
	group.Deskripsi = strings.TrimSpace(input.Deskripsi)
	group.Urutan = urutan

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Kelompok '%s' berhasil diperbarui", group.Nama),
		"group":   group,
	})
}

func (ctrl *AdminMasterController) DeleteSubjectGroup(c *gin.Context) {
	kode := strings.TrimSpace(c.Param("kode"))
	if kode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kode kelompok wajib ditentukan"})
		return
	}

	if strings.EqualFold(kode, "A") || strings.EqualFold(kode, "B") {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kelompok A dan B adalah muatan inti standar kurikulum dan tidak dapat dihapus"})
		return
	}

	targetKelompok := strings.TrimSpace(c.Query("target_kelompok"))
	if targetKelompok == "" {
		targetKelompok = "B"
	}

	db := config.DB
	tx := db.Begin()

	if err := tx.Model(&models.Subject{}).
		Where("kelompok = ?", kode).
		Updates(map[string]interface{}{
			"kelompok":   targetKelompok,
			"updated_at": time.Now(),
		}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memindahkan mata pelajaran: " + err.Error()})
		return
	}

	if err := tx.Where("kode = ?", kode).Delete(&models.SubjectGroup{}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus kelompok: " + err.Error()})
		return
	}

	tx.Commit()

	if config.RDB != nil {
		_ = config.RDB.Del(config.RedisCtx, "master:subjects", "dashboard:stats").Err()
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Kelompok '%s' berhasil dihapus. Mapel dialihkan ke Kelompok '%s'.", kode, targetKelompok),
	})
}
