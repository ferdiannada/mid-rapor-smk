package services

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/models"
)

type GradeService struct{}

func NewGradeService() *GradeService {
	return &GradeService{}
}

// cleanTpDescription removes common assessment prefixes entered by teachers
// and formats the first word properly for smooth narrative synthesis.
func cleanTpDescription(raw string) string {
	desc := strings.TrimSpace(raw)
	desc = strings.TrimRight(desc, ".")
	lower := strings.ToLower(desc)

	prefixes := []string{
		"menunjukkan penguasaan yang sangat baik dalam ",
		"menunjukkan penguasaan yang baik dalam ",
		"menunjukkan penguasaan dalam ",
		"peserta didik mampu ",
		"siswa mampu ",
		"dapat ",
		"mampu ",
	}

	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, prefix) {
			desc = strings.TrimSpace(desc[len(prefix):])
			lower = strings.ToLower(desc)
		}
	}

	if len(desc) == 0 {
		return desc
	}

	words := strings.Fields(desc)
	if len(words) > 0 {
		firstWord := words[0]
		isAllUpper := len(firstWord) >= 2
		for _, r := range firstWord {
			if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
				isAllUpper = false
				break
			}
		}
		if !isAllUpper && len(desc) > 1 {
			desc = strings.ToLower(desc[:1]) + desc[1:]
		}
	}

	return desc
}

// CalculateNilaiAkhir calculates the average score of all TP details
func (s *GradeService) CalculateNilaiAkhir(details []models.GradeDetail) float64 {
	if len(details) == 0 {
		return 0
	}

	var sum float64
	var count int
	var maxScore float64
	for _, d := range details {
		if d.Nilai > 0 {
			sum += d.Nilai
			count++
			if d.Nilai > maxScore {
				maxScore = d.Nilai
			}
		}
	}

	// In checkmark mode (where values are binary 1 or 0), do not calculate 1.0 as final grade.
	// Nilai Akhir is entered directly as 0-100 by the teacher.
	if count == 0 || maxScore <= 1.0 {
		return 0
	}

	avg := sum / float64(count)
	// Round to 2 decimal places
	return math.Round(avg*100) / 100
}

