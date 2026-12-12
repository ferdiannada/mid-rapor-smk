package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
)

func TestSyncDapodik_RejectsMalformedJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	syncCtrl := NewSyncController()
	r.POST("/admin/dapodik/sync", syncCtrl.SyncDapodik)

	req := httptest.NewRequest(http.MethodPost, "/admin/dapodik/sync", bytes.NewBufferString("{bad-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for malformed JSON, got %d (body: %s)", w.Code, w.Body.String())
	}
}

// Integration tests below run against a real PostgreSQL instance when TEST_DATABASE_URL is configured.
// Example: TEST_DATABASE_URL="host=localhost user=postgres password=postgrespassword dbname=rapor_smk port=5432 sslmode=disable" go test -race -v ./controllers
func openTestPostgres(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL concurrency integration test")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("failed to connect to test PostgreSQL: %v", err)
	}
	prev := config.DB
	config.DB = db
	t.Cleanup(func() {
		config.DB = prev
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestIntegration_TransferStudentThenBatchSaveGrades(t *testing.T) {
	db := openTestPostgres(t)
	gin.SetMode(gin.TestMode)

	now := time.Now()
	suffix := uuid.NewString()[:8]
	semID := "test-sem-" + suffix
	guruID := "test-guru-" + suffix
	subID := "test-sub-" + suffix
	tpID := "test-tp-" + suffix
	rombelA := "test-rA-" + suffix
	rombelB := "test-rB-" + suffix
	studentID := "test-stu-" + suffix

	hash, _ := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err := db.Create(&models.User{
		ID: guruID, Name: "Guru Test", Email: fmt.Sprintf("guru-%s@test.local", suffix),
		PasswordHash: string(hash), Role: models.RoleGuru, NipNik: "nip-" + suffix, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("seed guru: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Delete(&models.Grade{}, "student_id = ?", studentID).Error
		_ = db.Delete(&models.Student{}, "id = ?", studentID).Error
		_ = db.Delete(&models.TeachingAssignment{}, "guru_id = ?", guruID).Error
		_ = db.Delete(&models.LearningObjective{}, "id = ?", tpID).Error
		_ = db.Delete(&models.Subject{}, "id = ?", subID).Error
		_ = db.Delete(&models.Rombel{}, "id IN ?", []string{rombelA, rombelB}).Error
		_ = db.Delete(&models.Semester{}, "id = ?", semID).Error
		_ = db.Delete(&models.User{}, "id = ?", guruID).Error
	})

	_ = db.Create(&models.Semester{ID: semID, TahunAjaran: "2099/2100-" + suffix, Semester: 1, JenisRapor: "mid", IsActive: false, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.Rombel{ID: rombelA, Name: "X RPL 1 " + suffix, Tingkat: 10, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.Rombel{ID: rombelB, Name: "X RPL 2 " + suffix, Tingkat: 10, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.Subject{ID: subID, Nama: "Mapel " + suffix, Kelompok: "A", CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.LearningObjective{ID: tpID, SubjectID: subID, GuruID: &guruID, Tingkat: 10, KodeTP: "TP-1", Deskripsi: "Test TP", Urutan: 1, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.TeachingAssignment{ID: "taA-" + suffix, GuruID: guruID, SubjectID: subID, RombelID: rombelA, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.TeachingAssignment{ID: "taB-" + suffix, GuruID: guruID, SubjectID: subID, RombelID: rombelB, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&models.Student{ID: studentID, Name: "Siswa Mutasi", RombelID: rombelA, IsActive: true, CreatedAt: now, UpdatedAt: now}).Error

	gradeCtrl := NewGradeController()
	adminCtrl := NewAdminMasterController()

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", guruID)
		c.Set("user_role", string(models.RoleGuru))
		c.Next()
	})
	r.POST("/grades/batch", gradeCtrl.BatchSaveGrades)
	r.PUT("/admin/students/:id/transfer", adminCtrl.TransferStudentRombel)

	// 1. Save grade in Rombel A
	body1, _ := json.Marshal(map[string]interface{}{
		"rombel_id": rombelA, "subject_id": subID, "semester_id": semID,
		"grades": []map[string]interface{}{{
			"student_id": studentID,
			"tp_scores":  []map[string]interface{}{{"learning_objective_id": tpID, "nilai": 80}},
		}},
	})
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/grades/batch", bytes.NewReader(body1)))
	if w1.Code != http.StatusOK {
		t.Fatalf("save in rombelA failed: %d %s", w1.Code, w1.Body.String())
	}

	// 2. Transfer student to Rombel B
	transferBody, _ := json.Marshal(map[string]string{"target_rombel_id": rombelB})
	wt := httptest.NewRecorder()
	r.ServeHTTP(wt, httptest.NewRequest(http.MethodPut, "/admin/students/"+studentID+"/transfer", bytes.NewReader(transferBody)))
	if wt.Code != http.StatusOK {
		t.Fatalf("transfer failed: %d %s", wt.Code, wt.Body.String())
	}

	// 3. Save grade in Rombel B WITH duplicate student_id & duplicate tp_id (previously caused 23503 & 21000)
	body2, _ := json.Marshal(map[string]interface{}{
		"rombel_id": rombelB, "subject_id": subID, "semester_id": semID,
		"grades": []map[string]interface{}{
			{
				"student_id": studentID,
				"tp_scores":  []map[string]interface{}{{"learning_objective_id": tpID, "nilai": 85}},
			},
			{
				"student_id": studentID,
				"tp_scores": []map[string]interface{}{
					{"learning_objective_id": tpID, "nilai": 88},
					{"learning_objective_id": tpID, "nilai": 92},
				},
			},
		},
	})
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/grades/batch", bytes.NewReader(body2)))
	if w2.Code != http.StatusOK {
		t.Fatalf("save in rombelB after transfer failed: %d %s", w2.Code, w2.Body.String())
	}

	var g models.Grade
	if err := db.Preload("GradeDetails").Where("student_id = ? AND subject_id = ? AND semester_id = ?", studentID, subID, semID).First(&g).Error; err != nil {
		t.Fatalf("grade not found: %v", err)
	}
	if g.RombelID != rombelB {
		t.Fatalf("expected grade rombel_id=%s, got %s", rombelB, g.RombelID)
	}
	if len(g.GradeDetails) != 1 || g.GradeDetails[0].Nilai != 92 {
		t.Fatalf("expected 1 deduplicated grade detail with nilai 92, got %+v", g.GradeDetails)
	}
}

func TestIntegration_ConcurrentActivateSemester(t *testing.T) {
	db := openTestPostgres(t)
	gin.SetMode(gin.TestMode)

	now := time.Now()
	suffix := uuid.NewString()[:8]
	semIDs := []string{"t-sem-1-" + suffix, "t-sem-2-" + suffix, "t-sem-3-" + suffix}
	for i, id := range semIDs {
		if err := db.Create(&models.Semester{
			ID: id, TahunAjaran: fmt.Sprintf("209%d/209%d-%s", i, i+1, suffix),
			Semester: 1, JenisRapor: "mid", IsActive: false, CreatedAt: now, UpdatedAt: now,
		}).Error; err != nil {
			t.Fatalf("seed semester %s: %v", id, err)
		}
	}
	t.Cleanup(func() {
		_ = db.Model(&models.Semester{}).Where("id IN ?", semIDs).Update("is_active", false).Error
		_ = db.Delete(&models.Semester{}, "id IN ?", semIDs).Error
	})

	ctrl := NewSemesterController()
	r := gin.New()
	r.PUT("/admin/semesters/:id/activate", ctrl.ActivateSemester)

	var wg sync.WaitGroup
	var errCount int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		target := semIDs[i%len(semIDs)]
		go func(id string) {
			defer wg.Done()
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/admin/semesters/"+id+"/activate", nil))
			if w.Code != http.StatusOK {
				atomic.AddInt32(&errCount, 1)
				t.Errorf("ActivateSemester(%s) failed: %d %s", id, w.Code, w.Body.String())
			}
		}(target)
	}
	wg.Wait()

	if errCount > 0 {
		t.Fatalf("expected 0 errors during concurrent semester activations, got %d", errCount)
	}
	var activeCount int64
	db.Model(&models.Semester{}).Where("is_active = ?", true).Count(&activeCount)
	if activeCount != 1 {
		t.Fatalf("expected strictly 1 active semester, got %d", activeCount)
	}
}
