package services

import (
	"testing"
	"time"

	"rapor-smk-backend/models"
)

func TestBuildStudentTranscriptAcrossGradeLevels(t *testing.T) {
	now := time.Now()
	student := models.Student{
		ID:       "stu-1",
		Name:     "Aulia Rahmawati",
		Nisn:     "0088123456",
		RombelID: "rb-12",
	}
	rb10 := models.Rombel{ID: "rb-10", Name: "X RPL 1", Tingkat: 10}
	rb11 := models.Rombel{ID: "rb-11", Name: "XI RPL 1", Tingkat: 11}
	rb12 := models.Rombel{ID: "rb-12", Name: "XII RPL 1", Tingkat: 12}

	sem1Mid := models.Semester{ID: "sem-1-mid", TahunAjaran: "2024/2025", Semester: 1, JenisRapor: "mid", IsActive: false, CreatedAt: now}
	sem1Fin := models.Semester{ID: "sem-1-fin", TahunAjaran: "2024/2025", Semester: 1, JenisRapor: "final", IsActive: false, CreatedAt: now.Add(time.Hour)}
	sem3Fin := models.Semester{ID: "sem-3-fin", TahunAjaran: "2025/2026", Semester: 1, JenisRapor: "final", IsActive: false, CreatedAt: now.Add(2 * time.Hour)}
	sem5Fin := models.Semester{ID: "sem-5-fin", TahunAjaran: "2026/2027", Semester: 1, JenisRapor: "final", IsActive: true, CreatedAt: now.Add(3 * time.Hour)}
	semEmpty := models.Semester{ID: "sem-empty", TahunAjaran: "2023/2024", Semester: 2, JenisRapor: "mid", IsActive: false, CreatedAt: now.Add(-time.Hour)}

	subMath := models.Subject{ID: "sub-math", Nama: "Matematika", Kelompok: "B", Urutan: 1}
	subAgama := models.Subject{ID: "sub-agama", Nama: "Pendidikan Agama", Kelompok: "A", Urutan: 1}

	out := BuildStudentTranscript(transcriptBuildInput{
		Student:        student,
		CurrentRombel:  &rb12,
		SchoolName:     "SMKS AL AZHAR SEMPU",
		SemesterFormat: models.SemesterFormatTieredLabel,
		// Deliberately pass out-of-order semesters to verify chronological sorting
		Semesters: []models.Semester{sem5Fin, sem1Fin, semEmpty, sem3Fin, sem1Mid},
		Grades: []models.Grade{
			{StudentID: "stu-1", SubjectID: "sub-math", RombelID: "rb-10", SemesterID: "sem-1-mid", NilaiAkhir: 80, IsComplete: true},
			{StudentID: "stu-1", SubjectID: "sub-agama", RombelID: "rb-10", SemesterID: "sem-1-mid", NilaiAkhir: 90, IsComplete: true},
			{StudentID: "stu-1", SubjectID: "sub-math", RombelID: "rb-10", SemesterID: "sem-1-fin", NilaiAkhir: 84, IsComplete: true},
			{StudentID: "stu-1", SubjectID: "sub-math", RombelID: "rb-11", SemesterID: "sem-3-fin", NilaiAkhir: 88, IsComplete: true},
			// Locked team-teaching grade must not affect average
			{StudentID: "stu-1", SubjectID: "sub-agama", RombelID: "rb-11", SemesterID: "sem-3-fin", NilaiAkhir: 95, IsLocked: true, IsComplete: false},
			{StudentID: "stu-1", SubjectID: "sub-math", RombelID: "rb-12", SemesterID: "sem-5-fin", NilaiAkhir: 92, IsComplete: true},
		},
		Attendances: []models.Attendance{
			{StudentID: "stu-1", RombelID: "rb-10", SemesterID: "sem-1-fin", Sakit: 1, Izin: 2, TanpaKeterangan: 0},
		},
		RombelsByID: map[string]models.Rombel{
			"rb-10": rb10,
			"rb-11": rb11,
			"rb-12": rb12,
		},
		SubjectsByID: map[string]models.Subject{
			"sub-math":  subMath,
			"sub-agama": subAgama,
		},
	})

	if out.TotalPeriods != 4 {
		t.Fatalf("expected 4 non-empty/active periods (skipping empty inactive), got %d", out.TotalPeriods)
	}

	// Verify order: 2024/2025 Sem 1 mid -> 2024/2025 Sem 1 final -> 2025/2026 Sem 3 final -> 2026/2027 Sem 5 final
	expectedOrder := []struct {
		id         string
		semesterKe int
		display    string
		jenis      string
	}{
		{"sem-1-mid", 1, "1 (Ganjil)", "mid"},
		{"sem-1-fin", 1, "1 (Ganjil)", "final"},
		{"sem-3-fin", 3, "3 (Ganjil)", "final"},
		{"sem-5-fin", 5, "5 (Ganjil)", "final"},
	}

	for i, want := range expectedOrder {
		got := out.Periods[i]
		if got.SemesterID != want.id || got.SemesterKe != want.semesterKe || got.SemesterDisplay != want.display || got.JenisRapor != want.jenis {
			t.Errorf("period[%d] = (%s, ke=%d, display=%q, jenis=%s), want (%s, ke=%d, display=%q, jenis=%s)",
				i, got.SemesterID, got.SemesterKe, got.SemesterDisplay, got.JenisRapor,
				want.id, want.semesterKe, want.display, want.jenis)
		}
	}

	// Period 0 (Sem 1 mid): Kelompok A (Pendidikan Agama) must sort before Kelompok B (Matematika), avg = (90+80)/2 = 85
	if out.Periods[0].Grades[0].SubjectID != "sub-agama" {
		t.Errorf("expected Kelompok A subject first, got %s", out.Periods[0].Grades[0].SubjectID)
	}
	if out.Periods[0].AverageScore != 85 {
		t.Errorf("expected period 0 average 85, got %v", out.Periods[0].AverageScore)
	}

	// Period 2 (Sem 3 final): locked grade excluded from average -> avg = 88, graded count = 1
	if out.Periods[2].AverageScore != 88 || out.Periods[2].GradedSubjectCount != 1 {
		t.Errorf("expected period 2 avg=88 count=1, got avg=%v count=%d", out.Periods[2].AverageScore, out.Periods[2].GradedSubjectCount)
	}

	// CompletedSemesters must be [1, 3, 5]
	if len(out.CompletedSemesters) != 3 || out.CompletedSemesters[0] != 1 || out.CompletedSemesters[1] != 3 || out.CompletedSemesters[2] != 5 {
		t.Errorf("expected CompletedSemesters [1 3 5], got %v", out.CompletedSemesters)
	}
}
