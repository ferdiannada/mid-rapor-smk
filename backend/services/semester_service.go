package services

import (
	"errors"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

// ResolveSemester mengambil semester berdasarkan ID atau semester aktif jika ID kosong.
// Mengembalikan error jika semester yang diminta atau semester aktif tidak ditemukan.
func ResolveSemester(db *gorm.DB, reqSemID string) (*models.Semester, error) {
	if db == nil {
		return nil, errors.New("database connection is nil")
	}

	var sem models.Semester
	if reqSemID != "" {
		if err := db.Where("id = ?", reqSemID).First(&sem).Error; err != nil {
			return nil, err
		}
	} else {
		if err := db.Where("is_active = ?", true).First(&sem).Error; err != nil {
			return nil, err
		}
	}
	return &sem, nil
}
