package services

import (
	"strings"
	"sync"
	"testing"

	"rapor-smk-backend/models"
)

func TestGeneratePklDeskripsiCapaian(t *testing.T) {
	svc := NewPklService()
	tps := DefaultPklLearningObjectivesTemplate("DPB")
	tpMap := make(map[string]models.PklLearningObjective, len(tps))
	for _, tp := range tps {
		tpMap[tp.ID] = tp
	}

	// All 4 achieved with score 88
	allAchieved := make([]models.PklGradeDetail, 0, len(tps))
	for _, tp := range tps {
		allAchieved = append(allAchieved, models.PklGradeDetail{
			PklLearningObjectiveID: tp.ID,
			Nilai:                  1,
		})
	}
	descAll := svc.GeneratePklDeskripsiCapaian(88, allAchieved, tpMap)
	if !strings.HasPrefix(descAll, "Mencapai Kompetensi dengan sangat baik dalam hal") {
		t.Errorf("unexpected narrative for all achieved: %q", descAll)
	}

	// Mixed: 3 achieved, 1 unachieved
	mixed := []models.PklGradeDetail{
		{PklLearningObjectiveID: tps[0].ID, Nilai: 1},
		{PklLearningObjectiveID: tps[1].ID, Nilai: 1},
		{PklLearningObjectiveID: tps[2].ID, Nilai: 1},
		{PklLearningObjectiveID: tps[3].ID, Nilai: 0},
	}
	descMixed := svc.GeneratePklDeskripsiCapaian(80, mixed, tpMap)
	if !strings.Contains(descMixed, "Mencapai Kompetensi dengan baik") || !strings.Contains(descMixed, "serta perlu peningkatan dalam hal") {
		t.Errorf("unexpected narrative for mixed: %q", descMixed)
	}
}

func TestGeneratePklReportHTMLAndCertificateCSV(t *testing.T) {
	reportSvc := NewPklReportService()
	html, err := reportSvc.GeneratePklReportHTML(&PklStudentReportData{
		SekolahNama:      "SMKS AL AZHAR SEMPU",
		SekolahAlamat:    "JL. IMAM SYAFII 45 SEMPU BANYUWANGI",
		TahunAjaran:      "2026/2027",
		Semester:         "5 (Ganjil)",
		Fase:             "F",
		Kelas:            "XII DPB",
		DudikaNama:       "Butik Citra Busana",
		TutorDudikaNama:  "Ibu Rina",
		NilaiAkhir:       83,
		DeskripsiCapaian: "Mencapai Kompetensi dengan sangat baik dalam hal menerapkan norma, POS, dan K3LH.",
		Kokurikuler:      "Menyusun Surat Lamaran Kerja dan Curriculum Vitae.",
		WaliKelasNama:    "Yulia Nur Rismawati, M.Pd",
		KotaSekolah:      "Banyuwangi",
		TanggalCetak:     "23 Desember 2026",
		Student: models.Student{
			Name: "ANA RODIYA",
			Nis:  "4282/073.119",
			Nisn: "3065877337",
		},
	})
	if err != nil {
		t.Fatalf("GeneratePklReportHTML error: %v", err)
	}

	for _, want := range []string{
		"LAPORAN HASIL BELAJAR",
		"Praktik Kerja Lapangan",
		"4282/073.119 / 3065877337",
		"5 (Ganjil)",
		"Butik Citra Busana",
		"Ibu Rina",
		"83",
		"Tanggapan Orang Tua/Wali Murid",
		"23 Desember 2026",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected PKL report HTML to contain %q", want)
		}
	}

	pklSvc := NewPklService()
	csvBytes, err := pklSvc.ExportCertificateCSV([]CertificateExportRow{
		{
			No:             1,
			Nis:            "4282/073.119",
			Nisn:           "3065877337",
			StudentName:    "ANA RODIYA",
			Kelas:          "XII DPB",
			JurusanKode:    "DPB",
			DudikaNama:     "Butik Citra Busana",
			TutorNama:      "Ibu Rina",
			PembimbingNama: "Pak Ahmad",
			NilaiAkhir:     83,
		},
	})
	if err != nil {
		t.Fatalf("ExportCertificateCSV error: %v", err)
	}
	csvStr := string(csvBytes)
	for _, want := range []string{"Nama DUDIKA", "Nama Tutor DUDIKA", "ANA RODIYA", "Butik Citra Busana", "Ibu Rina", "83"} {
		if !strings.Contains(csvStr, want) {
			t.Errorf("expected certificate CSV to contain %q", want)
		}
	}
}

func TestConcurrentPrecompiledTemplates(t *testing.T) {
	reportSvc := NewReportService()
	pklReportSvc := NewPklReportService()
	var wg sync.WaitGroup

	for i := 0; i < 25; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			html, err := reportSvc.GenerateReportHTML(&StudentReportData{
				SekolahNama: "SMKS AL AZHAR SEMPU",
				Semester:    "5 (Ganjil)",
				Student:     models.Student{Name: "Siswa Test", Nis: "1001", Nisn: "2002"},
			})
			if err != nil || !strings.Contains(html, "1001 / 2002") {
				t.Errorf("concurrent GenerateReportHTML failed: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			html, err := pklReportSvc.GeneratePklReportHTML(&PklStudentReportData{
				SekolahNama: "SMKS AL AZHAR SEMPU",
				Semester:    "5 (Ganjil)",
				NilaiAkhir:  88,
				Student:     models.Student{Name: "Siswa PKL", Nis: "1002", Nisn: "2003"},
			})
			if err != nil || !strings.Contains(html, "1002 / 2003") {
				t.Errorf("concurrent GeneratePklReportHTML failed: %v", err)
			}
		}()
	}
	wg.Wait()
}
