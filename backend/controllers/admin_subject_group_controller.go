package controllers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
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

	// Deduplicate by lower-cased kode (last-wins) and sort deterministically to prevent deadlocks
	dedupOrders := make(map[string]ReorderSubjectGroupItem, len(input.Orders))
	for _, item := range input.Orders {
		k := strings.TrimSpace(item.Kode)
		if k == "" {
			continue
		}
		dedupOrders[strings.ToLower(k)] = ReorderSubjectGroupItem{Kode: k, Urutan: item.Urutan}
	}
	if len(dedupOrders) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Daftar urutan kelompok kosong"})
		return
	}

	sortedKeys := make([]string, 0, len(dedupOrders))
	for lk := range dedupOrders {
		sortedKeys = append(sortedKeys, lk)
	}
	sort.Strings(sortedKeys)

	db := config.DB.WithContext(c.Request.Context())
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "subject_groups:write"); err != nil {
			return err
		}

		// Lock target rows in deterministic primary-key order before bulk update
		var lockedCodes []string
		if err := tx.Model(&models.SubjectGroup{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("LOWER(kode) IN ?", sortedKeys).
			Order("kode ASC").
			Pluck("kode", &lockedCodes).Error; err != nil {
			return err
		}

		valParts := make([]string, 0, len(sortedKeys))
		args := make([]interface{}, 0, len(sortedKeys)*2)
		for _, lk := range sortedKeys {
			item := dedupOrders[lk]
			valParts = append(valParts, "(?::varchar, ?::int)")
			args = append(args, item.Kode, item.Urutan)
		}

		query := fmt.Sprintf(`
			UPDATE subject_groups AS sg
			SET urutan = v.urutan,
			    updated_at = NOW()
			FROM (VALUES %s) AS v(kode, urutan)
			WHERE LOWER(sg.kode) = LOWER(v.kode)
		`, strings.Join(valParts, ", "))

		return tx.Exec(query, args...).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan urutan kelompok: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil memperbarui urutan %d kelompok mata pelajaran", len(sortedKeys)),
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
	type cachedSummary struct {
		Groups        []SubjectGroupSummaryItem `json:"groups"`
		TotalSubjects int                       `json:"total_subjects"`
	}

	payload, _, err := utils.CacheGetOrLoadCtx(c.Request.Context(), utils.CacheKeySubjectGroupsSummary, 10*time.Minute, func(ctx context.Context) (cachedSummary, error) {
		loadDB := config.DB.WithContext(ctx)
		dbGroups, err := services.GetCachedSubjectGroups(loadDB)
		if err != nil {
			return cachedSummary{}, err
		}
		subjects, err := services.GetCachedMasterSubjects(loadDB)
		if err != nil {
			return cachedSummary{}, err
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

		return cachedSummary{
			Groups:        result,
			TotalSubjects: len(subjects),
		}, nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat kelompok mata pelajaran: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"groups":         payload.Groups,
		"total_subjects": payload.TotalSubjects,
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

	db := config.DB.WithContext(c.Request.Context())
	errDuplicateKode := errors.New("duplicate_group_kode")
	var group models.SubjectGroup

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "subject_groups:write"); err != nil {
			return err
		}

		var existing models.SubjectGroup
		if err := tx.Where("LOWER(kode) = LOWER(?)", kode).First(&existing).Error; err == nil {
			return errDuplicateKode
		}

		urutan := input.Urutan
		if urutan <= 0 {
			var maxUrutan int
			if err := tx.Model(&models.SubjectGroup{}).Select("COALESCE(MAX(urutan), 0)").Scan(&maxUrutan).Error; err != nil {
				return err
			}
			urutan = maxUrutan + 1
		}

		now := time.Now()
		group = models.SubjectGroup{
			Kode:      kode,
			Nama:      nama,
			Deskripsi: strings.TrimSpace(input.Deskripsi),
			Urutan:    urutan,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}

		if len(input.SubjectIDs) > 0 {
			if err := tx.Model(&models.Subject{}).
				Where("id IN ?", input.SubjectIDs).
				Updates(map[string]interface{}{
					"kelompok":           kode,
					"is_manual_override": true,
					"updated_at":         now,
				}).Error; err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, errDuplicateKode) || utils.IsUniqueViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": fmt.Sprintf("Kelompok dengan kode '%s' sudah terdaftar", kode)})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan kelompok: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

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

	db := config.DB.WithContext(c.Request.Context())
	var group models.SubjectGroup
	newKodeReq := strings.TrimSpace(input.Kode)
	errDuplicateKode := errors.New("duplicate_group_kode")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "subject_groups:write"); err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("LOWER(kode) = LOWER(?)", currentKode).First(&group).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// Initialize custom group atomically inside the same transaction (prevents orphan rows on rollback)
			group = models.SubjectGroup{
				Kode:      currentKode,
				Nama:      nama,
				Deskripsi: strings.TrimSpace(input.Deskripsi),
				Urutan:    1,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := tx.Create(&group).Error; err != nil {
				return err
			}
		}

		newKode := newKodeReq
		if newKode == "" {
			newKode = group.Kode
		}

		urutan := group.Urutan
		if input.Urutan != nil {
			urutan = *input.Urutan
		}

		if !strings.EqualFold(newKode, group.Kode) {
			var dupCount int64
			if err := tx.Model(&models.SubjectGroup{}).Where("LOWER(kode) = LOWER(?) AND LOWER(kode) != LOWER(?)", newKode, group.Kode).Count(&dupCount).Error; err != nil {
				return err
			}
			if dupCount > 0 {
				return errDuplicateKode
			}

			if err := tx.Model(&models.Subject{}).
				Where("kelompok = ?", group.Kode).
				Updates(map[string]interface{}{
					"kelompok":   newKode,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}

			if err := tx.Exec("UPDATE subject_groups SET kode = ?, nama = ?, deskripsi = ?, urutan = ?, updated_at = ? WHERE kode = ?",
				newKode, nama, strings.TrimSpace(input.Deskripsi), urutan, now, group.Kode).Error; err != nil {
				return err
			}
			group.Kode = newKode
		} else {
			if err := tx.Model(&models.SubjectGroup{}).
				Where("kode = ?", group.Kode).
				Updates(map[string]interface{}{
					"nama":       nama,
					"deskripsi":  strings.TrimSpace(input.Deskripsi),
					"urutan":     urutan,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}

		group.Nama = nama
		group.Deskripsi = strings.TrimSpace(input.Deskripsi)
		group.Urutan = urutan
		return nil
	})
	if err != nil {
		if errors.Is(err, errDuplicateKode) || utils.IsUniqueViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": fmt.Sprintf("Kode '%s' sudah digunakan oleh kelompok lain", newKodeReq)})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui kelompok: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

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

	db := config.DB.WithContext(c.Request.Context())
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "subject_groups:write"); err != nil {
			return err
		}

		if err := tx.Model(&models.Subject{}).
			Where("kelompok = ?", kode).
			Updates(map[string]interface{}{
				"kelompok":   targetKelompok,
				"updated_at": time.Now(),
			}).Error; err != nil {
			return err
		}

		return tx.Where("kode = ?", kode).Delete(&models.SubjectGroup{}).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus kelompok: " + err.Error()})
		return
	}

	utils.InvalidateSubjectCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Kelompok '%s' berhasil dihapus. Mapel dialihkan ke Kelompok '%s'.", kode, targetKelompok),
	})
}
