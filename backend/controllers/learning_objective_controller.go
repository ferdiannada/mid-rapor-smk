package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

type LearningObjectiveController struct{}

func NewLearningObjectiveController() *LearningObjectiveController {
	return &LearningObjectiveController{}
}

// verifyTeacherSubjectOrAdmin checks that user is Admin OR teaches this subject
func verifyTeacherSubjectOrAdmin(db *gorm.DB, c *gin.Context, subjectID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return false
	}
	var allowed bool
	if err := db.Raw("SELECT EXISTS(SELECT 1 FROM teaching_assignments WHERE guru_id = ? AND subject_id = ?)", userID, subjectID).Scan(&allowed).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memverifikasi penugasan mata pelajaran",
		})
		return false
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: Anda tidak ditugaskan mengajar mata pelajaran ini",
		})
		return false
	}
	return true
}

func (ctrl *LearningObjectiveController) GetBySubject(c *gin.Context) {
	subjectID := c.Param("id")
	tingkatStr := c.Query("tingkat")
	var tingkat int
	if tingkatStr != "" {
		tingkat, _ = strconv.Atoi(tingkatStr)
	}
	db := config.DB.WithContext(c.Request.Context())

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")

	var tps []models.LearningObjective

	if userRole == string(models.RoleGuru) && userID != nil {
		// Single query combining teacher-owned and global fallback TPs (replaces up to 4 sequential queries)
		userIDStr, _ := userID.(string)
		var allCandidates []models.LearningObjective
		if err := db.Where("subject_id = ? AND (guru_id = ? OR guru_id IS NULL OR guru_id = '')", subjectID, userIDStr).
			Order("tingkat ASC, urutan ASC, kode_tp ASC").
			Find(&allCandidates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": "Gagal mengambil data tujuan pembelajaran",
			})
			return
		}

		var guruExact, guruGeneral, guruAll []models.LearningObjective
		var globalExact, globalGeneral, globalAll []models.LearningObjective

		for _, tp := range allCandidates {
			isTeacherOwned := tp.GuruID != nil && *tp.GuruID == userIDStr
			if isTeacherOwned {
				guruAll = append(guruAll, tp)
				if tingkat > 0 {
					if tp.Tingkat == tingkat {
						guruExact = append(guruExact, tp)
					} else if tp.Tingkat == 0 {
						guruGeneral = append(guruGeneral, tp)
					}
				}
			} else {
				globalAll = append(globalAll, tp)
				if tingkat > 0 {
					if tp.Tingkat == tingkat {
						globalExact = append(globalExact, tp)
					} else if tp.Tingkat == 0 {
						globalGeneral = append(globalGeneral, tp)
					}
				}
			}
		}

		if tingkat > 0 {
			switch {
			case len(guruExact) > 0:
				tps = guruExact
			case len(guruGeneral) > 0:
				tps = guruGeneral
			case len(globalExact) > 0:
				tps = globalExact
			default:
				tps = globalGeneral
			}
		} else {
			if len(guruAll) > 0 {
				tps = guruAll
			} else {
				tps = globalAll
			}
		}
		if tps == nil {
			tps = []models.LearningObjective{}
		}
	} else {
		// Admin: dapat memfilter dengan query param ?guru_id=... dan ?tingkat=... atau melihat semua
		guruIDParam := c.Query("guru_id")
		query := db.Where("subject_id = ?", subjectID)
		if guruIDParam != "" {
			if guruIDParam == "global" {
				query = query.Where("guru_id IS NULL OR guru_id = ''")
			} else {
				query = query.Where("guru_id = ?", guruIDParam)
			}
		}
		if tingkat > 0 {
			query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", tingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{tingkat},
				}})
		} else {
			query = query.Order("tingkat ASC, urutan ASC, kode_tp ASC")
		}
		if err := query.Preload("Guru", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id, name, email, role")
		}).Find(&tps).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": "Gagal mengambil data tujuan pembelajaran",
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":              "success",
		"learning_objectives": tps,
		"count":               len(tps),
	})
}

