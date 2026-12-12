package controllers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type DashboardController struct{}

func NewDashboardController() *DashboardController {
	return &DashboardController{}
}

func (ctrl *DashboardController) GetStats(c *gin.Context) {
	type DashboardStats struct {
		TotalTeachers  int64            `json:"total_teachers"`
		TotalStudents  int64            `json:"total_students"`
		TotalRombels   int64            `json:"total_rombels"`
		TotalSubjects  int64            `json:"total_subjects"`
		ActiveSemester *models.Semester `json:"active_semester"`
		MyAssignments  int64            `json:"my_assignments"`
		MyStudentReach int64            `json:"my_student_reach"`
	}

	db := config.DB.WithContext(c.Request.Context())

	stats, _, err := utils.CacheGetOrLoadCtx(c.Request.Context(), utils.CacheKeyDashboardStats, 5*time.Minute, func(ctx context.Context) (DashboardStats, error) {
		loadDB := config.DB.WithContext(ctx)
		var s DashboardStats
		if err := loadDB.Model(&models.User{}).Where("role = ?", models.RoleGuru).Count(&s.TotalTeachers).Error; err != nil {
			return DashboardStats{}, err
		}
		if err := loadDB.Model(&models.Student{}).Where("is_active = ?", true).Count(&s.TotalStudents).Error; err != nil {
			return DashboardStats{}, err
		}
		if err := loadDB.Model(&models.Rombel{}).Count(&s.TotalRombels).Error; err != nil {
			return DashboardStats{}, err
		}
		if err := loadDB.Model(&models.Subject{}).Count(&s.TotalSubjects).Error; err != nil {
			return DashboardStats{}, err
		}

		if activeSem, semErr := services.ResolveSemester(loadDB, ""); semErr == nil && activeSem != nil {
			s.ActiveSemester = activeSem
		}
		return s, nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memuat statistik dashboard",
		})
		return
	}

	// User-specific stats scoped to the active semester and non-ekskul classes
	userID, exists := c.Get("user_id")
	if exists {
		userIDStr, _ := userID.(string)
		assignQuery := db.Model(&models.TeachingAssignment{}).
			Joins("JOIN rombels ON rombels.id = teaching_assignments.rombel_id AND rombels.is_ekskul = ?", false).
			Where("teaching_assignments.guru_id = ?", userIDStr)
		if stats.ActiveSemester != nil && stats.ActiveSemester.ID != "" {
			assignQuery = assignQuery.Where(
				"(teaching_assignments.semester_id = ? OR teaching_assignments.semester_id = '' OR teaching_assignments.semester_id IS NULL)",
				stats.ActiveSemester.ID,
			)
		}
		var assignedRombelIDs []string
		if err := assignQuery.Pluck("teaching_assignments.rombel_id", &assignedRombelIDs).Error; err == nil {
			stats.MyAssignments = int64(len(assignedRombelIDs))

			rombelIDs := make([]string, 0, len(assignedRombelIDs))
			seen := make(map[string]bool, len(assignedRombelIDs))
			for _, rid := range assignedRombelIDs {
				if rid != "" && !seen[rid] {
					seen[rid] = true
					rombelIDs = append(rombelIDs, rid)
				}
			}
			var totalReach int64
			if len(rombelIDs) > 0 {
				db.Model(&models.Student{}).
					Where("rombel_id IN ? AND is_active = ?", rombelIDs, true).
					Count(&totalReach)
			}
			stats.MyStudentReach = totalReach
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"stats":  stats,
	})
}
