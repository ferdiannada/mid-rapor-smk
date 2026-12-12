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

type GradeController struct {
	gradeService *services.GradeService
}

func NewGradeController() *GradeController {
	return &GradeController{
		gradeService: services.NewGradeService(),
	}
}

// GetActiveSemesterHelper retrieves active semester or specified semester ID (delegates to services.ResolveSemester)
func GetActiveSemesterHelper(db *gorm.DB, reqSemID string) (*models.Semester, error) {
	return services.ResolveSemester(db, reqSemID)
}

// GetGradesByRombelAndSubject returns student list with TP scores and final grades
func (ctrl *GradeController) GetGradesByRombelAndSubject(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	subjectID := c.Param("subject_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Semester aktif tidak ditemukan",
		})
		return
	}

	if !utils.VerifyGradeAccess(db, c, rombelID, subjectID) {
		return
	}

	// 1. Get Subject details
	var subject models.Subject
	if err := db.Where("id = ?", subjectID).First(&subject).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": "Mata pelajaran tidak ditemukan",
		})
		return
	}

	// 2. Get Rombel details
	var rombel models.Rombel
	if err := db.Preload("WaliKelas").Where("id = ?", rombelID).First(&rombel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": "Rombel tidak ditemukan",
		})
		return
	}

	// 3. Get Learning Objectives (TP) for this subject & assigned teacher
	var tps []models.LearningObjective
	var assignedGuruID string

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleGuru) {
		if uid, exists := c.Get("user_id"); exists && uid != nil {
			if uidStr, ok := uid.(string); ok && uidStr != "" {
				assignedGuruID = uidStr
			}
		}
	} else if userRole == string(models.RoleAdmin) {
		if gID := c.Query("guru_id"); gID != "" {
			assignedGuruID = gID
		}
	}

	if assignedGuruID == "" {
		var assignment models.TeachingAssignment
		if err := db.Where("rombel_id = ? AND subject_id = ? AND (semester_id = ? OR semester_id IS NULL OR semester_id = '')",
			rombelID, subjectID, sem.ID).First(&assignment).Error; err == nil {
			assignedGuruID = assignment.GuruID
		}
	}

	if assignedGuruID != "" {
		query := db.Where("subject_id = ? AND guru_id = ?", subjectID, assignedGuruID)
		if rombel.Tingkat > 0 {
			query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", rombel.Tingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{rombel.Tingkat},
				}})
		} else {
			query = query.Order("urutan ASC, kode_tp ASC")
		}
		query.Find(&tps)
	}

	// Fallback to legacy/global TPs if teacher hasn't created their own TPs yet
	if len(tps) == 0 {
		query := db.Where("subject_id = ? AND (guru_id IS NULL OR guru_id = '')", subjectID)
		if rombel.Tingkat > 0 {
			query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", rombel.Tingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{rombel.Tingkat},
				}})
		} else {
			query = query.Order("urutan ASC, kode_tp ASC")
		}
		query.Find(&tps)
	}

	// 4. Get Students in Rombel
	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data siswa",
		})
		return
	}

	// 5. Check Team Teaching assignments and status
	var assignments []models.TeachingAssignment
	db.Preload("Guru", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("rombel_id = ? AND subject_id = ? AND (semester_id = ? OR semester_id IS NULL OR semester_id = '')",
			rombelID, subjectID, sem.ID).Find(&assignments)

	totalAssigned := len(assignments)
	isTeamTeaching := totalAssigned > 1

	var allSubmittedTeacherGrades []models.TeacherGrade
	db.Select("guru_id").
		Where("rombel_id = ? AND subject_id = ? AND semester_id = ?", rombelID, subjectID, sem.ID).
		Distinct("guru_id").
		Find(&allSubmittedTeacherGrades)

	submittedGuruMap := make(map[string]bool, len(allSubmittedTeacherGrades))
	for _, stg := range allSubmittedTeacherGrades {
		submittedGuruMap[stg.GuruID] = true
	}

	type TeacherStatus struct {
		GuruID        string `json:"guru_id"`
		GuruName      string `json:"guru_name"`
		HasSubmitted  bool   `json:"has_submitted"`
		IsCurrentUser bool   `json:"is_current_user"`
		JamPerMinggu  int    `json:"jam_per_minggu"`
	}

	teacherStatuses := make([]TeacherStatus, 0, len(assignments))
	submittedCount := 0
	for _, a := range assignments {
		name := "Guru Pengampu"
		if a.Guru != nil && a.Guru.Name != "" {
			name = a.Guru.Name
		}
		hasSub := submittedGuruMap[a.GuruID]
		if hasSub {
			submittedCount++
		}
		teacherStatuses = append(teacherStatuses, TeacherStatus{
			GuruID:        a.GuruID,
			GuruName:      name,
			HasSubmitted:  hasSub,
			IsCurrentUser: a.GuruID == assignedGuruID,
			JamPerMinggu:  a.JamPerMinggu,
		})
	}

	// 6. Get existing Grades by student_id IN ? so transferred students retain visibility of prior grades
	var grades []models.Grade
	if len(students) > 0 {
		studentIDs := make([]string, len(students))
		for i, s := range students {
			studentIDs[i] = s.ID
		}
		db.Preload("GradeDetails").
			Where("student_id IN ? AND subject_id = ? AND semester_id = ?", studentIDs, subjectID, sem.ID).
			Find(&grades)
	}

	gradeMap := make(map[string]models.Grade, len(grades))
	for _, g := range grades {
		gradeMap[g.StudentID] = g
	}

	// Load this teacher's personal sub-grades from teacher_grades
	var myTeacherGrades []models.TeacherGrade
	if assignedGuruID != "" {
		db.Preload("TeacherGradeDetails").
			Where("guru_id = ? AND rombel_id = ? AND subject_id = ? AND semester_id = ?",
				assignedGuruID, rombelID, subjectID, sem.ID).Find(&myTeacherGrades)
	}

	teacherGradeMap := make(map[string]models.TeacherGrade, len(myTeacherGrades))
	for _, tg := range myTeacherGrades {
		teacherGradeMap[tg.StudentID] = tg
	}

	type TPScoreResponse struct {
		LearningObjectiveID string  `json:"learning_objective_id"`
		KodeTP              string  `json:"kode_tp"`
		Nilai               float64 `json:"nilai"`
	}

	type StudentGradeResponse struct {
		StudentID        string            `json:"student_id"`
		StudentName      string            `json:"student_name"`
		NISN             string            `json:"nisn"`
		NIS              string            `json:"nis"`
		GradeID          string            `json:"grade_id,omitempty"`
		NilaiAkhir       float64           `json:"nilai_akhir"`
		DeskripsiCapaian string            `json:"deskripsi_capaian"`
		TPScores         []TPScoreResponse `json:"tp_scores"`
	}

	var result []StudentGradeResponse
	for _, st := range students {
		item := StudentGradeResponse{
			StudentID:   st.ID,
			StudentName: st.Name,
			NISN:        st.Nisn,
			NIS:         st.Nis,
			TPScores:    make([]TPScoreResponse, 0),
		}

		if tg, exists := teacherGradeMap[st.ID]; exists {
			item.GradeID = tg.ID
			item.NilaiAkhir = tg.NilaiAkhir
			item.DeskripsiCapaian = tg.DeskripsiCapaian

			detailMap := make(map[string]float64, len(tg.TeacherGradeDetails))
			for _, d := range tg.TeacherGradeDetails {
				detailMap[d.LearningObjectiveID] = d.Nilai
			}

			for _, tp := range tps {
				item.TPScores = append(item.TPScores, TPScoreResponse{
					LearningObjectiveID: tp.ID,
					KodeTP:              tp.KodeTP,
					Nilai:               detailMap[tp.ID],
				})
			}
		} else if g, exists := gradeMap[st.ID]; exists && (!isTeamTeaching || (g.InputBy != nil && *g.InputBy == assignedGuruID)) {
			item.GradeID = g.ID
			item.NilaiAkhir = g.NilaiAkhir
			item.DeskripsiCapaian = g.DeskripsiCapaian

			detailMap := make(map[string]float64, len(g.GradeDetails))
			for _, d := range g.GradeDetails {
				detailMap[d.LearningObjectiveID] = d.Nilai
			}

			for _, tp := range tps {
				item.TPScores = append(item.TPScores, TPScoreResponse{
					LearningObjectiveID: tp.ID,
					KodeTP:              tp.KodeTP,
					Nilai:               detailMap[tp.ID],
				})
			}
		} else {
			for _, tp := range tps {
				item.TPScores = append(item.TPScores, TPScoreResponse{
					LearningObjectiveID: tp.ID,
					KodeTP:              tp.KodeTP,
					Nilai:               0,
				})
			}
		}

		result = append(result, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":              "success",
		"semester":            sem,
		"rombel":              rombel,
		"subject":             subject,
		"learning_objectives": tps,
		"students":            result,
		"team_teaching": gin.H{
			"is_team_teaching":   isTeamTeaching,
			"total_teachers":     totalAssigned,
			"submitted_teachers": submittedCount,
			"is_complete":        submittedCount >= totalAssigned,
			"teachers":           teacherStatuses,
		},
	})
}