type CreateTPInput struct {
	KodeTP    string  `json:"kode_tp" binding:"required"`
	Deskripsi string  `json:"deskripsi" binding:"required"`
	Urutan    int     `json:"urutan"`
	GuruID    *string `json:"guru_id"`
	Tingkat   int     `json:"tingkat"`
	Fase      string  `json:"fase"`
}

func (ctrl *LearningObjectiveController) Create(c *gin.Context) {
	subjectID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	if !verifyTeacherSubjectOrAdmin(db, c, subjectID) {
		return
	}

	var input CreateTPInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Kode TP dan Deskripsi wajib diisi",
		})
		return
	}

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")

	var guruID *string
	if userRole == string(models.RoleGuru) {
		if uid, ok := userID.(string); ok && uid != "" {
			guruID = &uid
		}
	} else if input.GuruID != nil && *input.GuruID != "" {
		guruID = input.GuruID
	}

	urutan := input.Urutan
	if urutan <= 0 {
		urutan = 1
	}

	fase := input.Fase
	if input.Tingkat == 10 && fase == "" {
		fase = "Fase E"
	} else if input.Tingkat >= 11 && fase == "" {
		fase = "Fase F"
	}

	// Validasi kode TP unik per guru, subject, dan tingkat
	var dupCount int64
	dupQuery := db.Model(&models.LearningObjective{}).
		Where("subject_id = ? AND kode_tp = ? AND tingkat = ?", subjectID, input.KodeTP, input.Tingkat)
	if guruID != nil && *guruID != "" {
		dupQuery = dupQuery.Where("guru_id = ?", *guruID)
	} else {
		dupQuery = dupQuery.Where("guru_id IS NULL OR guru_id = ''")
	}
	dupQuery.Count(&dupCount)
	if dupCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Kode TP '" + input.KodeTP + "' sudah pernah Anda gunakan pada kelas tingkat ini",
		})
		return
	}

	tp := models.LearningObjective{
		ID:        uuid.NewString(),
		SubjectID: subjectID,
		GuruID:    guruID,
		Tingkat:   input.Tingkat,
		Fase:      fase,
		KodeTP:    input.KodeTP,
		Deskripsi: input.Deskripsi,
		Urutan:    urutan,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := db.Create(&tp).Error; err != nil {
		if utils.IsUniqueViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Kode TP '" + input.KodeTP + "' sudah pernah Anda gunakan pada kelas tingkat ini",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal menambahkan Tujuan Pembelajaran: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"message":            "Tujuan Pembelajaran berhasil ditambahkan",
		"learning_objective": tp,
	})
}

type UpdateTPInput struct {
	KodeTP    string `json:"kode_tp"`
	Deskripsi string `json:"deskripsi"`
	Urutan    int    `json:"urutan"`
	Tingkat   int    `json:"tingkat"`
	Fase      string `json:"fase"`
}

