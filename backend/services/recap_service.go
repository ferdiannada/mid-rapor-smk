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
	if err := db.Preload("WaliKelas").Where("id = ?", rombelID).First(&rombel).Error; err != nil {
		return nil, err
	}

	// 2. Ambil data Siswa di Rombel
	var students []models.Student
	if err := db.Where("rombel_id = ?", rombelID).Order("name ASC").Find(&students).Error; err != nil {
		return nil, err
	}

	// 3. Ambil Penugasan Mengajar di Rombel untuk mendeteksi mata pelajaran yang diajarkan
	var assignments []models.TeachingAssignment
	db.Preload("Subject").Preload("Guru").
		Where("rombel_id = ?", rombelID).
		Find(&assignments)

	subjectMap := make(map[string]SubjectRecapItem)
	var subjectOrder []string
	for _, a := range assignments {
		if a.Subject != nil {
			if _, exists := subjectMap[a.Subject.ID]; !exists {
				guruName := ""
				if a.Guru != nil {
					guruName = a.Guru.Name
				}
				subjectMap[a.Subject.ID] = SubjectRecapItem{
					ID:       a.Subject.ID,
					Nama:     a.Subject.Nama,
					Kelompok: a.Subject.Kelompok,
					Urutan:   a.Subject.Urutan,
					GuruName: guruName,
				}
				subjectOrder = append(subjectOrder, a.Subject.ID)
			}
		}
	}

	// 4. Ambil semua Nilai untuk rombel dan semester aktif
	var grades []models.Grade
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&grades)

	studentGradeMap := make(map[string]map[string]StudentSubjectGrade)
	subjectTotalScores := make(map[string]float64)
	subjectScoreCounts := make(map[string]int)

	for _, g := range grades {
		if _, ok := studentGradeMap[g.StudentID]; !ok {
			studentGradeMap[g.StudentID] = make(map[string]StudentSubjectGrade)
		}
		studentGradeMap[g.StudentID][g.SubjectID] = StudentSubjectGrade{
			NilaiAkhir:       g.NilaiAkhir,
			DeskripsiCapaian: g.DeskripsiCapaian,
		}

		if g.NilaiAkhir > 0 {
			subjectTotalScores[g.SubjectID] += g.NilaiAkhir
			subjectScoreCounts[g.SubjectID]++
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

	// 6. Urutkan kolom rekap sesuai urutan kelompok mapel, lalu urutan mapel
	var sGroups []models.SubjectGroup
	groupOrderMap := make(map[string]int)
	if err := db.Order("urutan ASC, kode ASC").Find(&sGroups).Error; err == nil {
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