type InputTPScore struct {
	LearningObjectiveID string  `json:"learning_objective_id" binding:"required"`
	Nilai               float64 `json:"nilai"`
}

type InputStudentGrade struct {
	StudentID        string         `json:"student_id" binding:"required"`
	TPScores         []InputTPScore `json:"tp_scores"`
	NilaiAkhir       *float64       `json:"nilai_akhir"`
	DeskripsiCapaian string         `json:"deskripsi_capaian"`
}

type BatchSaveGradesInput struct {
	RombelID   string              `json:"rombel_id" binding:"required"`
	SubjectID  string              `json:"subject_id" binding:"required"`
	SemesterID string              `json:"semester_id"`
	GuruID     string              `json:"guru_id"`
	Grades     []InputStudentGrade `json:"grades" binding:"required"`
}

// BatchSaveGrades saves or updates grades and TP details in a transaction
func (ctrl *GradeController) BatchSaveGrades(c *gin.Context) {
	var input BatchSaveGradesInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Data payload input nilai tidak valid: " + err.Error(),
		})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	sem, err := services.ResolveSemester(db, input.SemesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Semester aktif tidak ditemukan",
		})
		return
	}

	// Current user
	var currentUserID *string
	if u, exists := c.Get("user_id"); exists {
		uid := u.(string)
		currentUserID = &uid
	}

	if currentUserID == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "message": "Sesi tidak valid"})
		return
	}

	userRole, _ := c.Get("user_role")
	var targetGuruID string
	var assignment models.TeachingAssignment

	if userRole == string(models.RoleAdmin) {
		if input.GuruID != "" {
			targetGuruID = input.GuruID
		} else {
			if err := db.Where("rombel_id = ? AND subject_id = ? AND (semester_id = ? OR semester_id IS NULL OR semester_id = '')",
				input.RombelID, input.SubjectID, sem.ID).First(&assignment).Error; err == nil {
				targetGuruID = assignment.GuruID
			} else {
				targetGuruID = *currentUserID
			}
		}
	} else {
		targetGuruID = *currentUserID
		if err := db.Where("guru_id = ? AND subject_id = ? AND rombel_id = ?", targetGuruID, input.SubjectID, input.RombelID).First(&assignment).Error; err != nil {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Anda tidak ditugaskan mengampu mata pelajaran ini di kelas yang dipilih",
			})
			return
		}
	}

	var currentRombel models.Rombel
	db.Where("id = ?", input.RombelID).First(&currentRombel)

	// Load TPs for description generation scoped to this teacher and class level
	var tps []models.LearningObjective
	query := db.Where("subject_id = ? AND guru_id = ?", input.SubjectID, targetGuruID)
	if currentRombel.Tingkat > 0 {
		query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", currentRombel.Tingkat).
			Clauses(clause.OrderBy{Expression: clause.Expr{
				SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
				Vars: []interface{}{currentRombel.Tingkat},
			}})
	} else {
		query = query.Order("urutan ASC, kode_tp ASC")
	}
	if err := query.Find(&tps).Error; err != nil || len(tps) == 0 {
		fallbackQuery := db.Where("subject_id = ? AND (guru_id IS NULL OR guru_id = '')", input.SubjectID)
		if currentRombel.Tingkat > 0 {
			fallbackQuery = fallbackQuery.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", currentRombel.Tingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{currentRombel.Tingkat},
				}})
		} else {
			fallbackQuery = fallbackQuery.Order("urutan ASC, kode_tp ASC")
		}
		fallbackQuery.Find(&tps)
	}
	tpMap := make(map[string]models.LearningObjective, len(tps))
	for _, tp := range tps {
		tpMap[tp.ID] = tp
	}

	// Load student names & validate membership in target rombel (prevents cross-class IDOR)
	var students []models.Student
	if err := db.Select("id, name").Where("rombel_id = ?", input.RombelID).Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat data siswa"})
		return
	}
	studentMap := make(map[string]string, len(students))
	for _, s := range students {
		studentMap[s.ID] = s.Name
	}

	// Validate inputs, deduplicate by StudentID (last-wins to prevent PG SQLSTATE 21000), and track any extra TP IDs
	dedupByStudent := make(map[string]InputStudentGrade, len(input.Grades))
	extraTPIDSet := make(map[string]struct{})
	for _, sg := range input.Grades {
		if _, belongs := studentMap[sg.StudentID]; !belongs {
			c.JSON(http.StatusForbidden, gin.H{
				"status":  "error",
				"message": "Akses ditolak: Terdapat peserta didik yang bukan anggota rombongan belajar ini",
			})
			return
		}
		if sg.NilaiAkhir != nil && (*sg.NilaiAkhir < 0 || *sg.NilaiAkhir > 100) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Nilai akhir harus berada di rentang 0 sampai 100",
			})
			return
		}
		for _, tp := range sg.TPScores {
			if tp.Nilai < 0 || tp.Nilai > 100 {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  "error",
					"message": "Nilai Tujuan Pembelajaran harus berada di rentang 0 sampai 100",
				})
				return
			}
			if _, ok := tpMap[tp.LearningObjectiveID]; !ok && tp.LearningObjectiveID != "" {
				extraTPIDSet[tp.LearningObjectiveID] = struct{}{}
			}
		}
		dedupByStudent[sg.StudentID] = sg
	}

	// Verify any referenced TP IDs not in tpMap still exist for this subject (prevents FK 23503)
	if len(extraTPIDSet) > 0 {
		extraIDs := make([]string, 0, len(extraTPIDSet))
		for id := range extraTPIDSet {
			extraIDs = append(extraIDs, id)
		}
		var extraTPs []models.LearningObjective
		if err := db.Where("id IN ? AND subject_id = ?", extraIDs, input.SubjectID).Find(&extraTPs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memvalidasi tujuan pembelajaran"})
			return
		}
		for _, etp := range extraTPs {
			tpMap[etp.ID] = etp
		}
	}

	// Deterministic StudentID ordering eliminates deadlock cycles (SQLSTATE 40P01) across concurrent saves
	sortedStudentIDs := make([]string, 0, len(dedupByStudent))
	for sid := range dedupByStudent {
		sortedStudentIDs = append(sortedStudentIDs, sid)
	}
	sort.Strings(sortedStudentIDs)

	var savedCount int
	err = db.Transaction(func(tx *gorm.DB) error {
		// 64-bit PostgreSQL transaction-level advisory lock for (rombel, subject, semester)
		lockKey := fmt.Sprintf("grades:%s:%s:%s", input.RombelID, input.SubjectID, sem.ID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return fmt.Errorf("gagal memperoleh kunci transaksi nilai: %w", err)
		}

		if len(sortedStudentIDs) == 0 {
			return nil
		}

		// Lock this teacher's existing sub-grades in deterministic StudentID order
		var existingTeacherGrades []models.TeacherGrade
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("guru_id = ? AND student_id IN ? AND rombel_id = ? AND subject_id = ? AND semester_id = ?",
				targetGuruID, sortedStudentIDs, input.RombelID, input.SubjectID, sem.ID).
			Order("student_id ASC").
			Find(&existingTeacherGrades).Error; err != nil {
			return fmt.Errorf("gagal membaca data nilai guru yang ada: %w", err)
		}

		existingTeacherGradeMap := make(map[string]models.TeacherGrade, len(existingTeacherGrades))
		for _, etg := range existingTeacherGrades {
			existingTeacherGradeMap[etg.StudentID] = etg
		}

		teacherGradesToSave := make([]models.TeacherGrade, 0, len(sortedStudentIDs))
		detailsByStudent := make(map[string][]models.GradeDetail, len(sortedStudentIDs))
		now := time.Now()

		for _, studentID := range sortedStudentIDs {
			sg := dedupByStudent[studentID]
			teacherGradeID := uuid.New().String()
			if etg, exists := existingTeacherGradeMap[studentID]; exists {
				teacherGradeID = etg.ID
			}

			// Convert and deduplicate TP scores (last-wins) and filter out non-existent TP IDs
			var details []models.GradeDetail
			if len(sg.TPScores) > 0 {
				tpIdxByID := make(map[string]int, len(sg.TPScores))
				for _, tp := range sg.TPScores {
					if _, validTP := tpMap[tp.LearningObjectiveID]; !validTP {
						continue
					}
					if idx, dup := tpIdxByID[tp.LearningObjectiveID]; dup {
						details[idx].Nilai = tp.Nilai
					} else {
						tpIdxByID[tp.LearningObjectiveID] = len(details)
						details = append(details, models.GradeDetail{
							LearningObjectiveID: tp.LearningObjectiveID,
							Nilai:               tp.Nilai,
						})
					}
				}
			} else if len(tps) > 0 {
				for _, tp := range tps {
					details = append(details, models.GradeDetail{
						LearningObjectiveID: tp.ID,
						Nilai:               0,
					})
				}
			}

			var finalScore float64
			if sg.NilaiAkhir != nil && *sg.NilaiAkhir > 0 {
				finalScore = *sg.NilaiAkhir
			} else {
				finalScore = ctrl.gradeService.CalculateNilaiAkhir(details)
			}

			deskripsi := sg.DeskripsiCapaian
			if deskripsi == "" {
				deskripsi = ctrl.gradeService.GenerateDeskripsiCapaian(
					studentMap[studentID],
					details,
					tpMap,
				)
			}

			teacherGradesToSave = append(teacherGradesToSave, models.TeacherGrade{
				ID:               teacherGradeID,
				GuruID:           targetGuruID,
				StudentID:        studentID,
				SubjectID:        input.SubjectID,
				RombelID:         input.RombelID,
				SemesterID:       sem.ID,
				NilaiAkhir:       finalScore,
				DeskripsiCapaian: deskripsi,
				IsSubmitted:      true,
				CreatedAt:        now,
				UpdatedAt:        now,
			})
			detailsByStudent[studentID] = details
		}

		// Atomic upsert sub-evaluations per teacher to prevent collisions in team teaching
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "guru_id"},
				{Name: "student_id"},
				{Name: "subject_id"},
				{Name: "rombel_id"},
				{Name: "semester_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"nilai_akhir", "deskripsi_capaian", "is_submitted", "updated_at",
			}),
		}).CreateInBatches(teacherGradesToSave, 100).Error; err != nil {
			return fmt.Errorf("gagal menyimpan batch nilai guru: %w", err)
		}

		// Resolve persisted teacher_grade IDs after upsert so detail rows never reference a discarded UUID
		var persistedTeacherGrades []struct {
			ID        string `gorm:"column:id"`
			StudentID string `gorm:"column:student_id"`
		}
		if err := tx.Model(&models.TeacherGrade{}).
			Select("id, student_id").
			Where("guru_id = ? AND student_id IN ? AND rombel_id = ? AND subject_id = ? AND semester_id = ?",
				targetGuruID, sortedStudentIDs, input.RombelID, input.SubjectID, sem.ID).
			Scan(&persistedTeacherGrades).Error; err != nil {
			return fmt.Errorf("gagal memverifikasi ID nilai guru tersimpan: %w", err)
		}

		persistedIDByStudent := make(map[string]string, len(persistedTeacherGrades))
		teacherGradeIDsToDeleteDetails := make([]string, 0, len(persistedTeacherGrades))
		for _, ptg := range persistedTeacherGrades {
			persistedIDByStudent[ptg.StudentID] = ptg.ID
			teacherGradeIDsToDeleteDetails = append(teacherGradeIDsToDeleteDetails, ptg.ID)
		}

		allTeacherDetailsToInsert := make([]models.TeacherGradeDetail, 0, len(sortedStudentIDs)*len(tps))
		for _, studentID := range sortedStudentIDs {
			tgID := persistedIDByStudent[studentID]
			if tgID == "" {
				continue
			}
			for _, d := range detailsByStudent[studentID] {
				if d.Nilai >= 0 {
					allTeacherDetailsToInsert = append(allTeacherDetailsToInsert, models.TeacherGradeDetail{
						ID:                  uuid.New().String(),
						TeacherGradeID:      tgID,
						LearningObjectiveID: d.LearningObjectiveID,
						Nilai:               d.Nilai,
						CreatedAt:           now,
						UpdatedAt:           now,
					})
				}
			}
		}

		if len(teacherGradeIDsToDeleteDetails) > 0 {
			if err := tx.Where("teacher_grade_id IN ?", teacherGradeIDsToDeleteDetails).Delete(&models.TeacherGradeDetail{}).Error; err != nil {
				return fmt.Errorf("gagal membersihkan rincian nilai lama guru: %w", err)
			}
		}

		if len(allTeacherDetailsToInsert) > 0 {
			if err := tx.CreateInBatches(allTeacherDetailsToInsert, 200).Error; err != nil {
				return fmt.Errorf("gagal menyimpan batch rincian TP guru: %w", err)
			}
		}

		if err := ctrl.gradeService.ConsolidateTeamTeachingGrades(tx, input.RombelID, input.SubjectID, sem.ID); err != nil {
			return fmt.Errorf("gagal melakukan konsolidasi nilai: %w", err)
		}

		savedCount = len(teacherGradesToSave)
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	// Invalidate dashboard and normalized grade-progress caches centrally
	utils.InvalidateCacheKeys(utils.CacheKeyDashboardStats)
	utils.InvalidateGradeCaches(sem.ID)

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     "Berhasil menyimpan nilai siswa",
		"saved_count": savedCount,
	})
}

