package services

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

// PklStudentReportData holds all fields for the standalone PKL Report (Rapor PKL).
type PklStudentReportData struct {
	SekolahNama      string                   `json:"sekolah_nama"`
	SekolahNPSN      string                   `json:"sekolah_npsn"`
	SekolahAlamat    string                   `json:"sekolah_alamat"`
	SekolahKecamatan string                   `json:"sekolah_kecamatan"`
	SekolahKabupaten string                   `json:"sekolah_kabupaten"`
	SekolahProvinsi  string                   `json:"sekolah_provinsi"`
	SekolahKodePos   string                   `json:"sekolah_kode_pos"`
	TahunAjaran      string                   `json:"tahun_ajaran"`
	Semester         string                   `json:"semester"`
	Fase             string                   `json:"fase"`
	Kelas            string                   `json:"kelas"`
	Student          models.Student           `json:"student"`
	DudikaNama       string                   `json:"dudika_nama"`
	DudikaAlamat     string                   `json:"dudika_alamat"`
	TutorDudikaNama  string                   `json:"tutor_dudika_nama"`
	PembimbingNama   string                   `json:"pembimbing_nama"`
	TanggalMulai     string                   `json:"tanggal_mulai"`
	TanggalSelesai   string                   `json:"tanggal_selesai"`
	NilaiAkhir       float64                  `json:"nilai_akhir"`
	DeskripsiCapaian string                   `json:"deskripsi_capaian"`
	Kokurikuler      string                   `json:"kokurikuler"`
	Extracurricular  []models.Extracurricular `json:"extracurricular"`
	Attendance       *models.Attendance       `json:"attendance"`
	WaliNote         *models.WaliKelasNote    `json:"wali_note"`
	WaliKelasNama    string                   `json:"wali_kelas_nama"`
	WaliKelasNIP     string                   `json:"wali_kelas_nip"`
	KepsekNama       string                   `json:"kepsek_nama"`
	KepsekNIP        string                   `json:"kepsek_nip"`
	TanggalCetak     string                   `json:"tanggal_cetak"`
	KotaSekolah      string                   `json:"kota_sekolah"`
	HasPklPlacement  bool                     `json:"has_pkl_placement"`
	HasPklGrade      bool                     `json:"has_pkl_grade"`
}

type PklReportService struct {
	reportService *ReportService
}

func NewPklReportService() *PklReportService {
	return &PklReportService{
		reportService: NewReportService(),
	}
}

func (s *PklReportService) GetPklStudentReportData(db *gorm.DB, studentID string, semesterID string) (*PklStudentReportData, error) {
	sem, err := ResolveSemester(db, semesterID)
	if err != nil {
		return nil, fmt.Errorf("semester tidak ditemukan: %w", err)
	}

	var student models.Student
	if err := db.Preload("Rombel").
		Preload("Rombel.WaliKelas", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, nip_nik") }).
		Where("id = ?", studentID).First(&student).Error; err != nil {
		return nil, fmt.Errorf("siswa tidak ditemukan: %w", err)
	}
	if student.Rombel == nil {
		return nil, fmt.Errorf("rombel siswa tidak valid")
	}

	var schoolProfile models.SchoolProfile
	hasSchoolProfile := false
	if cachedProfile, found, pErr := GetCachedSchoolProfile(db); pErr == nil && found && cachedProfile != nil {
		schoolProfile = *cachedProfile
		hasSchoolProfile = true
	}

	var dConfig models.DapodikConfig
	if !hasSchoolProfile || schoolProfile.NPSN == "" {
		_ = db.Select("id, npsn").Where("is_active = true").First(&dConfig).Error
	}

	var kepsek models.User
	if !hasSchoolProfile || schoolProfile.KepalaSekolahNama == "" {
		_ = db.Select("id, name, nip_nik").Where("role = ?", models.RoleAdmin).First(&kepsek).Error
	}

	// Placement & PKL grade
	var member models.PklGroupMember
	hasPlacement := db.Preload("PklGroup.Dudika").
		Preload("PklGroup.Pembimbing").
		Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).
		First(&member).Error == nil && member.PklGroup != nil

	var pklGrade models.PklGrade
	hasGrade := db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).First(&pklGrade).Error == nil

	var att models.Attendance
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).First(&att)

	ekskul := make([]models.Extracurricular, 0)
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).Find(&ekskul)

	var waliNote models.WaliKelasNote
	db.Where("student_id = ? AND semester_id = ?", student.ID, sem.ID).First(&waliNote)

	return s.assemblePklReportData(
		sem,
		student,
		student.Rombel,
		hasSchoolProfile,
		schoolProfile,
		dConfig,
		kepsek,
		hasPlacement,
		member.PklGroup,
		hasGrade,
		pklGrade,
		&att,
		ekskul,
		&waliNote,
	), nil
}

