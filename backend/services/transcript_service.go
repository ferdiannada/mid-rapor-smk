package services

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

type StudentTranscriptData struct {
	Student            models.Student            `json:"student"`
	CurrentRombel      *models.Rombel            `json:"current_rombel"`
	SchoolName         string                    `json:"school_name"`
	SemesterFormat     string                    `json:"semester_format"`
	TotalPeriods       int                       `json:"total_periods"`
	OverallAverage     float64                   `json:"overall_average"`
	CompletedSemesters []int                     `json:"completed_semesters"`
	Periods            []StudentTranscriptPeriod `json:"periods"`
}

type StudentTranscriptPeriod struct {
	SemesterID         string                       `json:"semester_id"`
	TahunAjaran        string                       `json:"tahun_ajaran"`
	Semester           int                          `json:"semester"`
	JenisRapor         string                       `json:"jenis_rapor"`
	JenisRaporLabel    string                       `json:"jenis_rapor_label"`
	IsActive           bool                         `json:"is_active"`
	RombelID           string                       `json:"rombel_id"`
	RombelName         string                       `json:"rombel_name"`
	Tingkat            int                          `json:"tingkat"`
	Fase               string                       `json:"fase"`
	SemesterKe         int                          `json:"semester_ke"`
	SemesterDisplay    string                       `json:"semester_display"`
	AverageScore       float64                      `json:"average_score"`
	GradedSubjectCount int                          `json:"graded_subject_count"`
	Grades             []StudentTranscriptGrade     `json:"grades"`
	Attendance         *StudentTranscriptAttendance `json:"attendance"`
	WaliNote           string                       `json:"wali_note"`
	Extracurriculars   []StudentTranscriptEkskul    `json:"extracurriculars"`
	Pkl                *StudentTranscriptPkl        `json:"pkl,omitempty"`
}

type StudentTranscriptGrade struct {
	SubjectID        string  `json:"subject_id"`
	SubjectNama      string  `json:"subject_nama"`
	Kelompok         string  `json:"kelompok"`
	KelompokNama     string  `json:"kelompok_nama"`
	Urutan           int     `json:"urutan"`
	NilaiAkhir       float64 `json:"nilai_akhir"`
	DeskripsiCapaian string  `json:"deskripsi_capaian"`
	IsLocked         bool    `json:"is_locked"`
}

type StudentTranscriptAttendance struct {
	Sakit           int `json:"sakit"`
	Izin            int `json:"izin"`
	TanpaKeterangan int `json:"tanpa_keterangan"`
	Total           int `json:"total"`
}

type StudentTranscriptEkskul struct {
	NamaEkskul string `json:"nama_ekskul"`
	Predikat   string `json:"predikat"`
	Keterangan string `json:"keterangan"`
}

type StudentTranscriptPkl struct {
	DudikaNama       string  `json:"dudika_nama"`
	NilaiAkhir       float64 `json:"nilai_akhir"`
	DeskripsiCapaian string  `json:"deskripsi_capaian"`
}

type transcriptBuildInput struct {
	Student        models.Student
	CurrentRombel  *models.Rombel
	SchoolName     string
	SemesterFormat string
	Semesters      []models.Semester
	Grades         []models.Grade
	Attendances    []models.Attendance
	WaliNotes      []models.WaliKelasNote
	EkskulMembers  []models.ExtracurricularMember
	LegacyEkskuls  []models.Extracurricular
	PklGrades      []models.PklGrade
	RombelsByID    map[string]models.Rombel
	SubjectsByID   map[string]models.Subject
	SubjectGroups  []models.SubjectGroup
}

