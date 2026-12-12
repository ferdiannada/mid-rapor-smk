package services

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

var pklSeedSF singleflight.Group

type PklService struct{}

func NewPklService() *PklService {
	return &PklService{}
}

// DefaultPklLearningObjectivesTemplate returns the 4 standard Kurikulum Merdeka PKL elements & TPs.
func DefaultPklLearningObjectivesTemplate(jurusanKode string) []models.PklLearningObjective {
	kode := utils.NormalizeJurusanKode(jurusanKode)
	now := time.Now()
	return []models.PklLearningObjective{
		{
			ID:          uuid.NewString(),
			JurusanKode: kode,
			Elemen:      "Internalisasi dan Penerapan Soft Skills",
			KodeTP:      "TP-PKL-1",
			Deskripsi:   "mampu menerapkan etika berkomunikasi secara lisan dan tulisan, integritas (antara lain jujur, disiplin, komitmen dan tanggung jawab), etos kerja, bekerja secara mandiri dan/atau secara tim, kepedulian sosial dan lingkungan, serta ketaatan terhadap norma, K3LH dan POS yang berlaku di dunia kerja",
			Urutan:      1,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          uuid.NewString(),
			JurusanKode: kode,
			Elemen:      "Penerapan Hard Skills",
			KodeTP:      "TP-PKL-2",
			Deskripsi:   "mampu menerapkan kompetensi teknis pada pekerjaan sesuai POS yang berlaku di dunia industri",
			Urutan:      2,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          uuid.NewString(),
			JurusanKode: kode,
			Elemen:      "Peningkatan dan Pengembangan Hard Skills",
			KodeTP:      "TP-PKL-3",
			Deskripsi:   "mampu menerapkan kompetensi teknik baru/atau kompetensi teknis yang belum tuntas dipelajari sesuai konsentrasi keahlian",
			Urutan:      3,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          uuid.NewString(),
			JurusanKode: kode,
			Elemen:      "Penyiapan Kemandirian Berwirausaha",
			KodeTP:      "TP-PKL-4",
			Deskripsi:   "mampu melakukan analisis usaha secara mandiri",
			Urutan:      4,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}
}

// EnsureDefaultPklTPs seeds the 4 standard Kurikulum Merdeka PKL TPs for a jurusan if none exist yet.
// Protected by singleflight + PostgreSQL transaction-level advisory lock to prevent duplicate seeding under concurrent requests.
func (s *PklService) EnsureDefaultPklTPs(db *gorm.DB, jurusanKode string) ([]models.PklLearningObjective, error) {
	kode := utils.NormalizeJurusanKode(jurusanKode)
	var existing []models.PklLearningObjective
	if err := db.Where("jurusan_kode = ?", kode).Order("urutan ASC, kode_tp ASC").Find(&existing).Error; err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return existing, nil
	}

	v, err, _ := pklSeedSF.Do(kode, func() (interface{}, error) {
		var result []models.PklLearningObjective
		txErr := db.Transaction(func(tx *gorm.DB) error {
			if err := utils.AcquireAdvisoryXactLock(tx, "pkl_tp_seed:"+kode); err != nil {
				return err
			}
			if err := tx.Where("jurusan_kode = ?", kode).Order("urutan ASC, kode_tp ASC").Find(&result).Error; err != nil {
				return err
			}
			if len(result) > 0 {
				return nil
			}
			defaults := DefaultPklLearningObjectivesTemplate(kode)
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&defaults).Error; err != nil {
				return err
			}
			return tx.Where("jurusan_kode = ?", kode).Order("urutan ASC, kode_tp ASC").Find(&result).Error
		})
		return result, txErr
	})
	if err != nil {
		return nil, err
	}
	// Return a cloned slice so coalesced singleflight callers never alias a shared mutable backing array
	shared := v.([]models.PklLearningObjective)
	out := make([]models.PklLearningObjective, len(shared))
	copy(out, shared)
	return out, nil
}

