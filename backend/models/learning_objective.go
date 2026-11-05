package models

import (
	"time"
)

type LearningObjective struct {
	ID        string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SubjectID string    `gorm:"not null;index" json:"subject_id"`
	Subject   *Subject  `gorm:"foreignKey:SubjectID;references:ID" json:"subject,omitempty"`
	GuruID    *string   `gorm:"type:varchar(64);index" json:"guru_id"`
	Guru      *User     `gorm:"foreignKey:GuruID;references:ID" json:"guru,omitempty"`
	Tingkat   int       `gorm:"default:0;index" json:"tingkat"` // 10, 11, 12, atau 0 (umum/semua)
	Fase      string    `gorm:"type:varchar(16)" json:"fase"`   // Fase E, Fase F
	KodeTP    string    `gorm:"not null;type:varchar(32)" json:"kode_tp"`
	Deskripsi string    `gorm:"not null;type:text" json:"deskripsi"`
	Urutan    int       `gorm:"default:1" json:"urutan"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
