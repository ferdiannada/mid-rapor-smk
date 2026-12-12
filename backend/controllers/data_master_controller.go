package controllers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type DataMasterController struct{}

func NewDataMasterController() *DataMasterController {
	return &DataMasterController{}
}

func (ctrl *DataMasterController) GetRombels(c *gin.Context) {
	rombels, cached, err := utils.CacheGetOrLoadCtx(c.Request.Context(), utils.CacheKeyRombels, 10*time.Minute, func(ctx context.Context) ([]models.Rombel, error) {
		loadDB := config.DB.WithContext(ctx)
		var list []models.Rombel
		if err := loadDB.Preload("WaliKelas", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id, name, email, nip_nik, role")
		}).Order("tingkat ASC, name ASC").Find(&list).Error; err != nil {
			return nil, err
		}

		// Compute active student count per rombel via bulk GROUP BY (errors are never cached)
		type RombelCount struct {
			RombelID string `gorm:"column:rombel_id"`
			Count    int64  `gorm:"column:count"`
		}
		var counts []RombelCount
		if err := loadDB.Model(&models.Student{}).
			Select("rombel_id, count(*) as count").
			Where("is_active = ?", true).
			Group("rombel_id").
			Scan(&counts).Error; err != nil {
			return nil, err
		}

		countMap := make(map[string]int64, len(counts))
		for _, rc := range counts {
			countMap[rc.RombelID] = rc.Count
		}

		for i := range list {
			list[i].StudentCount = countMap[list[i].ID]
		}
		return list, nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data rombel",
		})
		return
	}

	resp := gin.H{
		"status":  "success",
		"rombels": rombels,
	}
	if cached {
		resp["cached"] = true
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *DataMasterController) GetRombelStudents(c *gin.Context) {
	rombelID := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var students []models.Student
	query := db.Where("rombel_id = ?", rombelID)
	if c.Query("include_inactive") != "true" {
		query = query.Where("is_active = ?", true)
	}
	if err := query.Order("name ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data peserta didik",
		})
		return
	}

	var rombel models.Rombel
	_ = db.Preload("WaliKelas", func(tx *gorm.DB) *gorm.DB {
		return tx.Select("id, name, email, nip_nik, role")
	}).First(&rombel, "id = ?", rombelID)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"rombel":   rombel,
		"students": students,
		"count":    len(students),
	})
}

type SubjectWithTPCount struct {
	models.Subject
	LearningObjectiveCount int64 `json:"learning_objective_count"`
}

func (ctrl *DataMasterController) GetSubjects(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	subjects, err := services.GetCachedMasterSubjects(db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data mata pelajaran",
		})
		return
	}

	// Compute learning objectives count per subject via bulk GROUP BY (eliminates N+1 query)
	type SubjectTPCount struct {
		SubjectID string `gorm:"column:subject_id"`
		Count     int64  `gorm:"column:count"`
	}
	var tpCounts []SubjectTPCount
	tpQuery := db.Model(&models.LearningObjective{}).
		Select("subject_id, count(*) as count")

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")
	if userRole == string(models.RoleGuru) && userID != nil {
		tpQuery = tpQuery.Where("guru_id = ?", userID)
	}

	if err := tpQuery.Group("subject_id").Scan(&tpCounts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal menghitung tujuan pembelajaran",
		})
		return
	}

	tpCountMap := make(map[string]int64, len(tpCounts))
	for _, tc := range tpCounts {
		tpCountMap[tc.SubjectID] = tc.Count
	}

	result := make([]SubjectWithTPCount, len(subjects))
	for i := range subjects {
		result[i].Subject = subjects[i]
		result[i].LearningObjectiveCount = tpCountMap[subjects[i].ID]
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"subjects": result,
	})
}

func (ctrl *DataMasterController) GetTeachingAssignments(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	pag := utils.ParsePagination(c)

	query := db.Model(&models.TeachingAssignment{})
	var total int64
	if pag.Enabled {
		if err := query.Count(&total).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": "Gagal menghitung data penugasan mengajar",
			})
			return
		}
		query = query.Limit(pag.Limit).Offset(pag.Offset)
	}

	var assignments []models.TeachingAssignment
	if err := query.
		Preload("Guru", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, email, nip_nik, role") }).
		Preload("Subject").
		Preload("Rombel").
		Order("created_at DESC").
		Find(&assignments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data penugasan mengajar",
		})
		return
	}

	resp := gin.H{
		"status":      "success",
		"assignments": assignments,
	}
	if pag.Enabled {
		resp["pagination"] = utils.BuildPaginationMeta(pag, total)
	}
	c.JSON(http.StatusOK, resp)
}

func (ctrl *DataMasterController) GetMyTeachingAssignments(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userIDStr, ok := userID.(string)
	if !ok || userIDStr == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var assignments []models.TeachingAssignment
	if err := db.Where("guru_id = ?", userIDStr).Preload("Subject").Preload("Rombel").Order("created_at DESC").Find(&assignments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data penugasan mengajar Anda",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"assignments": assignments,
	})
}
