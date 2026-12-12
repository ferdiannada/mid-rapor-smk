package services

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

const (
	schoolProfileCacheTTL = 10 * time.Minute
	subjectGroupsCacheTTL = 10 * time.Minute
	masterSubjectsCacheTTL = 10 * time.Minute
)

type cachedSchoolProfilePayload struct {
	Found   bool                 `json:"found"`
	Profile models.SchoolProfile `json:"profile"`
}

// GetCachedSchoolProfile loads the active SchoolProfile via Redis/in-memory cache + singleflight.
// Real DB errors are returned and never cached.
func GetCachedSchoolProfile(db *gorm.DB) (*models.SchoolProfile, bool, error) {
	if db == nil {
		return nil, false, nil
	}

	payload, _, err := utils.CacheGetOrLoad(utils.CacheKeySchoolProfile, schoolProfileCacheTTL, func() (cachedSchoolProfilePayload, error) {
		var profile models.SchoolProfile
		err := db.Order("updated_at DESC").First(&profile).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return cachedSchoolProfilePayload{Found: false}, nil
			}
			return cachedSchoolProfilePayload{}, err
		}
		profile.SemesterFormat = models.NormalizeSemesterFormat(profile.SemesterFormat)
		return cachedSchoolProfilePayload{
			Found:   profile.ID != "",
			Profile: profile,
		}, nil
	})
	if err != nil {
		return nil, false, err
	}
	if !payload.Found {
		return nil, false, nil
	}
	p := payload.Profile
	return &p, true, nil
}

// GetCachedSubjectGroups loads all subject groups sorted by urutan/kode via cache + singleflight.
func GetCachedSubjectGroups(db *gorm.DB) ([]models.SubjectGroup, error) {
	if db == nil {
		return nil, nil
	}

	groups, _, err := utils.CacheGetOrLoad(utils.CacheKeySubjectGroups, subjectGroupsCacheTTL, func() ([]models.SubjectGroup, error) {
		var list []models.SubjectGroup
		if err := db.Order("urutan ASC, kode ASC").Find(&list).Error; err != nil {
			return nil, err
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return groups, nil
}

// GetCachedMasterSubjects loads all master subjects sorted by kelompok/urutan/nama via cache + singleflight.
func GetCachedMasterSubjects(db *gorm.DB) ([]models.Subject, error) {
	if db == nil {
		return nil, nil
	}

	subjects, _, err := utils.CacheGetOrLoad(utils.CacheKeySubjects, masterSubjectsCacheTTL, func() ([]models.Subject, error) {
		var list []models.Subject
		if err := db.Order("kelompok ASC, urutan ASC, nama ASC").Find(&list).Error; err != nil {
			return nil, err
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return subjects, nil
}