// GenerateDeskripsiCapaian generates Kurikulum Merdeka narrative competence description
// based on achieved/unachieved TP checkmarks or highest and lowest TP scores.
func (s *GradeService) GenerateDeskripsiCapaian(
	studentName string,
	details []models.GradeDetail,
	tpMap map[string]models.LearningObjective,
) string {
	if len(details) == 0 {
		return "Belum ada tujuan pembelajaran yang ditentukan untuk mata pelajaran ini."
	}

	type tpScore struct {
		kode      string
		deskripsi string
		nilai     float64
	}

	var allItems []tpScore
	var achieved []tpScore
	var unachieved []tpScore
	var maxScore float64

	for _, d := range details {
		tp, exists := tpMap[d.LearningObjectiveID]
		if !exists && d.LearningObjective != nil {
			tp = *d.LearningObjective
			exists = true
		}

		if exists {
			cleanDesc := cleanTpDescription(tp.Deskripsi)
			item := tpScore{
				kode:      tp.KodeTP,
				deskripsi: cleanDesc,
				nilai:     d.Nilai,
			}
			allItems = append(allItems, item)
			if d.Nilai > maxScore {
				maxScore = d.Nilai
			}

			// In checkmark mode (1 = tercapai, 0 = belum tercapai) or numeric (>= 75 = tercapai)
			if d.Nilai >= 1.0 {
				achieved = append(achieved, item)
			} else {
				unachieved = append(unachieved, item)
			}
		}
	}

	if len(allItems) == 0 {
		return "Belum ada tujuan pembelajaran yang ditentukan untuk mata pelajaran ini."
	}

	// -------------------------------------------------------------
	// 1. Binary Checkmark Mode (Values are 1 for Tercapai, 0 for Belum)
	// -------------------------------------------------------------
	if maxScore <= 1.0 {
		// All TPs achieved
		if len(unachieved) == 0 {
			if len(achieved) == 1 {
				return fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam %s.", achieved[0].deskripsi)
			} else if len(achieved) == 2 {
				return fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam %s dan %s.", achieved[0].deskripsi, achieved[1].deskripsi)
			} else if len(achieved) == 3 {
				return fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam %s, %s, dan %s.", achieved[0].deskripsi, achieved[1].deskripsi, achieved[2].deskripsi)
			}
			return fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam seluruh tujuan pembelajaran, terutama dalam %s dan %s.", achieved[0].deskripsi, achieved[1].deskripsi)
		}

		// None achieved (all unchecked)
		if len(achieved) == 0 {
			if len(unachieved) == 1 {
				return fmt.Sprintf("Perlu bimbingan dan peningkatan dalam %s.", unachieved[0].deskripsi)
			} else if len(unachieved) == 2 {
				return fmt.Sprintf("Perlu bimbingan dan peningkatan dalam %s serta %s.", unachieved[0].deskripsi, unachieved[1].deskripsi)
			} else if len(unachieved) == 3 {
				return fmt.Sprintf("Perlu bimbingan dan peningkatan dalam %s, %s, serta %s.", unachieved[0].deskripsi, unachieved[1].deskripsi, unachieved[2].deskripsi)
			}
			return fmt.Sprintf("Perlu bimbingan dan peningkatan dalam %s, %s, serta tujuan pembelajaran lainnya.", unachieved[0].deskripsi, unachieved[1].deskripsi)
		}

		// Mixed: Some achieved, some need guidance
		var highPart string
		if len(achieved) == 1 {
			highPart = fmt.Sprintf("Menunjukkan penguasaan yang baik dalam %s", achieved[0].deskripsi)
		} else if len(achieved) == 2 {
			highPart = fmt.Sprintf("Menunjukkan penguasaan yang baik dalam %s dan %s", achieved[0].deskripsi, achieved[1].deskripsi)
		} else {
			highPart = fmt.Sprintf("Menunjukkan penguasaan yang baik dalam %s serta %s", achieved[0].deskripsi, achieved[1].deskripsi)
		}

		var lowPart string
		if len(unachieved) == 1 {
			lowPart = fmt.Sprintf("perlu peningkatan dan bimbingan dalam %s", unachieved[0].deskripsi)
		} else if len(unachieved) == 2 {
			lowPart = fmt.Sprintf("perlu bimbingan dan peningkatan dalam %s serta %s", unachieved[0].deskripsi, unachieved[1].deskripsi)
		} else {
			lowPart = fmt.Sprintf("perlu bimbingan dan peningkatan dalam %s, %s, serta kompetensi lainnya", unachieved[0].deskripsi, unachieved[1].deskripsi)
		}

		return fmt.Sprintf("%s, serta %s.", highPart, lowPart)
	}

	// -------------------------------------------------------------
	// 2. Numeric Mode Fallback (Scores e.g. 70, 85, 95)
	// -------------------------------------------------------------
	var validScores []tpScore
	for _, item := range allItems {
		if item.nilai > 0 {
			validScores = append(validScores, item)
		}
	}

	if len(validScores) == 0 {
		return "Belum ada penilaian tujuan pembelajaran."
	}

	// Find highest and lowest
	highest := validScores[0]
	lowest := validScores[0]

	for _, item := range validScores[1:] {
		if item.nilai > highest.nilai {
			highest = item
		}
		if item.nilai < lowest.nilai {
			lowest = item
		}
	}

	// If only 1 TP
	if len(validScores) == 1 {
		if highest.nilai >= 85 {
			return fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam %s.", highest.deskripsi)
		} else if highest.nilai >= 75 {
			return fmt.Sprintf("Menunjukkan penguasaan yang baik dalam %s.", highest.deskripsi)
		} else {
			return fmt.Sprintf("Cukup menguasai dalam %s, perlu pendampingan lebih lanjut.", highest.deskripsi)
		}
	}

	// If all scores are equal
	if highest.nilai == lowest.nilai {
		if highest.nilai >= 85 {
			return fmt.Sprintf("Menunjukkan penguasaan yang sangat optimal dan merata dalam seluruh tujuan pembelajaran, khususnya %s.", highest.deskripsi)
		} else if highest.nilai >= 75 {
			return fmt.Sprintf("Menunjukkan penguasaan yang baik dan merata dalam seluruh tujuan pembelajaran yang dipelajari.")
		} else {
			return fmt.Sprintf("Perlu bimbingan dan peningkatan secara menyeluruh dalam seluruh tujuan pembelajaran yang dipelajari.")
		}
	}

	// Differentiated: highest vs lowest
	var highPart string
	if highest.nilai >= 85 {
		highPart = fmt.Sprintf("Menunjukkan penguasaan yang sangat baik dalam %s", highest.deskripsi)
	} else if highest.nilai >= 75 {
		highPart = fmt.Sprintf("Menunjukkan penguasaan yang baik dalam %s", highest.deskripsi)
	} else {
		highPart = fmt.Sprintf("Cukup menguasai dalam %s", highest.deskripsi)
	}

	var lowPart string
	if lowest.nilai < 70 {
		lowPart = fmt.Sprintf("perlu bimbingan intensif dan peningkatan dalam %s", lowest.deskripsi)
	} else if lowest.nilai < 80 {
		lowPart = fmt.Sprintf("perlu peningkatan dan pemantapan dalam %s", lowest.deskripsi)
	} else {
		lowPart = fmt.Sprintf("dapat ditingkatkan lebih lanjut dalam %s", lowest.deskripsi)
	}

	return fmt.Sprintf("%s, serta %s.", highPart, lowPart)
}