func (s *ReportService) GetStudentTranscript(db *gorm.DB, studentID string) (*StudentTranscriptData, error) {
	var student models.Student
	if err := db.Preload("Rombel").First(&student, "id = ?", studentID).Error; err != nil {
		return nil, fmt.Errorf("peserta didik tidak ditemukan: %w", err)
	}

	var currentRombel *models.Rombel
	if student.Rombel != nil {
		rb := *student.Rombel
		currentRombel = &rb
	} else if student.RombelID != "" {
		var rb models.Rombel
		if err := db.First(&rb, "id = ?", student.RombelID).Error; err == nil {
			currentRombel = &rb
		}
	}

	schoolProfile, hasProfile, _ := GetCachedSchoolProfile(db)
	schoolName := "SMK"
	semesterFormat := models.SemesterFormatTieredLabel
	if hasProfile {
		if strings.TrimSpace(schoolProfile.NamaSekolah) != "" {
			schoolName = schoolProfile.NamaSekolah
		}
		semesterFormat = models.NormalizeSemesterFormat(schoolProfile.SemesterFormat)
	}

	var semesters []models.Semester
	if err := db.Order("tahun_ajaran ASC, semester ASC, created_at ASC").Find(&semesters).Error; err != nil {
		return nil, fmt.Errorf("gagal memuat daftar semester: %w", err)
	}

	var grades []models.Grade
	db.Where("student_id = ?", studentID).Find(&grades)

	var attendances []models.Attendance
	db.Where("student_id = ?", studentID).Find(&attendances)

	var waliNotes []models.WaliKelasNote
	db.Where("student_id = ?", studentID).Find(&waliNotes)

	var ekskulMembers []models.ExtracurricularMember
	db.Preload("Extracurricular").Where("student_id = ?", studentID).Order("created_at ASC").Find(&ekskulMembers)

	var legacyEkskuls []models.Extracurricular
	db.Where("student_id = ?", studentID).Order("created_at ASC").Find(&legacyEkskuls)

	var pklGrades []models.PklGrade
	db.Preload("PklGroup.Dudika").Where("student_id = ?", studentID).Find(&pklGrades)

	rombelIDSet := make(map[string]struct{})
	if student.RombelID != "" {
		rombelIDSet[student.RombelID] = struct{}{}
	}
	for _, g := range grades {
		if g.RombelID != "" {
			rombelIDSet[g.RombelID] = struct{}{}
		}
	}
	for _, a := range attendances {
		if a.RombelID != "" {
			rombelIDSet[a.RombelID] = struct{}{}
		}
	}
	for _, n := range waliNotes {
		if n.RombelID != "" {
			rombelIDSet[n.RombelID] = struct{}{}
		}
	}
	for _, p := range pklGrades {
		if p.RombelID != "" {
			rombelIDSet[p.RombelID] = struct{}{}
		}
	}

	rombelsByID := make(map[string]models.Rombel, len(rombelIDSet))
	if len(rombelIDSet) > 0 {
		rombelIDs := make([]string, 0, len(rombelIDSet))
		for id := range rombelIDSet {
			rombelIDs = append(rombelIDs, id)
		}
		var rombels []models.Rombel
		db.Select("id, name, tingkat, wali_kelas_id").Where("id IN ?", rombelIDs).Find(&rombels)
		for _, rb := range rombels {
			rombelsByID[rb.ID] = rb
		}
	}

	subjectIDSet := make(map[string]struct{}, len(grades))
	for _, g := range grades {
		if g.SubjectID != "" {
			subjectIDSet[g.SubjectID] = struct{}{}
		}
	}
	subjectsByID := make(map[string]models.Subject, len(subjectIDSet))
	if len(subjectIDSet) > 0 {
		subjectIDs := make([]string, 0, len(subjectIDSet))
		for id := range subjectIDSet {
			subjectIDs = append(subjectIDs, id)
		}
		var subjects []models.Subject
		db.Where("id IN ?", subjectIDs).Find(&subjects)
		for _, sub := range subjects {
			subjectsByID[sub.ID] = sub
		}
	}

	subjectGroups, _ := GetCachedSubjectGroups(db)

	return BuildStudentTranscript(transcriptBuildInput{
		Student:        student,
		CurrentRombel:  currentRombel,
		SchoolName:     schoolName,
		SemesterFormat: semesterFormat,
		Semesters:      semesters,
		Grades:         grades,
		Attendances:    attendances,
		WaliNotes:      waliNotes,
		EkskulMembers:  ekskulMembers,
		LegacyEkskuls:  legacyEkskuls,
		PklGrades:      pklGrades,
		RombelsByID:    rombelsByID,
		SubjectsByID:   subjectsByID,
		SubjectGroups:  subjectGroups,
	}), nil
}

