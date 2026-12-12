package services

import (
	"errors"
	"math"
	"sort"
	"strings"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

// SubjectRecapItem merepresentasikan kolom mata pelajaran dalam rekapitulasi nilai
type SubjectRecapItem struct {
	ID        string  `json:"id"`
	Nama      string  `json:"nama"`
	Kelompok  string  `json:"kelompok"`
	Urutan    int     `json:"urutan"`
	GuruName  string  `json:"guru_name"`
	RataKelas float64 `json:"rata_kelas"`
}

// StudentSubjectGrade nilai per mapel untuk setiap siswa
type StudentSubjectGrade struct {
	NilaiAkhir       float64 `json:"nilai_akhir"`
	DeskripsiCapaian string  `json:"deskripsi_capaian"`
	IsLocked         bool    `json:"is_locked"`
}

// StudentRecapRow baris nilai per siswa beserta rata-rata dan peringkat
type StudentRecapRow struct {
	StudentID   string                         `json:"student_id"`
	StudentName string                         `json:"student_name"`
	NISN        string                         `json:"nisn"`
	NIS         string                         `json:"nis"`
	Grades      map[string]StudentSubjectGrade `json:"grades"` // subject_id -> grade
	RataRata    float64                        `json:"rata_rata"`
	Peringkat   int                            `json:"peringkat"`
}

// RecapResult hasil kalkulasi matriks rekapitulasi kelas
type RecapResult struct {
	Semester *models.Semester   `json:"semester"`
	Rombel   *models.Rombel     `json:"rombel"`
	Subjects []SubjectRecapItem `json:"subjects"`
	Students []StudentRecapRow  `json:"students"`
}

// RecapService menangani agregasi dan kalkulasi peringkat & rata-rata nilai rombel
type RecapService struct{}

// NewRecapService membuat instance baru RecapService
func NewRecapService() *RecapService {
	return &RecapService{}
}

// CalculateRombelRecap menghitung matriks rekapitulasi nilai, rata-rata mapel, rata-rata siswa, dan pemeringkatan kelas
func (s *RecapService) CalculateRombelRecap(db *gorm.DB, rombelID string, sem *models.Semester) (*RecapResult, error) {
	if sem == nil {
		return nil, errors.New("semester tidak boleh kosong")
	}

	// 1. Ambil data Rombel
	var rombel models.Rombel
	if err := db.Preload("WaliKelas", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, nip_nik") }).
		Where("id = ?", rombelID).First(&rombel).Error; err != nil {
		return nil, err
	}

	// 2. Ambil data Siswa aktif di Rombel
	var students []models.Student
	if err := db.Where("rombel_id = ? AND is_active = ?", rombelID, true).Order("name ASC").Find(&students).Error; err != nil {
		return nil, err
	}
	activeStudentSet := make(map[string]bool, len(students))
	for _, st := range students {
		activeStudentSet[st.ID] = true
	}

	// 3. Ambil semua Nilai untuk rombel dan semester aktif SEKALI saja (dipakai ulang untuk subject discovery)
	var grades []models.Grade
	if err := db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&grades).Error; err != nil {
		return nil, err
	}

	studentGradeMap := make(map[string]map[string]StudentSubjectGrade)
	subjectTotalScores := make(map[string]float64)
	subjectScoreCounts := make(map[string]int)
	gradedSubjectSet := make(map[string]struct{})
	gradedSubjectIDs := make([]string, 0)

	for _, g := range grades {
		if !activeStudentSet[g.StudentID] {
			continue
		}
		if _, ok := studentGradeMap[g.StudentID]; !ok {
			studentGradeMap[g.StudentID] = make(map[string]StudentSubjectGrade)
		}
		studentGradeMap[g.StudentID][g.SubjectID] = StudentSubjectGrade{
			NilaiAkhir:       g.NilaiAkhir,
			DeskripsiCapaian: g.DeskripsiCapaian,
			IsLocked:         g.IsLocked,
		}
		if g.SubjectID != "" {
			if _, seen := gradedSubjectSet[g.SubjectID]; !seen {
				gradedSubjectSet[g.SubjectID] = struct{}{}
				gradedSubjectIDs = append(gradedSubjectIDs, g.SubjectID)
			}
		}

		if g.NilaiAkhir > 0 {
			subjectTotalScores[g.SubjectID] += g.NilaiAkhir
			subjectScoreCounts[g.SubjectID]++
		}
	}

	// 4. Ambil seluruh mata pelajaran rombel (reuse gradedSubjectIDs -> 0 duplicate grades query)
	reportSvc := NewReportService()
	discoveredSubjects, err := reportSvc.DiscoverRombelSubjectsWithGradedIDs(db, rombel.ID, rombel.Tingkat, sem.ID, gradedSubjectIDs)
	if err != nil {
		return nil, err
	}

	subjectMap := make(map[string]SubjectRecapItem, len(discoveredSubjects))
	var subjectOrder []string
	for _, ds := range discoveredSubjects {
		if _, exists := subjectMap[ds.Subject.ID]; !exists {
			subjectMap[ds.Subject.ID] = SubjectRecapItem{
				ID:       ds.Subject.ID,
				Nama:     ds.Subject.Nama,
				Kelompok: ds.Subject.Kelompok,
				Urutan:   ds.Subject.Urutan,
				GuruName: ds.GuruNama,
			}
			subjectOrder = append(subjectOrder, ds.Subject.ID)
		}
	}

	// 5. Hitung rata-rata kelas per mata pelajaran
	var subjects []SubjectRecapItem
	for _, sid := range subjectOrder {
		item := subjectMap[sid]
		if count := subjectScoreCounts[sid]; count > 0 {
			item.RataKelas = math.Round((subjectTotalScores[sid]/float64(count))*100) / 100
		}
		subjects = append(subjects, item)
	}

	// 6. Urutkan kolom rekap sesuai urutan kelompok mapel dari cache, lalu urutan mapel
	groupOrderMap := make(map[string]int)
	if sGroups, err := GetCachedSubjectGroups(db); err == nil {
		for i, sg := range sGroups {
			orderVal := sg.Urutan
			if orderVal <= 0 {
				orderVal = i + 1
			}
			groupOrderMap[strings.ToUpper(strings.TrimSpace(sg.Kode))] = orderVal
		}
	}

	sort.SliceStable(subjects, func(i, j int) bool {
		gOrderI := groupOrderMap[strings.ToUpper(strings.TrimSpace(subjects[i].Kelompok))]
		if gOrderI == 0 {
			gOrderI = 999
		}
		gOrderJ := groupOrderMap[strings.ToUpper(strings.TrimSpace(subjects[j].Kelompok))]
		if gOrderJ == 0 {
			gOrderJ = 999
		}
		if gOrderI != gOrderJ {
			return gOrderI < gOrderJ
		}
		if subjects[i].Urutan != subjects[j].Urutan {
			return subjects[i].Urutan < subjects[j].Urutan
		}
		return subjects[i].Nama < subjects[j].Nama
	})

	// 7. Bangun baris nilai per siswa
	var rows []StudentRecapRow
	for _, st := range students {
		row := StudentRecapRow{
			StudentID:   st.ID,
			StudentName: st.Name,
			NISN:        st.Nisn,
			NIS:         st.Nis,
			Grades:      make(map[string]StudentSubjectGrade),
		}

		var total float64
		var count int
		if sgMap, exists := studentGradeMap[st.ID]; exists {
			row.Grades = sgMap
			for _, sid := range subjectOrder {
				if g, ok := sgMap[sid]; ok && g.NilaiAkhir > 0 {
					total += g.NilaiAkhir
					count++
				}
			}
		}

		if count > 0 {
			row.RataRata = math.Round((total/float64(count))*100) / 100
		}

		rows = append(rows, row)
	}

	// 8. Urutkan berdasarkan rata-rata descending untuk penentuan peringkat kelas
	type rankedIdx struct {
		idx  int
		avg  float64
		name string
	}
	rankingList := make([]rankedIdx, 0, len(rows))
	for i, r := range rows {
		rankingList = append(rankingList, rankedIdx{idx: i, avg: r.RataRata, name: r.StudentName})
	}
	sort.Slice(rankingList, func(i, j int) bool {
		if rankingList[i].avg != rankingList[j].avg {
			return rankingList[i].avg > rankingList[j].avg
		}
		return rankingList[i].name < rankingList[j].name
	})

	for rank, item := range rankingList {
		if item.avg > 0 {
			rows[item.idx].Peringkat = rank + 1
		} else {
			rows[item.idx].Peringkat = 0
		}
	}

	return &RecapResult{
		Semester: sem,
		Rombel:   &rombel,
		Subjects: subjects,
		Students: rows,
	}, nil
}
