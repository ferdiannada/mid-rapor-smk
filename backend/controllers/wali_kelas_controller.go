package controllers

import (
	"fmt"
	"net/http"
	"sort"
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

type WaliKelasController struct {
	recapService *services.RecapService
}

func NewWaliKelasController() *WaliKelasController {
	return &WaliKelasController{
		recapService: services.NewRecapService(),
	}
}

// -------------------------------------------------------------
// 1. REKAP NILAI SISWA (Matrix Siswa x Mapel)
// -------------------------------------------------------------



func (ctrl *WaliKelasController) GetRecap(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyWaliKelasOrAdmin(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	recap, err := ctrl.recapService.CalculateRombelRecap(db, rombelID, sem)
	if err != nil {
		if err.Error() == "rombel tidak ditemukan" {
			utils.NotFound(c, "Rombel tidak ditemukan")
			return
		}
		utils.InternalError(c, "Gagal mengambil data rekap nilai")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"rombel":   recap.Rombel,
		"subjects": recap.Subjects,
		"students": recap.Students,
	})
}

// -------------------------------------------------------------
// 2. KEHADIRAN / PRESENSI
// -------------------------------------------------------------

type AttendanceItemResponse struct {
	StudentID       string `json:"student_id"`
	StudentName     string `json:"student_name"`
	NISN            string `json:"nisn"`
	NIS             string `json:"nis"`
	AttendanceID    string `json:"attendance_id,omitempty"`
	Sakit           int    `json:"sakit"`
	Izin            int    `json:"izin"`
	TanpaKeterangan int    `json:"tanpa_keterangan"`
	Total           int    `json:"total"`
}

func (ctrl *WaliKelasController) GetAttendance(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyWaliKelasOnly(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data siswa"})
		return
	}

	var attendances []models.Attendance
	if len(students) > 0 {
		studentIDs := make([]string, len(students))
		for i, s := range students {
			studentIDs[i] = s.ID
		}
		db.Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).Find(&attendances)
	}

	attMap := make(map[string]models.Attendance)
	for _, a := range attendances {
		attMap[a.StudentID] = a
	}

	var result []AttendanceItemResponse
	for _, s := range students {
		item := AttendanceItemResponse{
			StudentID:   s.ID,
			StudentName: s.Name,
			NISN:        s.Nisn,
			NIS:         s.Nis,
		}
		if a, ok := attMap[s.ID]; ok {
			item.AttendanceID = a.ID
			item.Sakit = a.Sakit
			item.Izin = a.Izin
			item.TanpaKeterangan = a.TanpaKeterangan
			item.Total = a.Sakit + a.Izin + a.TanpaKeterangan
		}
		result = append(result, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"semester":    sem,
		"attendances": result,
	})
}

type BatchSaveAttendanceItem struct {
	StudentID       string `json:"student_id" binding:"required"`
	Sakit           int    `json:"sakit"`
	Izin            int    `json:"izin"`
	TanpaKeterangan int    `json:"tanpa_keterangan"`
}

type BatchSaveAttendanceInput struct {
	RombelID    string                    `json:"rombel_id" binding:"required"`
	SemesterID  string                    `json:"semester_id"`
	Attendances []BatchSaveAttendanceItem `json:"attendances" binding:"required"`
}