func (s *PklReportService) assemblePklReportData(
	sem *models.Semester,
	student models.Student,
	rombel *models.Rombel,
	hasSchoolProfile bool,
	schoolProfile models.SchoolProfile,
	dConfig models.DapodikConfig,
	kepsek models.User,
	hasPlacement bool,
	group *models.PklGroup,
	hasGrade bool,
	pklGrade models.PklGrade,
	att *models.Attendance,
	ekskul []models.Extracurricular,
	waliNote *models.WaliKelasNote,
) *PklStudentReportData {
	effectiveTingkat := ResolveEffectiveTingkat(rombel.Tingkat, rombel.Name)
	fase := "F"
	if effectiveTingkat == 10 {
		fase = "E"
	}

	semesterFormat := ""
	if hasSchoolProfile {
		semesterFormat = schoolProfile.SemesterFormat
	}
	semesterText := FormatSemesterByTingkat(rombel.Tingkat, rombel.Name, sem.Semester, semesterFormat)

	waliName := "-"
	waliNIP := ""
	if rombel.WaliKelas != nil {
		waliName = rombel.WaliKelas.Name
		rawNIP := strings.TrimSpace(rombel.WaliKelas.NipNik)
		if len(rawNIP) == 18 {
			waliNIP = rawNIP
		}
	}

	kepsekName := "Drs. H. Mulyadi, M.Pd."
	kepsekNIP := ""
	if hasSchoolProfile && schoolProfile.KepalaSekolahNama != "" {
		kepsekName = schoolProfile.KepalaSekolahNama
		raw := strings.TrimSpace(schoolProfile.KepalaSekolahNIP)
		if len(raw) == 18 {
			kepsekNIP = raw
		}
	} else if kepsek.Name != "" {
		kepsekName = kepsek.Name
		raw := strings.TrimSpace(kepsek.NipNik)
		if len(raw) == 18 {
			kepsekNIP = raw
		}
	}

	npsn := dConfig.Npsn
	sekolahNama := "SMK NEGERI 1 KOTA"
	sekolahAlamat := "-"
	kotaSekolah := "Banyuwangi"
	var kec, kab, prov, pos string
	if hasSchoolProfile {
		if schoolProfile.NPSN != "" {
			npsn = schoolProfile.NPSN
		}
		if schoolProfile.NamaSekolah != "" {
			sekolahNama = schoolProfile.NamaSekolah
		}
		if schoolProfile.Alamat != "" {
			sekolahAlamat = schoolProfile.Alamat
		}
		if schoolProfile.TitimangsaTempat != "" {
			kotaSekolah = schoolProfile.TitimangsaTempat
		} else if schoolProfile.KabupatenKota != "" {
			kotaSekolah = schoolProfile.KabupatenKota
		}
		kec = schoolProfile.Kecamatan
		kab = schoolProfile.KabupatenKota
		prov = schoolProfile.Provinsi
		pos = schoolProfile.KodePos
	}

	now := time.Now()
	bulanIndo := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	tanggalCetak := fmt.Sprintf("%d %s %d", now.Day(), bulanIndo[now.Month()], now.Year())
	if hasSchoolProfile {
		if sem.JenisRapor == "akhir" && schoolProfile.TanggalRaporPAS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPAS
		} else if schoolProfile.TanggalRaporPTS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPTS
		} else if schoolProfile.TanggalRaporPAS != "" {
			tanggalCetak = schoolProfile.TanggalRaporPAS
		}
	}

	data := &PklStudentReportData{
		SekolahNama:      sekolahNama,
		SekolahNPSN:      npsn,
		SekolahAlamat:    sekolahAlamat,
		SekolahKecamatan: kec,
		SekolahKabupaten: kab,
		SekolahProvinsi:  prov,
		SekolahKodePos:   pos,
		TahunAjaran:      sem.TahunAjaran,
		Semester:         semesterText,
		Fase:             fase,
		Kelas:            rombel.Name,
		Student:          student,
		Extracurricular:  ekskul,
		Attendance:       att,
		WaliNote:         waliNote,
		WaliKelasNama:    waliName,
		WaliKelasNIP:     waliNIP,
		KepsekNama:       kepsekName,
		KepsekNIP:        kepsekNIP,
		TanggalCetak:     tanggalCetak,
		KotaSekolah:      kotaSekolah,
		HasPklPlacement:  hasPlacement,
		HasPklGrade:      hasGrade,
	}

	if hasPlacement && group != nil {
		if group.Dudika != nil {
			data.DudikaNama = group.Dudika.Nama
			data.DudikaAlamat = group.Dudika.Alamat
		}
		data.TutorDudikaNama = group.TutorDudikaNama
		if group.Pembimbing != nil {
			data.PembimbingNama = group.Pembimbing.Name
		}
		data.TanggalMulai = group.TanggalMulai
		data.TanggalSelesai = group.TanggalSelesai
	}

	if hasGrade {
		data.NilaiAkhir = pklGrade.NilaiAkhir
		data.DeskripsiCapaian = pklGrade.DeskripsiCapaian
		data.Kokurikuler = pklGrade.Kokurikuler
	} else {
		data.DeskripsiCapaian = "Belum dilakukan penilaian Praktik Kerja Lapangan."
	}

	return data
}