// ExtractAvailableJurusanCodes discovers unique jurusan codes from rombels.
func ExtractAvailableJurusanCodes(rombels []models.Rombel) []string {
	seen := make(map[string]bool)
	codes := make([]string, 0)
	for _, r := range rombels {
		code := utils.ExtractJurusanFromRombelName(r.Name)
		if code != "" && !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes
}

// GeneratePklDeskripsiCapaian generates Kurikulum Merdeka PKL competency narrative
// from the checked/scored PKL Tujuan Pembelajaran elements.
func (s *PklService) GeneratePklDeskripsiCapaian(
	nilaiAkhir float64,
	details []models.PklGradeDetail,
	tpMap map[string]models.PklLearningObjective,
) string {
	if len(details) == 0 {
		return "Belum ada tujuan pembelajaran PKL yang dinilai."
	}

	type item struct {
		urutan    int
		deskripsi string
		nilai     float64
	}

	var achieved []item
	var unachieved []item
	var maxScore float64

	for _, d := range details {
		tp, ok := tpMap[d.PklLearningObjectiveID]
		if !ok && d.PklLearningObjective != nil {
			tp = *d.PklLearningObjective
			ok = true
		}
		if !ok {
			continue
		}

		clean := cleanTpDescription(tp.Deskripsi)
		if clean == "" {
			continue
		}

		entry := item{
			urutan:    tp.Urutan,
			deskripsi: clean,
			nilai:     d.Nilai,
		}
		if d.Nilai > maxScore {
			maxScore = d.Nilai
		}

		if d.Nilai >= 1.0 {
			achieved = append(achieved, entry)
		} else {
			unachieved = append(unachieved, entry)
		}
	}

	if len(achieved) == 0 && len(unachieved) == 0 {
		return "Belum ada tujuan pembelajaran PKL yang dinilai."
	}

	sort.SliceStable(achieved, func(i, j int) bool { return achieved[i].urutan < achieved[j].urutan })
	sort.SliceStable(unachieved, func(i, j int) bool { return unachieved[i].urutan < unachieved[j].urutan })

	// Numeric score mode (> 1.0): split by >= 75 as achieved, < 75 as needs guidance
	if maxScore > 1.0 {
		all := append(achieved, unachieved...)
		achieved = nil
		unachieved = nil
		for _, it := range all {
			if it.nilai >= 75 {
				achieved = append(achieved, it)
			} else {
				unachieved = append(unachieved, it)
			}
		}
	}

	predikat := "baik"
	if nilaiAkhir >= 85 || (nilaiAkhir == 0 && len(unachieved) == 0) {
		predikat = "sangat baik"
	} else if nilaiAkhir > 0 && nilaiAkhir < 70 {
		predikat = "cukup baik"
	}

	joinList := func(items []item) string {
		parts := make([]string, len(items))
		for i, it := range items {
			parts[i] = it.deskripsi
		}
		return strings.Join(parts, ", ")
	}

	if len(unachieved) == 0 {
		return fmt.Sprintf("Mencapai Kompetensi dengan %s dalam hal %s.", predikat, joinList(achieved))
	}
	if len(achieved) == 0 {
		return fmt.Sprintf("Perlu bimbingan dan peningkatan dalam hal %s.", joinList(unachieved))
	}

	return fmt.Sprintf(
		"Mencapai Kompetensi dengan %s dalam hal %s, serta perlu peningkatan dalam hal %s.",
		predikat,
		joinList(achieved),
		joinList(unachieved),
	)
}

// CertificateExportRow represents a single row for the Panitia PKL certificate dataset.
type CertificateExportRow struct {
	No               int     `json:"no"`
	Nis              string  `json:"nis"`
	Nisn             string  `json:"nisn"`
	StudentName      string  `json:"student_name"`
	Kelas            string  `json:"kelas"`
	JurusanKode      string  `json:"jurusan_kode"`
	DudikaNama       string  `json:"dudika_nama"`
	DudikaAlamat     string  `json:"dudika_alamat"`
	DudikaPimpinan   string  `json:"dudika_pimpinan"`
	TutorNama        string  `json:"tutor_nama"`
	TutorJabatan     string  `json:"tutor_jabatan"`
	PembimbingNama   string  `json:"pembimbing_nama"`
	TanggalMulai     string  `json:"tanggal_mulai"`
	TanggalSelesai   string  `json:"tanggal_selesai"`
	NilaiAkhir       float64 `json:"nilai_akhir"`
	DeskripsiCapaian string  `json:"deskripsi_capaian"`
}

// BuildCertificateExportRows builds certificate export rows filtered by semester and optional jurusan codes.
func (s *PklService) BuildCertificateExportRows(db *gorm.DB, semesterID string, allowedJurusan []string, filterJurusan string) ([]CertificateExportRow, error) {
	query := db.Preload("Dudika").
		Preload("Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Preload("Members.Student.Rombel").
		Where("semester_id = ?", semesterID)

	if filterJurusan != "" {
		query = query.Where("jurusan_kode = ?", utils.NormalizeJurusanKode(filterJurusan))
	} else if len(allowedJurusan) > 0 {
		query = query.Where("jurusan_kode IN ?", allowedJurusan)
	}

	var groups []models.PklGroup
	if err := query.Order("jurusan_kode ASC, created_at ASC").Find(&groups).Error; err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return []CertificateExportRow{}, nil
	}

	groupIDs := make([]string, len(groups))
	for i, grp := range groups {
		groupIDs[i] = grp.ID
	}

	var grades []models.PklGrade
	if err := db.Where("pkl_group_id IN ? AND semester_id = ?", groupIDs, semesterID).Find(&grades).Error; err != nil {
		return nil, err
	}
	gradeByStudent := make(map[string]models.PklGrade, len(grades))
	for _, g := range grades {
		gradeByStudent[g.StudentID] = g
	}

	rows := make([]CertificateExportRow, 0)
	for _, grp := range groups {
		dudikaNama := ""
		dudikaAlamat := ""
		dudikaPimpinan := ""
		if grp.Dudika != nil {
			dudikaNama = grp.Dudika.Nama
			dudikaAlamat = grp.Dudika.Alamat
			dudikaPimpinan = grp.Dudika.NamaPimpinan
		}
		pembimbingNama := ""
		if grp.Pembimbing != nil {
			pembimbingNama = grp.Pembimbing.Name
		}

		for _, m := range grp.Members {
			if m.Student == nil {
				continue
			}
			kelas := ""
			if m.Student.Rombel != nil {
				kelas = m.Student.Rombel.Name
			}
			g := gradeByStudent[m.StudentID]
			rows = append(rows, CertificateExportRow{
				Nis:              m.Student.Nis,
				Nisn:             m.Student.Nisn,
				StudentName:      m.Student.Name,
				Kelas:            kelas,
				JurusanKode:      grp.JurusanKode,
				DudikaNama:       dudikaNama,
				DudikaAlamat:     dudikaAlamat,
				DudikaPimpinan:   dudikaPimpinan,
				TutorNama:        grp.TutorDudikaNama,
				TutorJabatan:     grp.TutorDudikaJabatan,
				PembimbingNama:   pembimbingNama,
				TanggalMulai:     grp.TanggalMulai,
				TanggalSelesai:   grp.TanggalSelesai,
				NilaiAkhir:       g.NilaiAkhir,
				DeskripsiCapaian: g.DeskripsiCapaian,
			})
		}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Kelas != rows[j].Kelas {
			return rows[i].Kelas < rows[j].Kelas
		}
		return rows[i].StudentName < rows[j].StudentName
	})

	for i := range rows {
		rows[i].No = i + 1
	}

	return rows, nil
}