func (ctrl *WaliKelasController) BatchSaveAttendance(c *gin.Context) {
	var input BatchSaveAttendanceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload presensi tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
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

	// Security: Verify user is strictly Wali Kelas of this rombel
	if !utils.VerifyWaliKelasOnly(db, c, input.RombelID) {
		return
	}

	// Verify every student_id belongs to input.RombelID (prevents cross-rombel IDOR)
	var rombelStudentIDs []string
	db.Model(&models.Student{}).Where("rombel_id = ?", input.RombelID).Pluck("id", &rombelStudentIDs)
	validStudents := make(map[string]bool, len(rombelStudentIDs))
	for _, sid := range rombelStudentIDs {
		validStudents[sid] = true
	}

	// Deduplicate by StudentID (last-wins) and sort deterministically to avoid PG 21000 & 40P01 deadlocks
	dedupAtt := make(map[string]BatchSaveAttendanceItem, len(input.Attendances))
	for _, item := range input.Attendances {
		if !validStudents[item.StudentID] {
			utils.Forbidden(c, "Akses ditolak: Terdapat siswa yang bukan anggota rombel perwalian Anda")
			return
		}
		if item.Sakit < 0 || item.Izin < 0 || item.TanpaKeterangan < 0 {
			utils.BadRequest(c, "Jumlah ketidakhadiran tidak boleh bernilai negatif")
			return
		}
		dedupAtt[item.StudentID] = item
	}

	sortedStudentIDs := make([]string, 0, len(dedupAtt))
	for sid := range dedupAtt {
		sortedStudentIDs = append(sortedStudentIDs, sid)
	}
	sort.Strings(sortedStudentIDs)

	attendancesToSave := make([]models.Attendance, 0, len(sortedStudentIDs))
	now := time.Now()
	for _, sid := range sortedStudentIDs {
		item := dedupAtt[sid]
		attendancesToSave = append(attendancesToSave, models.Attendance{
			ID:              uuid.New().String(),
			StudentID:       item.StudentID,
			RombelID:        input.RombelID,
			SemesterID:      sem.ID,
			Sakit:           item.Sakit,
			Izin:            item.Izin,
			TanpaKeterangan: item.TanpaKeterangan,
			InputBy:         currentUserID,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		lockKey := fmt.Sprintf("attendance:%s:%s", input.RombelID, sem.ID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return err
		}
		if len(attendancesToSave) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "student_id"},
				{Name: "semester_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"rombel_id", "sakit", "izin", "tanpa_keterangan", "input_by", "updated_at",
			}),
		}).CreateInBatches(attendancesToSave, 100).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan batch presensi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Presensi kehadiran berhasil disimpan"})
}

// -------------------------------------------------------------
// 3. EKSTRAKURIKULER
// -------------------------------------------------------------

func (ctrl *WaliKelasController) GetExtracurriculars(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyWaliKelasOnly(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var items []models.Extracurricular
	db.Preload("Student").
		Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).
		Order("created_at ASC").
		Find(&items)

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"semester":         sem,
		"extracurriculars": items,
	})
}

type SaveEkskulInput struct {
	ID         string `json:"id"`
	StudentID  string `json:"student_id" binding:"required"`
	RombelID   string `json:"rombel_id" binding:"required"`
	SemesterID string `json:"semester_id"`
	NamaEkskul string `json:"nama_ekskul" binding:"required"`
	Predikat   string `json:"predikat" binding:"required"`
	Keterangan string `json:"keterangan"`
}

func (ctrl *WaliKelasController) SaveExtracurricular(c *gin.Context) {
	var input SaveEkskulInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload ekstrakurikuler tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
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

	// Security: Verify user is strictly Wali Kelas of this rombel
	if !utils.VerifyWaliKelasOnly(db, c, input.RombelID) {
		return
	}

	if input.ID != "" {
		// Targeted update scoped by id + rombel_id prevents lost updates and deleted-row resurrection
		now := time.Now()
		res := db.Model(&models.Extracurricular{}).
			Where("id = ? AND rombel_id = ?", input.ID, input.RombelID).
			Updates(map[string]interface{}{
				"nama_ekskul": input.NamaEkskul,
				"predikat":    input.Predikat,
				"keterangan":  input.Keterangan,
				"input_by":    currentUserID,
				"updated_at":  now,
			})
		if res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update ekskul: " + res.Error.Error()})
			return
		}
		if res.RowsAffected == 0 {
			var existing models.Extracurricular
			if err := db.Select("id, rombel_id").Where("id = ?", input.ID).First(&existing).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data ekstrakurikuler tidak ditemukan"})
				return
			}
			utils.Forbidden(c, "Akses ditolak: Data ekstrakurikuler tersebut bukan milik rombel perwalian Anda")
			return
		}
		var item models.Extracurricular
		_ = db.Where("id = ?", input.ID).First(&item).Error
		c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Ekstrakurikuler berhasil diperbarui", "extracurricular": item})
		return
	}

	// Verify student belongs to input.RombelID (prevents cross-rombel IDOR)
	var stuCount int64
	db.Model(&models.Student{}).Where("id = ? AND rombel_id = ?", input.StudentID, input.RombelID).Count(&stuCount)
	if stuCount == 0 {
		utils.Forbidden(c, "Akses ditolak: Peserta didik bukan anggota rombel perwalian Anda")
		return
	}

	newItem := models.Extracurricular{
		ID:         uuid.New().String(),
		StudentID:  input.StudentID,
		RombelID:   input.RombelID,
		SemesterID: sem.ID,
		NamaEkskul: input.NamaEkskul,
		Predikat:   input.Predikat,
		Keterangan: input.Keterangan,
		InputBy:    currentUserID,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	if err := db.Create(&newItem).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambah ekskul: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Ekstrakurikuler berhasil ditambahkan", "extracurricular": newItem})
}

