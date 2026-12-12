package models

import (
	"time"
)

type ExtracurricularMaster struct {
	ID          string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	Nama        string    `gorm:"type:varchar(128);not null" json:"nama"`
	Kategori    string    `gorm:"type:varchar(64);default:'Pilihan'" json:"kategori"`
	PembinaID   *string   `gorm:"type:varchar(64);index" json:"pembina_id,omitempty"`
	Pembina     *User     `gorm:"foreignKey:PembinaID;references:ID" json:"pembina,omitempty"`
	Deskripsi   string    `gorm:"type:text" json:"deskripsi"`
	IsActive    bool      `gorm:"default:true" json:"is_active"`
	MemberCount int       `gorm:"-" json:"member_count,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (ExtracurricularMaster) TableName() string {
	return "extracurricular_masters"
}

type ExtracurricularMember struct {
	ID                string                 `gorm:"primaryKey;type:varchar(64)" json:"id"`
	ExtracurricularID string                 `gorm:"type:varchar(64);not null;index" json:"extracurricular_id"`
	Extracurricular   *ExtracurricularMaster `gorm:"foreignKey:ExtracurricularID;references:ID" json:"extracurricular,omitempty"`
	StudentID         string                 `gorm:"type:varchar(64);not null;index" json:"student_id"`
	Student           *Student               `gorm:"foreignKey:StudentID;references:ID" json:"student,omitempty"`
	SemesterID        string                 `gorm:"type:varchar(64);not null;index" json:"semester_id"`
	Semester          *Semester              `gorm:"foreignKey:SemesterID;references:ID" json:"semester,omitempty"`
	Predikat          string                 `gorm:"type:varchar(32);not null;default:'Baik'" json:"predikat"`
	Keterangan        string                 `gorm:"type:text" json:"keterangan"`
	InputBy           *string                `gorm:"type:varchar(64)" json:"input_by,omitempty"`
	InputUser         *User                  `gorm:"foreignKey:InputBy;references:ID" json:"input_user,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

func (ExtracurricularMember) TableName() string {
	return "extracurricular_members"
}
