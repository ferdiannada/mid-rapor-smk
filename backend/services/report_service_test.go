package services

import (
	"testing"

	"rapor-smk-backend/models"
)

func TestGroupGradesByKelompokOrdering(t *testing.T) {
	sampleGrades := []ReportSubjectGrade{
		{SubjectID: "sub-b-2", SubjectNama: "Bahasa Inggris", Kelompok: "B", Urutan: 2},
		{SubjectID: "sub-a-2", SubjectNama: "Bahasa Indonesia", Kelompok: "A", Urutan: 2},
		{SubjectID: "sub-a-1", SubjectNama: "Pendidikan Agama", Kelompok: "A", Urutan: 1},
		{SubjectID: "sub-b-1", SubjectNama: "Matematika Kejuruan", Kelompok: "B", Urutan: 1},
		{SubjectID: "sub-mulok-1", SubjectNama: "Bahasa Jawa", Kelompok: "Muatan Lokal", Urutan: 1},
		{SubjectID: "sub-a-3", SubjectNama: "Pendidikan Pancasila", Kelompok: "A", Urutan: 3},
	}

	grouped, flat := GroupGradesByKelompok(sampleGrades)

	if len(grouped) < 3 {
		t.Fatalf("Expected at least 3 groups, got %d", len(grouped))
	}

	// Verify group 0 is Kelompok A
	if grouped[0].KodeKelompok != "A" {
		t.Errorf("Expected first group to be A, got %s", grouped[0].KodeKelompok)
	}

	// In Kelompok A, verify subjects order: Urutan 1, Urutan 2, Urutan 3
	if len(grouped[0].Grades) != 3 {
		t.Fatalf("Expected 3 grades in group A, got %d", len(grouped[0].Grades))
	}
	if grouped[0].Grades[0].SubjectNama != "Pendidikan Agama" || grouped[0].Grades[0].Urutan != 1 {
		t.Errorf("Expected first subject in A to be Pendidikan Agama (urutan 1), got %s", grouped[0].Grades[0].SubjectNama)
	}
	if grouped[0].Grades[1].SubjectNama != "Bahasa Indonesia" || grouped[0].Grades[1].Urutan != 2 {
		t.Errorf("Expected second subject in A to be Bahasa Indonesia (urutan 2), got %s", grouped[0].Grades[1].SubjectNama)
	}
	if grouped[0].Grades[2].SubjectNama != "Pendidikan Pancasila" || grouped[0].Grades[2].Urutan != 3 {
		t.Errorf("Expected third subject in A to be Pendidikan Pancasila (urutan 3), got %s", grouped[0].Grades[2].SubjectNama)
	}

	// Verify group 1 is Kelompok B
	if grouped[1].KodeKelompok != "B" {
		t.Errorf("Expected second group to be B, got %s", grouped[1].KodeKelompok)
	}
	if grouped[1].Grades[0].SubjectNama != "Matematika Kejuruan" || grouped[1].Grades[0].Urutan != 1 {
		t.Errorf("Expected first subject in B to be Matematika Kejuruan (urutan 1), got %s", grouped[1].Grades[0].SubjectNama)
	}

	// Verify sequential numbering across all items
	for i, f := range flat {
		if f.No != i+1 {
			t.Errorf("Expected flat[%d].No to be %d, got %d", i, i+1, f.No)
		}
	}
}

