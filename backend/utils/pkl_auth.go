package utils

import (
	"errors"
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

// getUserK3JurusanCodesCtx memoizes K3 jurusan codes within a single gin request.
func getUserK3JurusanCodesCtx(db *gorm.DB, c *gin.Context, userID string) []string {
	if c != nil {
		if v, ok := c.Get("k3_codes:" + userID); ok {
			if codes, valid := v.([]string); valid {
				return codes
			}
		}
	}
	codes := GetUserK3JurusanCodes(db, userID)
	if c != nil {
		c.Set("k3_codes:"+userID, codes)
	}
	return codes
}

// IsUserPklPembimbing checks if the user supervises at least one PKL group in the given semester
// (or across any semester if semesterID is empty) using an EXISTS short-circuit query.
func IsUserPklPembimbing(db *gorm.DB, userID string, semesterID string) bool {
	if db == nil || userID == "" {
		return false
	}
	var exists bool
	var err error
	if semesterID != "" {
		err = db.Raw(
			"SELECT EXISTS(SELECT 1 FROM pkl_groups WHERE pembimbing_id = ? AND semester_id = ?)",
			userID, semesterID,
		).Scan(&exists).Error
	} else {
		err = db.Raw(
			"SELECT EXISTS(SELECT 1 FROM pkl_groups WHERE pembimbing_id = ?)",
			userID,
		).Scan(&exists).Error
	}
	return err == nil && exists
}

// VerifyAdminOrK3 verifies the caller is either Admin or an assigned K3 teacher (memoized per request).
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

	codes := getUserK3JurusanCodesCtx(db, c, userIDStr)
	if len(codes) == 0 {
		Forbidden(c, "Akses ditolak: Hanya Admin atau K3 (Ketua Kompetensi Keahlian) yang dapat mengelola PKL")
		return false, nil, false
	}

	return false, codes, true
}

// VerifyPklGroupGradeWriteAccessLight verifies PKL group grade write ownership without preloading Dudika/Pembimbing.
func VerifyPklGroupGradeWriteAccessLight(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	userRole, _ := c.Get("user_role")
	isAdmin := userRole == string(models.RoleAdmin)

	var userIDStr string
	if !isAdmin {
		userID, exists := c.Get("user_id")
		var validStr bool
		userIDStr, validStr = userID.(string)
		if !exists || !validStr || userIDStr == "" {
			Unauthorized(c, "Sesi tidak valid")
			return nil, false
		}
	}

	var group models.PklGroup
	if err := db.First(&group, "id = ?", groupID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "Kelompok PKL tidak ditemukan")
			return nil, false
		}
		InternalError(c, "Gagal memverifikasi kelompok PKL")
		return nil, false
	}

	if !isAdmin && group.PembimbingID != userIDStr {
		Forbidden(c, "Akses ditolak: Anda bukan guru pembimbing PKL untuk kelompok ini")
		return nil, false
	}

	return &group, true
}

// VerifyPklGroupGradeWriteAccess verifies that only the assigned PKL supervisor (or Admin) can save PKL grades for a group.
func VerifyPklGroupGradeWriteAccess(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	group, ok := VerifyPklGroupGradeWriteAccessLight(db, c, groupID)
	if !ok {
		return nil, false
	}
	var full models.PklGroup
	if err := db.Preload("Dudika").
		Preload("Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, email, nip_nik, role") }).
		First(&full, "id = ?", group.ID).Error; err == nil {
		return &full, true
	}
	return group, true
}

// VerifyPklGroupViewAccessLight allows Admin, the assigned Pembimbing, or K3 of that jurusan to inspect a PKL group
// without preloading Dudika or Pembimbing.
func VerifyPklGroupViewAccessLight(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	userRole, _ := c.Get("user_role")
	isAdmin := userRole == string(models.RoleAdmin)

	var userIDStr string
	if !isAdmin {
		userID, exists := c.Get("user_id")
		var validStr bool
		userIDStr, validStr = userID.(string)
		if !exists || !validStr || userIDStr == "" {
			Unauthorized(c, "Sesi tidak valid")
			return nil, false
		}
	}

	var group models.PklGroup
	if err := db.First(&group, "id = ?", groupID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "Kelompok PKL tidak ditemukan")
			return nil, false
		}
		InternalError(c, "Gagal memverifikasi kelompok PKL")
		return nil, false
	}

	if !isAdmin && group.PembimbingID != userIDStr {
		k3Codes := getUserK3JurusanCodesCtx(db, c, userIDStr)
		if !HasJurusanCode(k3Codes, group.JurusanKode) {
			Forbidden(c, "Akses ditolak: Anda tidak memiliki hak akses untuk melihat kelompok PKL ini")
			return nil, false
		}
	}

	return &group, true
}

