package controllers

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

const (
	maxSchoolProfileBodyBytes = 7 * 1024 * 1024 // Allows 2x 2MB base64 logos (~5.4MB) + metadata fields
	maxSchoolLogoDataURLLen   = 3 * 1024 * 1024 // ~2.25MB binary image encoded in base64
	maxLogoUploadBodyBytes    = 3 * 1024 * 1024 // Hard cap before Gin multipart parser buffers 32MiB
)

type SchoolController struct{}

func NewSchoolController() *SchoolController {
	return &SchoolController{}
}

// GetProfile retrieves the active school identity profile (Redis/singleflight cached + ETag / 304 support)
func (ctrl *SchoolController) GetProfile(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	var profile models.SchoolProfile

	cachedProfile, found, err := services.GetCachedSchoolProfile(db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memuat profil identitas sekolah",
		})
		return
	}

	if found && cachedProfile != nil {
		profile = *cachedProfile
	} else {
		profile = models.SchoolProfile{
			ID:                "default",
			NamaSekolah:       "SMK NEGERI 1 KOTA",
			NPSN:              "20108921",
			BentukPendidikan:  "SMK",
			StatusSekolah:     "Negeri",
			Alamat:            "Jl. Pendidikan No. 45, Kompleks Edukasi",
			KabupatenKota:     "Jakarta",
			Provinsi:          "DKI Jakarta",
			KopBaris1:         "PEMERINTAH PROVINSI DAERAH KHUSUS IBUKOTA JAKARTA",
			KopBaris2:         "DINAS PENDIDIKAN",
			KepalaSekolahNama: "Drs. H. Mulyadi, M.Pd.",
			KepalaSekolahNIP:  "196805121994031004",
			TitimangsaTempat:  "Jakarta",
			SemesterFormat:    models.SemesterFormatTieredLabel,
		}
	}

	profile.SemesterFormat = models.NormalizeSemesterFormat(profile.SemesterFormat)
	if c.Query("include_logos") == "false" {
		profile.LogoKiri = ""
		profile.LogoKanan = ""
	}

	// Compute stable ETag so repeat fetches skip transferring multi-MB base64 logos
	payloadBytes, _ := json.Marshal(profile)
	sum := sha256.Sum256(payloadBytes)
	etag := fmt.Sprintf("\"%s\"", hex.EncodeToString(sum[:16]))

	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, max-age=300, must-revalidate")
	if strings.TrimSpace(c.GetHeader("If-None-Match")) == etag {
		c.Status(http.StatusNotModified)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"profile": profile,
	})
}