func TestGenerateReportHTMLWithSchoolProfile(t *testing.T) {
	svc := NewReportService()

	reportData := &StudentReportData{
		SekolahNama:      "SMK Negeri 1 Banyuwangi",
		SekolahNPSN:      "20525633",
		SekolahNSS:       "401052501001",
		SekolahAlamat:    "Jl. Wijaya Kusuma No. 46",
		SekolahKecamatan: "Giri",
		SekolahKabupaten: "Kab. Banyuwangi",
		SekolahProvinsi:  "Jawa Timur",
		SekolahKodePos:   "68425",
		SekolahTelepon:   "0333-424541",
		SekolahEmail:     "smkn1banyuwangi@yahoo.com",
		SekolahWebsite:   "https://smkn1bwi.sch.id",
		KopBaris1:        "PEMERINTAH PROVINSI JAWA TIMUR",
		KopBaris2:        "DINAS PENDIDIKAN",
		KopBaris3:        "CABANG DINAS PENDIDIKAN WILAYAH BANYUWANGI",
		LogoKiri:         "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
		LogoKanan:        "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
		TahunAjaran:      "2024/2025",
		Semester:         "1 (Ganjil)",
		JenisRapor:       "Laporan Hasil Penilaian Tengah Semester (PTS / STS)",
		Fase:             "Fase F",
		Kelas:            "XI RPL 1",
		KepsekNama:       "Drs. H. Mulyadi, M.Pd.",
		KepsekNIP:        "196805121994031004",
		WaliKelasNama:    "Pak Ahmad Fauzi, S.Pd.",
		WaliKelasNIP:     "198001012005011001",
		TanggalCetak:     "20 Oktober 2024",
		KotaSekolah:      "Banyuwangi",
	}

	html, err := svc.GenerateReportHTML(reportData)
	if err != nil {
		t.Fatalf("GenerateReportHTML returned error: %v", err)
	}

	if html == "" {
		t.Fatal("GenerateReportHTML returned empty string")
	}

	// Verify rendered school info
	expectedSubstrings := []string{
		"SMK Negeri 1 Banyuwangi",
		"20525633",
		"Jl. Wijaya Kusuma No. 46",
		"PEMERINTAH PROVINSI JAWA TIMUR",
		"DINAS PENDIDIKAN",
		"CABANG DINAS PENDIDIKAN WILAYAH BANYUWANGI",
		"Banyuwangi",
		"20 Oktober 2024",
		"data:image/png;base64",
	}

	for _, sub := range expectedSubstrings {
		if !containsString(html, sub) {
			t.Errorf("Expected HTML to contain %q, but was missing", sub)
		}
	}
}

func TestGenerateReportHTMLMultiPageRules(t *testing.T) {
	svc := NewReportService()

	reportData := &StudentReportData{
		SekolahNama:  "SMK Negeri 1 Banyuwangi",
		TahunAjaran:  "2024/2025",
		Semester:     "1 (Ganjil)",
		JenisRapor:   "Laporan Hasil Penilaian Tengah Semester (PTS / STS)",
		Fase:         "Fase F",
		Kelas:        "XI RPL 1",
		Student:      models.Student{Name: "Budi Pratama", Nisn: "0012345678"},
		TanggalCetak: "20 Oktober 2024",
		KotaSekolah:  "Banyuwangi",
	}

	htmlStandard, err := svc.GenerateReportHTMLWithOptions(reportData, "standard")
	if err != nil {
		t.Fatalf("GenerateReportHTMLWithOptions standard failed: %v", err)
	}

	requiredRules := []string{
		"table-header-group",
		"page-break-inside: avoid",
		"page-break-after: avoid",
		"tr.group-header-row",
		"keep-together",
		"@bottom-right",
		"@bottom-left",
		"@top-right",
		"@page :first",
		"A. Capaian Hasil Belajar",
	}

	for _, rule := range requiredRules {
		if !containsString(htmlStandard, rule) {
			t.Errorf("Expected standard HTML to contain multi-page rule %q, but was missing", rule)
		}
	}

	if !containsString(htmlStandard, "Budi Pratama • XI RPL 1") {
		t.Errorf("Expected footer to contain 'Budi Pratama • XI RPL 1'")
	}
	if containsString(htmlStandard, "Nama: Budi Pratama") {
		t.Errorf("Expected header not to contain 'Nama: Budi Pratama'")
	}
	if containsString(htmlStandard, "• Rapor Mid Semester") {
		t.Errorf("Expected footer not to contain '• Rapor Mid Semester'")
	}
	if !containsString(htmlStandard, "<title></title>") {
		t.Errorf("Expected empty title tag to prevent browser header titles")
	}
}

