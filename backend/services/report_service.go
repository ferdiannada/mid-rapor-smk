package services

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

type StudentReportData struct {
	SekolahNama      string                         `json:"sekolah_nama"`
	SekolahNPSN      string                         `json:"sekolah_npsn"`
	SekolahNSS       string                         `json:"sekolah_nss"`
	SekolahAlamat    string                         `json:"sekolah_alamat"`
	SekolahKelurahan string                         `json:"sekolah_kelurahan"`
	SekolahKecamatan string                         `json:"sekolah_kecamatan"`
	SekolahKabupaten string                         `json:"sekolah_kabupaten"`
	SekolahProvinsi  string                         `json:"sekolah_provinsi"`
	SekolahKodePos   string                         `json:"sekolah_kode_pos"`
	SekolahTelepon   string                         `json:"sekolah_telepon"`
	SekolahEmail     string                         `json:"sekolah_email"`
	SekolahWebsite   string                         `json:"sekolah_website"`
	KopBaris1        string                         `json:"kop_baris_1"`
	KopBaris2        string                         `json:"kop_baris_2"`
	KopBaris3        string                         `json:"kop_baris_3"`
	LogoKiri         string                         `json:"logo_kiri"`
	LogoKanan        string                         `json:"logo_kanan"`
	TahunAjaran      string                         `json:"tahun_ajaran"`
	Semester         string                         `json:"semester"`
	JenisRapor       string                         `json:"jenis_rapor"`
	JenisRaporCode   string                         `json:"jenis_rapor_code"`
	Fase             string                         `json:"fase"`
	Kelas            string                         `json:"kelas"`
	Student          models.Student                 `json:"student"`
	WaliKelasNama    string                         `json:"wali_kelas_nama"`
	WaliKelasNIP     string                         `json:"wali_kelas_nip"`
	KepsekNama       string                         `json:"kepsek_nama"`
	KepsekNIP        string                         `json:"kepsek_nip"`
	TanggalCetak     string                         `json:"tanggal_cetak"`
	KotaSekolah      string                         `json:"kota_sekolah"`
	Grades           []ReportSubjectGrade           `json:"grades"`
	GroupedGrades    []ReportGradeGroup             `json:"grouped_grades"`
	Attendance       *models.Attendance             `json:"attendance"`
	Extracurricular  []models.Extracurricular       `json:"extracurricular"`
	WaliNote         *models.WaliKelasNote          `json:"wali_note"`
	Density          string                         `json:"density,omitempty"`
}

type ReportGradeGroup struct {
	KodeKelompok string               `json:"kode_kelompok"`
	NamaKelompok string               `json:"nama_kelompok"`
	Grades       []ReportSubjectGrade `json:"grades"`
}

type ReportSubjectGrade struct {
	No               int     `json:"no"`
	SubjectID        string  `json:"subject_id"`
	SubjectNama      string  `json:"subject_nama"`
	Kelompok         string  `json:"kelompok"`
	Urutan           int     `json:"urutan"`
	GuruNama         string  `json:"guru_nama"`
	NilaiAkhir       float64 `json:"nilai_akhir"`
	DeskripsiCapaian string  `json:"deskripsi_capaian"`
}

type GradeProgressItem struct {
	RombelID         string   `json:"rombel_id"`
	RombelName       string   `json:"rombel_name"`
	SubjectID        string   `json:"subject_id"`
	SubjectName      string   `json:"subject_name"`
	GuruIDs          []string `json:"guru_ids,omitempty"`
	GuruName         string   `json:"guru_name"`
	TotalStudents    int      `json:"total_students"`
	GradedStudents   int      `json:"graded_students"`
	Percentage       float64  `json:"percentage"`
	IsComplete       bool     `json:"is_complete"`
	IsTeamTeaching   bool     `json:"is_team_teaching,omitempty"`
	MyGradedStudents *int     `json:"my_graded_students,omitempty"`
	MyPercentage     *float64 `json:"my_percentage,omitempty"`
	MyIsComplete     *bool    `json:"my_is_complete,omitempty"`
}

// ScopedGradeProgress separates school-wide, personal teaching, and homeroom progress by role.
type ScopedGradeProgress struct {
	Scope        string              `json:"scope"`
	Progress     []GradeProgressItem `json:"progress"`
	MyProgress   []GradeProgressItem `json:"my_progress"`
	WaliProgress []GradeProgressItem `json:"wali_progress"`
}

type ReportService struct{}

func NewReportService() *ReportService {
	return &ReportService{}
}

// ResolveEffectiveTingkat returns grade level (10, 11, or 12) from rombel.Tingkat,
// falling back to parsing the rombel name prefix (XII, XI, X) when tingkat is unset.
func ResolveEffectiveTingkat(tingkat int, rombelName string) int {
	if tingkat >= 10 && tingkat <= 12 {
		return tingkat
	}
	upper := strings.ToUpper(strings.TrimSpace(rombelName))
	switch {
	case strings.HasPrefix(upper, "XII"), strings.HasPrefix(upper, "12"):
		return 12
	case strings.HasPrefix(upper, "XI"), strings.HasPrefix(upper, "11"):
		return 11
	case strings.HasPrefix(upper, "X"), strings.HasPrefix(upper, "10"):
		return 10
	default:
		return 10
	}
}

// FormatSemesterByTingkat formats the report semester string according to the school's configured format:
//   - "tiered_label" (default): X -> 1 (Ganjil)/2 (Genap), XI -> 3 (Ganjil)/4 (Genap), XII -> 5 (Ganjil)/6 (Genap)
//   - "tiered_number": X -> 1/2, XI -> 3/4, XII -> 5/6
//   - "standard_label": all grades -> 1 (Ganjil)/2 (Genap)
//   - "standard_number": all grades -> 1/2
func FormatSemesterByTingkat(tingkat int, rombelName string, semester int, format ...string) string {
	selectedFormat := models.SemesterFormatTieredLabel
	if len(format) > 0 {
		selectedFormat = models.NormalizeSemesterFormat(format[0])
	}

	semOffset := 1
	label := "Ganjil"
	if semester == 2 {
		semOffset = 2
		label = "Genap"
	}

	semNum := semOffset
	if selectedFormat == models.SemesterFormatTieredLabel || selectedFormat == models.SemesterFormatTieredNumber {
		effectiveTingkat := ResolveEffectiveTingkat(tingkat, rombelName)
		semNum = (effectiveTingkat-10)*2 + semOffset
	}

	if selectedFormat == models.SemesterFormatTieredNumber || selectedFormat == models.SemesterFormatStandardNumber {
		return fmt.Sprintf("%d", semNum)
	}

	return fmt.Sprintf("%d (%s)", semNum, label)
}

func FormatKelompokTitle(k string) string {
	kClean := strings.ToUpper(strings.TrimSpace(k))
	switch kClean {
	case "A":
		return "A. Kelompok Mata Pelajaran Umum"
	case "B":
		return "B. Kelompok Mata Pelajaran Kejuruan"
	case "C":
		return "C. Kelompok Konsentrasi Keahlian"
	case "MUATAN LOKAL", "MULOK":
		return "Muatan Lokal"
	default:
		if kClean == "" {
			return "Mata Pelajaran Umum / Lainnya"
		}
		return "Kelompok " + k
	}
}

func GroupGradesByKelompok(grades []ReportSubjectGrade, cachedGroups ...[]models.SubjectGroup) ([]ReportGradeGroup, []ReportSubjectGrade) {
	groupOrder := []string{"A", "B", "C", "Muatan Lokal"}
	titleMap := make(map[string]string)

	var sGroups []models.SubjectGroup
	if len(cachedGroups) > 0 && len(cachedGroups[0]) > 0 {
		sGroups = cachedGroups[0]
	} else if config.DB != nil {
		_ = config.DB.Order("urutan ASC, kode ASC").Find(&sGroups).Error
	}

	if len(sGroups) > 0 {
		groupOrder = make([]string, 0, len(sGroups))
		for _, sg := range sGroups {
			groupOrder = append(groupOrder, sg.Kode)
			titleMap[strings.ToUpper(strings.TrimSpace(sg.Kode))] = sg.Nama
		}
	}

	groupMap := make(map[string][]ReportSubjectGrade)

	for _, g := range grades {
		k := strings.TrimSpace(g.Kelompok)
		if k == "" {
			k = "A"
		}
		normalized := k
		for _, goKey := range groupOrder {
			if strings.EqualFold(goKey, k) {
				normalized = goKey
				break
			}
		}
		groupMap[normalized] = append(groupMap[normalized], g)
	}

	allKeys := make([]string, 0, len(groupOrder))
	for _, goKey := range groupOrder {
		if len(groupMap[goKey]) > 0 {
			allKeys = append(allKeys, goKey)
		}
	}
	for k := range groupMap {
		found := false
		for _, ek := range allKeys {
			if ek == k {
				found = true
				break
			}
		}
		if !found {
			allKeys = append(allKeys, k)
		}
	}

	grouped := make([]ReportGradeGroup, 0, len(allKeys))
	flatSorted := make([]ReportSubjectGrade, 0, len(grades))
	sequentialNo := 1

	for _, key := range allKeys {
		items := groupMap[key]

		// Urutkan mapel dalam kelompok berdasarkan urutan ASC, lalu abjad SubjectNama ASC
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].Urutan != items[j].Urutan {
				return items[i].Urutan < items[j].Urutan
			}
			return items[i].SubjectNama < items[j].SubjectNama
		})

		updatedItems := make([]ReportSubjectGrade, len(items))
		for i, it := range items {
			it.No = sequentialNo
			updatedItems[i] = it
			flatSorted = append(flatSorted, it)
			sequentialNo++
		}

		groupTitle := titleMap[strings.ToUpper(strings.TrimSpace(key))]
		if groupTitle == "" {
			groupTitle = FormatKelompokTitle(key)
		}

		grouped = append(grouped, ReportGradeGroup{
			KodeKelompok: key,
			NamaKelompok: groupTitle,
			Grades:       updatedItems,
		})
	}

	return grouped, flatSorted
}

