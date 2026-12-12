package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type ExtracurricularController struct{}

func NewExtracurricularController() *ExtracurricularController {
	return &ExtracurricularController{}
}

func normalizeOptionalUserID(id *string) *string {
	if id == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*id)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func preloadPembinaLite(tx *gorm.DB) *gorm.DB {
	return tx.Select("id, name, email, nip_nik, role")
}

func (ctrl *ExtracurricularController) ListMasters(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	semesterID := c.Query("semester_id")

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var masters []models.ExtracurricularMaster
	if err := db.Preload("Pembina", preloadPembinaLite).Order("nama ASC").Find(&masters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data master ekskul: " + err.Error()})
		return
	}

	type memberCountResult struct {
		ExtracurricularID string
		Count             int
	}
	var counts []memberCountResult
	db.Model(&models.ExtracurricularMember{}).
		Select("extracurricular_id, count(*) as count").
		Where("semester_id = ?", sem.ID).
		Group("extracurricular_id").
		Scan(&counts)

	countMap := make(map[string]int, len(counts))
	for _, cnt := range counts {
		countMap[cnt.ExtracurricularID] = cnt.Count
	}

	for i := range masters {
		masters[i].MemberCount = countMap[masters[i].ID]
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"ekskuls":  masters,
	})
}

type CreateMasterInput struct {
	Nama      string  `json:"nama" binding:"required"`
	Kategori  string  `json:"kategori"`
	PembinaID *string `json:"pembina_id"`
	Deskripsi string  `json:"deskripsi"`
	IsActive  *bool   `json:"is_active"`
}

func (ctrl *ExtracurricularController) CreateMaster(c *gin.Context) {
	var input CreateMasterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	namaClean := strings.TrimSpace(input.Nama)
	if namaClean == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama kegiatan ekstrakurikuler wajib diisi"})
		return
	}

	kategori := "Pilihan"
	if strings.TrimSpace(input.Kategori) != "" {
		kategori = strings.TrimSpace(input.Kategori)
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	db := config.DB.WithContext(c.Request.Context())
	master := models.ExtracurricularMaster{
		ID:        uuid.New().String(),
		Nama:      namaClean,
		Kategori:  kategori,
		PembinaID: normalizeOptionalUserID(input.PembinaID),
		Deskripsi: input.Deskripsi,
		IsActive:  isActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := db.Create(&master).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat master ekskul: " + err.Error()})
		return
	}

	if master.PembinaID != nil && *master.PembinaID != "" {
		db.Preload("Pembina", preloadPembinaLite).First(&master, "id = ?", master.ID)
	}

	c.JSON(http.StatusCreated, gin.H{
		"status":  "success",
		"message": "Kegiatan ekstrakurikuler berhasil ditambahkan",
		"ekskul":  master,
	})
}

func (ctrl *ExtracurricularController) UpdateMaster(c *gin.Context) {
	id := c.Param("id")
	var input CreateMasterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var master models.ExtracurricularMaster
	if err := db.Where("id = ?", id).First(&master).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Master ekskul tidak ditemukan"})
		return
	}

	if strings.TrimSpace(input.Nama) != "" {
		master.Nama = strings.TrimSpace(input.Nama)
	}
	if strings.TrimSpace(input.Kategori) != "" {
		master.Kategori = strings.TrimSpace(input.Kategori)
	}
	master.PembinaID = normalizeOptionalUserID(input.PembinaID)
	master.Deskripsi = input.Deskripsi
	if input.IsActive != nil {
		master.IsActive = *input.IsActive
	}
	master.UpdatedAt = time.Now()

	if err := db.Save(&master).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update master ekskul: " + err.Error()})
		return
	}

	db.Preload("Pembina", preloadPembinaLite).First(&master, "id = ?", master.ID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Kegiatan ekstrakurikuler berhasil diperbarui",
		"ekskul":  master,
	})
}

func (ctrl *ExtracurricularController) DeleteMaster(c *gin.Context) {
	id := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var master models.ExtracurricularMaster
	if err := db.Where("id = ?", id).First(&master).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Master ekskul tidak ditemukan"})
		return
	}

	if err := db.Delete(&master).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus master ekskul: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Kegiatan ekstrakurikuler berhasil dihapus",
	})
}

func (ctrl *ExtracurricularController) GetMyEkskuls(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")
	semesterID := c.Query("semester_id")

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var masters []models.ExtracurricularMaster
	query := db.Preload("Pembina", preloadPembinaLite).Where("is_active = true")

	if userRole != string(models.RoleAdmin) {
		if uidStr, ok := userID.(string); ok && uidStr != "" {
			query = query.Where("pembina_id = ?", uidStr)
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
			return
		}
	}

	if err := query.Order("nama ASC").Find(&masters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data ekskul: " + err.Error()})
		return
	}

	type countRes struct {
		ExtracurricularID string
		Count             int
	}
	var counts []countRes
	db.Model(&models.ExtracurricularMember{}).
		Select("extracurricular_id, count(*) as count").
		Where("semester_id = ?", sem.ID).
		Group("extracurricular_id").
		Scan(&counts)

	countMap := make(map[string]int, len(counts))
	for _, cnt := range counts {
		countMap[cnt.ExtracurricularID] = cnt.Count
	}

	for i := range masters {
		masters[i].MemberCount = countMap[masters[i].ID]
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"ekskuls":  masters,
	})
}