// ConsolidateTeamTeachingGrades reconciles multi-teacher evaluations using equal-weight averages.
// Grades stay locked until every assigned teacher submits evaluations.
func (s *GradeService) ConsolidateTeamTeachingGrades(db *gorm.DB, rombelID, subjectID, semesterID string) error {
	var assignments []models.TeachingAssignment
	if err := db.Preload("Guru", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("rombel_id = ? AND subject_id = ? AND (semester_id = ? OR semester_id IS NULL OR semester_id = '')",
			rombelID, subjectID, semesterID).Find(&assignments).Error; err != nil {
		return err
	}

	totalAssigned := len(assignments)
	assignedGuruIDs := make([]string, 0, totalAssigned)
	guruNameMap := make(map[string]string, totalAssigned)

	if totalAssigned == 0 {
		var distinctGurus []string
		db.Model(&models.TeacherGrade{}).
			Where("rombel_id = ? AND subject_id = ? AND semester_id = ?", rombelID, subjectID, semesterID).
			Distinct().Pluck("guru_id", &distinctGurus)
		if len(distinctGurus) == 0 {
			return nil
		}
		totalAssigned = len(distinctGurus)
		for _, gID := range distinctGurus {
			assignedGuruIDs = append(assignedGuruIDs, gID)
			guruNameMap[gID] = "Pengampu / Admin"
		}
	} else {
		for _, a := range assignments {
			assignedGuruIDs = append(assignedGuruIDs, a.GuruID)
			if a.Guru != nil && a.Guru.Name != "" {
				guruNameMap[a.GuruID] = a.Guru.Name
			} else {
				guruNameMap[a.GuruID] = "Guru Pengampu"
			}
		}
	}

	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		return err
	}
	if len(students) == 0 {
		return nil
	}

	studentIDs := make([]string, len(students))
	for i, st := range students {
		studentIDs[i] = st.ID
	}

	var allTeacherGrades []models.TeacherGrade
	if err := db.Preload("TeacherGradeDetails").
		Where("rombel_id = ? AND subject_id = ? AND semester_id = ?", rombelID, subjectID, semesterID).
		Find(&allTeacherGrades).Error; err != nil {
		return err
	}

	studentTeacherGradesMap := make(map[string][]models.TeacherGrade, len(students))
	submittedGuruIDs := make(map[string]bool)
	for _, tg := range allTeacherGrades {
		submittedGuruIDs[tg.GuruID] = true
		studentTeacherGradesMap[tg.StudentID] = append(studentTeacherGradesMap[tg.StudentID], tg)
	}

	var pendingTeachers []string
	for _, gID := range assignedGuruIDs {
		if !submittedGuruIDs[gID] {
			pendingTeachers = append(pendingTeachers, guruNameMap[gID])
		}
	}
	isAllSubmitted := len(pendingTeachers) == 0

	var allTPs []models.LearningObjective
	db.Where("subject_id = ?", subjectID).Find(&allTPs)
	tpMap := make(map[string]models.LearningObjective, len(allTPs))
	for _, tp := range allTPs {
		tpMap[tp.ID] = tp
	}

	// Lookup by student_id IN ? so transferred students retain stable grade IDs across rombel moves.
	var existingGrades []models.Grade
	db.Where("student_id IN ? AND subject_id = ? AND semester_id = ?", studentIDs, subjectID, semesterID).
		Find(&existingGrades)
	existingGradeMap := make(map[string]models.Grade, len(existingGrades))
	for _, eg := range existingGrades {
		existingGradeMap[eg.StudentID] = eg
	}

	now := time.Now()
	gradesToSave := make([]models.Grade, 0, len(students))
	detailsByStudent := make(map[string][]models.GradeDetail, len(students))

	for _, st := range students {
		gradeID := uuid.New().String()
		if eg, exists := existingGradeMap[st.ID]; exists {
			gradeID = eg.ID
		}

		tGrades := studentTeacherGradesMap[st.ID]
		studentSubmittedCount := len(tGrades)

		var finalScore float64
		var deskripsi string
		var isComplete bool
		var isLocked bool
		var combinedDetails []models.GradeDetail

		if !isAllSubmitted || studentSubmittedCount < totalAssigned {
			isComplete = false
			isLocked = true
			finalScore = 0
			if len(pendingTeachers) > 0 {
				deskripsi = fmt.Sprintf("Penilaian belum lengkap. Menunggu penginputan nilai dari guru: %s.", strings.Join(pendingTeachers, ", "))
			} else {
				deskripsi = "Penilaian belum lengkap. Menunggu kelengkapan penginputan dari seluruh guru pengampu."
			}
		} else {
			var sumNA float64
			type tpAcc struct {
				sum   float64
				count int
			}
			tpMapScores := make(map[string]*tpAcc)
			for _, tg := range tGrades {
				sumNA += tg.NilaiAkhir
				for _, tgd := range tg.TeacherGradeDetails {
					acc, ok := tpMapScores[tgd.LearningObjectiveID]
					if !ok {
						acc = &tpAcc{}
						tpMapScores[tgd.LearningObjectiveID] = acc
					}
					acc.sum += tgd.Nilai
					acc.count++
				}
			}

			for tpID, acc := range tpMapScores {
				avgScore := acc.sum / float64(acc.count)
				combinedDetails = append(combinedDetails, models.GradeDetail{
					LearningObjectiveID: tpID,
					Nilai:               math.Round(avgScore*100) / 100,
				})
			}

			finalScore = math.Round((sumNA/float64(totalAssigned))*100) / 100
			deskripsi = s.GenerateDeskripsiCapaian(st.Name, combinedDetails, tpMap)
			isComplete = true
			isLocked = false
		}

		var inputBy *string
		if len(tGrades) > 0 {
			firstGuruID := tGrades[0].GuruID
			inputBy = &firstGuruID
		}

		gradesToSave = append(gradesToSave, models.Grade{
			ID:               gradeID,
			StudentID:        st.ID,
			SubjectID:        subjectID,
			RombelID:         rombelID,
			SemesterID:       semesterID,
			NilaiAkhir:       finalScore,
			DeskripsiCapaian: deskripsi,
			IsLocked:         isLocked,
			IsComplete:       isComplete,
			InputBy:          inputBy,
			CreatedAt:        now,
			UpdatedAt:        now,
		})
		if isComplete && len(combinedDetails) > 0 {
			detailsByStudent[st.ID] = combinedDetails
		}
	}

	return persistConsolidatedGrades(db, studentIDs, subjectID, semesterID, gradesToSave, detailsByStudent, now)
}