// DiscoveredSubject merepresentasikan mata pelajaran yang teridentifikasi untuk suatu rombel
type DiscoveredSubject struct {
	Subject  models.Subject
	GuruNama string
}

// ShouldIncludeMasterSubject menentukan apakah mata pelajaran master termasuk dalam kurikulum wajib tingkat tersebut
func ShouldIncludeMasterSubject(s models.Subject, tingkat int) bool {
	namaLower := strings.ToLower(s.Nama)
	kel := strings.ToUpper(strings.TrimSpace(s.Kelompok))

	// Kelompok A (Mata Pelajaran Umum - Wajib Nasional Kurikulum Merdeka SMK)
	if kel == "A" {
		if strings.Contains(namaLower, "seni budaya") {
			return tingkat == 10
		}
		if strings.Contains(namaLower, "sejarah") {
			return tingkat == 10
		}
		if strings.Contains(namaLower, "jasmani") || strings.Contains(namaLower, "olahraga") {
			return tingkat <= 11
		}
		// Agama, Pancasila, Bahasa Indonesia wajib di semua tingkat (10, 11, 12)
		return true
	}

	// Kelompok B (Kejuruan Umum)
	if kel == "B" {
		if strings.Contains(namaLower, "matematika") || strings.Contains(namaLower, "inggris") {
			return true
		}
		if strings.Contains(namaLower, "informatika") ||
			strings.Contains(namaLower, "alam dan sosial") ||
			strings.Contains(namaLower, "dasar program keahlian") {
			return tingkat == 10
		}
		if strings.Contains(namaLower, "konsentrasi keahlian") ||
			strings.Contains(namaLower, "produk kreatif") {
			return tingkat >= 11
		}
	}

	// Kelompok D (Muatan Lokal Wajib)
	// Di Jawa Timur, Bahasa Jawa adalah muatan lokal wajib untuk semua tingkat
	if kel == "D" {
		if strings.Contains(namaLower, "jawa") {
			return true
		}
	}

	return false
}

// DiscoverRombelSubjects menggabungkan penugasan mengajar, nilai yang telah diinput, dan mapel kurikulum nasional wajib.
func (s *ReportService) DiscoverRombelSubjects(db *gorm.DB, rombelID string, tingkat int, semesterID string) ([]DiscoveredSubject, error) {
	return s.DiscoverRombelSubjectsWithGradedIDs(db, rombelID, tingkat, semesterID, nil)
}