func (ctrl *LearningObjectiveController) Update(c *gin.Context) {
	tpID := c.Param("id")
	var input UpdateTPInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var tp models.LearningObjective
	if err := db.First(&tp, "id = ?", tpID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Tujuan Pembelajaran tidak ditemukan"})
		return
	}

	if !verifyTeacherSubjectOrAdmin(db, c, tp.SubjectID) {
		return
	}

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")

	errNotFound := errors.New("tp_not_found")
	errForbiddenSystem := errors.New("tp_forbidden_system")
	errForbiddenOwner := errors.New("tp_forbidden_owner")
	errDuplicateKode := errors.New("tp_duplicate_kode")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&tp, "id = ?", tpID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}

		// Jika guru, pastikan hanya mengedit TP miliknya sendiri
		if userRole != string(models.RoleAdmin) {
			if tp.GuruID == nil || *tp.GuruID == "" {
				return errForbiddenSystem
			}
			if userID == nil || *tp.GuruID != userID.(string) {
				return errForbiddenOwner
			}
		}

		updates := map[string]interface{}{
			"updated_at": time.Now(),
		}

		if input.KodeTP != "" && (input.KodeTP != tp.KodeTP || (input.Tingkat > 0 && input.Tingkat != tp.Tingkat)) {
			checkTingkat := tp.Tingkat
			if input.Tingkat > 0 {
				checkTingkat = input.Tingkat
			}
			var dupCount int64
			dupQuery := tx.Model(&models.LearningObjective{}).
				Where("id != ? AND subject_id = ? AND kode_tp = ? AND tingkat = ?", tp.ID, tp.SubjectID, input.KodeTP, checkTingkat)
			if tp.GuruID != nil && *tp.GuruID != "" {
				dupQuery = dupQuery.Where("guru_id = ?", *tp.GuruID)
			} else {
				dupQuery = dupQuery.Where("guru_id IS NULL OR guru_id = ''")
			}
			if err := dupQuery.Count(&dupCount).Error; err != nil {
				return err
			}
			if dupCount > 0 {
				return errDuplicateKode
			}
			updates["kode_tp"] = input.KodeTP
			tp.KodeTP = input.KodeTP
		}

		if input.Deskripsi != "" {
			updates["deskripsi"] = input.Deskripsi
			tp.Deskripsi = input.Deskripsi
		}
		if input.Urutan > 0 {
			updates["urutan"] = input.Urutan
			tp.Urutan = input.Urutan
		}
		if input.Tingkat > 0 {
			updates["tingkat"] = input.Tingkat
			tp.Tingkat = input.Tingkat
			fase := input.Fase
			if fase == "" {
				if input.Tingkat == 10 {
					fase = "Fase E"
				} else {
					fase = "Fase F"
				}
			}
			updates["fase"] = fase
			tp.Fase = fase
		} else if input.Fase != "" {
			updates["fase"] = input.Fase
			tp.Fase = input.Fase
		}

		res := tx.Model(&models.LearningObjective{}).Where("id = ?", tpID).Updates(updates)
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
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Tujuan Pembelajaran tidak ditemukan"})
			return
		}
		if errors.Is(err, errForbiddenSystem) {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Tujuan Pembelajaran bawaan sistem tidak dapat diubah oleh guru. Silakan tambahkan TP mandiri baru.",
			})
			return
		}
		if errors.Is(err, errForbiddenOwner) {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Anda hanya dapat mengubah Tujuan Pembelajaran milik Anda sendiri",
			})
			return
		}
		if errors.Is(err, errDuplicateKode) || utils.IsUniqueViolation(err) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Kode TP '" + input.KodeTP + "' sudah pernah Anda gunakan pada kelas tingkat ini",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui Tujuan Pembelajaran"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"message":            "Tujuan Pembelajaran berhasil diperbarui",
		"learning_objective": tp,
	})
}

func (ctrl *LearningObjectiveController) Delete(c *gin.Context) {
	tpID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var tp models.LearningObjective
	if err := db.First(&tp, "id = ?", tpID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Tujuan Pembelajaran tidak ditemukan"})
		return
	}

	if !verifyTeacherSubjectOrAdmin(db, c, tp.SubjectID) {
		return
	}

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")

	// Jika guru, pastikan hanya menghapus TP miliknya sendiri
	if userRole != string(models.RoleAdmin) {
		if tp.GuruID == nil || *tp.GuruID == "" {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Tujuan Pembelajaran bawaan sistem tidak dapat dihapus oleh guru.",
			})
			return
		}
		if userID == nil || *tp.GuruID != userID.(string) {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Anda hanya dapat menghapus Tujuan Pembelajaran milik Anda sendiri",
			})
			return
		}
	}

	if err := db.Delete(&tp).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus Tujuan Pembelajaran"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Tujuan Pembelajaran berhasil dihapus",
	})
}