// BuildStudentTranscript assembles chronologically ordered multi-semester student history (Semesters 1-6).
func BuildStudentTranscript(in transcriptBuildInput) *StudentTranscriptData {
	gradesBySem := make(map[string][]models.Grade)
	for _, g := range in.Grades {
		gradesBySem[g.SemesterID] = append(gradesBySem[g.SemesterID], g)
	}

	attBySem := make(map[string]models.Attendance)
	for _, a := range in.Attendances {
		attBySem[a.SemesterID] = a
	}

	noteBySem := make(map[string]models.WaliKelasNote)
	for _, n := range in.WaliNotes {
		noteBySem[n.SemesterID] = n
	}

	ekskulBySem := make(map[string][]StudentTranscriptEkskul)
	for _, m := range in.EkskulMembers {
		nama := ""
		if m.Extracurricular != nil {
			nama = strings.TrimSpace(m.Extracurricular.Nama)
		}
		if nama == "" {
			continue
		}
		ekskulBySem[m.SemesterID] = append(ekskulBySem[m.SemesterID], StudentTranscriptEkskul{
			NamaEkskul: nama,
			Predikat:   m.Predikat,
			Keterangan: m.Keterangan,
		})
	}
	for _, leg := range in.LegacyEkskuls {
		if len(ekskulBySem[leg.SemesterID]) > 0 {
			continue
		}
		ekskulBySem[leg.SemesterID] = append(ekskulBySem[leg.SemesterID], StudentTranscriptEkskul{
			NamaEkskul: leg.NamaEkskul,
			Predikat:   leg.Predikat,
			Keterangan: leg.Keterangan,
		})
	}

	pklBySem := make(map[string]models.PklGrade)
	for _, p := range in.PklGrades {
		pklBySem[p.SemesterID] = p
	}

	// Build subject group ordering map
	groupOrderMap := make(map[string]int, len(in.SubjectGroups)+4)
	groupNameMap := make(map[string]string, len(in.SubjectGroups)+4)
	for idx, sg := range in.SubjectGroups {
		k := strings.ToUpper(strings.TrimSpace(sg.Kode))
		groupOrderMap[k] = sg.Urutan
		if sg.Urutan == 0 {
			groupOrderMap[k] = idx + 1
		}
		groupNameMap[k] = sg.Nama
	}
	defaultOrder := map[string]int{"A": 1, "B": 2, "C": 3, "D": 4, "MUATAN LOKAL": 5, "MULOK": 5}

	sortedSemesters := make([]models.Semester, len(in.Semesters))
	copy(sortedSemesters, in.Semesters)
	sort.SliceStable(sortedSemesters, func(i, j int) bool {
		if sortedSemesters[i].TahunAjaran != sortedSemesters[j].TahunAjaran {
			return sortedSemesters[i].TahunAjaran < sortedSemesters[j].TahunAjaran
		}
		if sortedSemesters[i].Semester != sortedSemesters[j].Semester {
			return sortedSemesters[i].Semester < sortedSemesters[j].Semester
		}
		iFinal := sortedSemesters[i].IsFinal()
		jFinal := sortedSemesters[j].IsFinal()
		if iFinal != jFinal {
			return !iFinal // mid (STS) before final (SAS)
		}
		return sortedSemesters[i].CreatedAt.Before(sortedSemesters[j].CreatedAt)
	})

	periods := make([]StudentTranscriptPeriod, 0, len(sortedSemesters))
	completedSemSet := make(map[int]struct{})
	var overallSum float64
	var overallCount int

	for _, sem := range sortedSemesters {
		semGrades := gradesBySem[sem.ID]
		att, hasAtt := attBySem[sem.ID]
		note, hasNote := noteBySem[sem.ID]
		ekskuls := ekskulBySem[sem.ID]
		pkl, hasPkl := pklBySem[sem.ID]

		hasAnyData := len(semGrades) > 0 || hasAtt || (hasNote && strings.TrimSpace(note.Catatan) != "") || len(ekskuls) > 0 || hasPkl
		if !hasAnyData && !sem.IsActive {
			continue
		}

		// Determine historical rombel for this semester (prefers grade/attendance rombel over current rombel)
		histRombelID := ""
		for _, g := range semGrades {
			if g.RombelID != "" {
				histRombelID = g.RombelID
				break
			}
		}
		if histRombelID == "" && hasAtt && att.RombelID != "" {
			histRombelID = att.RombelID
		}
		if histRombelID == "" && hasNote && note.RombelID != "" {
			histRombelID = note.RombelID
		}
		if histRombelID == "" && hasPkl && pkl.RombelID != "" {
			histRombelID = pkl.RombelID
		}
		if histRombelID == "" {
			histRombelID = in.Student.RombelID
		}

		var rb models.Rombel
		if found, ok := in.RombelsByID[histRombelID]; ok {
			rb = found
		} else if in.CurrentRombel != nil {
			rb = *in.CurrentRombel
		}

		tingkat := ResolveEffectiveTingkat(rb.Tingkat, rb.Name)
		fase := "Fase E"
		if tingkat >= 11 {
			fase = "Fase F"
		}
		semOffset := 1
		if sem.Semester == 2 {
			semOffset = 2
		}
		semesterKe := (tingkat-10)*2 + semOffset
		semesterDisplay := FormatSemesterByTingkat(tingkat, rb.Name, sem.Semester, in.SemesterFormat)

		transcriptGrades := make([]StudentTranscriptGrade, 0, len(semGrades))
		var sumScore float64
		var gradedCount int
		for _, g := range semGrades {
			sub := in.SubjectsByID[g.SubjectID]
			subNama := sub.Nama
			if subNama == "" {
				subNama = g.SubjectID
			}
			kel := strings.TrimSpace(sub.Kelompok)
			if kel == "" {
				kel = "A"
			}
			kelUpper := strings.ToUpper(kel)
			kelNama := groupNameMap[kelUpper]
			if kelNama == "" {
				kelNama = FormatKelompokTitle(kel)
			}

			isLocked := g.IsLocked || !g.IsComplete
			score := g.NilaiAkhir
			desc := g.DeskripsiCapaian
			if isLocked {
				score = 0
				if strings.TrimSpace(desc) == "" {
					desc = "Menunggu kelengkapan input guru team teaching."
				}
			} else if score > 0 {
				sumScore += score
				gradedCount++
			}

			transcriptGrades = append(transcriptGrades, StudentTranscriptGrade{
				SubjectID:        g.SubjectID,
				SubjectNama:      subNama,
				Kelompok:         kel,
				KelompokNama:     kelNama,
				Urutan:           sub.Urutan,
				NilaiAkhir:       score,
				DeskripsiCapaian: desc,
				IsLocked:         isLocked,
			})
		}

		sort.SliceStable(transcriptGrades, func(i, j int) bool {
			ki := strings.ToUpper(strings.TrimSpace(transcriptGrades[i].Kelompok))
			kj := strings.ToUpper(strings.TrimSpace(transcriptGrades[j].Kelompok))
			oi, okI := groupOrderMap[ki]
			if !okI {
				oi = defaultOrder[ki]
				if oi == 0 {
					oi = 99
				}
			}
			oj, okJ := groupOrderMap[kj]
			if !okJ {
				oj = defaultOrder[kj]
				if oj == 0 {
					oj = 99
				}
			}
			if oi != oj {
				return oi < oj
			}
			if transcriptGrades[i].Urutan != transcriptGrades[j].Urutan {
				return transcriptGrades[i].Urutan < transcriptGrades[j].Urutan
			}
			return transcriptGrades[i].SubjectNama < transcriptGrades[j].SubjectNama
		})

		avg := 0.0
		if gradedCount > 0 {
			avg = math.Round((sumScore/float64(gradedCount))*100) / 100
			completedSemSet[semesterKe] = struct{}{}
			overallSum += sumScore
			overallCount += gradedCount
		}

		var attItem *StudentTranscriptAttendance
		if hasAtt {
			attItem = &StudentTranscriptAttendance{
				Sakit:           att.Sakit,
				Izin:            att.Izin,
				TanpaKeterangan: att.TanpaKeterangan,
				Total:           att.Sakit + att.Izin + att.TanpaKeterangan,
			}
		}

		var pklItem *StudentTranscriptPkl
		if hasPkl {
			dudikaNama := "-"
			if pkl.PklGroup != nil && pkl.PklGroup.Dudika != nil && strings.TrimSpace(pkl.PklGroup.Dudika.Nama) != "" {
				dudikaNama = pkl.PklGroup.Dudika.Nama
			}
			pklItem = &StudentTranscriptPkl{
				DudikaNama:       dudikaNama,
				NilaiAkhir:       pkl.NilaiAkhir,
				DeskripsiCapaian: pkl.DeskripsiCapaian,
			}
		}

		jenisCode := "mid"
		if sem.IsFinal() {
			jenisCode = "final"
		}

		if ekskuls == nil {
			ekskuls = []StudentTranscriptEkskul{}
		}

		periods = append(periods, StudentTranscriptPeriod{
			SemesterID:         sem.ID,
			TahunAjaran:        sem.TahunAjaran,
			Semester:           sem.Semester,
			JenisRapor:         jenisCode,
			JenisRaporLabel:    sem.EventLabel(),
			IsActive:           sem.IsActive,
			RombelID:           rb.ID,
			RombelName:         rb.Name,
			Tingkat:            tingkat,
			Fase:               fase,
			SemesterKe:         semesterKe,
			SemesterDisplay:    semesterDisplay,
			AverageScore:       avg,
			GradedSubjectCount: gradedCount,
			Grades:             transcriptGrades,
			Attendance:         attItem,
			WaliNote:           note.Catatan,
			Extracurriculars:   ekskuls,
			Pkl:                pklItem,
		})
	}

	completedSemesters := make([]int, 0, len(completedSemSet))
	for sNum := range completedSemSet {
		completedSemesters = append(completedSemesters, sNum)
	}
	sort.Ints(completedSemesters)

	overallAvg := 0.0
	if overallCount > 0 {
		overallAvg = math.Round((overallSum/float64(overallCount))*100) / 100
	}

	return &StudentTranscriptData{
		Student:            in.Student,
		CurrentRombel:      in.CurrentRombel,
		SchoolName:         in.SchoolName,
		SemesterFormat:     in.SemesterFormat,
		TotalPeriods:       len(periods),
		OverallAverage:     overallAvg,
		CompletedSemesters: completedSemesters,
		Periods:            periods,
	}
}