// ForceConsolidateTeamTeachingGrades unlocks and consolidates grades by averaging available submissions.
func (s *GradeService) ForceConsolidateTeamTeachingGrades(db *gorm.DB, rombelID, subjectID, semesterID string) error {
	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		return err
	}
	if len(students) == 0 {
		return nil
	}

	studentIDs := make([]string, len(students))
	for i, st := range students {
		studentIDs[i] = st.ID
	}

	var allTeacherGrades []models.TeacherGrade
	if err := db.Preload("TeacherGradeDetails").
		Where("rombel_id = ? AND subject_id = ? AND semester_id = ?", rombelID, subjectID, semesterID).
		Find(&allTeacherGrades).Error; err != nil {
		return err
	}

	studentTeacherGradesMap := make(map[string][]models.TeacherGrade, len(students))
	for _, tg := range allTeacherGrades {
		studentTeacherGradesMap[tg.StudentID] = append(studentTeacherGradesMap[tg.StudentID], tg)
	}

	var allTPs []models.LearningObjective
	db.Where("subject_id = ?", subjectID).Find(&allTPs)
	tpMap := make(map[string]models.LearningObjective, len(allTPs))
	for _, tp := range allTPs {
		tpMap[tp.ID] = tp
	}

	var existingGrades []models.Grade
	db.Where("student_id IN ? AND subject_id = ? AND semester_id = ?", studentIDs, subjectID, semesterID).
		Find(&existingGrades)
	existingGradeMap := make(map[string]models.Grade, len(existingGrades))
	for _, eg := range existingGrades {
		existingGradeMap[eg.StudentID] = eg
	}

	now := time.Now()
	gradesToSave := make([]models.Grade, 0, len(students))
	detailsByStudent := make(map[string][]models.GradeDetail, len(students))

	for _, st := range students {
		gradeID := uuid.New().String()
		if eg, exists := existingGradeMap[st.ID]; exists {
			gradeID = eg.ID
		}

		tGrades := studentTeacherGradesMap[st.ID]
		submittedCount := len(tGrades)

		var finalScore float64
		var deskripsi string
		var combinedDetails []models.GradeDetail

		if submittedCount == 0 {
			finalScore = 0
			deskripsi = "Belum dilakukan penilaian capaian pembelajaran."
		} else {
			var sumNA float64
			type tpAcc struct {
				sum   float64
				count int
			}
			tpMapScores := make(map[string]*tpAcc)
			for _, tg := range tGrades {
				sumNA += tg.NilaiAkhir
				for _, tgd := range tg.TeacherGradeDetails {
					acc, ok := tpMapScores[tgd.LearningObjectiveID]
					if !ok {
						acc = &tpAcc{}
						tpMapScores[tgd.LearningObjectiveID] = acc
					}
					acc.sum += tgd.Nilai
					acc.count++
				}
			}

			for tpID, acc := range tpMapScores {
				avgScore := acc.sum / float64(acc.count)
				combinedDetails = append(combinedDetails, models.GradeDetail{
					LearningObjectiveID: tpID,
					Nilai:               math.Round(avgScore*100) / 100,
				})
			}

			finalScore = math.Round((sumNA/float64(submittedCount))*100) / 100
			deskripsi = s.GenerateDeskripsiCapaian(st.Name, combinedDetails, tpMap)
		}

		var inputBy *string
		if len(tGrades) > 0 {
			firstGuruID := tGrades[0].GuruID
			inputBy = &firstGuruID
		}

		gradesToSave = append(gradesToSave, models.Grade{
			ID:               gradeID,
			StudentID:        st.ID,
			SubjectID:        subjectID,
			RombelID:         rombelID,
			SemesterID:       semesterID,
			NilaiAkhir:       finalScore,
			DeskripsiCapaian: deskripsi,
			IsLocked:         false,
			IsComplete:       true,
			InputBy:          inputBy,
			CreatedAt:        now,
			UpdatedAt:        now,
		})
		if len(combinedDetails) > 0 {
			detailsByStudent[st.ID] = combinedDetails
		}
	}

	return persistConsolidatedGrades(db, studentIDs, subjectID, semesterID, gradesToSave, detailsByStudent, now)
}