func TestGroupGradesByKelompokWithPreloadedGroups(t *testing.T) {
	customGroups := []models.SubjectGroup{
		{Kode: "MUATAN_KHUSUS", Nama: "Kelompok Kejuruan Khusus", Urutan: 1},
		{Kode: "A", Nama: "Kelompok Umum A", Urutan: 2},
	}

	sampleGrades := []ReportSubjectGrade{
		{SubjectID: "sub-1", SubjectNama: "Dasar Jurusan", Kelompok: "MUATAN_KHUSUS", Urutan: 1},
		{SubjectID: "sub-2", SubjectNama: "Pendidikan Agama", Kelompok: "A", Urutan: 1},
	}

	grouped, flat := GroupGradesByKelompok(sampleGrades, customGroups)

	if len(grouped) != 2 {
		t.Fatalf("Expected 2 groups, got %d", len(grouped))
	}

	// Because MUATAN_KHUSUS has Urutan: 1 in customGroups, it should appear first
	if grouped[0].KodeKelompok != "MUATAN_KHUSUS" {
		t.Errorf("Expected first group to be MUATAN_KHUSUS, got %s", grouped[0].KodeKelompok)
	}
	if grouped[1].KodeKelompok != "A" {
		t.Errorf("Expected second group to be A, got %s", grouped[1].KodeKelompok)
	}

	if len(flat) != 2 {
		t.Fatalf("Expected 2 flat grades, got %d", len(flat))
	}
}

func TestFormatSemesterByTingkat(t *testing.T) {
	cases := []struct {
		name       string
		tingkat    int
		rombelName string
		semester   int
		expected   string
	}{
		{"Kelas X Ganjil", 10, "X TKR 2", 1, "1 (Ganjil)"},
		{"Kelas X Genap", 10, "X TKR 2", 2, "2 (Genap)"},
		{"Kelas XI Ganjil", 11, "XI RPL 1", 1, "3 (Ganjil)"},
		{"Kelas XI Genap", 11, "XI RPL 1", 2, "4 (Genap)"},
		{"Kelas XII Ganjil", 12, "XII DPB", 1, "5 (Ganjil)"},
		{"Kelas XII Genap", 12, "XII DPB", 2, "6 (Genap)"},
		{"Fallback name XII when tingkat 0", 0, "XII DPB", 1, "5 (Ganjil)"},
		{"Fallback name XI when tingkat 0", 0, "XI TKR 1", 1, "3 (Ganjil)"},
		{"Fallback name X when tingkat 0", 0, "X TKJ 1", 2, "2 (Genap)"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatSemesterByTingkat(tc.tingkat, tc.rombelName, tc.semester)
			if got != tc.expected {
				t.Errorf("FormatSemesterByTingkat(%d, %q, %d) = %q, want %q",
					tc.tingkat, tc.rombelName, tc.semester, got, tc.expected)
			}
		})
	}
}

func TestFormatSemesterByTingkatFlexibleFormats(t *testing.T) {
	cases := []struct {
		name     string
		tingkat  int
		semester int
		format   string
		expected string
	}{
		{"tiered_label XII Ganjil", 12, 1, models.SemesterFormatTieredLabel, "5 (Ganjil)"},
		{"tiered_number X Ganjil", 10, 1, models.SemesterFormatTieredNumber, "1"},
		{"tiered_number XI Ganjil", 11, 1, models.SemesterFormatTieredNumber, "3"},
		{"tiered_number XII Ganjil", 12, 1, models.SemesterFormatTieredNumber, "5"},
		{"tiered_number XII Genap", 12, 2, models.SemesterFormatTieredNumber, "6"},
		{"standard_label XI Ganjil", 11, 1, models.SemesterFormatStandardLabel, "1 (Ganjil)"},
		{"standard_label XII Genap", 12, 2, models.SemesterFormatStandardLabel, "2 (Genap)"},
		{"standard_number XII Ganjil", 12, 1, models.SemesterFormatStandardNumber, "1"},
		{"standard_number XII Genap", 12, 2, models.SemesterFormatStandardNumber, "2"},
		{"unknown format falls back to tiered_label", 11, 1, "invalid_mode", "3 (Ganjil)"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatSemesterByTingkat(tc.tingkat, "", tc.semester, tc.format)
			if got != tc.expected {
				t.Errorf("FormatSemesterByTingkat(%d, %d, %q) = %q, want %q",
					tc.tingkat, tc.semester, tc.format, got, tc.expected)
			}
		})
	}
}