// VerifyPklGroupViewAccess allows Admin, the assigned Pembimbing, or K3 of that jurusan to inspect group grades.
// Ownership is checked on the lightweight row before preloading Dudika and Pembimbing.
func VerifyPklGroupViewAccess(db *gorm.DB, c *gin.Context, groupID string) (*models.PklGroup, bool) {
	group, ok := VerifyPklGroupViewAccessLight(db, c, groupID)
	if !ok {
		return nil, false
	}

	var full models.PklGroup
	if err := db.Preload("Dudika").
		Preload("Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, email, nip_nik, role") }).
		First(&full, "id = ?", group.ID).Error; err == nil {
		return &full, true
	}
	return group, true
}

// VerifyPklStudentReportAccess allows Admin, Wali Kelas, K3 of student's jurusan, or student's PKL Pembimbing.
func VerifyPklStudentReportAccess(db *gorm.DB, c *gin.Context, studentID string, semesterID string) bool {
	ctxKey := "verified:pkl_student_report:" + studentID + ":" + semesterID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var student models.Student
	if err := db.Select("id, rombel_id").
		Preload("Rombel", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, wali_kelas_id") }).
		First(&student, "id = ?", studentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "Peserta didik tidak ditemukan")
			return false
		}
		InternalError(c, "Gagal memverifikasi data peserta didik")
		return false
	}

	if student.Rombel != nil {
		if student.Rombel.WaliKelasID == userIDStr {
			markVerifiedInContext(c, ctxKey)
			return true
		}
		k3Codes := getUserK3JurusanCodesCtx(db, c, userIDStr)
		if RombelMatchesAnyJurusan(student.Rombel.Name, k3Codes) {
			markVerifiedInContext(c, ctxKey)
			return true
		}
	}

	var isSupervisor bool
	var err error
	if semesterID != "" {
		err = db.Raw(`
			SELECT EXISTS(
				SELECT 1 FROM pkl_group_members m
				JOIN pkl_groups g ON g.id = m.pkl_group_id
				WHERE m.student_id = ? AND g.pembimbing_id = ? AND m.semester_id = ?
			)
		`, studentID, userIDStr, semesterID).Scan(&isSupervisor).Error
	} else {
		err = db.Raw(`
			SELECT EXISTS(
				SELECT 1 FROM pkl_group_members m
				JOIN pkl_groups g ON g.id = m.pkl_group_id
				WHERE m.student_id = ? AND g.pembimbing_id = ?
			)
		`, studentID, userIDStr).Scan(&isSupervisor).Error
	}
	if err != nil {
		InternalError(c, "Gagal memverifikasi hak akses pembimbing PKL")
		return false
	}
	if isSupervisor {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	Forbidden(c, "Akses ditolak: Anda tidak memiliki izin untuk mengakses rapor PKL siswa ini")
	return false
}

// VerifyPklRombelReportAccess allows Admin, Wali Kelas of the rombel, or K3 matching the rombel's jurusan.
func VerifyPklRombelReportAccess(db *gorm.DB, c *gin.Context, rombelID string) bool {
	ctxKey := "verified:pkl_rombel_report:" + rombelID
	if isVerifiedInContext(c, ctxKey) {
		return true
	}

	userRole, _ := c.Get("user_role")
	if userRole == string(models.RoleAdmin) {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	userID, exists := c.Get("user_id")
	userIDStr, validStr := userID.(string)
	if !exists || !validStr || userIDStr == "" {
		Unauthorized(c, "Sesi tidak valid")
		return false
	}

	var rombel models.Rombel
	if err := db.Select("id, name, wali_kelas_id").First(&rombel, "id = ?", rombelID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "Rombongan belajar tidak ditemukan")
			return false
		}
		InternalError(c, "Gagal memverifikasi data rombongan belajar")
		return false
	}

	if rombel.WaliKelasID == userIDStr {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	k3Codes := getUserK3JurusanCodesCtx(db, c, userIDStr)
	if RombelMatchesAnyJurusan(rombel.Name, k3Codes) {
		markVerifiedInContext(c, ctxKey)
		return true
	}

	Forbidden(c, "Akses ditolak: Hanya Admin, Wali Kelas, atau K3 jurusan terkait yang dapat mengunduh rapor PKL kelas ini")
	return false
}