// StreamCertificateCSV streams CertificateExportRows as UTF-8 BOM CSV directly to w without buffering in RAM.
func (s *PklService) StreamCertificateCSV(w io.Writer, rows []CertificateExportRow) error {
	// Write UTF-8 BOM so Microsoft Excel preserves Indonesian characters properly
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}

	writer := csv.NewWriter(w)
	headers := []string{
		"No",
		"NIS",
		"NISN",
		"Nama Peserta Didik",
		"Kelas",
		"Jurusan",
		"Nama DUDIKA",
		"Alamat DUDIKA",
		"Pimpinan DUDIKA",
		"Nama Tutor DUDIKA",
		"Jabatan Tutor",
		"Guru Pembimbing Sekolah",
		"Tanggal Mulai",
		"Tanggal Selesai",
		"Nilai Akhir PKL",
		"Capaian Kompetensi",
	}
	if err := writer.Write(headers); err != nil {
		return err
	}

	for _, r := range rows {
		nilaiStr := ""
		if r.NilaiAkhir > 0 {
			nilaiStr = fmt.Sprintf("%.2f", r.NilaiAkhir)
			nilaiStr = strings.TrimSuffix(strings.TrimSuffix(nilaiStr, "0"), ".")
		}
		record := []string{
			fmt.Sprintf("%d", r.No),
			utils.SanitizeCSVCell(r.Nis),
			utils.SanitizeCSVCell(r.Nisn),
			utils.SanitizeCSVCell(r.StudentName),
			utils.SanitizeCSVCell(r.Kelas),
			utils.SanitizeCSVCell(r.JurusanKode),
			utils.SanitizeCSVCell(r.DudikaNama),
			utils.SanitizeCSVCell(r.DudikaAlamat),
			utils.SanitizeCSVCell(r.DudikaPimpinan),
			utils.SanitizeCSVCell(r.TutorNama),
			utils.SanitizeCSVCell(r.TutorJabatan),
			utils.SanitizeCSVCell(r.PembimbingNama),
			utils.SanitizeCSVCell(r.TanggalMulai),
			utils.SanitizeCSVCell(r.TanggalSelesai),
			nilaiStr,
			utils.SanitizeCSVCell(r.DeskripsiCapaian),
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}

	writer.Flush()
	return writer.Error()
}

// ExportCertificateCSV renders CertificateExportRows into a UTF-8 BOM CSV byte slice for tests/callers.
func (s *PklService) ExportCertificateCSV(rows []CertificateExportRow) ([]byte, error) {
	var buf bytes.Buffer
	if err := s.StreamCertificateCSV(&buf, rows); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