func (ctrl *WaliKelasController) DeleteExtracurricular(c *gin.Context) {
	id := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var item models.Extracurricular
	if err := db.Where("id = ?", id).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data ekstrakurikuler tidak ditemukan"})
		return
	}

	// Security: Verify user is strictly Wali Kelas of this rombel
	if !utils.VerifyWaliKelasOnly(db, c, item.RombelID) {
		return
	}

	if err := db.Delete(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus ekskul: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Ekstrakurikuler berhasil dihapus"})
}

// -------------------------------------------------------------
// 4. CATATAN WALI KELAS
// -------------------------------------------------------------

type WaliNoteItemResponse struct {
	StudentID   string `json:"student_id"`
	StudentName string `json:"student_name"`
	NISN        string `json:"nisn"`
	NIS         string `json:"nis"`
	NoteID      string `json:"note_id,omitempty"`
	Catatan     string `json:"catatan"`
}

func (ctrl *WaliKelasController) GetWaliNotes(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyWaliKelasOnly(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data siswa"})
		return
	}

	var notes []models.WaliKelasNote
	if len(students) > 0 {
		studentIDs := make([]string, len(students))
		for i, s := range students {
			studentIDs[i] = s.ID
		}
		db.Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).Find(&notes)
	}

	noteMap := make(map[string]models.WaliKelasNote)
	for _, n := range notes {
		noteMap[n.StudentID] = n
	}

	var result []WaliNoteItemResponse
	for _, s := range students {
		item := WaliNoteItemResponse{
			StudentID:   s.ID,
			StudentName: s.Name,
			NISN:        s.Nisn,
			NIS:         s.Nis,
		}
		if n, ok := noteMap[s.ID]; ok {
			item.NoteID = n.ID
			item.Catatan = n.Catatan
		}
		result = append(result, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"notes":    result,
	})
}

type BatchSaveWaliNotesItem struct {
	StudentID string `json:"student_id" binding:"required"`
	Catatan   string `json:"catatan"`
}

type BatchSaveWaliNotesInput struct {
	RombelID   string                   `json:"rombel_id" binding:"required"`
	SemesterID string                   `json:"semester_id"`
	Notes      []BatchSaveWaliNotesItem `json:"notes" binding:"required"`
}

func (ctrl *WaliKelasController) BatchSaveWaliNotes(c *gin.Context) {
	var input BatchSaveWaliNotesInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload catatan wali kelas tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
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

	// Security: Verify user is strictly Wali Kelas of this rombel
	if !utils.VerifyWaliKelasOnly(db, c, input.RombelID) {
		return
	}

	// Verify every student_id belongs to input.RombelID (prevents cross-rombel IDOR)
	var rombelStudentIDs []string
	db.Model(&models.Student{}).Where("rombel_id = ?", input.RombelID).Pluck("id", &rombelStudentIDs)
	validStudents := make(map[string]bool, len(rombelStudentIDs))
	for _, sid := range rombelStudentIDs {
		validStudents[sid] = true
	}

	// Deduplicate by StudentID (last-wins) and sort deterministically to prevent PG 21000 & 40P01 deadlocks
	dedupNotes := make(map[string]BatchSaveWaliNotesItem, len(input.Notes))
	for _, item := range input.Notes {
		if !validStudents[item.StudentID] {
			utils.Forbidden(c, "Akses ditolak: Terdapat siswa yang bukan anggota rombel perwalian Anda")
			return
		}
		dedupNotes[item.StudentID] = item
	}

	sortedStudentIDs := make([]string, 0, len(dedupNotes))
	for sid := range dedupNotes {
		sortedStudentIDs = append(sortedStudentIDs, sid)
	}
	sort.Strings(sortedStudentIDs)

	notesToSave := make([]models.WaliKelasNote, 0, len(sortedStudentIDs))
	now := time.Now()
	for _, sid := range sortedStudentIDs {
		item := dedupNotes[sid]
		notesToSave = append(notesToSave, models.WaliKelasNote{
			ID:         uuid.New().String(),
			StudentID:  item.StudentID,
			RombelID:   input.RombelID,
			SemesterID: sem.ID,
			Catatan:    item.Catatan,
			InputBy:    currentUserID,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		lockKey := fmt.Sprintf("wali_notes:%s:%s", input.RombelID, sem.ID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return err
		}
		if len(notesToSave) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "student_id"},
				{Name: "semester_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"rombel_id", "catatan", "input_by", "updated_at",
			}),
		}).CreateInBatches(notesToSave, 100).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan batch catatan: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Catatan wali kelas berhasil disimpan"})
}