func TestGenerateReportHTMLNisNisnAndTieredSemester(t *testing.T) {
	svc := NewReportService()
	reportData := &StudentReportData{
		SekolahNama:  "SMKS AL AZHAR SEMPU",
		TahunAjaran:  "2026/2027",
		Semester:     FormatSemesterByTingkat(12, "XII DPB", 1),
		Fase:         "Fase F",
		Kelas:        "XII DPB",
		TanggalCetak: "23 Desember 2026",
		KotaSekolah:  "Banyuwangi",
		Student: models.Student{
			Name: "ANA RODIYA",
			Nis:  "4282/073.119",
			Nisn: "3065877337",
		},
	}

	html, err := svc.GenerateReportHTML(reportData)
	if err != nil {
		t.Fatalf("GenerateReportHTML returned error: %v", err)
	}

	for _, want := range []string{
		"4282/073.119 / 3065877337",
		"5 (Ganjil)",
		"23 Desember 2026",
	} {
		if !containsString(html, want) {
			t.Errorf("Expected HTML to contain %q", want)
		}
	}
}

func TestGenerateReportHTMLFinalSemesterHeader(t *testing.T) {
	svc := NewReportService()
	reportData := &StudentReportData{
		SekolahNama:    "SMKS AL AZHAR SEMPU",
		TahunAjaran:    "2026/2027",
		Semester:       "1 (Ganjil)",
		JenisRapor:     "Laporan Hasil Penilaian Akhir Semester (PAS / SAS)",
		JenisRaporCode: "final",
		Fase:           "Fase E",
		Kelas:          "X TKJ 1",
		TanggalCetak:   "23 Desember 2026",
		KotaSekolah:    "Banyuwangi",
		Student:        models.Student{Name: "Siti Rahma", Nisn: "0099887766"},
	}

	html, err := svc.GenerateReportHTML(reportData)
	if err != nil {
		t.Fatalf("GenerateReportHTML returned error: %v", err)
	}
	if !containsString(html, "Capaian Kompetensi Akhir Semester") {
		t.Errorf("Expected final report HTML to contain 'Capaian Kompetensi Akhir Semester'")
	}
}