type GenerateDescriptionInput struct {
	SubjectID string              `json:"subject_id" binding:"required"`
	GuruID    string              `json:"guru_id"`
	RombelID  string              `json:"rombel_id"`
	Tingkat   int                 `json:"tingkat"`
	Students  []InputStudentGrade `json:"students" binding:"required"`
}

// GenerateAutoDescriptions generates narrative descriptions on the fly for UI preview
func (ctrl *GradeController) GenerateAutoDescriptions(c *gin.Context) {
	var input GenerateDescriptionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Data payload tidak valid",
		})
		return
	}
	if len(input.Students) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Maksimal 200 siswa per permintaan generate deskripsi",
		})
		return
	}
	for _, sg := range input.Students {
		if len(sg.TPScores) > 100 {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Maksimal 100 nilai TP per siswa",
			})
			return
		}
	}

	db := config.DB.WithContext(c.Request.Context())

	// Authorization: verify teacher teaches this rombel+subject (or subject when rombel is omitted) or is admin
	if input.RombelID != "" {
		if !utils.VerifyGradeAccess(db, c, input.RombelID, input.SubjectID) {
			return
		}
	} else {
		if !verifyTeacherSubjectOrAdmin(db, c, input.SubjectID) {
			return
		}
	}

	var tps []models.LearningObjective

	userRole, _ := c.Get("user_role")
	userID, _ := c.Get("user_id")

	var targetGuruID string
	if userRole == string(models.RoleGuru) && userID != nil {
		if uid, ok := userID.(string); ok && uid != "" {
			targetGuruID = uid
		}
	} else if input.GuruID != "" {
		targetGuruID = input.GuruID
	} else if input.RombelID != "" {
		var assignment models.TeachingAssignment
		if err := db.Where("rombel_id = ? AND subject_id = ?", input.RombelID, input.SubjectID).First(&assignment).Error; err == nil {
			targetGuruID = assignment.GuruID
		}
	}

	currentTingkat := input.Tingkat
	if currentTingkat == 0 && input.RombelID != "" {
		var r models.Rombel
		if err := db.Where("id = ?", input.RombelID).First(&r).Error; err == nil {
			currentTingkat = r.Tingkat
		}
	}

	if targetGuruID != "" {
		query := db.Where("subject_id = ? AND guru_id = ?", input.SubjectID, targetGuruID)
		if currentTingkat > 0 {
			query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", currentTingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{currentTingkat},
				}})
		} else {
			query = query.Order("urutan ASC, kode_tp ASC")
		}
		query.Find(&tps)
	}

	if len(tps) == 0 {
		query := db.Where("subject_id = ? AND (guru_id IS NULL OR guru_id = '')", input.SubjectID)
		if currentTingkat > 0 {
			query = query.Where("(tingkat = ? OR tingkat = 0 OR tingkat IS NULL)", currentTingkat).
				Clauses(clause.OrderBy{Expression: clause.Expr{
					SQL:  "(CASE WHEN tingkat = ? THEN 0 ELSE 1 END), urutan ASC, kode_tp ASC",
					Vars: []interface{}{currentTingkat},
				}})
		} else {
			query = query.Order("urutan ASC, kode_tp ASC")
		}
		query.Find(&tps)
	}

	tpMap := make(map[string]models.LearningObjective, len(tps))
	for _, tp := range tps {
		tpMap[tp.ID] = tp
	}

	type GeneratedResult struct {
		StudentID        string  `json:"student_id"`
		NilaiAkhir       float64 `json:"nilai_akhir"`
		DeskripsiCapaian string  `json:"deskripsi_capaian"`
	}

	var results []GeneratedResult
	for _, sg := range input.Students {
		var details []models.GradeDetail
		if len(sg.TPScores) > 0 {
			for _, tp := range sg.TPScores {
				details = append(details, models.GradeDetail{
					LearningObjectiveID: tp.LearningObjectiveID,
					Nilai:               tp.Nilai,
				})
			}
		} else if len(tps) > 0 {
			for _, tp := range tps {
				details = append(details, models.GradeDetail{
					LearningObjectiveID: tp.ID,
					Nilai:               0,
				})
			}
		}

		finalScore := 0.0
		if sg.NilaiAkhir != nil && *sg.NilaiAkhir > 0 {
			finalScore = *sg.NilaiAkhir
		} else {
			finalScore = ctrl.gradeService.CalculateNilaiAkhir(details)
		}
		desc := ctrl.gradeService.GenerateDeskripsiCapaian("", details, tpMap)

		results = append(results, GeneratedResult{
			StudentID:        sg.StudentID,
			NilaiAkhir:       finalScore,
			DeskripsiCapaian: desc,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"results": results,
	})
}

type ForceConsolidateInput struct {
	RombelID   string `json:"rombel_id" binding:"required"`
	SubjectID  string `json:"subject_id" binding:"required"`
	SemesterID string `json:"semester_id"`
}

func (ctrl *GradeController) ForceConsolidateGrades(c *gin.Context) {
	var input ForceConsolidateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	sem, err := services.ResolveSemester(db, input.SemesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester aktif tidak ditemukan"})
		return
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		lockKey := fmt.Sprintf("grades:%s:%s:%s", input.RombelID, input.SubjectID, sem.ID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return fmt.Errorf("gagal memperoleh kunci transaksi nilai: %w", err)
		}
		return ctrl.gradeService.ForceConsolidateTeamTeachingGrades(tx, input.RombelID, input.SubjectID, sem.ID)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal konsolidasi paksa: " + err.Error()})
		return
	}

	utils.InvalidateCacheKeys(utils.CacheKeyDashboardStats)
	utils.InvalidateGradeCaches(sem.ID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Nilai rapor berhasil dikonsolidasi paksa dan kunci dibuka",
	})
}