var (
	parsedPklReportTmpl     *template.Template
	parsedPklReportTmplErr  error
	parsedPklReportTmplOnce sync.Once
)

func getCompiledPklReportTemplate() (*template.Template, error) {
	parsedPklReportTmplOnce.Do(func() {
		htmlTmpl := `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <title>Rapor PKL - {{.Student.Name}}</title>
  <style>
    @page {
      size: A4 portrait;
      margin: 14mm 15mm 14mm 15mm;
    }
    * {
      box-sizing: border-box;
      -webkit-print-color-adjust: exact !important;
      print-color-adjust: exact !important;
    }
    body {
      font-family: Arial, Helvetica, sans-serif;
      font-size: 9.5pt;
      line-height: 1.4;
      color: #111;
      margin: 0;
      padding: 0;
      background: #fff;
    }
    .student-info {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 14px;
      font-size: 9.5pt;
    }
    .student-info td {
      padding: 2px 3px;
      vertical-align: top;
    }
    .doc-title {
      text-align: center;
      font-size: 11.5pt;
      font-weight: bold;
      letter-spacing: 0.4px;
      margin: 8px 0 12px 0;
      text-transform: uppercase;
    }
    table.pkl-table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 12px;
      font-size: 9pt;
    }
    table.pkl-table th, table.pkl-table td {
      border: 1px solid #222;
      padding: 5px 7px;
      vertical-align: top;
    }
    table.pkl-table th {
      background-color: #f4f4f4;
      font-weight: bold;
      text-align: center;
    }
    .text-center { text-align: center; }
    .text-bold { font-weight: bold; }
    .box-header {
      border: 1px solid #222;
      border-bottom: none;
      background-color: #f4f4f4;
      font-weight: bold;
      text-align: center;
      padding: 5px 8px;
      font-size: 9pt;
    }
    .box-body {
      border: 1px solid #222;
      padding: 8px 10px;
      min-height: 48px;
      margin-bottom: 12px;
      font-size: 9pt;
      text-align: justify;
      white-space: pre-line;
    }
    .two-col {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 12px;
    }
    .two-col > tbody > tr > td {
      vertical-align: top;
      padding: 0;
    }
    .signatures {
      width: 100%;
      margin-top: 18px;
      border-collapse: collapse;
      font-size: 9.5pt;
      page-break-inside: avoid;
    }
    .signatures td {
      vertical-align: top;
      padding: 0 6px;
    }
    .sig-space {
      height: 54px;
    }
    .sig-name {
      font-weight: bold;
      text-decoration: underline;
    }
    .footer-line {
      margin-top: 20px;
      border-top: 1px solid #222;
      padding-top: 4px;
      font-size: 8pt;
      font-family: 'Courier New', Courier, monospace;
      display: flex;
      justify-content: space-between;
    }
  </style>
</head>
<body>

  <table class="student-info">
    <tr>
      <td style="width: 15%;">Nama Murid</td>
      <td style="width: 2%;">:</td>
      <td style="width: 48%; text-transform: uppercase;">{{.Student.Name}}</td>
      <td style="width: 14%;">Kelas</td>
      <td style="width: 2%;">:</td>
      <td style="width: 19%;">{{.Kelas}}</td>
    </tr>
    <tr>
      <td>NIS/NISN</td>
      <td>:</td>
      <td>{{formatNisNisn .Student.Nis .Student.Nisn}}</td>
      <td>Fase</td>
      <td>:</td>
      <td>{{.Fase}}</td>
    </tr>
    <tr>
      <td>Sekolah</td>
      <td>:</td>
      <td>{{.SekolahNama}}</td>
      <td>Semester</td>
      <td>:</td>
      <td>{{.Semester}}</td>
    </tr>
    <tr>
      <td>Alamat</td>
      <td>:</td>
      <td>{{cleanAddress .SekolahAlamat .SekolahKecamatan .SekolahKabupaten .SekolahProvinsi .SekolahKodePos}}</td>
      <td>Tahun Ajaran</td>
      <td>:</td>
      <td>{{.TahunAjaran}}</td>
    </tr>
  </table>

  <div class="doc-title">LAPORAN HASIL BELAJAR</div>

  <table class="pkl-table">
    <thead>
      <tr>
        <th style="width: 6%;">No</th>
        <th style="width: 26%;">Mata Pelajaran</th>
        <th style="width: 11%;">Nilai Akhir</th>
        <th style="width: 57%;">Capaian Kompetensi</th>
      </tr>
    </thead>
    <tbody>
      <tr>
        <td colspan="4" class="text-bold">Mata Pelajaran Kejuruan</td>
      </tr>
      <tr>
        <td class="text-center" style="vertical-align: middle;">1</td>
        <td style="vertical-align: middle;">
          <div>Praktik Kerja Lapangan</div>
          {{if .DudikaNama}}
          <div style="font-size: 8pt; color: #444; margin-top: 4px;">
            DUDIKA: {{.DudikaNama}}{{if .TutorDudikaNama}}<br/>Tutor: {{.TutorDudikaNama}}{{end}}
          </div>
          {{end}}
        </td>
        <td class="text-center" style="vertical-align: middle;">{{formatNilai .NilaiAkhir}}</td>
        <td style="text-align: justify;">{{.DeskripsiCapaian}}</td>
      </tr>
    </tbody>
  </table>

  {{if .Kokurikuler}}
  <div class="box-header">Kokurikuler</div>
  <div class="box-body">{{.Kokurikuler}}</div>
  {{end}}

  <table class="pkl-table">
    <thead>
      <tr>
        <th style="width: 6%;">No</th>
        <th style="width: 38%;">Ekstrakurikuler</th>
        <th style="width: 56%;">Keterangan</th>
      </tr>
    </thead>
    <tbody>
      {{if .Extracurricular}}
        {{range $i, $e := .Extracurricular}}
        <tr>
          <td class="text-center">{{add $i 1}}</td>
          <td>{{$e.NamaEkskul}}</td>
          <td>{{if $e.Predikat}}({{$e.Predikat}}) {{end}}{{$e.Keterangan}}</td>
        </tr>
        {{end}}
      {{else}}
        <tr>
          <td class="text-center">1</td>
          <td>&nbsp;</td>
          <td>&nbsp;</td>
        </tr>
        <tr>
          <td class="text-center">2</td>
          <td>&nbsp;</td>
          <td>&nbsp;</td>
        </tr>
      {{end}}
    </tbody>
  </table>

  <table class="two-col">
    <tr>
      <td style="width: 34%; padding-right: 12px;">
        <table class="pkl-table" style="margin-bottom: 0;">
          <thead>
            <tr>
              <th colspan="2">Ketidakhadiran</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td style="width: 62%;">Sakit</td>
              <td style="width: 38%;">: {{if .Attendance}}{{.Attendance.Sakit}}{{else}}0{{end}} hari</td>
            </tr>
            <tr>
              <td>Izin</td>
              <td>: {{if .Attendance}}{{.Attendance.Izin}}{{else}}0{{end}} hari</td>
            </tr>
            <tr>
              <td>Tanpa Keterangan</td>
              <td>: {{if .Attendance}}{{.Attendance.TanpaKeterangan}}{{else}}0{{end}} hari</td>
            </tr>
          </tbody>
        </table>
      </td>
      <td style="width: 66%;">
        <table class="pkl-table" style="margin-bottom: 0;">
          <thead>
            <tr>
              <th>Catatan Wali Kelas</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td style="height: 78px; vertical-align: middle;">
                {{if and .WaliNote .WaliNote.Catatan}}{{.WaliNote.Catatan}}{{else}}&nbsp;{{end}}
              </td>
            </tr>
          </tbody>
        </table>
      </td>
    </tr>
  </table>

  <div class="box-header">Tanggapan Orang Tua/Wali Murid</div>
  <div class="box-body" style="min-height: 54px;">&nbsp;</div>

  <table class="signatures">
    <tr>
      <td style="width: 58%;"></td>
      <td style="width: 42%;">
        <div>{{.KotaSekolah}}, {{.TanggalCetak}}</div>
        <div>Wali Kelas,</div>
        <div class="sig-space"></div>
        <div class="sig-name">{{.WaliKelasNama}}</div>
        <div>NIP. {{.WaliKelasNIP}}</div>
      </td>
    </tr>
  </table>

  <div class="footer-line">
    <span>{{.Kelas}} | {{.Student.Name}}{{if .Student.Nis}} | {{.Student.Nis}}{{end}}</span>
    <span>Halaman : 1</span>
  </div>

</body>
</html>`

	tmpl, err := template.New("rapor_pkl").Funcs(template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"formatNilai": func(v float64) string {
			if v <= 0 {
				return "-"
			}
			s := fmt.Sprintf("%.2f", v)
			s = strings.TrimSuffix(strings.TrimSuffix(s, "0"), ".")
			return s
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
	}).Parse(htmlTmpl)
		parsedPklReportTmpl = tmpl
		parsedPklReportTmplErr = err
	})
	return parsedPklReportTmpl, parsedPklReportTmplErr
}

