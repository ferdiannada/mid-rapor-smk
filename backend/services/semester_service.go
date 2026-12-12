package services

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

const (
	activeSemesterCacheTTL = 5 * time.Minute
	semesterByIDCacheTTL   = 10 * time.Minute
)

// ResolveSemester mengambil semester berdasarkan ID atau semester aktif jika ID kosong,
// dengan caching Redis/in-memory + singleflight (error tidak pernah di-cache).
func ResolveSemester(db *gorm.DB, reqSemID string) (*models.Semester, error) {
	if db == nil {
		return nil, errors.New("database connection is nil")
	}

	cacheKey := utils.CacheKeyActiveSemester
	ttl := activeSemesterCacheTTL
	if reqSemID != "" {
		cacheKey = utils.CacheKeySemesterByID(reqSemID)
		ttl = semesterByIDCacheTTL
	}

	sem, _, err := utils.CacheGetOrLoad(cacheKey, ttl, func() (models.Semester, error) {
		var s models.Semester
		if reqSemID != "" {
			if err := db.Where("id = ?", reqSemID).First(&s).Error; err != nil {
				return models.Semester{}, err
			}
		} else {
			if err := db.Where("is_active = ?", true).First(&s).Error; err != nil {
				return models.Semester{}, err
			}
		}
		return s, nil
	})
	if err != nil {
		return nil, err
	}
	return &sem, nil
}
