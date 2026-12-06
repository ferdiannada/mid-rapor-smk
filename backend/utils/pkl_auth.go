package utils

import (
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/models"
)

// NormalizeJurusanKode standardizes jurusan codes to uppercase trimmed form (e.g. "dpb" -> "DPB").
func NormalizeJurusanKode(kode string) string {
	return strings.ToUpper(strings.TrimSpace(kode))
}

// tokenizeRombel splits a rombel name into uppercase alphanumeric tokens.
func tokenizeRombel(rombelName string) []string {
	upper := strings.ToUpper(strings.TrimSpace(rombelName))
	if upper == "" {
		return nil
	}
	return strings.FieldsFunc(upper, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// ExtractJurusanFromRombelName extracts the jurusan code from rombel names like "XII DPB", "XII TKR 2", "XI TKJ 1".
func ExtractJurusanFromRombelName(rombelName string) string {
	tokens := tokenizeRombel(rombelName)
	if len(tokens) == 0 {
		return ""
	}

	// Skip leading grade token (X, XI, XII, 10, 11, 12)
	start := 0
	switch tokens[0] {
	case "X", "XI", "XII", "10", "11", "12":
		start = 1
	}

	remaining := tokens[start:]
	if len(remaining) == 0 {
		return ""
	}

	// Find first non-purely-numeric token (e.g. "TKR" in "XII TKR 2", "DPB" in "XII DPB")
	for _, tok := range remaining {
		allDigits := true
		for _, r := range tok {
			if !unicode.IsDigit(r) {
				allDigits = false
				break
			}
		}
		if !allDigits {
			return tok
		}
	}

	return remaining[0]
}

// RombelMatchesJurusan returns true if the rombel name contains jurusanKode as an exact token.
func RombelMatchesJurusan(rombelName, jurusanKode string) bool {
	target := NormalizeJurusanKode(jurusanKode)
	if target == "" {
		return false
	}
	for _, tok := range tokenizeRombel(rombelName) {
		if tok == target {
			return true
		}
	}
	return false
}

// RombelMatchesAnyJurusan returns true if rombelName matches any jurusan code in the list.
func RombelMatchesAnyJurusan(rombelName string, jurusanCodes []string) bool {
	for _, code := range jurusanCodes {
		if RombelMatchesJurusan(rombelName, code) {
			return true
		}
	}
	return false
}

// HasJurusanCode checks whether target exists in allowedCodes (case-insensitive).
func HasJurusanCode(allowedCodes []string, target string) bool {
	norm := NormalizeJurusanKode(target)
	if norm == "" {
		return false
	}
	for _, code := range allowedCodes {
		if NormalizeJurusanKode(code) == norm {
			return true
		}
	}
	return false
}

// GetUserK3Assignments returns all K3 assignments for a user.
func GetUserK3Assignments(db *gorm.DB, userID string) []models.K3Assignment {
	if db == nil || userID == "" {
		return nil
	}
	var list []models.K3Assignment
	db.Where("guru_id = ?", userID).Order("jurusan_kode ASC").Find(&list)
	return list
}

// GetUserK3JurusanCodes returns normalized jurusan codes managed by a K3 user.
func GetUserK3JurusanCodes(db *gorm.DB, userID string) []string {
	list := GetUserK3Assignments(db, userID)
	codes := make([]string, 0, len(list))
	for _, item := range list {
		if norm := NormalizeJurusanKode(item.JurusanKode); norm != "" {
			codes = append(codes, norm)
		}
	}
	return codes
}

// IsUserPklPembimbing checks if the user supervises at least one PKL group in the given semester
// (or across any semester if semesterID is empty).
func IsUserPklPembimbing(db *gorm.DB, userID string, semesterID string) bool {
	if db == nil || userID == "" {
		return false
	}
	query := db.Model(&models.PklGroup{}).Where("pembimbing_id = ?", userID)
	if semesterID != "" {
		query = query.Where("semester_id = ?", semesterID)
	}
	var count int64
	query.Count(&count)
	return count > 0
}

// VerifyAdminOrK3 verifies the caller is either Admin or an assigned K3 teacher.
func VerifyAdminOrK3(db *gorm.DB, c *gin.Context) (isAdmin bool, k3Codes []string, ok bool) {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true, nil, true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return false, nil, false
	}

	codes := GetUserK3JurusanCodes(db, userIDStr)
	if len(codes) == 0 {
		Forbidden(c, "Akses ditolak: Hanya Admin atau K3 (Ketua Kompetensi Keahlian) yang dapat mengelola PKL")
		return false, nil, false
	}

	return false, codes, true
}

// VerifyPklGroupGradeWriteAccess verifies that only the assigned PKL supervisor (or Admin) can save PKL grades for a group.
func VerifyPklGroupGradeWriteAccess(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	var group models.PklGroup
	if err := db.Preload("Dudika").Preload("Pembimbing").First(&group, "id = ?", groupID).Error; err != nil {
		NotFound(c, "Kelompok PKL tidak ditemukan")
		return nil, false
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return &group, true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return nil, false
	}

	if group.PembimbingID != userIDStr {
		Forbidden(c, "Akses ditolak: Anda bukan guru pembimbing PKL untuk kelompok ini")
		return nil, false
	}

	return &group, true
}

// VerifyPklGroupViewAccess allows Admin, the assigned Pembimbing, or K3 of that jurusan to inspect group grades.
func VerifyPklGroupViewAccess(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	var group models.PklGroup
	if err := db.Preload("Dudika").Preload("Pembimbing").First(&group, "id = ?", groupID).Error; err != nil {
		NotFound(c, "Kelompok PKL tidak ditemukan")
		return nil, false
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return &group, true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return nil, false
	}

	if group.PembimbingID == userIDStr {
		return &group, true
	}

	k3Codes := GetUserK3JurusanCodes(db, userIDStr)
	if HasJurusanCode(k3Codes, group.JurusanKode) {
		return &group, true
	}

	Forbidden(c, "Akses ditolak: Anda tidak memiliki hak akses untuk melihat kelompok PKL ini")
	return nil, false
}

// VerifyPklStudentReportAccess allows Admin, Wali Kelas, K3 of student's jurusan, or student's PKL Pembimbing.
func VerifyPklStudentReportAccess(db *gorm.DB, c *gin.Context, studentID string, semesterID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var student models.Student
	if err := db.Preload("Rombel").First(&student, "id = ?", studentID).Error; err != nil {
		NotFound(c, "Peserta didik tidak ditemukan")
		return false
	}

	if student.Rombel != nil {
		if student.Rombel.WaliKelasID == userIDStr {
			return true
		}
		k3Codes := GetUserK3JurusanCodes(db, userIDStr)
		if RombelMatchesAnyJurusan(student.Rombel.Name, k3Codes) {
			return true
		}
	}

	// Check if caller is the student's PKL supervisor
	var count int64
	q := db.Model(&models.PklGroupMember{}).
		Joins("JOIN pkl_groups ON pkl_groups.id = pkl_group_members.pkl_group_id").
		Where("pkl_group_members.student_id = ? AND pkl_groups.pembimbing_id = ?", studentID, userIDStr)
	if semesterID != "" {
		q = q.Where("pkl_group_members.semester_id = ?", semesterID)
	}
	q.Count(&count)
	if count > 0 {
		return true
	}

	Forbidden(c, "Akses ditolak: Anda tidak memiliki izin untuk mengakses rapor PKL siswa ini")
	return false
}

// VerifyPklRombelReportAccess allows Admin, Wali Kelas of the rombel, or K3 matching the rombel's jurusan.
func VerifyPklRombelReportAccess(db *gorm.DB, c *gin.Context, rombelID string) bool {
	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		return true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var rombel models.Rombel
	if err := db.First(&rombel, "id = ?", rombelID).Error; err != nil {
		NotFound(c, "Rombongan belajar tidak ditemukan")
		return false
	}

	if rombel.WaliKelasID == userIDStr {
		return true
	}

	k3Codes := GetUserK3JurusanCodes(db, userIDStr)
	if RombelMatchesAnyJurusan(rombel.Name, k3Codes) {
		return true
	}

	Forbidden(c, "Akses ditolak: Hanya Admin, Wali Kelas, atau K3 jurusan terkait yang dapat mengunduh rapor PKL kelas ini")
	return false
}
