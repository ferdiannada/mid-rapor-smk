package controllers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type ReportController struct {
	reportService *services.ReportService
}

func NewReportController() *ReportController {
	return &ReportController{
		reportService: services.NewReportService(),
	}
}

// GetStudentReportPreview returns JSON payload of the entire student report
func (ctrl *ReportController) GetStudentReportPreview(c *gin.Context) {
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyStudentReportAccess(db, c, studentID) {
		return
	}

	data, err := ctrl.reportService.GetStudentReportData(db, studentID, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"report": data,
	})
}

// GetStudentReportHTML returns the compiled print-ready HTML for iframe or preview
func (ctrl *ReportController) GetStudentReportHTML(c *gin.Context) {
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyStudentReportAccess(db, c, studentID) {
		return
	}

	data, err := ctrl.reportService.GetStudentReportData(db, studentID, semesterID)
	if err != nil {
		c.String(http.StatusBadRequest, "Error: %s", err.Error())
		return
	}

	htmlContent, err := ctrl.reportService.GenerateReportHTML(data)
	if err != nil {
		c.String(http.StatusInternalServerError, "Gagal membuat template HTML: %s", err.Error())
		return
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, htmlContent)
}

// GetStudentReportPDF generates and streams PDF using headless Chrome
func (ctrl *ReportController) GetStudentReportPDF(c *gin.Context) {
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyStudentReportAccess(db, c, studentID) {
		return
	}

	data, err := ctrl.reportService.GetStudentReportData(db, studentID, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	htmlContent, err := ctrl.reportService.GenerateReportHTML(data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal generate HTML template: " + err.Error(),
		})
		return
	}

	pdfBytes, err := ctrl.reportService.GeneratePDFWithContext(c.Request.Context(), htmlContent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal generate PDF: " + err.Error(),
		})
		return
	}

	fileName := fmt.Sprintf("Rapor_Mid_%s_%s.pdf", utils.SanitizeFilename(data.Student.Nisn), utils.SanitizeFilename(data.Student.Name))
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
	c.Header("Content-Length", fmt.Sprintf("%d", len(pdfBytes)))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetRombelReportZip downloads all active student PDFs in a rombel as a streaming ZIP archive.
// Validates semester, rombel, and student presence BEFORE emitting ZIP headers so errors return proper JSON.
func (ctrl *ReportController) GetRombelReportZip(c *gin.Context) {
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")
	db := config.DB.WithContext(c.Request.Context())

	if !utils.VerifyRombelReportAccess(db, c, rombelID) {
		return
	}

	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Semester tidak ditemukan: " + err.Error()})
		return
	}

	var rombel models.Rombel
	if err := db.Select("id, name").Where("id = ?", rombelID).First(&rombel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Rombongan belajar tidak ditemukan"})
		return
	}

	var hasStudents bool
	if err := db.Raw("SELECT EXISTS(SELECT 1 FROM students WHERE rombel_id = ? AND is_active = ?)", rombelID, true).Scan(&hasStudents).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memeriksa daftar siswa rombel"})
		return
	}
	if !hasStudents {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Tidak ada peserta didik aktif di rombongan belajar ini"})
		return
	}

	zipFilename := fmt.Sprintf("Rapor_Mid_%s.zip", utils.SanitizeFilename(rombel.Name))
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", zipFilename))
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	streamWriter := utils.NewStreamingDeadlineWriter(c.Writer, 3*time.Minute)
	_, err = ctrl.reportService.StreamRombelZipWithContext(c.Request.Context(), db, rombelID, sem.ID, streamWriter)
	if err != nil {
		_ = c.Error(err)
		return
	}
}

// GetGradeProgress returns real-time completion tracking per subject & rombel
func (ctrl *ReportController) GetGradeProgress(c *gin.Context) {
	semesterID := c.Query("semester_id")
	ctx := c.Request.Context()
	db := config.DB.WithContext(ctx)

	// Normalize cache key using resolved semester ID so ?semester_id= and ?semester_id=<activeID> share 1 cache entry
	sem, err := services.ResolveSemester(db, semesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Semester tidak ditemukan: " + err.Error(),
		})
		return
	}

	cacheKey := utils.CacheKeyGradeProgress(sem.ID)
	progress, cached, err := utils.CacheGetOrLoadCtx(ctx, cacheKey, 2*time.Minute, func(loadCtx context.Context) ([]services.GradeProgressItem, error) {
		return ctrl.reportService.GetGradeProgress(config.DB.WithContext(loadCtx), sem.ID)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memuat progres penilaian: " + err.Error(),
		})
		return
	}

	resp := gin.H{
		"status":   "success",
		"progress": progress,
	}
	if cached {
		resp["cached"] = true
	}
	c.JSON(http.StatusOK, resp)
}