type EkskulMemberResponse struct {
	ID                string `json:"id"`
	ExtracurricularID string `json:"extracurricular_id"`
	StudentID         string `json:"student_id"`
	StudentName       string `json:"student_name"`
	NISN              string `json:"nisn"`
	NIS               string `json:"nis"`
	JenisKelamin      string `json:"jenis_kelamin"`
	RombelID          string `json:"rombel_id"`
	RombelName        string `json:"rombel_name"`
	Tingkat           int    `json:"tingkat"`
	Predikat          string `json:"predikat"`
	Keterangan        string `json:"keterangan"`
	UpdatedAt         string `json:"updated_at"`
}

func verifyPembinaAccess(db *gorm.DB, c *gin.Context, ekskulID string) (*models.ExtracurricularMaster, bool) {
	var master models.ExtracurricularMaster
	if err := db.Preload("Pembina", preloadPembinaLite).Where("id = ?", ekskulID).First(&master).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Kegiatan ekstrakurikuler tidak ditemukan"})
		return nil, false
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return &master, true
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return nil, false
	}

	uidStr, _ := userID.(string)
	if master.PembinaID == nil || *master.PembinaID != uidStr {
		c.JSON(http.StatusForbidden, gin.H{"status": "error", "message": "Akses ditolak: Anda bukan pembina dari kegiatan ekstrakurikuler ini"})
		return nil, false
	}

	return &master, true
}

func (ctrl *ExtracurricularController) GetEkskulMembers(c *gin.Context) {
	ekskulID := c.Param("id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	master, ok := verifyPembinaAccess(db, c, ekskulID)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var members []models.ExtracurricularMember
	if err := db.Preload("Student").
		Preload("Student.Rombel").
		Where("extracurricular_id = ? AND semester_id = ?", ekskulID, sem.ID).
		Find(&members).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data anggota: " + err.Error()})
		return
	}

	results := make([]EkskulMemberResponse, 0, len(members))
	for _, m := range members {
		var sName, nisn, nis, jk, rID, rName string
		var tingkat int
		if m.Student != nil {
			sName = m.Student.Name
			nisn = m.Student.Nisn
			nis = m.Student.Nis
			jk = m.Student.JenisKelamin
			rID = m.Student.RombelID
			if m.Student.Rombel != nil {
				rName = m.Student.Rombel.Name
				tingkat = m.Student.Rombel.Tingkat
			}
		}

		results = append(results, EkskulMemberResponse{
			ID:                m.ID,
			ExtracurricularID: m.ExtracurricularID,
			StudentID:         m.StudentID,
			StudentName:       sName,
			NISN:              nisn,
			NIS:               nis,
			JenisKelamin:      jk,
			RombelID:          rID,
			RombelName:        rName,
			Tingkat:           tingkat,
			Predikat:          m.Predikat,
			Keterangan:        m.Keterangan,
			UpdatedAt:         m.UpdatedAt.Format(time.RFC3339),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"ekskul":   master,
		"semester": sem,
		"members":  results,
	})
}

type AddMembersInput struct {
	StudentIDs []string `json:"student_ids" binding:"required"`
	SemesterID string   `json:"semester_id"`
}

func (ctrl *ExtracurricularController) AddMembers(c *gin.Context) {
	ekskulID := c.Param("id")
	var input AddMembersInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	if len(input.StudentIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Daftar siswa tidak boleh kosong"})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	_, ok := verifyPembinaAccess(db, c, ekskulID)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, input.SemesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var currentUserID *string
	if u, exists := c.Get("user_id"); exists {
		uid := u.(string)
		currentUserID = &uid
	}

	now := time.Now()
	newMembers := make([]models.ExtracurricularMember, 0, len(input.StudentIDs))
	for _, sID := range input.StudentIDs {
		if strings.TrimSpace(sID) == "" {
			continue
		}
		newMembers = append(newMembers, models.ExtracurricularMember{
			ID:                uuid.New().String(),
			ExtracurricularID: ekskulID,
			StudentID:         sID,
			SemesterID:        sem.ID,
			Predikat:          "Baik",
			Keterangan:        "Aktif mengikuti kegiatan ekstrakurikuler.",
			InputBy:           currentUserID,
			CreatedAt:         now,
			UpdatedAt:         now,
		})
	}

	if len(newMembers) > 0 {
		err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "extracurricular_id"}, {Name: "student_id"}, {Name: "semester_id"}},
			DoNothing: true,
		}).CreateInBatches(newMembers, 100).Error

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambahkan anggota ekskul: " + err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil mendaftarkan %d siswa ke ekstrakurikuler", len(newMembers)),
	})
}