// DiscoverRombelSubjectsWithGradedIDs allows callers that already fetched grades for the rombel
// (such as CalculateRombelRecap and StreamRombelZipWithContext) to avoid querying grades twice.
func (s *ReportService) DiscoverRombelSubjectsWithGradedIDs(
	db *gorm.DB,
	rombelID string,
	tingkat int,
	semesterID string,
	preloadedGradedSubjectIDs []string,
) ([]DiscoveredSubject, error) {
	// 1. Ambil seluruh Master Subjects dari cache (menghindari query & Preload("Subject") berulang)
	allMasterSubjects, err := GetCachedMasterSubjects(db)
	if err != nil {
		return nil, err
	}
	masterByID := make(map[string]models.Subject, len(allMasterSubjects))
	for _, ms := range allMasterSubjects {
		masterByID[ms.ID] = ms
	}

	// 2. Ambil Penugasan Mengajar eksisting di rombel ini untuk semester aktif atau penugasan global
	var assignments []models.TeachingAssignment
	assignQuery := db.
		Preload("Guru", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("rombel_id = ?", rombelID)
	if semesterID != "" {
		assignQuery = assignQuery.Where("(semester_id = ? OR semester_id = '' OR semester_id IS NULL)", semesterID)
	}
	if err := assignQuery.Find(&assignments).Error; err != nil {
		return nil, err
	}

	subjectTeachersMap := make(map[string][]string)
	subjectModelMap := make(map[string]models.Subject)
	var subjectOrder []string

	for _, a := range assignments {
		subj, ok := masterByID[a.SubjectID]
		if !ok || subj.ID == "" {
			continue
		}
		if _, seen := subjectModelMap[subj.ID]; !seen {
			subjectModelMap[subj.ID] = subj
			subjectOrder = append(subjectOrder, subj.ID)
		}
		if a.Guru != nil && a.Guru.Name != "" {
			name := strings.TrimSpace(a.Guru.Name)
			exists := false
			for _, existingName := range subjectTeachersMap[subj.ID] {
				if existingName == name {
					exists = true
					break
				}
			}
			if !exists {
				subjectTeachersMap[subj.ID] = append(subjectTeachersMap[subj.ID], name)
			}
		}
	}

	discoveredMap := make(map[string]DiscoveredSubject, len(subjectOrder))
	var discoveredList []DiscoveredSubject

	for _, sID := range subjectOrder {
		item := DiscoveredSubject{
			Subject:  subjectModelMap[sID],
			GuruNama: strings.Join(subjectTeachersMap[sID], " / "),
		}
		discoveredMap[sID] = item
		discoveredList = append(discoveredList, item)
	}

	// 3. Ambil mapel dari nilai yang telah diinput untuk rombel dan semester aktif
	if semesterID != "" {
		gradedSubjectIDs := preloadedGradedSubjectIDs
		if gradedSubjectIDs == nil {
			if err := db.Model(&models.Grade{}).
				Where("rombel_id = ? AND semester_id = ?", rombelID, semesterID).
				Distinct("subject_id").
				Pluck("subject_id", &gradedSubjectIDs).Error; err != nil {
				return nil, err
			}
		}

		for _, sID := range gradedSubjectIDs {
			if _, exists := discoveredMap[sID]; !exists && sID != "" {
				if subj, found := masterByID[sID]; found {
					item := DiscoveredSubject{
						Subject:  subj,
						GuruNama: "",
					}
					discoveredMap[sID] = item
					discoveredList = append(discoveredList, item)
				}
			}
		}
	}

	// 4. Sertakan Mata Pelajaran Kurikulum Wajib Berdasarkan Tingkat
	for _, ms := range allMasterSubjects {
		if _, exists := discoveredMap[ms.ID]; !exists && ShouldIncludeMasterSubject(ms, tingkat) {
			item := DiscoveredSubject{
				Subject:  ms,
				GuruNama: "",
			}
			discoveredMap[ms.ID] = item
			discoveredList = append(discoveredList, item)
		}
	}

	return discoveredList, nil
}

// GetStudentReportData gathers all components of a student report
func (s *ReportService) GetStudentReportData(db *gorm.DB, studentID string, semesterID string) (*StudentReportData, error) {
	// 1. Get Semester
	sem, err := ResolveSemester(db, semesterID)
	if err != nil {
		return nil, fmt.Errorf("semester tidak ditemukan: %w", err)
	}

	// 2. Get Student with Rombel (lightweight WaliKelas select)
	var student models.Student
	if err := db.Preload("Rombel").
		Preload("Rombel.WaliKelas", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, nip_nik") }).
		Where("id = ?", studentID).First(&student).Error; err != nil {
		return nil, fmt.Errorf("siswa tidak ditemukan: %w", err)
	}

	rombel := student.Rombel
	if rombel == nil {
		return nil, fmt.Errorf("rombel siswa tidak valid")
	}

	// 3. Get School Profile from cache (eliminates 5MB TOAST reads per preview/PDF)
	var schoolProfile models.SchoolProfile
	hasSchoolProfile := false
	if cachedProfile, found, pErr := GetCachedSchoolProfile(db); pErr == nil && found && cachedProfile != nil {
		schoolProfile = *cachedProfile
		hasSchoolProfile = true
	}

	// 4. Only query fallback DapodikConfig / Admin user if SchoolProfile is missing NPSN or Kepala Sekolah
	var dConfig models.DapodikConfig
	if !hasSchoolProfile || schoolProfile.NPSN == "" {
		_ = db.Select("id, npsn").Where("is_active = true").First(&dConfig).Error
	}

	var kepsek models.User
	if !hasSchoolProfile || schoolProfile.KepalaSekolahNama == "" {
		_ = db.Select("id, name, nip_nik").Where("role = ?", models.RoleAdmin).First(&kepsek).Error
	}

	// Determine Fase: Tingkat 10 = Fase E, Tingkat 11-12 = Fase F
	effectiveTingkat := ResolveEffectiveTingkat(rombel.Tingkat, rombel.Name)
	fase := "Fase F"
	if effectiveTingkat == 10 {
		fase = "Fase E"
	}

	semesterFormat := ""
	if hasSchoolProfile {
		semesterFormat = schoolProfile.SemesterFormat
	}
	semesterText := FormatSemesterByTingkat(rombel.Tingkat, rombel.Name, sem.Semester, semesterFormat)

	// 6. Discover all subjects for this rombel (Assignments + Grades + Curriculum Mandatory)
	discoveredSubjects, err := s.DiscoverRombelSubjects(db, rombel.ID, rombel.Tingkat, sem.ID)
	if err != nil {
		return nil, err
	}

	// 7. Get student's grades
	var grades []models.Grade
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).Find(&grades)
	gradeMap := make(map[string]models.Grade, len(grades))
	for _, g := range grades {
		gradeMap[g.SubjectID] = g
	}

	// Map subjects and grades
	reportGrades := make([]ReportSubjectGrade, 0, len(discoveredSubjects))
	for idx, ds := range discoveredSubjects {
		item := ReportSubjectGrade{
			No:          idx + 1,
			SubjectID:   ds.Subject.ID,
			SubjectNama: ds.Subject.Nama,
			Kelompok:    ds.Subject.Kelompok,
			Urutan:      ds.Subject.Urutan,
			GuruNama:    ds.GuruNama,
		}

		if g, exists := gradeMap[ds.Subject.ID]; exists {
			if g.IsLocked || !g.IsComplete {
				item.NilaiAkhir = 0
				item.DeskripsiCapaian = g.DeskripsiCapaian
				if item.DeskripsiCapaian == "" {
					item.DeskripsiCapaian = "Penilaian belum lengkap (menunggu input dari seluruh guru pengampu)."
				}
			} else {
				item.NilaiAkhir = g.NilaiAkhir
				item.DeskripsiCapaian = g.DeskripsiCapaian
			}
		} else {
			item.NilaiAkhir = 0
			item.DeskripsiCapaian = "Belum dilakukan penilaian capaian pembelajaran."
		}

		reportGrades = append(reportGrades, item)
	}

	// 8. Get Attendance
	var att models.Attendance
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).First(&att)

	// 9. Get Extracurriculars (prefer cross-rombel extracurricular_members, fall back to legacy table)
	ekskul := make([]models.Extracurricular, 0)
	var ekskulMembers []models.ExtracurricularMember
	if err := db.Preload("Extracurricular").
		Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).
		Find(&ekskulMembers).Error; err == nil && len(ekskulMembers) > 0 {
		for _, em := range ekskulMembers {
			nama := "Ekstrakurikuler"
			if em.Extracurricular != nil && em.Extracurricular.Nama != "" {
				nama = em.Extracurricular.Nama
			}
			ekskul = append(ekskul, models.Extracurricular{
				ID:         em.ID,
				StudentID:  em.StudentID,
				SemesterID: em.SemesterID,
				NamaEkskul: nama,
				Predikat:   em.Predikat,
				Keterangan: em.Keterangan,
			})
		}
	}
	if len(ekskul) == 0 {
		db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).Find(&ekskul)
	}

	// 10. Get Wali Note
	var waliNote models.WaliKelasNote
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).First(&waliNote)

	waliName := "-"
	waliNIP := "-"
	if rombel.WaliKelas != nil {
		waliName = rombel.WaliKelas.Name
		rawNIP := strings.TrimSpace(rombel.WaliKelas.NipNik)
		// NIP PNS berformat 18 digit. Jangan gunakan NIK (16 digit) sebagai NIP
		if len(rawNIP) == 18 {
			waliNIP = rawNIP
		} else {
			waliNIP = "-"
		}
	}

	kepsekName := "Drs. H. Mulyadi, M.Pd."
	kepsekNIP := "-"
	if hasSchoolProfile && schoolProfile.KepalaSekolahNama != "" {
		kepsekName = schoolProfile.KepalaSekolahNama
		rawKepsekNIP := strings.TrimSpace(schoolProfile.KepalaSekolahNIP)
		if rawKepsekNIP != "" && rawKepsekNIP != "-" && len(rawKepsekNIP) == 18 {
			kepsekNIP = rawKepsekNIP
		} else {
			kepsekNIP = "-"
		}
	} else if kepsek.Name != "" {
		kepsekName = kepsek.Name
		rawKepsekNIP := strings.TrimSpace(kepsek.NipNik)
		if len(rawKepsekNIP) == 18 {
			kepsekNIP = rawKepsekNIP
		} else {
			kepsekNIP = "-"
		}
	}

	npsn := "20108921"
	if hasSchoolProfile && schoolProfile.NPSN != "" {
		npsn = schoolProfile.NPSN
	} else if dConfig.Npsn != "" {
		npsn = dConfig.Npsn
	}

	sekolahNama := "SMK NEGERI 1 KOTA"
	if hasSchoolProfile && schoolProfile.NamaSekolah != "" {
		sekolahNama = schoolProfile.NamaSekolah
	}

	sekolahAlamat := "Jl. Pendidikan No. 45, Kompleks Edukasi"
	if hasSchoolProfile && schoolProfile.Alamat != "" {
		sekolahAlamat = schoolProfile.Alamat
	}

	kotaSekolah := "Jakarta"
	if hasSchoolProfile && schoolProfile.TitimangsaTempat != "" {
		kotaSekolah = schoolProfile.TitimangsaTempat
	} else if hasSchoolProfile && schoolProfile.KabupatenKota != "" {
		kotaSekolah = schoolProfile.KabupatenKota
	}

	kopBaris1 := ""
	kopBaris2 := ""
	kopBaris3 := ""
	if hasSchoolProfile {
		kopBaris1 = schoolProfile.KopBaris1
		kopBaris2 = schoolProfile.KopBaris2
		kopBaris3 = schoolProfile.KopBaris3
	}

	logoKiri := ""
	logoKanan := ""
	sekolahNSS := ""
	sekolahKelurahan := ""
	sekolahKecamatan := ""
	sekolahKabupaten := ""
	sekolahProvinsi := ""
	sekolahKodePos := ""
	sekolahTelepon := ""
	sekolahEmail := ""
	sekolahWebsite := ""
	if hasSchoolProfile {
		logoKiri = schoolProfile.LogoKiri
		logoKanan = schoolProfile.LogoKanan
		sekolahNSS = schoolProfile.NSS
		sekolahKelurahan = schoolProfile.DesaKelurahan
		sekolahKecamatan = schoolProfile.Kecamatan
		sekolahKabupaten = schoolProfile.KabupatenKota
		sekolahProvinsi = schoolProfile.Provinsi
		sekolahKodePos = schoolProfile.KodePos
		sekolahTelepon = schoolProfile.Telepon
		sekolahEmail = schoolProfile.Email
		sekolahWebsite = schoolProfile.Website
	}

	// Format tanggal cetak Indonesia
	now := time.Now()
	bulanIndo := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	tanggalCetak := fmt.Sprintf("%d %s %d", now.Day(), bulanIndo[now.Month()], now.Year())
	if hasSchoolProfile {
		if sem.IsFinal() && schoolProfile.TanggalRaporPAS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPAS
		} else if !sem.IsFinal() && schoolProfile.TanggalRaporPTS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPTS
		}
	}

	jenisRaporLabel := "Laporan Hasil Penilaian Tengah Semester (PTS / STS)"
	jenisRaporCode := "mid"
	if sem.IsFinal() {
		jenisRaporLabel = "Laporan Hasil Penilaian Akhir Semester (PAS / SAS)"
		jenisRaporCode = "final"
	}

	preloadedSubjectGroups, _ := GetCachedSubjectGroups(db)
	groupedGrades, sortedGrades := GroupGradesByKelompok(reportGrades, preloadedSubjectGroups)

	return &StudentReportData{
		SekolahNama:      sekolahNama,
		SekolahNPSN:      npsn,
		SekolahNSS:       sekolahNSS,
		SekolahAlamat:    sekolahAlamat,
		SekolahKelurahan: sekolahKelurahan,
		SekolahKecamatan: sekolahKecamatan,
		SekolahKabupaten: sekolahKabupaten,
		SekolahProvinsi:  sekolahProvinsi,
		SekolahKodePos:   sekolahKodePos,
		SekolahTelepon:   sekolahTelepon,
		SekolahEmail:     sekolahEmail,
		SekolahWebsite:   sekolahWebsite,
		KopBaris1:        kopBaris1,
		KopBaris2:        kopBaris2,
		KopBaris3:        kopBaris3,
		LogoKiri:         logoKiri,
		LogoKanan:        logoKanan,
		TahunAjaran:      sem.TahunAjaran,
		Semester:         semesterText,
		JenisRapor:       jenisRaporLabel,
		JenisRaporCode:   jenisRaporCode,
		Fase:             fase,
		Kelas:            rombel.Name,
		Student:          student,
		WaliKelasNama:    waliName,
		WaliKelasNIP:     waliNIP,
		KepsekNama:       kepsekName,
		KepsekNIP:        kepsekNIP,
		TanggalCetak:     tanggalCetak,
		KotaSekolah:      kotaSekolah,
		Grades:           sortedGrades,
		GroupedGrades:    groupedGrades,
		Attendance:       &att,
		Extracurricular:  ekskul,
		WaliNote:         &waliNote,
	}, nil
}

var (
	parsedReportTmpl     *template.Template
	parsedReportTmplErr  error
	parsedReportTmplOnce sync.Once
)

func sanitizeCSSContent(s string) string {
	replacer := strings.NewReplacer(
		"\\", "",
		"\"", "",
		"\r", " ",
		"\n", " ",
		"<", "",
		">", "",
		"{", "",
		"}", "",
		";", "",
	)
	return strings.TrimSpace(replacer.Replace(s))
}

