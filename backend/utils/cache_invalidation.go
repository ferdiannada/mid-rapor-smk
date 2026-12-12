package utils

import (
	"math"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Canonical cache keys shared across controllers and services.
const (
	CacheKeyActiveSemester       = "master:semester:active"
	CacheKeySemesterByIDPrefix   = "master:semester:id:"
	CacheKeySemestersList        = "master:semesters:list"
	CacheKeySchoolProfile        = "master:school_profile"
	CacheKeySubjectGroups        = "master:subject_groups"
	CacheKeySubjectGroupsSummary = "master:subject_groups:summary"
	CacheKeySubjects             = "master:subjects"
	CacheKeyRombels              = "master:rombels"
	CacheKeyDashboardStats       = "dashboard:stats"
	CacheKeyGradeProgressPrefix  = "dashboard:grade-progress:v2:sem:"
	CacheKeyUserAuthPrefix       = "auth:user_state:"
	CacheKeyUserAuthVerPrefix    = "auth:user_ver:"
)

func CacheKeySemesterByID(id string) string {
	return CacheKeySemesterByIDPrefix + id
}

func CacheKeyGradeProgress(resolvedSemesterID string) string {
	return CacheKeyGradeProgressPrefix + resolvedSemesterID
}

func InvalidateSemesterCaches() {
	InvalidateCacheKeys(
		CacheKeyActiveSemester,
		CacheKeySemestersList,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeySemesterByIDPrefix)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateSchoolProfileCache() {
	InvalidateCacheKeys(CacheKeySchoolProfile)
}

func InvalidateSubjectCaches() {
	InvalidateCacheKeys(
		CacheKeySubjects,
		CacheKeySubjectGroups,
		CacheKeySubjectGroupsSummary,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateRombelCaches() {
	InvalidateCacheKeys(
		CacheKeyRombels,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateStudentCaches() {
	InvalidateCacheKeys(
		CacheKeyRombels,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateTeacherCaches() {
	InvalidateCacheKeys(
		CacheKeyRombels,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateAssignmentCaches() {
	InvalidateCacheKeys(CacheKeyDashboardStats)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
}

func InvalidateGradeCaches(semesterID string) {
	if semesterID != "" {
		InvalidateCacheKeys(
			CacheKeyGradeProgress(semesterID),
			CacheKeyGradeProgress(""),
		)
	} else {
		InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
	}
}

func InvalidateAllMasterCaches() {
	InvalidateCacheKeys(
		CacheKeyActiveSemester,
		CacheKeySemestersList,
		CacheKeySchoolProfile,
		CacheKeySubjectGroups,
		CacheKeySubjectGroupsSummary,
		CacheKeySubjects,
		CacheKeyRombels,
		CacheKeyDashboardStats,
	)
	InvalidateCachePrefix(CacheKeySemesterByIDPrefix)
	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)
	InvalidateCachePrefix(CacheKeyUserAuthPrefix)
}

// PaginationParams describes optional pagination extracted from HTTP query parameters.
type PaginationParams struct {
	Enabled bool
	Page    int
	Limit   int
	Offset  int
}

// PaginationMeta is returned alongside paginated responses.
type PaginationMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// ParsePagination parses optional ?page and ?limit query params (default limit 50, max 200).
// When neither parameter is provided, Enabled is false so legacy clients still receive full lists.
func ParsePagination(c *gin.Context) PaginationParams {
	pageStr := c.Query("page")
	limitStr := c.Query("limit")
	if pageStr == "" && limitStr == "" {
		return PaginationParams{Enabled: false}
	}

	page := 1
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}

	limit := 50
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}
	if limit > 200 {
		limit = 200
	}

	return PaginationParams{
		Enabled: true,
		Page:    page,
		Limit:   limit,
		Offset:  (page - 1) * limit,
	}
}

func BuildPaginationMeta(p PaginationParams, total int64) PaginationMeta {
	totalPages := 1
	if p.Limit > 0 && total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(p.Limit)))
	}
	return PaginationMeta{
		Page:       p.Page,
		Limit:      p.Limit,
		Total:      total,
		TotalPages: totalPages,
	}
}