// UpdateProfile updates or creates the school profile
func (ctrl *SchoolController) UpdateProfile(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSchoolProfileBodyBytes)

	db := config.DB.WithContext(c.Request.Context())
	var input models.SchoolProfile

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Format data tidak valid atau ukuran payload melebihi batas: " + err.Error(),
		})
		return
	}

	namaSekolah := strings.TrimSpace(input.NamaSekolah)
	if namaSekolah == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nama sekolah wajib diisi",
		})
		return
	}

	npsn := strings.TrimSpace(input.NPSN)
	if npsn == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "NPSN wajib diisi",
		})
		return
	}

	input.NamaSekolah = namaSekolah
	input.NPSN = npsn
	input.SemesterFormat = models.NormalizeSemesterFormat(input.SemesterFormat)

	// Validate logo URLs and enforce size cap to block XSS, SSRF, and oversized TOAST bloat
	if strings.TrimSpace(input.LogoKiri) != "" {
		if len(input.LogoKiri) > maxSchoolLogoDataURLLen {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"status":  "error",
				"message": "Ukuran data logo kiri melebihi batas maksimal 2 MB.",
			})
			return
		}
		cleanLogo := utils.SanitizeLogoURL(input.LogoKiri)
		if cleanLogo == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Format URL logo kiri tidak valid. Gunakan gambar PNG, JPEG, atau WEBP.",
			})
			return
		}
		input.LogoKiri = cleanLogo
	}
	if strings.TrimSpace(input.LogoKanan) != "" {
		if len(input.LogoKanan) > maxSchoolLogoDataURLLen {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"status":  "error",
				"message": "Ukuran data logo kanan melebihi batas maksimal 2 MB.",
			})
			return
		}
		cleanLogo := utils.SanitizeLogoURL(input.LogoKanan)
		if cleanLogo == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Format URL logo kanan tidak valid. Gunakan gambar PNG, JPEG, atau WEBP.",
			})
			return
		}
		input.LogoKanan = cleanLogo
	}

	currentUserID, _ := c.Get("user_id")
	currentUserIDStr, _ := currentUserID.(string)

	var existing models.SchoolProfile
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := utils.AcquireAdvisoryXactLock(tx, "school_profile:write"); err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("updated_at DESC").First(&existing).Error; err != nil {
			input.ID = "default"
			input.CreatedAt = now
			input.UpdatedAt = now
			input.UpdatedBy = currentUserIDStr
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"nama_sekolah", "npsn", "nss", "bentuk_pendidikan", "status_sekolah",
					"alamat", "desa_kelurahan", "kecamatan", "kabupaten_kota", "provinsi",
					"kode_pos", "telepon", "email", "website",
					"kop_baris_1", "kop_baris_2", "kop_baris_3", "logo_kiri", "logo_kanan",
					"kepala_sekolah_nama", "kepala_sekolah_nip", "titimangsa_tempat",
					"tanggal_rapor_pts", "tanggal_rapor_pas", "semester_format",
					"updated_at", "updated_by",
				}),
			}).Create(&input).Error; err != nil {
				return err
			}
			existing = input
			return nil
		}

		input.ID = existing.ID
		input.CreatedAt = existing.CreatedAt
		input.UpdatedAt = now
		input.UpdatedBy = currentUserIDStr
		if err := tx.Model(&models.SchoolProfile{}).Where("id = ?", existing.ID).Select("*").Omit("id", "created_at").Updates(&input).Error; err != nil {
			return err
		}
		existing = input
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memperbarui identitas sekolah: " + err.Error(),
		})
		return
	}

	utils.InvalidateSchoolProfileCache()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Identitas sekolah berhasil diperbarui",
		"profile": existing,
	})
}

// UploadLogo handles direct image upload and returns a data URL
func (ctrl *SchoolController) UploadLogo(c *gin.Context) {
	// Cap raw request body before Gin parses multipart form (prevents 32MiB memory spikes)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxLogoUploadBodyBytes)

	fileHeader, err := c.FormFile("logo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "File logo tidak ditemukan dalam request",
		})
		return
	}

	if fileHeader.Size > 2*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Ukuran file logo maksimal 2 MB",
		})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal membuka file logo",
		})
		return
	}
	defer file.Close()

	const maxLogoBytes = 2 * 1024 * 1024
	fileBytes, err := io.ReadAll(io.LimitReader(file, maxLogoBytes+1))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal membaca isi file logo",
		})
		return
	}
	if len(fileBytes) > maxLogoBytes {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Ukuran file logo maksimal 2 MB",
		})
		return
	}

	// Strictly detect real raster image MIME via magic bytes (blocks SVG/HTML XSS payloads)
	mimeType := http.DetectContentType(fileBytes)
	allowedMimes := map[string]bool{
		"image/png":  true,
		"image/jpeg": true,
		"image/webp": true,
	}

	if !allowedMimes[mimeType] {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Format file tidak didukung (%s). Gunakan gambar PNG, JPEG, atau WEBP.", mimeType),
		})
		return
	}

	base64Encoded := base64.StdEncoding.EncodeToString(fileBytes)
	dataURL := fmt.Sprintf("data:%s;base64,%s", mimeType, base64Encoded)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  "Logo berhasil diproses",
		"data_url": dataURL,
	})
}