func (ctrl *ExtracurricularController) RemoveMember(c *gin.Context) {
	ekskulID := c.Param("id")
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	_, ok := verifyPembinaAccess(db, c, ekskulID)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	if err := db.Where("extracurricular_id = ? AND student_id = ? AND semester_id = ?", ekskulID, studentID, sem.ID).
		Delete(&models.ExtracurricularMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus anggota: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Siswa berhasil dikeluarkan dari kegiatan ekstrakurikuler",
	})
}

type GradeInputItem struct {
	StudentID  string `json:"student_id" binding:"required"`
	Predikat   string `json:"predikat" binding:"required"`
	Keterangan string `json:"keterangan"`
}

type BatchSaveEkskulGradesInput struct {
	SemesterID string           `json:"semester_id"`
	Grades     []GradeInputItem `json:"grades" binding:"required"`
}

func (ctrl *ExtracurricularController) BatchSaveGrades(c *gin.Context) {
	ekskulID := c.Param("id")
	var input BatchSaveEkskulGradesInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	_, ok := verifyPembinaAccess(db, c, ekskulID)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, input.SemesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var currentUserID *string
	if u, exists := c.Get("user_id"); exists {
		uid := u.(string)
		currentUserID = &uid
	}

	now := time.Now()
	membersToSave := make([]models.ExtracurricularMember, 0, len(input.Grades))
	for _, g := range input.Grades {
		predikat := strings.TrimSpace(g.Predikat)
		if predikat == "" {
			predikat = "Baik"
		}
		membersToSave = append(membersToSave, models.ExtracurricularMember{
			ID:                uuid.New().String(),
			ExtracurricularID: ekskulID,
			StudentID:         g.StudentID,
			SemesterID:        sem.ID,
			Predikat:          predikat,
			Keterangan:        strings.TrimSpace(g.Keterangan),
			InputBy:           currentUserID,
			CreatedAt:         now,
			UpdatedAt:         now,
		})
	}

	if len(membersToSave) > 0 {
		err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "extracurricular_id"},
				{Name: "student_id"},
				{Name: "semester_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"predikat", "keterangan", "input_by", "updated_at",
			}),
		}).CreateInBatches(membersToSave, 100).Error

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan batch nilai ekskul: " + err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     "Berhasil menyimpan nilai ekstrakurikuler",
		"saved_count": len(membersToSave),
	})
}

type RombelEkskulItemResponse struct {
	StudentID   string `json:"student_id"`
	StudentName string `json:"student_name"`
	NISN        string `json:"nisn"`
	EkskulID    string `json:"ekskul_id"`
	NamaEkskul  string `json:"nama_ekskul"`
	Kategori    string `json:"kategori"`
	PembinaName string `json:"pembina_name"`
	Predikat    string `json:"predikat"`
	Keterangan  string `json:"keterangan"`
	IsFinal     bool   `json:"is_final"`
}

func (ctrl *ExtracurricularController) GetRombelExtracurriculars(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyWaliKelasOrAdmin(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data siswa: " + err.Error()})
		return
	}

	studentIDs := make([]string, 0, len(students))
	studentMap := make(map[string]models.Student, len(students))
	for _, s := range students {
		studentIDs = append(studentIDs, s.ID)
		studentMap[s.ID] = s
	}

	var members []models.ExtracurricularMember
	if len(studentIDs) > 0 {
		db.Preload("Extracurricular").
			Preload("Extracurricular.Pembina", preloadPembinaLite).
			Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).
			Find(&members)
	}

	results := make([]RombelEkskulItemResponse, 0, len(members))
	for _, m := range members {
		st := studentMap[m.StudentID]
		ekskulName := "-"
		kategori := "-"
		pembinaName := "-"
		if m.Extracurricular != nil {
			ekskulName = m.Extracurricular.Nama
			kategori = m.Extracurricular.Kategori
			if m.Extracurricular.Pembina != nil {
				pembinaName = m.Extracurricular.Pembina.Name
			}
		}

		results = append(results, RombelEkskulItemResponse{
			StudentID:   m.StudentID,
			StudentName: st.Name,
			NISN:        st.Nisn,
			EkskulID:    m.ExtracurricularID,
			NamaEkskul:  ekskulName,
			Kategori:    kategori,
			PembinaName: pembinaName,
			Predikat:    m.Predikat,
			Keterangan:  m.Keterangan,
			IsFinal:     true,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"semester":         sem,
		"extracurriculars": results,
	})
}