func getCompiledReportTemplate() (*template.Template, error) {
	parsedReportTmplOnce.Do(func() {
		htmlTmpl := `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <title></title>
  <style>
    @page {
      size: A4 portrait;
      margin: 12mm 15mm 15mm 15mm;
      @top-left {
        content: "";
      }
      @top-center {
        content: "";
      }
      @top-right {
        content: "";
      }
      @bottom-left {
        content: {{safeCSSFooter .Student.Name .Kelas}};
        font-family: 'Times New Roman', Times, serif;
        font-size: 8.5pt;
        color: #555;
      }
      @bottom-center {
        content: "";
      }
      @bottom-right {
        content: "Halaman " counter(page) " dari " counter(pages);
        font-family: 'Times New Roman', Times, serif;
        font-size: 8.5pt;
        color: #555;
      }
    }
    @page :first {
      @top-left {
        content: "";
      }
      @top-center {
        content: "";
      }
      @top-right {
        content: none;
      }
    }
    * {
      box-sizing: border-box;
      -webkit-print-color-adjust: exact !important;
      print-color-adjust: exact !important;
    }
    body {
      font-family: 'Times New Roman', Times, serif;
      font-size: 10.5pt;
      line-height: 1.38;
      color: #111;
      margin: 0;
      padding: 0;
      background: #fff;
    }
    .header-kop {
      border-bottom: 3px double #000;
      padding-bottom: 6px;
      margin-bottom: 8px;
    }
    .header-kop .kop-line-1 {
      margin: 0;
      font-size: 11pt;
      font-weight: bold;
      text-transform: uppercase;
      letter-spacing: 0.5px;
      line-height: 1.25;
    }
    .header-kop .kop-line-2 {
      margin: 1px 0 0 0;
      font-size: 11pt;
      font-weight: bold;
      text-transform: uppercase;
      letter-spacing: 0.4px;
      line-height: 1.2;
    }
    .header-kop .kop-line-3 {
      margin: 1px 0 0 0;
      font-size: 10pt;
      font-weight: bold;
      text-transform: uppercase;
      letter-spacing: 0.4px;
      line-height: 1.2;
    }
    .header-kop .school-name {
      margin: 2px 0 0 0;
      font-size: 12.5pt;
      font-weight: bold;
      text-transform: uppercase;
      letter-spacing: 0.5px;
      line-height: 1.2;
    }
    .header-kop p {
      margin: 2px 0 0 0;
      font-size: 8.5pt;
      font-style: normal;
      line-height: 1.25;
    }
    .student-info {
      width: 100%;
      margin-bottom: 12px;
      font-size: 10pt;
      border-collapse: collapse;
      page-break-inside: avoid;
      break-inside: avoid;
    }
    .student-info td {
      padding: 2.5px 4px;
      vertical-align: top;
    }
    table.data-table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 12px;
      font-size: 9.5pt;
      page-break-inside: auto;
      break-inside: auto;
    }
    table.data-table thead {
      display: table-header-group !important;
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    table.data-table tbody tr {
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    table.data-table th, table.data-table td {
      border: 1px solid #333;
      padding: 5px 6.5px;
      vertical-align: top;
    }
    table.data-table th {
      background-color: #f2f2f2;
      font-weight: bold;
      text-align: center;
    }
    tr.group-header-row {
      background-color: #f2f4f7;
      page-break-inside: avoid !important;
      break-inside: avoid !important;
      page-break-after: avoid !important;
      break-after: avoid !important;
    }
    .text-center { text-align: center; }
    .text-bold { font-weight: bold; }
    .section-title {
      font-size: 10pt;
      font-weight: bold;
      margin-top: 10px;
      margin-bottom: 4px;
      text-transform: uppercase;
      page-break-after: avoid !important;
      break-after: avoid !important;
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    .keep-together {
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    .signatures {
      width: 100%;
      margin-top: 22px;
      border-collapse: collapse;
      font-size: 9.5pt;
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    .signatures tr {
      page-break-inside: avoid !important;
      break-inside: avoid !important;
    }
    .signatures td {
      text-align: center;
      vertical-align: top;
      padding: 0 5px;
    }
    .sig-space {
      height: 55px;
    }
    .sig-name {
      font-weight: bold;
      text-decoration: underline;
    }
  </style>
</head>
<body>

  <!-- KOP SURAT (DARI IDENTITAS SEKOLAH) -->
  <div class="header-kop">
    <table style="width: 100%; border-collapse: collapse; margin-bottom: 2px;">
      <tr>
        {{if .LogoKiri}}
        <td style="width: 80px; text-align: center; vertical-align: middle; padding-right: 12px;">
          <img src="{{safeURL .LogoKiri}}" alt="Logo Sekolah" style="max-height: 75px; max-width: 80px; object-fit: contain; display: block; margin: 0 auto;" />
        </td>
        {{end}}
        <td style="text-align: center; vertical-align: middle;">
          {{if .KopBaris1}}<div class="kop-line-1">{{.KopBaris1}}</div>{{end}}
          {{if .KopBaris2}}<div class="kop-line-2">{{.KopBaris2}}</div>{{end}}
          {{if .KopBaris3}}<div class="kop-line-3">{{.KopBaris3}}</div>{{end}}
          <div class="school-name">{{.SekolahNama}}</div>
          <p>{{cleanAddress .SekolahAlamat .SekolahKecamatan .SekolahKabupaten .SekolahProvinsi .SekolahKodePos}}</p>
          {{$kontak := formatKontakKop .SekolahTelepon .SekolahEmail .SekolahWebsite .SekolahNPSN .SekolahNSS}}
          {{if $kontak}}<p>{{$kontak}}</p>{{end}}
        </td>
        {{if .LogoKanan}}
        <td style="width: 80px; text-align: center; vertical-align: middle; padding-left: 12px;">
          <img src="{{safeURL .LogoKanan}}" alt="Logo Pemda" style="max-height: 75px; max-width: 80px; object-fit: contain; display: block; margin: 0 auto;" />
        </td>
        {{else if .LogoKiri}}
        <td style="width: 80px; padding-left: 12px;"></td>
        {{end}}
      </tr>
    </table>
  </div>

  <!-- IDENTITAS SISWA -->
  <table class="student-info">
    <tr>
      <td style="width: 18%; vertical-align: top;">Nama Peserta Didik</td>
      <td style="width: 2%; vertical-align: top;">:</td>
      <td style="width: 42%; vertical-align: top; font-weight: bold; text-transform: uppercase;">{{.Student.Name}}</td>
      <td style="width: 16%; vertical-align: top;">Kelas</td>
      <td style="width: 2%; vertical-align: top;">:</td>
      <td style="width: 20%; vertical-align: top;">{{.Kelas}}</td>
    </tr>
    <tr>
      <td style="vertical-align: top;">Nomor Induk/NISN</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top;">{{formatNisNisn .Student.Nis .Student.Nisn}}</td>
      <td style="vertical-align: top;">Fase</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top;">{{cleanFase .Fase}}</td>
    </tr>
    <tr>
      <td style="vertical-align: top;">Sekolah</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top;">{{.SekolahNama}}</td>
      <td style="vertical-align: top;">Semester</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top;">{{.Semester}}</td>
    </tr>
    <tr>
      <td style="vertical-align: top;">Alamat</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top; line-height: 1.3;">{{cleanAddress .SekolahAlamat .SekolahKecamatan .SekolahKabupaten .SekolahProvinsi .SekolahKodePos}}</td>
      <td style="vertical-align: top;">Tahun Pelajaran</td>
      <td style="vertical-align: top;">:</td>
      <td style="vertical-align: top;">{{.TahunAjaran}}</td>
    </tr>
  </table>

  <!-- TABEL CAPAIAN HASIL BELAJAR -->
  <div class="section-title">A. Capaian Hasil Belajar Mata Pelajaran</div>
  <table class="data-table">
    <thead>
      <tr>
        <th style="width: 5%;">No</th>
        <th style="width: 32%;">Mata Pelajaran</th>
        <th style="width: 10%;">Nilai Akhir</th>
        <th style="width: 53%;">{{if eq .JenisRaporCode "final"}}Capaian Kompetensi Akhir Semester{{else}}Capaian Kompetensi Tengah Semester{{end}}</th>
      </tr>
    </thead>
    <tbody>
      {{if .GroupedGrades}}
        {{range .GroupedGrades}}
        <tr class="group-header-row" style="background-color: #f2f4f7;">
          <td colspan="4" style="font-weight: bold; font-size: 9.5pt; padding: 5px 8px; text-transform: uppercase; letter-spacing: 0.3px;">
            {{.NamaKelompok}}
          </td>
        </tr>
        {{range .Grades}}
        <tr>
          <td class="text-center">{{.No}}</td>
          <td>
            <div class="text-bold">{{.SubjectNama}}</div>
            <div style="font-size: 8.5pt; color: #555;">{{if .GuruNama}}Pengampu: {{.GuruNama}}{{end}}</div>
          </td>
          <td class="text-center text-bold">{{if gt .NilaiAkhir 0.0}}{{.NilaiAkhir}}{{else}}-{{end}}</td>
          <td style="text-align: justify; font-size: 9.5pt;">{{.DeskripsiCapaian}}</td>
        </tr>
        {{end}}
        {{end}}
      {{else if .Grades}}
        {{range .Grades}}
        <tr>
          <td class="text-center">{{.No}}</td>
          <td>
            <div class="text-bold">{{.SubjectNama}}</div>
            <div style="font-size: 8.5pt; color: #555;">{{if .GuruNama}}Pengampu: {{.GuruNama}}{{end}}</div>
          </td>
          <td class="text-center text-bold">{{if gt .NilaiAkhir 0.0}}{{.NilaiAkhir}}{{else}}-{{end}}</td>
          <td style="text-align: justify; font-size: 9.5pt;">{{.DeskripsiCapaian}}</td>
        </tr>
        {{end}}
      {{else}}
        <tr>
          <td colspan="4" class="text-center" style="font-style: italic; color: #777; padding: 10px;">Belum ada data mata pelajaran atau nilai pada semester ini.</td>
        </tr>
      {{end}}
    </tbody>
  </table>

  <!-- EKSTRAKURIKULER -->
  <div class="keep-together">
    <div class="section-title">B. Kegiatan Ekstrakurikuler</div>
    <table class="data-table">
      <thead>
        <tr>
          <th style="width: 5%;">No</th>
          <th style="width: 35%;">Kegiatan Ekstrakurikuler</th>
          <th style="width: 15%;">Predikat</th>
          <th style="width: 45%;">Keterangan</th>
        </tr>
      </thead>
      <tbody>
        {{if .Extracurricular}}
          {{range $i, $e := .Extracurricular}}
          <tr>
            <td class="text-center">{{add $i 1}}</td>
            <td class="text-bold">{{$e.NamaEkskul}}</td>
            <td class="text-center">{{$e.Predikat}}</td>
            <td>{{$e.Keterangan}}</td>
          </tr>
          {{end}}
        {{else}}
          <tr>
            <td class="text-center">1</td>
            <td class="text-center">-</td>
            <td class="text-center">-</td>
            <td class="text-center">-</td>
          </tr>
        {{end}}
      </tbody>
    </table>
  </div>

  <!-- PRESENSI & CATATAN WALI KELAS -->
  <div class="keep-together">
    <table style="width: 100%; border-collapse: collapse; margin-bottom: 10px;">
      <tr>
        <!-- Kolom Ketidakhadiran -->
        <td style="width: 40%; vertical-align: top; padding-right: 10px;">
          <div class="section-title">C. Ketidakhadiran</div>
          <table class="data-table">
            <tr>
              <td style="width: 65%;">Sakit</td>
              <td style="width: 35%;" class="text-center text-bold">{{if .Attendance}}{{.Attendance.Sakit}} hari{{else}}0 hari{{end}}</td>
            </tr>
            <tr>
              <td>Izin</td>
              <td class="text-center text-bold">{{if .Attendance}}{{.Attendance.Izin}} hari{{else}}0 hari{{end}}</td>
            </tr>
            <tr>
              <td>Tanpa Keterangan</td>
              <td class="text-center text-bold">{{if .Attendance}}{{.Attendance.TanpaKeterangan}} hari{{else}}0 hari{{end}}</td>
            </tr>
          </table>
        </td>

        <!-- Kolom Catatan Wali Kelas -->
        <td style="width: 60%; vertical-align: top;">
          <div class="section-title">D. Catatan Wali Kelas</div>
          <table class="data-table">
            <tr>
              <td style="min-height: 80px; font-style: italic; padding: 10px; font-size: 9.5pt; text-align: justify;">
                {{if and .WaliNote .WaliNote.Catatan}}
                  "{{.WaliNote.Catatan}}"
                {{else}}
                  "Tingkatkan kedisiplinan dan semangat belajar dalam mencapai kompetensi yang diharapkan."
                {{end}}
              </td>
            </tr>
          </table>
        </td>
      </tr>
    </table>
  </div>

  <!-- TANDA TANGAN -->
  <div class="keep-together">
    <table class="signatures">
      <tr>
        <td style="width: 45%; vertical-align: top;">
          <div>Orang Tua/Wali</div>
          <div class="sig-space"></div>
          <div style="letter-spacing: 1px;">................................................</div>
        </td>
        <td style="width: 10%;"></td>
        <td style="width: 45%; vertical-align: top;">
          <div>{{.KotaSekolah}}, {{.TanggalCetak}}</div>
          <div>Wali Kelas</div>
          <div class="sig-space"></div>
          <div class="sig-name">{{.WaliKelasNama}}</div>
          <div>NIP. {{formatNip .WaliKelasNIP}}</div>
        </td>
      </tr>
      <tr>
        <td colspan="3" style="vertical-align: top; padding-top: 18px;">
          <div>Mengetahui,</div>
          <div>Kepala Sekolah</div>
          <div class="sig-space"></div>
          <div class="sig-name">{{.KepsekNama}}</div>
          <div>NIP. {{formatNip .KepsekNIP}}</div>
        </td>
      </tr>
    </table>
  </div>

</body>
</html>`

	tmpl, err := template.New("rapor").Funcs(template.FuncMap{
		"add":     func(a, b int) int { return a + b },
		"safeURL": func(u string) template.URL { return template.URL(sanitizeTemplateLogoURL(u)) },
		"safeCSSFooter": func(studentName, kelas string) template.CSS {
			return template.CSS(fmt.Sprintf(`"%s • %s"`, sanitizeCSSContent(studentName), sanitizeCSSContent(kelas)))
		},
		"cleanFase": func(f string) string {
			return strings.TrimSpace(strings.TrimPrefix(f, "Fase"))
		},
		"formatNisNisn": func(nis, nisn string) string {
			nis = strings.TrimSpace(nis)
			nisn = strings.TrimSpace(nisn)
			hasNis := nis != "" && nis != "-"
			hasNisn := nisn != "" && nisn != "-"
			if hasNis && hasNisn {
				return nis + " / " + nisn
			}
			if hasNis {
				return nis
			}
			if hasNisn {
				return nisn
			}
			return "-"
		},
		"cleanAddress": func(addr, kec, kab, prov, pos string) string {
			clean := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(addr), ", Indonesia"))
			if clean == "" {
				return "-"
			}
			lower := strings.ToLower(clean)
			if kec != "" && !strings.Contains(lower, strings.ToLower(kec)) {
				clean += ", Kec. " + kec
			}
			if kab != "" && !strings.Contains(lower, strings.ToLower(kab)) {
				clean += ", " + kab
			}
			if prov != "" && !strings.Contains(lower, strings.ToLower(prov)) {
				clean += ", " + prov
			}
			if pos != "" && !strings.Contains(clean, pos) {
				clean += " " + pos
			}
			return clean
		},
		"formatKontakKop": func(telp, email, web, npsn, nss string) string {
			parts := make([]string, 0, 5)
			if telp = strings.TrimSpace(telp); telp != "" {
				parts = append(parts, "Telp: "+telp)
			}
			if email = strings.TrimSpace(email); email != "" {
				parts = append(parts, "Email: "+email)
			}
			if web = strings.TrimSpace(web); web != "" {
				parts = append(parts, "Web: "+web)
			}
			if npsn = strings.TrimSpace(npsn); npsn != "" {
				parts = append(parts, "NPSN: "+npsn)
			}
			if nss = strings.TrimSpace(nss); nss != "" {
				parts = append(parts, "NSS: "+nss)
			}
			return strings.Join(parts, " • ")
		},
		"formatNip": func(nip string) string {
			nip = strings.TrimSpace(nip)
			if nip == "" || nip == "-" || len(nip) == 16 {
				return "-"
			}
			return nip
		},
	}).Parse(htmlTmpl)
		parsedReportTmpl = tmpl
		parsedReportTmplErr = err
	})
	return parsedReportTmpl, parsedReportTmplErr
}

