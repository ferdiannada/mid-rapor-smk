package models

import (
	"strings"
	"time"
)

type Semester struct {
	ID          string    `gorm:"primaryKey;type:varchar(64)" json:"id"`     // UUID
	TahunAjaran string    `gorm:"not null" json:"tahun_ajaran"`              // contoh: "2024/2025"
	Semester    int       `gorm:"not null" json:"semester"`                  // 1 (Ganjil) atau 2 (Genap)
	JenisRapor  string    `gorm:"not null;default:'mid'" json:"jenis_rapor"` // "mid" atau "final"/"akhir"
	IsActive    bool      `gorm:"default:false" json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s Semester) IsFinal() bool {
	j := strings.ToLower(strings.TrimSpace(s.JenisRapor))
	return j == "final" || j == "akhir"
}

func (s Semester) EventLabel() string {
	if s.IsFinal() {
		return "Akhir Semester (SAS)"
	}
	return "Tengah Semester (STS)"
}

func (s Semester) SemesterLabel() string {
	if s.Semester == 2 {
		return "Genap"
	}
	return "Ganjil"
}