func TestFilterGradeProgressForUser(t *testing.T) {
	all := []GradeProgressItem{
		{RombelID: "r1", RombelName: "X RPL 1", SubjectID: "s1", SubjectName: "Matematika", GuruIDs: []string{"g1"}, GuruName: "Guru A", TotalStudents: 30, GradedStudents: 30, Percentage: 100, IsComplete: true},
		{RombelID: "r1", RombelName: "X RPL 1", SubjectID: "s2", SubjectName: "Bahasa Indonesia", GuruIDs: []string{"g2"}, GuruName: "Guru B", TotalStudents: 30, GradedStudents: 15, Percentage: 50, IsComplete: false},
		{RombelID: "r1", RombelName: "X RPL 1", SubjectID: "s3", SubjectName: "Konsentrasi Keahlian", GuruIDs: []string{"g1", "g3"}, GuruName: "Guru A / Guru C", TotalStudents: 30, GradedStudents: 0, Percentage: 0, IsComplete: false, IsTeamTeaching: true},
		{RombelID: "r2", RombelName: "XI RPL 1", SubjectID: "s1", SubjectName: "Matematika", GuruIDs: []string{"g1"}, GuruName: "Guru A", TotalStudents: 28, GradedStudents: 14, Percentage: 50, IsComplete: false},
		{RombelID: "r2", RombelName: "XI RPL 1", SubjectID: "s4", SubjectName: "Sejarah", GuruIDs: nil, GuruName: "-", TotalStudents: 28, GradedStudents: 0, Percentage: 0, IsComplete: false},
		{RombelID: "r3", RombelName: "XII TKJ 1", SubjectID: "s2", SubjectName: "Bahasa Indonesia", GuruIDs: []string{"g2"}, GuruName: "Guru B", TotalStudents: 32, GradedStudents: 32, Percentage: 100, IsComplete: true},
	}

	t.Run("admin sees all subjects across all rombels", func(t *testing.T) {
		res := FilterGradeProgressForUser(all, string(models.RoleAdmin), "admin-1", nil)
		if res.Scope != "admin" {
			t.Fatalf("expected scope admin, got %s", res.Scope)
		}
		if len(res.Progress) != len(all) {
			t.Fatalf("expected %d items, got %d", len(all), len(res.Progress))
		}
		if len(res.MyProgress) != 0 || len(res.WaliProgress) != 0 {
			t.Fatalf("expected empty my/wali slices for admin, got my=%d wali=%d", len(res.MyProgress), len(res.WaliProgress))
		}
		// Mutating returned slice must not mutate original cached slice
		res.Progress[0].SubjectName = "Mutated"
		if all[0].SubjectName != "Matematika" {
			t.Fatal("mutating returned admin progress corrupted source slice")
		}
	})

	t.Run("regular guru sees only own subjects including team teaching", func(t *testing.T) {
		res := FilterGradeProgressForUser(all, string(models.RoleGuru), "g1", nil)
		if res.Scope != "guru" {
			t.Fatalf("expected scope guru, got %s", res.Scope)
		}
		if len(res.MyProgress) != 3 {
			t.Fatalf("expected 3 owned items for g1, got %d", len(res.MyProgress))
		}
		if len(res.Progress) != 3 {
			t.Fatalf("expected progress to mirror my_progress (3), got %d", len(res.Progress))
		}
		if len(res.WaliProgress) != 0 {
			t.Fatalf("expected 0 wali items for regular guru, got %d", len(res.WaliProgress))
		}
		for _, item := range res.MyProgress {
			found := false
			for _, gid := range item.GuruIDs {
				if gid == "g1" {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("unexpected item %s/%s not taught by g1", item.RombelID, item.SubjectID)
			}
		}
	})

	t.Run("wali kelas sees own subjects and all subjects in homeroom without duplicates in combined progress", func(t *testing.T) {
		// g1 is wali kelas of r1 (3 subjects: s1 by g1, s2 by g2, s3 by g1+g3) and also teaches r2/s1
		res := FilterGradeProgressForUser(all, string(models.RoleGuru), "g1", []string{"r1"})
		if res.Scope != "wali_kelas" {
			t.Fatalf("expected scope wali_kelas, got %s", res.Scope)
		}
		if len(res.MyProgress) != 3 {
			t.Fatalf("expected 3 own subjects for g1, got %d", len(res.MyProgress))
		}
		if len(res.WaliProgress) != 3 {
			t.Fatalf("expected 3 subjects in homeroom r1, got %d", len(res.WaliProgress))
		}
		// Combined union: r1/s1, r1/s2, r1/s3, r2/s1 (4 unique items, r3/s2 and r2/s4 excluded)
		if len(res.Progress) != 4 {
			t.Fatalf("expected 4 deduplicated combined items, got %d", len(res.Progress))
		}
		for _, item := range res.Progress {
			if item.RombelID == "r3" || (item.RombelID == "r2" && item.SubjectID == "s4") {
				t.Errorf("leaked unrelated item %s/%s into wali kelas response", item.RombelID, item.SubjectID)
			}
		}
	})

	t.Run("multi-rombel wali kelas with no teaching assignments still sees all homeroom subjects", func(t *testing.T) {
		res := FilterGradeProgressForUser(all, string(models.RoleGuru), "g-wali-only", []string{"r1", "r2"})
		if res.Scope != "wali_kelas" {
			t.Fatalf("expected scope wali_kelas, got %s", res.Scope)
		}
		if len(res.MyProgress) != 0 {
			t.Fatalf("expected 0 own subjects, got %d", len(res.MyProgress))
		}
		if len(res.WaliProgress) != 5 {
			t.Fatalf("expected 5 subjects across r1 and r2, got %d", len(res.WaliProgress))
		}
		if len(res.Progress) != 5 {
			t.Fatalf("expected 5 combined items, got %d", len(res.Progress))
		}
	})
}

func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || (len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
