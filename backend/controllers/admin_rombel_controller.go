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
	"rapor-smk-backend/utils"
)

// -------------------------------------------------------------
// MANAJEMEN ROMBEL & WALI KELAS
// -------------------------------------------------------------

type SetWaliKelasInput struct {
	WaliKelasID string `json:"wali_kelas_id"` // Boleh kosong jika lepas jabatan
}

func (ctrl *AdminMasterController) SetWaliKelas(c *gin.Context) {
	rombelID := c.Param("id")
	var input SetWaliKelasInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var rombel models.Rombel
	if err := db.First(&rombel, "id = ?", rombelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Rombel tidak ditemukan"})
		return
	}

	trimmedWali := strings.TrimSpace(input.WaliKelasID)
	if trimmedWali == "" {
		if err := db.Model(&models.Rombel{}).Where("id = ?", rombelID).Updates(map[string]interface{}{
			"wali_kelas_id":      nil,
			"is_manual_override": true,
			"updated_at":         time.Now(),
		}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengosongkan Wali Kelas: " + err.Error()})
			return
		}
		utils.InvalidateRombelCaches()
		rombel.WaliKelasID = ""
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "Wali Kelas berhasil dikosongkan",
			"rombel":  rombel,
		})
		return
	}

	var guru models.User
	if err := db.Select("id").First(&guru, "id = ?", trimmedWali).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Guru yang dipilih tidak ditemukan"})
		return
	}

	now := time.Now()
	res := db.Model(&models.Rombel{}).Where("id = ?", rombelID).Updates(map[string]interface{}{
		"wali_kelas_id":      trimmedWali,
		"is_manual_override": true,
		"updated_at":         now,
	})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui Wali Kelas: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Rombel tidak ditemukan"})
		return
	}

	rombel.WaliKelasID = trimmedWali
	rombel.IsManualOverride = true
	rombel.UpdatedAt = now

	utils.InvalidateRombelCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Wali Kelas berhasil diperbarui",
		"rombel":  rombel,
	})
}

func (ctrl *AdminMasterController) RemoveWaliKelas(c *gin.Context) {
	rombelID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())
	var rombel models.Rombel
	if err := db.First(&rombel, "id = ?", rombelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Rombel tidak ditemukan"})
		return
	}

	if rombel.WaliKelasID == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "Rombel ini belum memiliki penugasan wali kelas",
			"rombel":  rombel,
		})
		return
	}

	if err := db.Model(&models.Rombel{}).Where("id = ?", rombelID).Updates(map[string]interface{}{
		"wali_kelas_id":      nil,
		"is_manual_override": true,
		"updated_at":         time.Now(),
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan penugasan Wali Kelas: " + err.Error()})
		return
	}

	utils.InvalidateRombelCaches()

	rombel.WaliKelasID = ""
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Penugasan wali kelas berhasil dibatalkan",
		"rombel":  rombel,
	})
}

type CreateRombelInput struct {
	Name        string `json:"name" binding:"required"`
	Tingkat     int    `json:"tingkat" binding:"required"` // 10, 11, 12
	WaliKelasID string `json:"wali_kelas_id"`
}

func (ctrl *AdminMasterController) CreateRombel(c *gin.Context) {
	var input CreateRombelInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama rombel dan tingkat kelas wajib diisi"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	now := time.Now()
	// Use dedicated manual-rombel-<uuid> prefix so manual rombels never collide on name
	// and can never be targeted by mock-data cleanup predicates.
	rombelID := fmt.Sprintf("manual-rombel-%s", uuid.NewString())

	trimmedWali := strings.TrimSpace(input.WaliKelasID)
	if trimmedWali != "" {
		var guru models.User
		if err := db.Select("id").First(&guru, "id = ?", trimmedWali).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Guru wali kelas yang dipilih tidak ditemukan"})
			return
		}
	}

	rombel := models.Rombel{
		ID:               rombelID,
		Name:             strings.TrimSpace(input.Name),
		Tingkat:          input.Tingkat,
		WaliKelasID:      trimmedWali,
		IsManualOverride: true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	var err error
	if trimmedWali == "" {
		err = db.Omit("wali_kelas_id").Create(&rombel).Error
	} else {
		err = db.Create(&rombel).Error
	}

	if err != nil {
		if utils.IsForeignKeyViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Guru wali kelas yang dipilih tidak valid"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat rombel baru: " + err.Error()})
		return
	}

	utils.InvalidateRombelCaches()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Rombongan belajar baru berhasil dibuat secara manual",
		"rombel":  rombel,
	})
}