// GenerateReportHTML builds the complete print-ready HTML for Kurikulum Merdeka Mid Semester
func (s *ReportService) GenerateReportHTML(data *StudentReportData) (string, error) {
	return s.GenerateReportHTMLWithOptions(data, "standard")
}

// GenerateReportHTMLWithOptions builds print-ready multi-page A4 HTML using the compiled XSS-safe template.
func (s *ReportService) GenerateReportHTMLWithOptions(data *StudentReportData, density string) (string, error) {
	if density != "compact" {
		density = "standard"
	}
	if data != nil {
		data.Density = density
	}
	tmpl, err := getCompiledReportTemplate()
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

var (
	chromeBinPath string
	chromeBinOnce sync.Once
)

func getChromeBinary() string {
	chromeBinOnce.Do(func() {
		chromeBinPath = "google-chrome"
		for _, candidate := range []string{"google-chrome", "chromium-browser", "chromium"} {
			if path, err := exec.LookPath(candidate); err == nil {
				chromeBinPath = path
				break
			}
		}
	})
	return chromeBinPath
}

// GeneratePDF renders HTML to PDF using the persistent Chromium CDP pool (interactive single-PDF priority).
func (s *ReportService) GeneratePDF(htmlContent string) ([]byte, error) {
	return s.GeneratePDFWithPriority(context.Background(), htmlContent, PDFPrioritySingle)
}

// GeneratePDFWithContext renders HTML to PDF respecting request cancellation with single-PDF priority.
func (s *ReportService) GeneratePDFWithContext(ctx context.Context, htmlContent string) ([]byte, error) {
	return s.GeneratePDFWithPriority(ctx, htmlContent, PDFPrioritySingle)
}

// GeneratePDFWithPriority renders HTML to PDF using the persistent Chromium CDP pool with priority lane scheduling.
func (s *ReportService) GeneratePDFWithPriority(ctx context.Context, htmlContent string, priority PDFPriority) ([]byte, error) {
	return getDefaultChromePool().RenderPDF(ctx, htmlContent, priority)
}

// StreamRombelZip streams a ZIP file containing PDFs of all students directly to an io.Writer (e.g. gin ResponseWriter)
// Minimizes RAM usage from tens of megabytes to a few megabytes and eliminates N+1 database queries.
func (s *ReportService) StreamRombelZip(db *gorm.DB, rombelID string, semesterID string, out io.Writer) (string, error) {
	return s.StreamRombelZipWithContextAndDensity(context.Background(), db, rombelID, semesterID, out, "standard")
}

func (s *ReportService) StreamRombelZipWithContext(ctx context.Context, db *gorm.DB, rombelID string, semesterID string, out io.Writer) (string, error) {
	return s.StreamRombelZipWithContextAndDensity(ctx, db, rombelID, semesterID, out, "standard")
}

func (s *ReportService) StreamRombelZipWithContextAndDensity(ctx context.Context, db *gorm.DB, rombelID string, semesterID string, out io.Writer, density string) (string, error) {
	if density != "compact" {
		density = "standard"
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("proses pembuatan zip dibatalkan sebelum dimulai: %w", err)
	}

	// 1. Get Semester once
	sem, err := ResolveSemester(db, semesterID)
	if err != nil {
		return "", fmt.Errorf("semester tidak ditemukan: %w", err)
	}

	// 2. Get Rombel with WaliKelas once
	var rombel models.Rombel
	if err := db.Preload("WaliKelas", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, nip_nik") }).
		Where("id = ?", rombelID).First(&rombel).Error; err != nil {
		return "", fmt.Errorf("rombel tidak ditemukan: %w", err)
	}

	// 3. Get active Students in Rombel only
	var students []models.Student
	if err := db.Where("rombel_id = ? AND is_active = ?", rombelID, true).Order("name ASC").Find(&students).Error; err != nil {
		return "", fmt.Errorf("gagal mengambil data siswa: %w", err)
	}

	if len(students) == 0 {
		return "", fmt.Errorf("tidak ada siswa aktif di rombel ini")
	}

	// 4. Get School Profile from cache once
	var schoolProfile models.SchoolProfile
	hasSchoolProfile := false
	if cachedProfile, found, pErr := GetCachedSchoolProfile(db); pErr == nil && found && cachedProfile != nil {
		schoolProfile = *cachedProfile
		hasSchoolProfile = true
	}

	// 5. Only query fallback DapodikConfig / Admin user if SchoolProfile is missing NPSN or Kepala Sekolah
	var dConfig models.DapodikConfig
	if !hasSchoolProfile || schoolProfile.NPSN == "" {
		_ = db.Select("id, npsn").Where("is_active = true").First(&dConfig).Error
	}

	var kepsek models.User
	if !hasSchoolProfile || schoolProfile.KepalaSekolahNama == "" {
		_ = db.Select("id, name, nip_nik").Where("role = ?", models.RoleAdmin).First(&kepsek).Error
	}

	// 6. Bulk fetch all grades in this rombel & semester ONCE and reuse graded subject IDs for discovery
	var allGrades []models.Grade
	if err := db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&allGrades).Error; err != nil {
		return "", fmt.Errorf("gagal memuat nilai rombel: %w", err)
	}
	studentGradesMap := make(map[string]map[string]models.Grade)
	gradedSubjectSet := make(map[string]struct{})
	gradedSubjectIDs := make([]string, 0)
	for _, g := range allGrades {
		if _, ok := studentGradesMap[g.StudentID]; !ok {
			studentGradesMap[g.StudentID] = make(map[string]models.Grade)
		}
		studentGradesMap[g.StudentID][g.SubjectID] = g
		if g.SubjectID != "" {
			if _, seen := gradedSubjectSet[g.SubjectID]; !seen {
				gradedSubjectSet[g.SubjectID] = struct{}{}
				gradedSubjectIDs = append(gradedSubjectIDs, g.SubjectID)
			}
		}
	}

	// 7. Discover all subjects for this rombel once (reusing gradedSubjectIDs to avoid a 2nd grades query)
	discoveredSubjects, err := s.DiscoverRombelSubjectsWithGradedIDs(db, rombel.ID, rombel.Tingkat, sem.ID, gradedSubjectIDs)
	if err != nil {
		return "", err
	}

	// 8. Pre-fetch Subject Groups from cache once
	preloadedSubjectGroups, _ := GetCachedSubjectGroups(db)

	// 10. Bulk fetch attendances, extracurriculars, wali notes in this rombel (3 queries instead of 3xN)
	var allAttendances []models.Attendance
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&allAttendances)
	attendanceMap := make(map[string]models.Attendance)
	for _, a := range allAttendances {
		attendanceMap[a.StudentID] = a
	}

	studentIDs := make([]string, 0, len(students))
	for _, s := range students {
		studentIDs = append(studentIDs, s.ID)
	}

	ekskulMap := make(map[string][]models.Extracurricular)
	var allEkskulMembers []models.ExtracurricularMember
	if len(studentIDs) > 0 {
		db.Preload("Extracurricular").
			Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).
			Find(&allEkskulMembers)
	}
	if len(allEkskulMembers) > 0 {
		for _, em := range allEkskulMembers {
			nama := "Ekstrakurikuler"
			if em.Extracurricular != nil && em.Extracurricular.Nama != "" {
				nama = em.Extracurricular.Nama
			}
			ekskulMap[em.StudentID] = append(ekskulMap[em.StudentID], models.Extracurricular{
				ID:         em.ID,
				StudentID:  em.StudentID,
				SemesterID: em.SemesterID,
				NamaEkskul: nama,
				Predikat:   em.Predikat,
				Keterangan: em.Keterangan,
			})
		}
	} else {
		var allEkskuls []models.Extracurricular
		db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&allEkskuls)
		for _, e := range allEkskuls {
			ekskulMap[e.StudentID] = append(ekskulMap[e.StudentID], e)
		}
	}

	var allNotes []models.WaliKelasNote
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&allNotes)
	notesMap := make(map[string]models.WaliKelasNote)
	for _, n := range allNotes {
		notesMap[n.StudentID] = n
	}

	// Common metadata constants
	effectiveTingkat := ResolveEffectiveTingkat(rombel.Tingkat, rombel.Name)
	fase := "Fase F"
	if effectiveTingkat == 10 {
		fase = "Fase E"
	}
	semesterFormat := ""
	if hasSchoolProfile {
		semesterFormat = schoolProfile.SemesterFormat
	}
	semesterText := FormatSemesterByTingkat(rombel.Tingkat, rombel.Name, sem.Semester, semesterFormat)
	waliName := "-"
	waliNIP := "-"
	if rombel.WaliKelas != nil {
		waliName = rombel.WaliKelas.Name
		rawNIP := strings.TrimSpace(rombel.WaliKelas.NipNik)
		if len(rawNIP) == 18 {
			waliNIP = rawNIP
		} else {
			waliNIP = "-"
		}
	}
	kepsekName := "Drs. H. Mulyadi, M.Pd."
	kepsekNIP := "-"
	if hasSchoolProfile && schoolProfile.KepalaSekolahNama != "" {
		kepsekName = schoolProfile.KepalaSekolahNama
		rawKepsekNIP := strings.TrimSpace(schoolProfile.KepalaSekolahNIP)
		if rawKepsekNIP != "" && rawKepsekNIP != "-" && len(rawKepsekNIP) == 18 {
			kepsekNIP = rawKepsekNIP
		} else {
			kepsekNIP = "-"
		}
	} else if kepsek.Name != "" {
		kepsekName = kepsek.Name
		rawKepsekNIP := strings.TrimSpace(kepsek.NipNik)
		if len(rawKepsekNIP) == 18 {
			kepsekNIP = rawKepsekNIP
		} else {
			kepsekNIP = "-"
		}
	}

	npsn := "20108921"
	if hasSchoolProfile && schoolProfile.NPSN != "" {
		npsn = schoolProfile.NPSN
	} else if dConfig.Npsn != "" {
		npsn = dConfig.Npsn
	}

	sekolahNama := "SMK NEGERI 1 KOTA"
	if hasSchoolProfile && schoolProfile.NamaSekolah != "" {
		sekolahNama = schoolProfile.NamaSekolah
	}

	sekolahAlamat := "Jl. Pendidikan No. 45, Kompleks Edukasi"
	if hasSchoolProfile && schoolProfile.Alamat != "" {
		sekolahAlamat = schoolProfile.Alamat
	}

	kotaSekolah := "Jakarta"
	if hasSchoolProfile && schoolProfile.TitimangsaTempat != "" {
		kotaSekolah = schoolProfile.TitimangsaTempat
	} else if hasSchoolProfile && schoolProfile.KabupatenKota != "" {
		kotaSekolah = schoolProfile.KabupatenKota
	}

	kopBaris1 := ""
	kopBaris2 := ""
	kopBaris3 := ""
	if hasSchoolProfile {
		kopBaris1 = schoolProfile.KopBaris1
		kopBaris2 = schoolProfile.KopBaris2
		kopBaris3 = schoolProfile.KopBaris3
	}

	logoKiri := ""
	logoKanan := ""
	sekolahNSS := ""
	sekolahKelurahan := ""
	sekolahKecamatan := ""
	sekolahKabupaten := ""
	sekolahProvinsi := ""
	sekolahKodePos := ""
	sekolahTelepon := ""
	sekolahEmail := ""
	sekolahWebsite := ""
	if hasSchoolProfile {
		logoKiri = schoolProfile.LogoKiri
		logoKanan = schoolProfile.LogoKanan
		sekolahNSS = schoolProfile.NSS
		sekolahKelurahan = schoolProfile.DesaKelurahan
		sekolahKecamatan = schoolProfile.Kecamatan
		sekolahKabupaten = schoolProfile.KabupatenKota
		sekolahProvinsi = schoolProfile.Provinsi
		sekolahKodePos = schoolProfile.KodePos
		sekolahTelepon = schoolProfile.Telepon
		sekolahEmail = schoolProfile.Email
		sekolahWebsite = schoolProfile.Website
	}

	// Format tanggal cetak Indonesia
	now := time.Now()
	bulanIndo := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	tanggalCetak := fmt.Sprintf("%d %s %d", now.Day(), bulanIndo[now.Month()], now.Year())
	if hasSchoolProfile {
		if sem.IsFinal() && schoolProfile.TanggalRaporPAS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPAS
		} else if !sem.IsFinal() && schoolProfile.TanggalRaporPTS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPTS
		}
	}

	jenisRaporLabel := "Laporan Hasil Penilaian Tengah Semester (PTS / STS)"
	jenisRaporCode := "mid"
	if sem.IsFinal() {
		jenisRaporLabel = "Laporan Hasil Penilaian Akhir Semester (PAS / SAS)"
		jenisRaporCode = "final"
	}

	// Serve decoded base64 logos once over an ephemeral 127.0.0.1 asset server instead of
	// cloning 2x 2.67MB base64 strings into every student's HTML document.
	logoSrv, renderLogoKiri, renderLogoKanan := newZipLogoServer(logoKiri, logoKanan)
	defer logoSrv.Close()

	// 11. Fixed worker pool with bounded backpressure channel and fail-fast cancellation
	const workerCount = 3
	type studentPDFJob struct {
		idx     int
		student models.Student
	}
	type studentPDFResult struct {
		idx      int
		fileName string
		pdfBytes []byte
		err      error
	}

	zipCtx, cancelZip := context.WithCancel(ctx)
	defer cancelZip()

	jobs := make(chan studentPDFJob)
	resultsChan := make(chan studentPDFResult, workerCount)
	var wg sync.WaitGroup

	numWorkers := workerCount
	if len(students) < numWorkers {
		numWorkers = len(students)
	}

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if zipCtx.Err() != nil {
					return
				}
				i := job.idx
				st := job.student

				gradeMap := studentGradesMap[st.ID]
				reportGrades := make([]ReportSubjectGrade, 0, len(discoveredSubjects))
				for itemIdx, ds := range discoveredSubjects {
					item := ReportSubjectGrade{
						No:          itemIdx + 1,
						SubjectID:   ds.Subject.ID,
						SubjectNama: ds.Subject.Nama,
						Kelompok:    ds.Subject.Kelompok,
						Urutan:      ds.Subject.Urutan,
						GuruNama:    ds.GuruNama,
					}
					if g, exists := gradeMap[ds.Subject.ID]; exists {
						if g.IsLocked || !g.IsComplete {
							item.NilaiAkhir = 0
							item.DeskripsiCapaian = g.DeskripsiCapaian
							if item.DeskripsiCapaian == "" {
								item.DeskripsiCapaian = "Penilaian belum lengkap (menunggu input dari seluruh guru pengampu)."
							}
						} else {
							item.NilaiAkhir = g.NilaiAkhir
							item.DeskripsiCapaian = g.DeskripsiCapaian
						}
					} else {
						item.NilaiAkhir = 0
						item.DeskripsiCapaian = "Belum dilakukan penilaian capaian pembelajaran."
					}
					reportGrades = append(reportGrades, item)
				}

				att := attendanceMap[st.ID]
				ekskul := ekskulMap[st.ID]
				waliNote := notesMap[st.ID]

				groupedGrades, sortedGrades := GroupGradesByKelompok(reportGrades, preloadedSubjectGroups)

				data := &StudentReportData{
					SekolahNama:      sekolahNama,
					SekolahNPSN:      npsn,
					SekolahNSS:       sekolahNSS,
					SekolahAlamat:    sekolahAlamat,
					SekolahKelurahan: sekolahKelurahan,
					SekolahKecamatan: sekolahKecamatan,
					SekolahKabupaten: sekolahKabupaten,
					SekolahProvinsi:  sekolahProvinsi,
					SekolahKodePos:   sekolahKodePos,
					SekolahTelepon:   sekolahTelepon,
					SekolahEmail:     sekolahEmail,
					SekolahWebsite:   sekolahWebsite,
					KopBaris1:        kopBaris1,
					KopBaris2:        kopBaris2,
					KopBaris3:        kopBaris3,
					LogoKiri:         renderLogoKiri,
					LogoKanan:        renderLogoKanan,
					TahunAjaran:      sem.TahunAjaran,
					Semester:         semesterText,
					JenisRapor:       jenisRaporLabel,
					JenisRaporCode:   jenisRaporCode,
					Fase:             fase,
					Kelas:            rombel.Name,
					Student:          st,
					WaliKelasNama:    waliName,
					WaliKelasNIP:     waliNIP,
					KepsekNama:       kepsekName,
					KepsekNIP:        kepsekNIP,
					TanggalCetak:     tanggalCetak,
					KotaSekolah:      kotaSekolah,
					Grades:           sortedGrades,
					GroupedGrades:    groupedGrades,
					Attendance:       &att,
					Extracurricular:  ekskul,
					WaliNote:         &waliNote,
					Density:          density,
				}

				htmlContent, err := s.GenerateReportHTMLWithOptions(data, density)
				if err != nil {
					select {
					case resultsChan <- studentPDFResult{idx: i, err: fmt.Errorf("siswa %s: %w", st.Name, err)}:
					case <-zipCtx.Done():
					}
					return
				}

				pdfBytes, err := s.GeneratePDFWithPriority(zipCtx, htmlContent, PDFPriorityBatch)
				if err != nil {
					select {
					case resultsChan <- studentPDFResult{idx: i, err: fmt.Errorf("siswa %s: %w", st.Name, err)}:
					case <-zipCtx.Done():
					}
					return
				}

				fileName := fmt.Sprintf("%02d_%s_%s.pdf", i+1, utils.SanitizeFilename(st.Nisn), utils.SanitizeFilename(st.Name))
				select {
				case resultsChan <- studentPDFResult{
					idx:      i,
					fileName: fileName,
					pdfBytes: pdfBytes,
				}:
				case <-zipCtx.Done():
					return
				}
			}
		}()
	}

	// Producer feeds fixed worker pool and stops immediately on cancellation
	go func() {
		defer close(jobs)
		for idx, student := range students {
			select {
			case jobs <- studentPDFJob{idx: idx, student: student}:
			case <-zipCtx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	zipWriter := zip.NewWriter(out)
	var firstErr error
	for res := range resultsChan {
		if firstErr != nil {
			continue
		}
		if res.err != nil {
			firstErr = res.err
			cancelZip()
			continue
		}
		if len(res.pdfBytes) == 0 {
			firstErr = fmt.Errorf("hasil PDF kosong untuk entri %s", res.fileName)
			cancelZip()
			continue
		}
		f, err := zipWriter.Create(res.fileName)
		if err != nil {
			firstErr = fmt.Errorf("gagal membuat entri ZIP %s: %w", res.fileName, err)
			cancelZip()
			continue
		}
		if _, err := f.Write(res.pdfBytes); err != nil {
			firstErr = fmt.Errorf("gagal menulis entri ZIP %s: %w", res.fileName, err)
			cancelZip()
			continue
		}
	}

	if firstErr != nil {
		return "", fmt.Errorf("proses pembuatan zip gagal: %w", firstErr)
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("proses pembuatan zip dibatalkan: %w", err)
	}

	if err := zipWriter.Close(); err != nil {
		return "", fmt.Errorf("gagal menyelesaikan file ZIP: %w", err)
	}

	zipFilename := fmt.Sprintf("Rapor_Mid_%s.zip", utils.SanitizeFilename(rombel.Name))
	return zipFilename, nil
}

// GenerateRombelZip generates a ZIP file containing PDFs of all students in a rombel
func (s *ReportService) GenerateRombelZip(db *gorm.DB, rombelID string, semesterID string) ([]byte, string, error) {
	buf := new(bytes.Buffer)
	zipFilename, err := s.StreamRombelZipWithContext(context.Background(), db, rombelID, semesterID, buf)
	if err != nil {
		return nil, "", err
	}
	return buf.Bytes(), zipFilename, nil
}

// GetGradeProgress calculates completion percentage of grade inputs per subject & rombel
func (s *ReportService) GetGradeProgress(db *gorm.DB, semesterID string) ([]GradeProgressItem, error) {
	sem, err := ResolveSemester(db, semesterID)
	if err != nil {
		return nil, err
	}

	// 1. Ambil seluruh rombel utama (non-ekskul via indexed boolean column; does not exclude SMK Multimedia classes)
	var rombels []models.Rombel
	if err := db.Where("is_ekskul = ?", false).
		Order("tingkat ASC, name ASC").Find(&rombels).Error; err != nil {
		return nil, err
	}

	// Bulk aggregate active students per rombel
	type RombelTotal struct {
		RombelID string `gorm:"column:rombel_id"`
		Total    int64  `gorm:"column:total"`
	}
	var rombelTotals []RombelTotal
	if err := db.Model(&models.Student{}).
		Select("rombel_id, count(*) as total").
		Where("is_active = ?", true).
		Group("rombel_id").
		Scan(&rombelTotals).Error; err != nil {
		return nil, err
	}

	totalStudentsMap := make(map[string]int64, len(rombelTotals))
	for _, rt := range rombelTotals {
		totalStudentsMap[rt.RombelID] = rt.Total
	}

	// Bulk aggregate graded active students per rombel + subject in this semester
	type GradedTotal struct {
		RombelID  string `gorm:"column:rombel_id"`
		SubjectID string `gorm:"column:subject_id"`
		Graded    int64  `gorm:"column:graded"`
	}
	var gradedTotals []GradedTotal
	if err := db.Table("grades").
		Select("grades.rombel_id, grades.subject_id, COUNT(*) as graded").
		Joins("JOIN students ON students.id = grades.student_id AND students.is_active = ?", true).
		Where("grades.semester_id = ? AND grades.nilai_akhir > 0", sem.ID).
		Group("grades.rombel_id, grades.subject_id").
		Scan(&gradedTotals).Error; err != nil {
		return nil, err
	}

	gradedMap := make(map[string]int64, len(gradedTotals))
	gradedSubjectsByRombel := make(map[string][]string)
	for _, gt := range gradedTotals {
		key := fmt.Sprintf("%s_%s", gt.RombelID, gt.SubjectID)
		gradedMap[key] = gt.Graded
		gradedSubjectsByRombel[gt.RombelID] = append(gradedSubjectsByRombel[gt.RombelID], gt.SubjectID)
	}

	// Load master subjects from cache & teaching assignments for active/global semester without redundant Subject preload
	allMasterSubjects, err := GetCachedMasterSubjects(db)
	if err != nil {
		return nil, err
	}
	masterByID := make(map[string]models.Subject, len(allMasterSubjects))
	for _, ms := range allMasterSubjects {
		masterByID[ms.ID] = ms
	}

	var allAssignments []models.TeachingAssignment
	if err := db.
		Preload("Guru", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("semester_id = ? OR semester_id = '' OR semester_id IS NULL", sem.ID).
		Find(&allAssignments).Error; err != nil {
		return nil, err
	}
	assignmentsByRombel := make(map[string][]models.TeachingAssignment)
	for _, a := range allAssignments {
		assignmentsByRombel[a.RombelID] = append(assignmentsByRombel[a.RombelID], a)
	}

	progressList := make([]GradeProgressItem, 0)

	for _, r := range rombels {
		totalStudents := totalStudentsMap[r.ID]
		if totalStudents == 0 {
			continue
		}

		// Discover subjects in-memory from preloaded assignments (joining team-teaching names), graded subjects, and master curriculum
		seenSubjects := make(map[string]bool)
		subjectTeachers := make(map[string][]string)
		subjectTeacherIDs := make(map[string][]string)
		subjectOrder := make([]string, 0)
		discoveredSubjects := make([]DiscoveredSubject, 0)

		for _, a := range assignmentsByRombel[r.ID] {
			subj, ok := masterByID[a.SubjectID]
			if !ok || subj.ID == "" {
				continue
			}
			if !seenSubjects[subj.ID] {
				seenSubjects[subj.ID] = true
				subjectOrder = append(subjectOrder, subj.ID)
			}
			if a.GuruID != "" {
				dupID := false
				for _, existingID := range subjectTeacherIDs[subj.ID] {
					if existingID == a.GuruID {
						dupID = true
						break
					}
				}
				if !dupID {
					subjectTeacherIDs[subj.ID] = append(subjectTeacherIDs[subj.ID], a.GuruID)
				}
			}
			if a.Guru != nil && strings.TrimSpace(a.Guru.Name) != "" {
				gName := strings.TrimSpace(a.Guru.Name)
				dup := false
				for _, existing := range subjectTeachers[subj.ID] {
					if existing == gName {
						dup = true
						break
					}
				}
				if !dup {
					subjectTeachers[subj.ID] = append(subjectTeachers[subj.ID], gName)
				}
			}
		}
		for _, sID := range subjectOrder {
			discoveredSubjects = append(discoveredSubjects, DiscoveredSubject{
				Subject:  masterByID[sID],
				GuruNama: strings.Join(subjectTeachers[sID], " / "),
			})
		}

		for _, sID := range gradedSubjectsByRombel[r.ID] {
			if !seenSubjects[sID] {
				if subj, ok := masterByID[sID]; ok {
					seenSubjects[sID] = true
					discoveredSubjects = append(discoveredSubjects, DiscoveredSubject{
						Subject:  subj,
						GuruNama: "",
					})
				}
			}
		}

		for _, ms := range allMasterSubjects {
			if !seenSubjects[ms.ID] && ShouldIncludeMasterSubject(ms, r.Tingkat) {
				seenSubjects[ms.ID] = true
				discoveredSubjects = append(discoveredSubjects, DiscoveredSubject{
					Subject:  ms,
					GuruNama: "",
				})
			}
		}

		for _, ds := range discoveredSubjects {
			gradedStudents := gradedMap[fmt.Sprintf("%s_%s", r.ID, ds.Subject.ID)]

			percentage := float64(0)
			if totalStudents > 0 {
				percentage = float64(gradedStudents) / float64(totalStudents) * 100
				percentage = float64(int(percentage*10)) / 10
			}

			guruName := "-"
			if ds.GuruNama != "" {
				guruName = ds.GuruNama
			}

			guruIDs := subjectTeacherIDs[ds.Subject.ID]

			progressList = append(progressList, GradeProgressItem{
				RombelID:       r.ID,
				RombelName:     r.Name,
				SubjectID:      ds.Subject.ID,
				SubjectName:    ds.Subject.Nama,
				GuruIDs:        guruIDs,
				GuruName:       guruName,
				TotalStudents:  int(totalStudents),
				GradedStudents: int(gradedStudents),
				Percentage:     percentage,
				IsComplete:     gradedStudents >= totalStudents && totalStudents > 0,
				IsTeamTeaching: len(guruIDs) > 1,
			})
		}
	}

	return progressList, nil
}

// FilterGradeProgressForUser returns role-scoped slices without mutating the shared cached slice.
func FilterGradeProgressForUser(
	allProgress []GradeProgressItem,
	userRole string,
	userID string,
	waliRombelIDs []string,
) ScopedGradeProgress {
	if userRole == string(models.RoleAdmin) {
		copied := make([]GradeProgressItem, len(allProgress))
		copy(copied, allProgress)
		return ScopedGradeProgress{
			Scope:        "admin",
			Progress:     copied,
			MyProgress:   []GradeProgressItem{},
			WaliProgress: []GradeProgressItem{},
		}
	}

	waliSet := make(map[string]bool, len(waliRombelIDs))
	for _, rid := range waliRombelIDs {
		if rid != "" {
			waliSet[rid] = true
		}
	}
	isWali := len(waliSet) > 0

	myProgress := make([]GradeProgressItem, 0)
	waliProgress := make([]GradeProgressItem, 0)
	combined := make([]GradeProgressItem, 0)

	for _, item := range allProgress {
		isMine := false
		if userID != "" {
			for _, gid := range item.GuruIDs {
				if gid == userID {
					isMine = true
					break
				}
			}
		}
		isInWaliRombel := isWali && waliSet[item.RombelID]

		if isMine {
			myProgress = append(myProgress, item)
		}
		if isInWaliRombel {
			waliProgress = append(waliProgress, item)
		}
		if isMine || isInWaliRombel {
			combined = append(combined, item)
		}
	}

	scope := "guru"
	if isWali {
		scope = "wali_kelas"
	}

	return ScopedGradeProgress{
		Scope:        scope,
		Progress:     combined,
		MyProgress:   myProgress,
		WaliProgress: waliProgress,
	}
}

// EnrichTeamTeachingPersonalProgress attaches the teacher's own submission counts on team-teaching subjects.
func EnrichTeamTeachingPersonalProgress(
	db *gorm.DB,
	semesterID string,
	guruID string,
	items []GradeProgressItem,
) []GradeProgressItem {
	if db == nil || semesterID == "" || guruID == "" || len(items) == 0 {
		return items
	}

	hasTeamTeaching := false
	for _, item := range items {
		if item.IsTeamTeaching {
			hasTeamTeaching = true
			break
		}
	}
	if !hasTeamTeaching {
		return items
	}

	type PersonalGradedTotal struct {
		RombelID  string `gorm:"column:rombel_id"`
		SubjectID string `gorm:"column:subject_id"`
		Graded    int64  `gorm:"column:graded"`
	}
	var totals []PersonalGradedTotal
	if err := db.Table("teacher_grades").
		Select("teacher_grades.rombel_id, teacher_grades.subject_id, COUNT(*) as graded").
		Joins("JOIN students ON students.id = teacher_grades.student_id AND students.is_active = ?", true).
		Where("teacher_grades.semester_id = ? AND teacher_grades.guru_id = ? AND teacher_grades.nilai_akhir > 0", semesterID, guruID).
		Group("teacher_grades.rombel_id, teacher_grades.subject_id").
		Scan(&totals).Error; err != nil {
		return items
	}

	personalMap := make(map[string]int, len(totals))
	for _, pt := range totals {
		personalMap[fmt.Sprintf("%s_%s", pt.RombelID, pt.SubjectID)] = int(pt.Graded)
	}

	enriched := make([]GradeProgressItem, len(items))
	copy(enriched, items)
	for i := range enriched {
		if !enriched[i].IsTeamTeaching {
			continue
		}
		graded := personalMap[fmt.Sprintf("%s_%s", enriched[i].RombelID, enriched[i].SubjectID)]
		pct := float64(0)
		if enriched[i].TotalStudents > 0 {
			pct = float64(graded) / float64(enriched[i].TotalStudents) * 100
			pct = float64(int(pct*10)) / 10
		}
		complete := graded >= enriched[i].TotalStudents && enriched[i].TotalStudents > 0
		enriched[i].MyGradedStudents = &graded
		enriched[i].MyPercentage = &pct
		enriched[i].MyIsComplete = &complete
	}

	return enriched
}