// GeneratePklReportHTML renders the standalone PKL Report (Rapor PKL) matching the official SMK PKL layout.
func (s *PklReportService) GeneratePklReportHTML(data *PklStudentReportData) (string, error) {
	tmpl, err := getCompiledPklReportTemplate()
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *PklReportService) GeneratePklPDFWithContext(ctx context.Context, htmlContent string) ([]byte, error) {
	return s.reportService.GeneratePDFWithPriority(ctx, htmlContent, PDFPrioritySingle)
}

func (s *PklReportService) GeneratePklPDFWithPriority(ctx context.Context, htmlContent string, priority PDFPriority) ([]byte, error) {
	return s.reportService.GeneratePDFWithPriority(ctx, htmlContent, priority)
}

// StreamPklRombelZipWithContext streams each rendered PKL PDF directly into out (e.g. HTTP ResponseWriter)
// so server RAM remains bounded (~3 MB) instead of buffering all student PDFs and the full ZIP in memory.
func (s *PklReportService) StreamPklRombelZipWithContext(ctx context.Context, db *gorm.DB, rombelID string, semesterID string, out io.Writer) (string, error) {
	sem, err := ResolveSemester(db, semesterID)
	if err != nil {
		return "", fmt.Errorf("semester tidak ditemukan: %w", err)
	}

	var rombel models.Rombel
	if err := db.Preload("WaliKelas", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, nip_nik") }).
		First(&rombel, "id = ?", rombelID).Error; err != nil {
		return "", fmt.Errorf("rombel tidak ditemukan: %w", err)
	}

	var students []models.Student
	if err := db.Where("rombel_id = ? AND is_active = ?", rombelID, true).Order("name ASC").Find(&students).Error; err != nil {
		return "", err
	}
	if len(students) == 0 {
		return "", fmt.Errorf("tidak ada siswa aktif di rombel ini")
	}

	var schoolProfile models.SchoolProfile
	hasSchoolProfile := false
	if cachedProfile, found, pErr := GetCachedSchoolProfile(db); pErr == nil && found && cachedProfile != nil {
		schoolProfile = *cachedProfile
		hasSchoolProfile = true
	}

	var dConfig models.DapodikConfig
	if !hasSchoolProfile || schoolProfile.NPSN == "" {
		_ = db.Select("id, npsn").Where("is_active = true").First(&dConfig).Error
	}

	var kepsek models.User
	if !hasSchoolProfile || schoolProfile.KepalaSekolahNama == "" {
		_ = db.Select("id, name, nip_nik").Where("role = ?", models.RoleAdmin).First(&kepsek).Error
	}

	studentIDs := make([]string, len(students))
	for i, st := range students {
		studentIDs[i] = st.ID
	}

	var members []models.PklGroupMember
	db.Preload("PklGroup.Dudika").Preload("PklGroup.Pembimbing").
		Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).
		Find(&members)
	groupByStudent := make(map[string]*models.PklGroup, len(members))
	for _, m := range members {
		if m.PklGroup != nil {
			groupByStudent[m.StudentID] = m.PklGroup
		}
	}

	var grades []models.PklGrade
	db.Where("student_id IN ? AND semester_id = ?", studentIDs, sem.ID).Find(&grades)
	gradeByStudent := make(map[string]models.PklGrade, len(grades))
	for _, g := range grades {
		gradeByStudent[g.StudentID] = g
	}

	var attendances []models.Attendance
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&attendances)
	attMap := make(map[string]models.Attendance, len(attendances))
	for _, a := range attendances {
		attMap[a.StudentID] = a
	}

	var ekskuls []models.Extracurricular
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&ekskuls)
	ekskulMap := make(map[string][]models.Extracurricular)
	for _, e := range ekskuls {
		ekskulMap[e.StudentID] = append(ekskulMap[e.StudentID], e)
	}

	var notes []models.WaliKelasNote
	db.Where("rombel_id = ? AND semester_id = ?", rombelID, sem.ID).Find(&notes)
	noteMap := make(map[string]models.WaliKelasNote, len(notes))
	for _, n := range notes {
		noteMap[n.StudentID] = n
	}

	const workerCount = 3
	type pklPDFJob struct {
		idx     int
		student models.Student
	}
	type pdfResult struct {
		filename string
		data     []byte
		err      error
	}

	zipCtx, cancelZip := context.WithCancel(ctx)
	defer cancelZip()

	jobs := make(chan pklPDFJob)
	resultsChan := make(chan pdfResult, workerCount)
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
				idx := job.idx
				student := job.student

				grp, hasPlacement := groupByStudent[student.ID]
				grd, hasGrade := gradeByStudent[student.ID]
				att := attMap[student.ID]
				note := noteMap[student.ID]

				reportData := s.assemblePklReportData(
					sem,
					student,
					&rombel,
					hasSchoolProfile,
					schoolProfile,
					dConfig,
					kepsek,
					hasPlacement,
					grp,
					hasGrade,
					grd,
					&att,
					ekskulMap[student.ID],
					&note,
				)

				htmlStr, err := s.GeneratePklReportHTML(reportData)
				if err != nil {
					select {
					case resultsChan <- pdfResult{err: fmt.Errorf("siswa %s: %w", student.Name, err)}:
					case <-zipCtx.Done():
					}
					return
				}

				pdfBytes, err := s.GeneratePklPDFWithPriority(zipCtx, htmlStr, PDFPriorityBatch)
				if err != nil {
					select {
					case resultsChan <- pdfResult{err: fmt.Errorf("siswa %s: %w", student.Name, err)}:
					case <-zipCtx.Done():
					}
					return
				}

				select {
				case resultsChan <- pdfResult{
					filename: fmt.Sprintf("%02d_Rapor_PKL_%s_%s.pdf", idx+1, utils.SanitizeFilename(student.Nisn), utils.SanitizeFilename(student.Name)),
					data:     pdfBytes,
				}:
				case <-zipCtx.Done():
					return
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for i, st := range students {
			select {
			case jobs <- pklPDFJob{idx: i, student: st}:
			case <-zipCtx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	zw := zip.NewWriter(out)
	var firstErr error
	for r := range resultsChan {
		if firstErr != nil {
			continue
		}
		if r.err != nil {
			firstErr = r.err
			cancelZip()
			continue
		}
		if len(r.data) == 0 {
			firstErr = fmt.Errorf("hasil PDF PKL kosong untuk entri %s", r.filename)
			cancelZip()
			continue
		}
		f, err := zw.Create(r.filename)
		if err != nil {
			firstErr = fmt.Errorf("gagal membuat entri ZIP PKL %s: %w", r.filename, err)
			cancelZip()
			continue
		}
		if _, err := f.Write(r.data); err != nil {
			firstErr = fmt.Errorf("gagal menulis entri ZIP PKL %s: %w", r.filename, err)
			cancelZip()
			continue
		}
	}

	if firstErr != nil {
		return "", fmt.Errorf("proses pembuatan zip Rapor PKL gagal: %w", firstErr)
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("proses pembuatan zip Rapor PKL dibatalkan: %w", err)
	}
	if err := zw.Close(); err != nil {
		return "", err
	}

	zipName := fmt.Sprintf("Rapor_PKL_%s.zip", utils.SanitizeFilename(rombel.Name))
	return zipName, nil
}
