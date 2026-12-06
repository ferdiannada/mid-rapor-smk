package models

import (
	"time"
)

// K3Assignment maps a teacher (User) as Ketua Kompetensi Keahlian (K3) for a specific jurusan code.
type K3Assignment struct {
	ID          string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	GuruID      string    `gorm:"not null;index;type:varchar(64)" json:"guru_id"`
	Guru        *User     `gorm:"foreignKey:GuruID;references:ID" json:"guru,omitempty"`
	JurusanKode string    `gorm:"not null;index;type:varchar(64)" json:"jurusan_kode"`
	JurusanNama string    `gorm:"type:varchar(150);default:''" json:"jurusan_nama"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PklDudika stores industry/workplace partner (DUDIKA) master data.
type PklDudika struct {
	ID           string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	Nama         string    `gorm:"not null;type:varchar(255)" json:"nama"`
	Alamat       string    `gorm:"type:text;default:''" json:"alamat"`
	BidangUsaha  string    `gorm:"type:varchar(150);default:''" json:"bidang_usaha"`
	NamaPimpinan string    `gorm:"type:varchar(150);default:''" json:"nama_pimpinan"`
	Telepon      string    `gorm:"type:varchar(32);default:''" json:"telepon"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PklGroup represents a PKL placement group pairing one DUDIKA, one industry tutor, and one school supervisor.
type PklGroup struct {
	ID                 string           `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SemesterID         string           `gorm:"not null;index;type:varchar(64)" json:"semester_id"`
	Semester           *Semester        `gorm:"foreignKey:SemesterID;references:ID" json:"semester,omitempty"`
	JurusanKode        string           `gorm:"not null;index;type:varchar(64)" json:"jurusan_kode"`
	DudikaID           string           `gorm:"not null;type:varchar(64)" json:"dudika_id"`
	Dudika             *PklDudika       `gorm:"foreignKey:DudikaID;references:ID" json:"dudika,omitempty"`
	TutorDudikaNama    string           `gorm:"not null;type:varchar(255)" json:"tutor_dudika_nama"`
	TutorDudikaJabatan string           `gorm:"type:varchar(150);default:''" json:"tutor_dudika_jabatan"`
	PembimbingID       string           `gorm:"not null;index;type:varchar(64)" json:"pembimbing_id"`
	Pembimbing         *User            `gorm:"foreignKey:PembimbingID;references:ID" json:"pembimbing,omitempty"`
	TanggalMulai       string           `gorm:"type:varchar(32);default:''" json:"tanggal_mulai"`
	TanggalSelesai     string           `gorm:"type:varchar(32);default:''" json:"tanggal_selesai"`
	Catatan            string           `gorm:"type:text;default:''" json:"catatan"`
	CreatedBy          *string          `gorm:"type:varchar(64)" json:"created_by,omitempty"`
	Members            []PklGroupMember `gorm:"foreignKey:PklGroupID;references:ID" json:"members,omitempty"`
	MemberCount        int              `gorm:"-" json:"member_count"`
	GradedCount        int              `gorm:"-" json:"graded_count"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}

// PklGroupMember links a student to exactly one PklGroup per semester.
type PklGroupMember struct {
	ID         string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	PklGroupID string    `gorm:"not null;index;type:varchar(64)" json:"pkl_group_id"`
	PklGroup   *PklGroup `gorm:"foreignKey:PklGroupID;references:ID" json:"pkl_group,omitempty"`
	StudentID  string    `gorm:"not null;index;type:varchar(64)" json:"student_id"`
	Student    *Student  `gorm:"foreignKey:StudentID;references:ID" json:"student,omitempty"`
	SemesterID string    `gorm:"not null;index;type:varchar(64)" json:"semester_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// PklLearningObjective represents PKL Tujuan Pembelajaran (4 Kurikulum Merdeka elements per jurusan).
type PklLearningObjective struct {
	ID          string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JurusanKode string    `gorm:"not null;index;type:varchar(64)" json:"jurusan_kode"`
	Elemen      string    `gorm:"not null;type:varchar(255)" json:"elemen"`
	KodeTP      string    `gorm:"not null;type:varchar(32)" json:"kode_tp"`
	Deskripsi   string    `gorm:"not null;type:text" json:"deskripsi"`
	Urutan      int       `gorm:"default:1" json:"urutan"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PklGrade stores separate PKL assessment grades & competency narrative per student per semester.
type PklGrade struct {
	ID                string           `gorm:"primaryKey;type:varchar(64)" json:"id"`
	PklGroupID        string           `gorm:"not null;index;type:varchar(64)" json:"pkl_group_id"`
	PklGroup          *PklGroup        `gorm:"foreignKey:PklGroupID;references:ID" json:"pkl_group,omitempty"`
	StudentID         string           `gorm:"not null;index;type:varchar(64)" json:"student_id"`
	Student           *Student         `gorm:"foreignKey:StudentID;references:ID" json:"student,omitempty"`
	RombelID          string           `gorm:"not null;index;type:varchar(64)" json:"rombel_id"`
	Rombel            *Rombel          `gorm:"foreignKey:RombelID;references:ID" json:"rombel,omitempty"`
	SemesterID        string           `gorm:"not null;index;type:varchar(64)" json:"semester_id"`
	NilaiAkhir        float64          `gorm:"type:numeric(5,2);default:0" json:"nilai_akhir"`
	DeskripsiCapaian  string           `gorm:"type:text;default:''" json:"deskripsi_capaian"`
	Kokurikuler       string           `gorm:"type:text;default:''" json:"kokurikuler"`
	CatatanPembimbing string           `gorm:"type:text;default:''" json:"catatan_pembimbing"`
	InputBy           *string          `gorm:"type:varchar(64)" json:"input_by,omitempty"`
	GradeDetails      []PklGradeDetail `gorm:"foreignKey:PklGradeID;references:ID" json:"grade_details,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

// PklGradeDetail stores per-TP achievement score/checkmark for a student's PKL grade.
type PklGradeDetail struct {
	ID                     string                `gorm:"primaryKey;type:varchar(64)" json:"id"`
	PklGradeID             string                `gorm:"not null;index;type:varchar(64)" json:"pkl_grade_id"`
	PklLearningObjectiveID string                `gorm:"not null;index;type:varchar(64)" json:"pkl_learning_objective_id"`
	PklLearningObjective   *PklLearningObjective `gorm:"foreignKey:PklLearningObjectiveID;references:ID" json:"pkl_learning_objective,omitempty"`
	Nilai                  float64               `gorm:"type:numeric(5,2);default:0" json:"nilai"`
	CreatedAt              time.Time             `json:"created_at"`
	UpdatedAt              time.Time             `json:"updated_at"`
}