func persistConsolidatedGrades(
	db *gorm.DB,
	studentIDs []string,
	subjectID string,
	semesterID string,
	gradesToSave []models.Grade,
	detailsByStudent map[string][]models.GradeDetail,
	now time.Time,
) error {
	if len(gradesToSave) > 0 {
		err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "student_id"},
				{Name: "subject_id"},
				{Name: "semester_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"rombel_id", "nilai_akhir", "deskripsi_capaian", "is_locked", "is_complete", "input_by", "updated_at",
			}),
		}).CreateInBatches(gradesToSave, 100).Error
		if err != nil {
			return err
		}
	}

	// Resolve persisted grade IDs after upsert so grade_details never reference a discarded UUID on conflict.
	var persistedGrades []struct {
		ID        string `gorm:"column:id"`
		StudentID string `gorm:"column:student_id"`
	}
	if err := db.Model(&models.Grade{}).
		Select("id, student_id").
		Where("student_id IN ? AND subject_id = ? AND semester_id = ?", studentIDs, subjectID, semesterID).
		Scan(&persistedGrades).Error; err != nil {
		return err
	}

	persistedIDByStudent := make(map[string]string, len(persistedGrades))
	gradeIDsToDeleteDetails := make([]string, 0, len(persistedGrades))
	for _, pg := range persistedGrades {
		persistedIDByStudent[pg.StudentID] = pg.ID
		gradeIDsToDeleteDetails = append(gradeIDsToDeleteDetails, pg.ID)
	}

	if len(gradeIDsToDeleteDetails) > 0 {
		if err := db.Where("grade_id IN ?", gradeIDsToDeleteDetails).Delete(&models.GradeDetail{}).Error; err != nil {
			return err
		}
	}

	var allDetailsToInsert []models.GradeDetail
	for _, studentID := range studentIDs {
		gradeID := persistedIDByStudent[studentID]
		if gradeID == "" {
			continue
		}
		for _, cd := range detailsByStudent[studentID] {
			allDetailsToInsert = append(allDetailsToInsert, models.GradeDetail{
				ID:                  uuid.New().String(),
				GradeID:             gradeID,
				LearningObjectiveID: cd.LearningObjectiveID,
				Nilai:               cd.Nilai,
				CreatedAt:           now,
				UpdatedAt:           now,
			})
		}
	}

	if len(allDetailsToInsert) > 0 {
		if err := db.CreateInBatches(allDetailsToInsert, 200).Error; err != nil {
			return err
		}
	}

	return nil
}
