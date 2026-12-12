package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/services"
	"rapor-smk-backend/utils"
)

type PklController struct {
	pklService       *services.PklService
	pklReportService *services.PklReportService
}

func NewPklController() *PklController {
	return &PklController{
		pklService:       services.NewPklService(),
		pklReportService: services.NewPklReportService(),
	}
}

// -------------------------------------------------------------
// 1. K3 ASSIGNMENTS (ADMIN ONLY) & JURUSAN DISCOVERY
// -------------------------------------------------------------

func (ctrl *PklController) GetK3Assignments(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	var list []models.K3Assignment
	if err := db.Preload("Guru").Order("jurusan_kode ASC, created_at ASC").Find(&list).Error; err != nil {
		utils.InternalError(c, "Gagal memuat data penugasan K3")
		return
	}

	var rombels []models.Rombel
	db.Find(&rombels)
	jurusans := services.ExtractAvailableJurusanCodes(rombels)

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"k3_assignments":     list,
		"available_jurusans": jurusans,
	})
}

type CreateK3AssignmentInput struct {
	GuruID      string `json:"guru_id" binding:"required"`
	JurusanKode string `json:"jurusan_kode" binding:"required"`
	JurusanNama string `json:"jurusan_nama"`
}

func (ctrl *PklController) CreateK3Assignment(c *gin.Context) {
	var input CreateK3AssignmentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Guru dan kode jurusan wajib diisi")
		return
	}

	kode := utils.NormalizeJurusanKode(input.JurusanKode)
	if kode == "" {
		utils.BadRequest(c, "Kode jurusan tidak valid")
		return
	}

	db := config.DB.WithContext(c.Request.Context())
	var guru models.User
	if err := db.First(&guru, "id = ?", input.GuruID).Error; err != nil {
		utils.NotFound(c, "Guru tidak ditemukan")
		return
	}

	var existing int64
	db.Model(&models.K3Assignment{}).
		Where("guru_id = ? AND jurusan_kode = ?", input.GuruID, kode).
		Count(&existing)
	if existing > 0 {
		utils.BadRequest(c, fmt.Sprintf("Guru '%s' sudah ditugaskan sebagai K3 jurusan %s", guru.Name, kode))
		return
	}

	nama := strings.TrimSpace(input.JurusanNama)
	if nama == "" {
		nama = kode
	}

	now := time.Now()
	rec := models.K3Assignment{
		ID:          uuid.NewString(),
		GuruID:      input.GuruID,
		JurusanKode: kode,
		JurusanNama: nama,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := db.Create(&rec).Error; err != nil {
		if utils.IsUniqueViolation(err) {
			utils.BadRequest(c, fmt.Sprintf("Guru '%s' sudah ditugaskan sebagai K3 jurusan %s", guru.Name, kode))
			return
		}
		utils.InternalError(c, "Gagal menyimpan penugasan K3: "+err.Error())
		return
	}
	rec.Guru = &guru

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"message":       fmt.Sprintf("%s berhasil ditetapkan sebagai K3 %s", guru.Name, kode),
		"k3_assignment": rec,
	})
}

func (ctrl *PklController) DeleteK3Assignment(c *gin.Context) {
	id := c.Param("id")
	db := config.DB.WithContext(c.Request.Context())

	var rec models.K3Assignment
	if err := db.First(&rec, "id = ?", id).Error; err != nil {
		utils.NotFound(c, "Data penugasan K3 tidak ditemukan")
		return
	}

	if err := db.Delete(&rec).Error; err != nil {
		utils.InternalError(c, "Gagal menghapus penugasan K3")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Penugasan K3 berhasil dihapus",
	})
}

// GetAvailableJurusans returns jurusan codes accessible by caller (all for Admin, assigned for K3).
func (ctrl *PklController) GetAvailableJurusans(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	if !isAdmin {
		sort.Strings(k3Codes)
		c.JSON(http.StatusOK, gin.H{
			"status":   "success",
			"jurusans": k3Codes,
		})
		return
	}

	var rombels []models.Rombel
	db.Find(&rombels)
	codes := services.ExtractAvailableJurusanCodes(rombels)

	// Include any jurusan already used in k3_assignments or pkl_groups
	seen := make(map[string]bool, len(codes))
	for _, cd := range codes {
		seen[cd] = true
	}
	var k3List []models.K3Assignment
	db.Find(&k3List)
	for _, k := range k3List {
		norm := utils.NormalizeJurusanKode(k.JurusanKode)
		if norm != "" && !seen[norm] {
			seen[norm] = true
			codes = append(codes, norm)
		}
	}
	sort.Strings(codes)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"jurusans": codes,
	})
}

// GetPklTeachers returns active teachers so both Admin and K3 can assign PKL supervisors.
func (ctrl *PklController) GetPklTeachers(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	if _, _, ok := utils.VerifyAdminOrK3(db, c); !ok {
		return
	}

	var teachers []models.User
	db.Select("id, name, email, role, nip_nik, phone, is_active").
		Where("role = ? AND is_active = ?", models.RoleGuru, true).
		Order("name ASC").
		Find(&teachers)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"teachers": teachers,
	})
}

// -------------------------------------------------------------
// 2. MASTER DUDIKA CRUD
// -------------------------------------------------------------

func (ctrl *PklController) ListDudikas(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	q := strings.TrimSpace(c.Query("q"))
	pag := utils.ParsePagination(c)

	query := db.Model(&models.PklDudika{})
	if q != "" {
		like := "%" + strings.ToLower(q) + "%"
		query = query.Where("LOWER(nama) LIKE ? OR LOWER(alamat) LIKE ? OR LOWER(bidang_usaha) LIKE ?", like, like, like)
	}

	var total int64
	if pag.Enabled {
		if err := query.Count(&total).Error; err != nil {
			utils.InternalError(c, "Gagal menghitung data DUDIKA")
			return
		}
		query = query.Limit(pag.Limit).Offset(pag.Offset)
	}

	var list []models.PklDudika
	if err := query.Order("nama ASC").Find(&list).Error; err != nil {
		utils.InternalError(c, "Gagal memuat data DUDIKA")
		return
	}

	resp := gin.H{
		"status":  "success",
		"dudikas": list,
	}
	if pag.Enabled {
		resp["pagination"] = utils.BuildPaginationMeta(pag, total)
	}
	c.JSON(http.StatusOK, resp)
}

type DudikaInput struct {
	Nama         string `json:"nama" binding:"required"`
	Alamat       string `json:"alamat"`
	BidangUsaha  string `json:"bidang_usaha"`
	NamaPimpinan string `json:"nama_pimpinan"`
	Telepon      string `json:"telepon"`
}

func (ctrl *PklController) CreateDudika(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	if _, _, ok := utils.VerifyAdminOrK3(db, c); !ok {
		return
	}

	var input DudikaInput
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Nama) == "" {
		utils.BadRequest(c, "Nama DUDIKA wajib diisi")
		return
	}

	now := time.Now()
	dudika := models.PklDudika{
		ID:           uuid.NewString(),
		Nama:         strings.TrimSpace(input.Nama),
		Alamat:       strings.TrimSpace(input.Alamat),
		BidangUsaha:  strings.TrimSpace(input.BidangUsaha),
		NamaPimpinan: strings.TrimSpace(input.NamaPimpinan),
		Telepon:      strings.TrimSpace(input.Telepon),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := db.Create(&dudika).Error; err != nil {
		utils.InternalError(c, "Gagal menambahkan DUDIKA: "+err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data DUDIKA berhasil ditambahkan",
		"dudika":  dudika,
	})
}

func (ctrl *PklController) UpdateDudika(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	if _, _, ok := utils.VerifyAdminOrK3(db, c); !ok {
		return
	}

	id := c.Param("id")
	var input DudikaInput
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Nama) == "" {
		utils.BadRequest(c, "Nama DUDIKA wajib diisi")
		return
	}

	now := time.Now()
	res := db.Model(&models.PklDudika{}).Where("id = ?", id).Updates(map[string]interface{}{
		"nama":          strings.TrimSpace(input.Nama),
		"alamat":        strings.TrimSpace(input.Alamat),
		"bidang_usaha":  strings.TrimSpace(input.BidangUsaha),
		"nama_pimpinan": strings.TrimSpace(input.NamaPimpinan),
		"telepon":       strings.TrimSpace(input.Telepon),
		"updated_at":    now,
	})
	if res.Error != nil {
		utils.InternalError(c, "Gagal memperbarui DUDIKA")
		return
	}
	if res.RowsAffected == 0 {
		utils.NotFound(c, "Data DUDIKA tidak ditemukan")
		return
	}

	var dudika models.PklDudika
	_ = db.First(&dudika, "id = ?", id).Error

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data DUDIKA berhasil diperbarui",
		"dudika":  dudika,
	})
}

func (ctrl *PklController) DeleteDudika(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	if _, _, ok := utils.VerifyAdminOrK3(db, c); !ok {
		return
	}

	id := c.Param("id")
	errNotFound := errors.New("dudika_not_found")
	errInUse := errors.New("dudika_in_use")

	err := db.Transaction(func(tx *gorm.DB) error {
		var dudika models.PklDudika
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dudika, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}

		var hasGroup int
		if err := tx.Raw("SELECT 1 FROM pkl_groups WHERE dudika_id = ? LIMIT 1", id).Scan(&hasGroup).Error; err != nil {
			return err
		}
		if hasGroup == 1 {
			return errInUse
		}

		return tx.Delete(&models.PklDudika{}, "id = ?", id).Error
	})
	if err != nil {
		if errors.Is(err, errNotFound) {
			utils.NotFound(c, "Data DUDIKA tidak ditemukan")
			return
		}
		if errors.Is(err, errInUse) || utils.IsForeignKeyViolation(err) {
			utils.BadRequest(c, "DUDIKA masih digunakan pada kelompok PKL aktif. Hapus atau ubah kelompok PKL terkait terlebih dahulu.")
			return
		}
		utils.InternalError(c, "Gagal menghapus DUDIKA")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data DUDIKA berhasil dihapus",
	})
}

// -------------------------------------------------------------
// 3. PKL GROUPS & STUDENT PLACEMENT
// -------------------------------------------------------------

func enrichGroupCounts(db *gorm.DB, groups []models.PklGroup, semesterID string) {
	if len(groups) == 0 {
		return
	}
	groupIDs := make([]string, len(groups))
	for i, g := range groups {
		groupIDs[i] = g.ID
	}

	type countRow struct {
		PklGroupID string `gorm:"column:pkl_group_id"`
		Cnt        int    `gorm:"column:cnt"`
	}

	// Join pkl_group_members so removed students' historical pkl_grades never make GradedCount exceed MemberCount
	var gradedRows []countRow
	db.Table("pkl_grades").
		Select("pkl_group_members.pkl_group_id, COUNT(DISTINCT pkl_grades.student_id) as cnt").
		Joins("JOIN pkl_group_members ON pkl_group_members.student_id = pkl_grades.student_id AND pkl_group_members.semester_id = pkl_grades.semester_id AND pkl_group_members.pkl_group_id = pkl_grades.pkl_group_id").
		Where("pkl_group_members.pkl_group_id IN ? AND pkl_grades.semester_id = ? AND pkl_grades.nilai_akhir > 0", groupIDs, semesterID).
		Group("pkl_group_members.pkl_group_id").
		Scan(&gradedRows)

	gradedMap := make(map[string]int, len(gradedRows))
	for _, r := range gradedRows {
		gradedMap[r.PklGroupID] = r.Cnt
	}

	for i := range groups {
		groups[i].MemberCount = len(groups[i].Members)
		groups[i].GradedCount = gradedMap[groups[i].ID]
	}
}

// enrichGroupCountsFromDB computes both member counts and graded counts via GROUP BY without preloading Members rows.
func enrichGroupCountsFromDB(db *gorm.DB, groups []models.PklGroup, semesterID string) {
	if len(groups) == 0 {
		return
	}
	groupIDs := make([]string, len(groups))
	for i, g := range groups {
		groupIDs[i] = g.ID
	}

	type countRow struct {
		PklGroupID string `gorm:"column:pkl_group_id"`
		Cnt        int    `gorm:"column:cnt"`
	}

	var memberRows []countRow
	db.Table("pkl_group_members").
		Select("pkl_group_id, COUNT(*) as cnt").
		Where("pkl_group_id IN ? AND semester_id = ?", groupIDs, semesterID).
		Group("pkl_group_id").
		Scan(&memberRows)

	memberMap := make(map[string]int, len(memberRows))
	for _, r := range memberRows {
		memberMap[r.PklGroupID] = r.Cnt
	}

	var gradedRows []countRow
	db.Table("pkl_grades").
		Select("pkl_group_members.pkl_group_id, COUNT(DISTINCT pkl_grades.student_id) as cnt").
		Joins("JOIN pkl_group_members ON pkl_group_members.student_id = pkl_grades.student_id AND pkl_group_members.semester_id = pkl_grades.semester_id AND pkl_group_members.pkl_group_id = pkl_grades.pkl_group_id").
		Where("pkl_group_members.pkl_group_id IN ? AND pkl_grades.semester_id = ? AND pkl_grades.nilai_akhir > 0", groupIDs, semesterID).
		Group("pkl_group_members.pkl_group_id").
		Scan(&gradedRows)

	gradedMap := make(map[string]int, len(gradedRows))
	for _, r := range gradedRows {
		gradedMap[r.PklGroupID] = r.Cnt
	}

	for i := range groups {
		groups[i].MemberCount = memberMap[groups[i].ID]
		groups[i].GradedCount = gradedMap[groups[i].ID]
	}
}

func (ctrl *PklController) ListPklGroups(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	jurusanFilter := utils.NormalizeJurusanKode(c.Query("jurusan_kode"))
	pembimbingFilter := strings.TrimSpace(c.Query("pembimbing_id"))
	pag := utils.ParsePagination(c)

	if !isAdmin && jurusanFilter != "" && !utils.HasJurusanCode(k3Codes, jurusanFilter) {
		utils.Forbidden(c, "Akses ditolak: Anda tidak memiliki akses ke jurusan "+jurusanFilter)
		return
	}

	baseFilter := db.Model(&models.PklGroup{}).Where("semester_id = ?", sem.ID)
	if jurusanFilter != "" {
		baseFilter = baseFilter.Where("jurusan_kode = ?", jurusanFilter)
	} else if !isAdmin {
		baseFilter = baseFilter.Where("jurusan_kode IN ?", k3Codes)
	}
	if pembimbingFilter != "" {
		baseFilter = baseFilter.Where("pembimbing_id = ?", pembimbingFilter)
	}

	var total int64
	if pag.Enabled {
		if err := baseFilter.Count(&total).Error; err != nil {
			utils.InternalError(c, "Gagal menghitung kelompok PKL")
			return
		}
	}

	query := baseFilter.
		Preload("Dudika").
		Preload("Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name, email, nip_nik") }).
		Preload("Members.Student.Rombel")

	if pag.Enabled {
		query = query.Limit(pag.Limit).Offset(pag.Offset)
	}

	var groups []models.PklGroup
	if err := query.Order("jurusan_kode ASC, created_at DESC").Find(&groups).Error; err != nil {
		utils.InternalError(c, "Gagal memuat kelompok PKL")
		return
	}

	enrichGroupCounts(db, groups, sem.ID)

	resp := gin.H{
		"status":   "success",
		"semester": sem,
		"groups":   groups,
	}
	if pag.Enabled {
		resp["pagination"] = utils.BuildPaginationMeta(pag, total)
	}
	c.JSON(http.StatusOK, resp)
}

// GetMyPklGroups returns ONLY PKL groups supervised by the logged-in teacher.
func (ctrl *PklController) GetMyPklGroups(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)
	if userIDStr == "" {
		utils.Unauthorized(c, "Sesi tidak valid")
		return
	}

	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	var groups []models.PklGroup
	if err := db.Preload("Dudika").
		Preload("Pembimbing").
		Preload("Members.Student.Rombel").
		Where("semester_id = ? AND pembimbing_id = ?", sem.ID, userIDStr).
		Order("created_at ASC").
		Find(&groups).Error; err != nil {
		utils.InternalError(c, "Gagal memuat daftar kelompok bimbingan PKL")
		return
	}

	enrichGroupCounts(db, groups, sem.ID)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"groups":   groups,
	})
}

type AvailableStudentItem struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Nis                  string `json:"nis"`
	Nisn                 string `json:"nisn"`
	RombelID             string `json:"rombel_id"`
	RombelName           string `json:"rombel_name"`
	Tingkat              int    `json:"tingkat"`
	JurusanKode          string `json:"jurusan_kode"`
	IsPlaced             bool   `json:"is_placed"`
	PlacedGroupID        string `json:"placed_group_id,omitempty"`
	PlacedDudikaNama     string `json:"placed_dudika_nama,omitempty"`
	PlacedPembimbingNama string `json:"placed_pembimbing_nama,omitempty"`
}

// GetAvailableStudents returns students in scope along with placement status so UI can lock already-placed students.
func (ctrl *PklController) GetAvailableStudents(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	jurusanFilter := utils.NormalizeJurusanKode(c.Query("jurusan_kode"))
	excludeGroupID := strings.TrimSpace(c.Query("exclude_group_id"))
	onlyTingkat12 := c.Query("all_tingkat") != "true"

	if !isAdmin && jurusanFilter != "" && !utils.HasJurusanCode(k3Codes, jurusanFilter) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+jurusanFilter)
		return
	}

	var rombels []models.Rombel
	db.Order("tingkat DESC, name ASC").Find(&rombels)

	matchingRombelIDs := make([]string, 0)
	rombelMap := make(map[string]models.Rombel, len(rombels))
	for _, r := range rombels {
		if onlyTingkat12 && services.ResolveEffectiveTingkat(r.Tingkat, r.Name) != 12 {
			continue
		}
		if jurusanFilter != "" {
			if !utils.RombelMatchesJurusan(r.Name, jurusanFilter) {
				continue
			}
		} else if !isAdmin {
			if !utils.RombelMatchesAnyJurusan(r.Name, k3Codes) {
				continue
			}
		}
		matchingRombelIDs = append(matchingRombelIDs, r.ID)
		rombelMap[r.ID] = r
	}

	if len(matchingRombelIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"status":   "success",
			"students": []AvailableStudentItem{},
		})
		return
	}

	var students []models.Student
	if err := db.Where("rombel_id IN ? AND is_active = ?", matchingRombelIDs, true).
		Order("name ASC").
		Find(&students).Error; err != nil {
		utils.InternalError(c, "Gagal memuat daftar siswa jurusan")
		return
	}

	if len(students) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"status":   "success",
			"students": []AvailableStudentItem{},
		})
		return
	}

	studentIDs := make([]string, len(students))
	for i, st := range students {
		studentIDs[i] = st.ID
	}

	var members []models.PklGroupMember
	if err := db.Preload("PklGroup.Dudika").
		Preload("PklGroup.Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("semester_id = ? AND student_id IN ?", sem.ID, studentIDs).
		Find(&members).Error; err != nil {
		utils.InternalError(c, "Gagal memuat status penempatan PKL siswa")
		return
	}

	placedMap := make(map[string]models.PklGroupMember, len(members))
	for _, m := range members {
		placedMap[m.StudentID] = m
	}

	items := make([]AvailableStudentItem, 0, len(students))
	for _, st := range students {
		rb := rombelMap[st.RombelID]
		item := AvailableStudentItem{
			ID:          st.ID,
			Name:        st.Name,
			Nis:         st.Nis,
			Nisn:        st.Nisn,
			RombelID:    st.RombelID,
			RombelName:  rb.Name,
			Tingkat:     rb.Tingkat,
			JurusanKode: utils.ExtractJurusanFromRombelName(rb.Name),
		}
		if placed, exists := placedMap[st.ID]; exists && placed.PklGroupID != excludeGroupID {
			item.IsPlaced = true
			item.PlacedGroupID = placed.PklGroupID
			if placed.PklGroup != nil {
				if placed.PklGroup.Dudika != nil {
					item.PlacedDudikaNama = placed.PklGroup.Dudika.Nama
				}
				if placed.PklGroup.Pembimbing != nil {
					item.PlacedPembimbingNama = placed.PklGroup.Pembimbing.Name
				}
			}
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].RombelName != items[j].RombelName {
			return items[i].RombelName < items[j].RombelName
		}
		return items[i].Name < items[j].Name
	})

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"students": items,
	})
}

type PklGroupInput struct {
	SemesterID         string   `json:"semester_id"`
	JurusanKode        string   `json:"jurusan_kode" binding:"required"`
	DudikaID           string   `json:"dudika_id" binding:"required"`
	TutorDudikaNama    string   `json:"tutor_dudika_nama" binding:"required"`
	TutorDudikaJabatan string   `json:"tutor_dudika_jabatan"`
	PembimbingID       string   `json:"pembimbing_id" binding:"required"`
	TanggalMulai       string   `json:"tanggal_mulai"`
	TanggalSelesai     string   `json:"tanggal_selesai"`
	Catatan            string   `json:"catatan"`
	StudentIDs         []string `json:"student_ids" binding:"required,min=1"`
}

func validateGroupStudents(
	db *gorm.DB,
	semesterID string,
	jurusanKode string,
	studentIDs []string,
	excludeGroupID string,
) ([]models.Student, string) {
	// Deduplicate student IDs
	uniqueIDs := make([]string, 0, len(studentIDs))
	seen := make(map[string]bool, len(studentIDs))
	for _, sid := range studentIDs {
		sid = strings.TrimSpace(sid)
		if sid != "" && !seen[sid] {
			seen[sid] = true
			uniqueIDs = append(uniqueIDs, sid)
		}
	}
	if len(uniqueIDs) == 0 {
		return nil, "Minimal pilih 1 siswa anggota kelompok PKL"
	}

	var students []models.Student
	db.Preload("Rombel").Where("id IN ?", uniqueIDs).Find(&students)
	if len(students) != len(uniqueIDs) {
		return nil, "Terdapat siswa yang tidak ditemukan di database"
	}

	for _, st := range students {
		if st.Rombel == nil || !utils.RombelMatchesJurusan(st.Rombel.Name, jurusanKode) {
			rombelName := "-"
			if st.Rombel != nil {
				rombelName = st.Rombel.Name
			}
			return nil, fmt.Sprintf("Siswa '%s' (kelas %s) bukan bagian dari jurusan %s", st.Name, rombelName, jurusanKode)
		}
	}

	// Ensure no student is already placed in another group this semester
	var conflicts []models.PklGroupMember
	q := db.Preload("Student").
		Preload("PklGroup.Dudika").
		Preload("PklGroup.Pembimbing").
		Where("semester_id = ? AND student_id IN ?", semesterID, uniqueIDs)
	if excludeGroupID != "" {
		q = q.Where("pkl_group_id <> ?", excludeGroupID)
	}
	q.Find(&conflicts)
	if len(conflicts) > 0 {
		c := conflicts[0]
		sName := c.StudentID
		if c.Student != nil {
			sName = c.Student.Name
		}
		dName := "kelompok lain"
		pName := ""
		if c.PklGroup != nil {
			if c.PklGroup.Dudika != nil {
				dName = c.PklGroup.Dudika.Nama
			}
			if c.PklGroup.Pembimbing != nil {
				pName = " (Pembimbing: " + c.PklGroup.Pembimbing.Name + ")"
			}
		}
		return nil, fmt.Sprintf("Siswa '%s' sudah terdaftar di DUDIKA %s%s pada semester ini", sName, dName, pName)
	}

	return students, ""
}

func (ctrl *PklController) CreatePklGroup(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	var input PklGroupInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Lengkapi jurusan, DUDIKA, nama tutor DUDIKA, guru pembimbing, dan minimal 1 siswa")
		return
	}

	jurusanKode := utils.NormalizeJurusanKode(input.JurusanKode)
	if !isAdmin && !utils.HasJurusanCode(k3Codes, jurusanKode) {
		utils.Forbidden(c, "Akses ditolak: Anda hanya dapat membuat kelompok PKL untuk jurusan yang Anda kelola")
		return
	}

	sem, err := services.ResolveSemester(db, input.SemesterID)
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	var dudika models.PklDudika
	if err := db.First(&dudika, "id = ?", input.DudikaID).Error; err != nil {
		utils.NotFound(c, "Data DUDIKA tidak ditemukan")
		return
	}

	var pembimbing models.User
	if err := db.First(&pembimbing, "id = ?", input.PembimbingID).Error; err != nil {
		utils.NotFound(c, "Guru pembimbing tidak ditemukan")
		return
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)
	var createdBy *string
	if userIDStr != "" {
		createdBy = &userIDStr
	}

	now := time.Now()
	group := models.PklGroup{
		ID:                 uuid.NewString(),
		SemesterID:         sem.ID,
		JurusanKode:        jurusanKode,
		DudikaID:           dudika.ID,
		TutorDudikaNama:    strings.TrimSpace(input.TutorDudikaNama),
		TutorDudikaJabatan: strings.TrimSpace(input.TutorDudikaJabatan),
		PembimbingID:       pembimbing.ID,
		TanggalMulai:       strings.TrimSpace(input.TanggalMulai),
		TanggalSelesai:     strings.TrimSpace(input.TanggalSelesai),
		Catatan:            strings.TrimSpace(input.Catatan),
		CreatedBy:          createdBy,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	var students []models.Student
	var validationErrMsg string
	err = db.Transaction(func(tx *gorm.DB) error {
		// Serialize student placement per semester + jurusan with 64-bit advisory lock
		if err := utils.AcquireAdvisoryXactLock(tx, "pkl_place:"+sem.ID+":"+jurusanKode); err != nil {
			return err
		}
		var msg string
		students, msg = validateGroupStudents(tx, sem.ID, jurusanKode, input.StudentIDs, "")
		if msg != "" {
			validationErrMsg = msg
			return fmt.Errorf("validation_failed")
		}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
		members := make([]models.PklGroupMember, 0, len(students))
		for _, st := range students {
			members = append(members, models.PklGroupMember{
				ID:         uuid.NewString(),
				PklGroupID: group.ID,
				StudentID:  st.ID,
				SemesterID: sem.ID,
				CreatedAt:  now,
			})
		}
		return tx.Create(&members).Error
	})
	if validationErrMsg != "" {
		utils.BadRequest(c, validationErrMsg)
		return
	}
	if err != nil {
		if utils.IsUniqueViolation(err) || strings.Contains(err.Error(), "uq_pkl_member_student_semester") {
			utils.BadRequest(c, "Salah satu siswa sudah ditempatkan di kelompok PKL lain pada semester ini")
			return
		}
		if utils.IsForeignKeyViolation(err) {
			utils.BadRequest(c, "Referensi DUDIKA, guru pembimbing, atau siswa tidak lagi valid")
			return
		}
		utils.InternalError(c, "Gagal membuat kelompok PKL: "+err.Error())
		return
	}

	// Ensure 4 default PKL TPs exist for this jurusan
	_, _ = ctrl.pklService.EnsureDefaultPklTPs(db, jurusanKode)

	db.Preload("Dudika").Preload("Pembimbing").Preload("Members.Student.Rombel").First(&group, "id = ?", group.ID)
	group.MemberCount = len(group.Members)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Kelompok PKL di %s berhasil dibuat (%d siswa)", dudika.Nama, len(students)),
		"group":   group,
	})
}

func (ctrl *PklController) UpdatePklGroup(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	groupID := c.Param("id")
	var group models.PklGroup
	if err := db.First(&group, "id = ?", groupID).Error; err != nil {
		utils.NotFound(c, "Kelompok PKL tidak ditemukan")
		return
	}

	if !isAdmin && !utils.HasJurusanCode(k3Codes, group.JurusanKode) {
		utils.Forbidden(c, "Akses ditolak: Anda tidak berwenang mengubah kelompok PKL jurusan ini")
		return
	}

	var input PklGroupInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Lengkapi DUDIKA, nama tutor DUDIKA, guru pembimbing, dan minimal 1 siswa")
		return
	}

	jurusanKode := utils.NormalizeJurusanKode(input.JurusanKode)
	if !isAdmin && !utils.HasJurusanCode(k3Codes, jurusanKode) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+jurusanKode)
		return
	}

	var dudika models.PklDudika
	if err := db.First(&dudika, "id = ?", input.DudikaID).Error; err != nil {
		utils.NotFound(c, "Data DUDIKA tidak ditemukan")
		return
	}

	var pembimbing models.User
	if err := db.First(&pembimbing, "id = ?", input.PembimbingID).Error; err != nil {
		utils.NotFound(c, "Guru pembimbing tidak ditemukan")
		return
	}

	now := time.Now()
	var validationErrMsg string
	errGroupNotFound := errors.New("pkl_group_not_found")
	errForbiddenGroup := errors.New("pkl_group_forbidden")

	err := db.Transaction(func(tx *gorm.DB) error {
		// Lock group row inside tx to prevent deleted-row resurrection and serialize with DeletePklGroup / BatchSavePklGrades
		var liveGroup models.PklGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&liveGroup, "id = ?", groupID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errGroupNotFound
			}
			return err
		}
		if !isAdmin && !utils.HasJurusanCode(k3Codes, liveGroup.JurusanKode) {
			return errForbiddenGroup
		}

		// Acquire placement advisory locks in deterministic sorted order if jurusan changes
		lockKeys := []string{"pkl_place:" + liveGroup.SemesterID + ":" + liveGroup.JurusanKode}
		newLockKey := "pkl_place:" + liveGroup.SemesterID + ":" + jurusanKode
		if newLockKey != lockKeys[0] {
			lockKeys = append(lockKeys, newLockKey)
			sort.Strings(lockKeys)
		}
		for _, lk := range lockKeys {
			if err := utils.AcquireAdvisoryXactLock(tx, lk); err != nil {
				return err
			}
		}

		students, msg := validateGroupStudents(tx, liveGroup.SemesterID, jurusanKode, input.StudentIDs, liveGroup.ID)
		if msg != "" {
			validationErrMsg = msg
			return fmt.Errorf("validation_failed")
		}

		// Targeted Updates (never tx.Save) guarantees deleted groups can never be resurrected
		res := tx.Model(&models.PklGroup{}).Where("id = ?", liveGroup.ID).Updates(map[string]interface{}{
			"jurusan_kode":         jurusanKode,
			"dudika_id":            dudika.ID,
			"tutor_dudika_nama":    strings.TrimSpace(input.TutorDudikaNama),
			"tutor_dudika_jabatan": strings.TrimSpace(input.TutorDudikaJabatan),
			"pembimbing_id":        pembimbing.ID,
			"tanggal_mulai":        strings.TrimSpace(input.TanggalMulai),
			"tanggal_selesai":      strings.TrimSpace(input.TanggalSelesai),
			"catatan":              strings.TrimSpace(input.Catatan),
			"updated_at":           now,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errGroupNotFound
		}

		// Sync group members under lock
		newIDSet := make(map[string]bool, len(students))
		for _, st := range students {
			newIDSet[st.ID] = true
		}

		var currentMembers []models.PklGroupMember
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("pkl_group_id = ?", liveGroup.ID).
			Order("id ASC").
			Find(&currentMembers).Error; err != nil {
			return err
		}
		currentIDSet := make(map[string]bool, len(currentMembers))
		var removeIDs []string
		for _, cm := range currentMembers {
			currentIDSet[cm.StudentID] = true
			if !newIDSet[cm.StudentID] {
				removeIDs = append(removeIDs, cm.ID)
			}
		}
		if len(removeIDs) > 0 {
			if err := tx.Where("id IN ?", removeIDs).Delete(&models.PklGroupMember{}).Error; err != nil {
				return err
			}
		}

		var toAdd []models.PklGroupMember
		for _, st := range students {
			if !currentIDSet[st.ID] {
				toAdd = append(toAdd, models.PklGroupMember{
					ID:         uuid.NewString(),
					PklGroupID: liveGroup.ID,
					StudentID:  st.ID,
					SemesterID: liveGroup.SemesterID,
					CreatedAt:  now,
				})
			}
		}
		if len(toAdd) > 0 {
			if err := tx.Create(&toAdd).Error; err != nil {
				return err
			}
		}
		group = liveGroup
		return nil
	})
	if validationErrMsg != "" {
		utils.BadRequest(c, validationErrMsg)
		return
	}
	if err != nil {
		if errors.Is(err, errGroupNotFound) {
			utils.NotFound(c, "Kelompok PKL tidak ditemukan")
			return
		}
		if errors.Is(err, errForbiddenGroup) {
			utils.Forbidden(c, "Akses ditolak: Anda tidak berwenang mengubah kelompok PKL jurusan ini")
			return
		}
		if utils.IsUniqueViolation(err) || strings.Contains(err.Error(), "uq_pkl_member_student_semester") {
			utils.BadRequest(c, "Salah satu siswa sudah ditempatkan di kelompok PKL lain pada semester ini")
			return
		}
		if utils.IsForeignKeyViolation(err) {
			utils.BadRequest(c, "Referensi DUDIKA, guru pembimbing, atau siswa tidak lagi valid")
			return
		}
		utils.InternalError(c, "Gagal memperbarui kelompok PKL: "+err.Error())
		return
	}

	db.Preload("Dudika").Preload("Pembimbing").Preload("Members.Student.Rombel").First(&group, "id = ?", group.ID)
	group.MemberCount = len(group.Members)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Kelompok PKL berhasil diperbarui",
		"group":   group,
	})
}

func (ctrl *PklController) DeletePklGroup(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	groupID := c.Param("id")
	errNotFound := errors.New("pkl_group_not_found")
	errForbidden := errors.New("pkl_group_forbidden")

	err := db.Transaction(func(tx *gorm.DB) error {
		var group models.PklGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, "id = ?", groupID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}
		if !isAdmin && !utils.HasJurusanCode(k3Codes, group.JurusanKode) {
			return errForbidden
		}
		return tx.Delete(&models.PklGroup{}, "id = ?", groupID).Error
	})
	if err != nil {
		if errors.Is(err, errNotFound) {
			utils.NotFound(c, "Kelompok PKL tidak ditemukan")
			return
		}
		if errors.Is(err, errForbidden) {
			utils.Forbidden(c, "Akses ditolak: Anda tidak berwenang menghapus kelompok PKL jurusan ini")
			return
		}
		utils.InternalError(c, "Gagal menghapus kelompok PKL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Kelompok PKL berhasil dihapus",
	})
}

// -------------------------------------------------------------
// 4. PKL LEARNING OBJECTIVES (4 ELEMEN TP PKL PER JURUSAN)
// -------------------------------------------------------------

func (ctrl *PklController) ListPklLearningObjectives(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	jurusanKode := utils.NormalizeJurusanKode(c.Query("jurusan_kode"))
	if jurusanKode == "" {
		utils.BadRequest(c, "Parameter jurusan_kode wajib diisi")
		return
	}

	tps, err := ctrl.pklService.EnsureDefaultPklTPs(db, jurusanKode)
	if err != nil {
		utils.InternalError(c, "Gagal memuat Tujuan Pembelajaran PKL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":              "success",
		"jurusan_kode":        jurusanKode,
		"learning_objectives": tps,
	})
}

type PklTPInput struct {
	JurusanKode string `json:"jurusan_kode" binding:"required"`
	Elemen      string `json:"elemen" binding:"required"`
	KodeTP      string `json:"kode_tp" binding:"required"`
	Deskripsi   string `json:"deskripsi" binding:"required"`
	Urutan      int    `json:"urutan"`
}

func (ctrl *PklController) CreatePklLearningObjective(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	var input PklTPInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Jurusan, elemen, kode TP, dan deskripsi wajib diisi")
		return
	}

	kode := utils.NormalizeJurusanKode(input.JurusanKode)
	if !isAdmin && !utils.HasJurusanCode(k3Codes, kode) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+kode)
		return
	}

	var tp models.PklLearningObjective
	err := db.Transaction(func(tx *gorm.DB) error {
		// Coordinate with EnsureDefaultPklTPs using the same per-jurusan advisory lock
		if err := utils.AcquireAdvisoryXactLock(tx, "pkl_tp_seed:"+kode); err != nil {
			return err
		}

		urutan := input.Urutan
		if urutan <= 0 {
			var maxUrutan int
			if err := tx.Model(&models.PklLearningObjective{}).
				Where("jurusan_kode = ?", kode).
				Select("COALESCE(MAX(urutan), 0)").
				Scan(&maxUrutan).Error; err != nil {
				return err
			}
			urutan = maxUrutan + 1
		}

		now := time.Now()
		tp = models.PklLearningObjective{
			ID:          uuid.NewString(),
			JurusanKode: kode,
			Elemen:      strings.TrimSpace(input.Elemen),
			KodeTP:      strings.TrimSpace(input.KodeTP),
			Deskripsi:   strings.TrimSpace(input.Deskripsi),
			Urutan:      urutan,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return tx.Create(&tp).Error
	})
	if err != nil {
		if utils.IsUniqueViolation(err) {
			utils.BadRequest(c, fmt.Sprintf("Kode TP '%s' sudah terdaftar pada jurusan %s", strings.TrimSpace(input.KodeTP), kode))
			return
		}
		utils.InternalError(c, "Gagal menambahkan TP PKL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"message":            "Tujuan Pembelajaran PKL berhasil ditambahkan",
		"learning_objective": tp,
	})
}

func (ctrl *PklController) UpdatePklLearningObjective(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	id := c.Param("id")
	var input struct {
		Elemen    string `json:"elemen" binding:"required"`
		KodeTP    string `json:"kode_tp" binding:"required"`
		Deskripsi string `json:"deskripsi" binding:"required"`
		Urutan    int    `json:"urutan"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Elemen, kode TP, dan deskripsi wajib diisi")
		return
	}

	var tp models.PklLearningObjective
	errNotFound := errors.New("pkl_tp_not_found")
	errForbidden := errors.New("pkl_tp_forbidden")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&tp, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotFound
			}
			return err
		}
		if !isAdmin && !utils.HasJurusanCode(k3Codes, tp.JurusanKode) {
			return errForbidden
		}

		updates := map[string]interface{}{
			"elemen":     strings.TrimSpace(input.Elemen),
			"kode_tp":    strings.TrimSpace(input.KodeTP),
			"deskripsi":  strings.TrimSpace(input.Deskripsi),
			"updated_at": time.Now(),
		}
		if input.Urutan > 0 {
			updates["urutan"] = input.Urutan
			tp.Urutan = input.Urutan
		}

		res := tx.Model(&models.PklLearningObjective{}).Where("id = ?", id).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNotFound
		}
		tp.Elemen = strings.TrimSpace(input.Elemen)
		tp.KodeTP = strings.TrimSpace(input.KodeTP)
		tp.Deskripsi = strings.TrimSpace(input.Deskripsi)
		return nil
	})
	if err != nil {
		if errors.Is(err, errNotFound) {
			utils.NotFound(c, "Tujuan Pembelajaran PKL tidak ditemukan")
			return
		}
		if errors.Is(err, errForbidden) {
			utils.Forbidden(c, "Akses ditolak untuk jurusan "+tp.JurusanKode)
			return
		}
		if utils.IsUniqueViolation(err) {
			utils.BadRequest(c, fmt.Sprintf("Kode TP '%s' sudah digunakan pada jurusan %s", strings.TrimSpace(input.KodeTP), tp.JurusanKode))
			return
		}
		utils.InternalError(c, "Gagal memperbarui TP PKL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"message":            "Tujuan Pembelajaran PKL berhasil diperbarui",
		"learning_objective": tp,
	})
}

func (ctrl *PklController) DeletePklLearningObjective(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	id := c.Param("id")
	var tp models.PklLearningObjective
	if err := db.First(&tp, "id = ?", id).Error; err != nil {
		utils.NotFound(c, "Tujuan Pembelajaran PKL tidak ditemukan")
		return
	}

	if !isAdmin && !utils.HasJurusanCode(k3Codes, tp.JurusanKode) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+tp.JurusanKode)
		return
	}

	if err := db.Delete(&tp).Error; err != nil {
		utils.InternalError(c, "Gagal menghapus TP PKL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Tujuan Pembelajaran PKL berhasil dihapus",
	})
}

// -------------------------------------------------------------
// 5. PKL GRADE INPUT (STRICTLY SCOPED TO ASSIGNED PEMBIMBING)
// -------------------------------------------------------------

type PklTPScoreDTO struct {
	PklLearningObjectiveID string  `json:"pkl_learning_objective_id"`
	KodeTP                 string  `json:"kode_tp"`
	Nilai                  float64 `json:"nilai"`
}

type PklStudentGradeRow struct {
	StudentID         string          `json:"student_id"`
	StudentName       string          `json:"student_name"`
	Nis               string          `json:"nis"`
	Nisn              string          `json:"nisn"`
	RombelID          string          `json:"rombel_id"`
	RombelName        string          `json:"rombel_name"`
	PklGradeID        string          `json:"pkl_grade_id,omitempty"`
	NilaiAkhir        float64         `json:"nilai_akhir"`
	DeskripsiCapaian  string          `json:"deskripsi_capaian"`
	Kokurikuler       string          `json:"kokurikuler"`
	CatatanPembimbing string          `json:"catatan_pembimbing"`
	TpScores          []PklTPScoreDTO `json:"tp_scores"`
}

func (ctrl *PklController) GetPklGroupGrades(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	groupID := c.Param("id")

	group, ok := utils.VerifyPklGroupViewAccessLight(db, c, groupID)
	if !ok {
		return
	}

	tps, err := ctrl.pklService.EnsureDefaultPklTPs(db, group.JurusanKode)
	if err != nil {
		utils.InternalError(c, "Gagal memuat TP PKL")
		return
	}

	var members []models.PklGroupMember
	db.Preload("Student.Rombel").Where("pkl_group_id = ?", group.ID).Find(&members)

	sort.SliceStable(members, func(i, j int) bool {
		if members[i].Student == nil || members[j].Student == nil {
			return false
		}
		return members[i].Student.Name < members[j].Student.Name
	})

	studentIDs := make([]string, 0, len(members))
	for _, m := range members {
		studentIDs = append(studentIDs, m.StudentID)
	}

	var grades []models.PklGrade
	if len(studentIDs) > 0 {
		db.Preload("GradeDetails").
			Where("student_id IN ? AND semester_id = ?", studentIDs, group.SemesterID).
			Find(&grades)
	}
	gradeByStudent := make(map[string]models.PklGrade, len(grades))
	for _, g := range grades {
		gradeByStudent[g.StudentID] = g
	}

	rows := make([]PklStudentGradeRow, 0, len(members))
	for _, m := range members {
		if m.Student == nil {
			continue
		}
		rombelName := ""
		if m.Student.Rombel != nil {
			rombelName = m.Student.Rombel.Name
		}

		g, hasGrade := gradeByStudent[m.StudentID]
		detailMap := make(map[string]float64)
		if hasGrade {
			for _, d := range g.GradeDetails {
				detailMap[d.PklLearningObjectiveID] = d.Nilai
			}
		}

		tpScores := make([]PklTPScoreDTO, 0, len(tps))
		for _, tp := range tps {
			tpScores = append(tpScores, PklTPScoreDTO{
				PklLearningObjectiveID: tp.ID,
				KodeTP:                 tp.KodeTP,
				Nilai:                  detailMap[tp.ID],
			})
		}

		rows = append(rows, PklStudentGradeRow{
			StudentID:         m.Student.ID,
			StudentName:       m.Student.Name,
			Nis:               m.Student.Nis,
			Nisn:              m.Student.Nisn,
			RombelID:          m.Student.RombelID,
			RombelName:        rombelName,
			PklGradeID:        g.ID,
			NilaiAkhir:        g.NilaiAkhir,
			DeskripsiCapaian:  g.DeskripsiCapaian,
			Kokurikuler:       g.Kokurikuler,
			CatatanPembimbing: g.CatatanPembimbing,
			TpScores:          tpScores,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":              "success",
		"group":               group,
		"learning_objectives": tps,
		"students":            rows,
	})
}

type BatchSavePklGradesInput struct {
	Grades []struct {
		StudentID         string `json:"student_id" binding:"required"`
		NilaiAkhir        float64 `json:"nilai_akhir"`
		DeskripsiCapaian  string `json:"deskripsi_capaian"`
		Kokurikuler       string `json:"kokurikuler"`
		CatatanPembimbing string `json:"catatan_pembimbing"`
		TpScores          []struct {
			PklLearningObjectiveID string  `json:"pkl_learning_objective_id" binding:"required"`
			Nilai                  float64 `json:"nilai"`
		} `json:"tp_scores"`
	} `json:"grades" binding:"required"`
}

func (ctrl *PklController) BatchSavePklGrades(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	groupID := c.Param("id")

	// Layer 1: Only the assigned PKL Pembimbing (or Admin) can write grades for this group (lightweight, no preload)
	group, ok := utils.VerifyPklGroupGradeWriteAccessLight(db, c, groupID)
	if !ok {
		return
	}

	var input BatchSavePklGradesInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Format data nilai PKL tidak valid: "+err.Error())
		return
	}

	// Deduplicate by StudentID (last-wins) and validate score ranges before entering transaction
	dedupIdxByStudent := make(map[string]int, len(input.Grades))
	for i, gItem := range input.Grades {
		if gItem.NilaiAkhir < 0 || gItem.NilaiAkhir > 100 {
			utils.BadRequest(c, "Nilai akhir PKL harus berada di rentang 0 sampai 100")
			return
		}
		dedupIdxByStudent[gItem.StudentID] = i
	}

	sortedStudentIDs := make([]string, 0, len(dedupIdxByStudent))
	for sid := range dedupIdxByStudent {
		sortedStudentIDs = append(sortedStudentIDs, sid)
	}
	sort.Strings(sortedStudentIDs)

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)
	userRole, _ := c.Get("user_role")
	isAdmin := userRole == string(models.RoleAdmin)
	var inputBy *string
	if userIDStr != "" {
		inputBy = &userIDStr
	}

	now := time.Now()
	savedCount := 0
	errGroupNotFound := errors.New("pkl_group_not_found")
	errForbiddenGroup := errors.New("pkl_group_forbidden")
	errForbiddenMember := errors.New("pkl_member_forbidden")

	err := db.Transaction(func(tx *gorm.DB) error {
		// Lock group row to coordinate cleanly with UpdatePklGroup and DeletePklGroup
		var liveGroup models.PklGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&liveGroup, "id = ?", group.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errGroupNotFound
			}
			return err
		}
		if !isAdmin && liveGroup.PembimbingID != userIDStr {
			return errForbiddenGroup
		}

		// Serialize concurrent saves on the same PKL group + semester using 64-bit advisory lock
		lockKey := fmt.Sprintf("pkl_grades:%s:%s", liveGroup.ID, liveGroup.SemesterID)
		if err := utils.AcquireAdvisoryXactLock(tx, lockKey); err != nil {
			return err
		}

		// Layer 2 (inside tx): Verify EVERY student_id currently belongs to this PKL group
		var members []models.PklGroupMember
		if err := tx.Preload("Student").Where("pkl_group_id = ?", liveGroup.ID).Find(&members).Error; err != nil {
			return err
		}
		memberByStudent := make(map[string]models.PklGroupMember, len(members))
		for _, m := range members {
			memberByStudent[m.StudentID] = m
		}
		for _, sid := range sortedStudentIDs {
			if _, allowed := memberByStudent[sid]; !allowed {
				return errForbiddenMember
			}
		}

		if len(sortedStudentIDs) == 0 {
			return nil
		}

		// Load TPs for narrative synthesis scoped to live group jurusan
		var tps []models.PklLearningObjective
		if err := tx.Where("jurusan_kode = ?", liveGroup.JurusanKode).Order("urutan ASC, kode_tp ASC").Find(&tps).Error; err != nil {
			return err
		}
		tpMap := make(map[string]models.PklLearningObjective, len(tps))
		for _, tp := range tps {
			tpMap[tp.ID] = tp
		}

		// Bulk load existing PKL grades with row lock in deterministic StudentID order (prevents 40P01 deadlocks)
		var existingGrades []models.PklGrade
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("student_id IN ? AND semester_id = ?", sortedStudentIDs, liveGroup.SemesterID).
			Order("student_id ASC").
			Find(&existingGrades).Error; err != nil {
			return err
		}
		existingMap := make(map[string]models.PklGrade, len(existingGrades))
		for _, eg := range existingGrades {
			existingMap[eg.StudentID] = eg
		}

		gradesToSave := make([]models.PklGrade, 0, len(sortedStudentIDs))
		detailsByStudent := make(map[string][]models.PklGradeDetail, len(sortedStudentIDs))

		for _, sid := range sortedStudentIDs {
			gItem := input.Grades[dedupIdxByStudent[sid]]
			member := memberByStudent[sid]
			rombelID := ""
			if member.Student != nil {
				rombelID = member.Student.RombelID
			}

			gradeID := uuid.NewString()
			if existing, found := existingMap[sid]; found {
				gradeID = existing.ID
			}

			details := make([]models.PklGradeDetail, 0, len(gItem.TpScores))
			tpIdx := make(map[string]int, len(gItem.TpScores))
			for _, ts := range gItem.TpScores {
				if _, validTP := tpMap[ts.PklLearningObjectiveID]; !validTP {
					continue
				}
				if idx, dup := tpIdx[ts.PklLearningObjectiveID]; dup {
					details[idx].Nilai = ts.Nilai
				} else {
					tpIdx[ts.PklLearningObjectiveID] = len(details)
					details = append(details, models.PklGradeDetail{
						PklLearningObjectiveID: ts.PklLearningObjectiveID,
						Nilai:                  ts.Nilai,
					})
				}
			}

			desc := strings.TrimSpace(gItem.DeskripsiCapaian)
			if desc == "" && len(details) > 0 {
				desc = ctrl.pklService.GeneratePklDeskripsiCapaian(gItem.NilaiAkhir, details, tpMap)
			}

			gradesToSave = append(gradesToSave, models.PklGrade{
				ID:                gradeID,
				PklGroupID:        liveGroup.ID,
				StudentID:         sid,
				RombelID:          rombelID,
				SemesterID:        liveGroup.SemesterID,
				NilaiAkhir:        gItem.NilaiAkhir,
				DeskripsiCapaian:  desc,
				Kokurikuler:       strings.TrimSpace(gItem.Kokurikuler),
				CatatanPembimbing: strings.TrimSpace(gItem.CatatanPembimbing),
				InputBy:           inputBy,
				CreatedAt:         now,
				UpdatedAt:         now,
			})
			detailsByStudent[sid] = details
		}

		// 1. Bulk upsert pkl_grades
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "student_id"}, {Name: "semester_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"pkl_group_id", "rombel_id", "nilai_akhir", "deskripsi_capaian",
				"kokurikuler", "catatan_pembimbing", "input_by", "updated_at",
			}),
		}).CreateInBatches(gradesToSave, 100).Error; err != nil {
			return err
		}

		// Resolve authoritative persisted IDs before rewriting details
		var persisted []struct {
			ID        string `gorm:"column:id"`
			StudentID string `gorm:"column:student_id"`
		}
		if err := tx.Model(&models.PklGrade{}).
			Select("id, student_id").
			Where("student_id IN ? AND semester_id = ?", sortedStudentIDs, liveGroup.SemesterID).
			Scan(&persisted).Error; err != nil {
			return err
		}

		persistedIDByStudent := make(map[string]string, len(persisted))
		gradeIDsToClear := make([]string, 0, len(persisted))
		for _, p := range persisted {
			persistedIDByStudent[p.StudentID] = p.ID
			gradeIDsToClear = append(gradeIDsToClear, p.ID)
		}

		allDetailsToInsert := make([]models.PklGradeDetail, 0, len(sortedStudentIDs)*len(tps))
		for _, sid := range sortedStudentIDs {
			gradeID := persistedIDByStudent[sid]
			if gradeID == "" {
				continue
			}
			for _, d := range detailsByStudent[sid] {
				allDetailsToInsert = append(allDetailsToInsert, models.PklGradeDetail{
					ID:                     uuid.NewString(),
					PklGradeID:             gradeID,
					PklLearningObjectiveID: d.PklLearningObjectiveID,
					Nilai:                  d.Nilai,
					CreatedAt:              now,
					UpdatedAt:              now,
				})
			}
		}

		// 2. Bulk delete old pkl_grade_details
		if len(gradeIDsToClear) > 0 {
			if err := tx.Where("pkl_grade_id IN ?", gradeIDsToClear).Delete(&models.PklGradeDetail{}).Error; err != nil {
				return err
			}
		}

		// 3. Bulk insert new pkl_grade_details
		if len(allDetailsToInsert) > 0 {
			if err := tx.CreateInBatches(allDetailsToInsert, 200).Error; err != nil {
				return err
			}
		}

		savedCount = len(gradesToSave)
		return nil
	})
	if err != nil {
		if errors.Is(err, errGroupNotFound) {
			utils.NotFound(c, "Kelompok PKL tidak ditemukan")
			return
		}
		if errors.Is(err, errForbiddenGroup) {
			utils.Forbidden(c, "Akses ditolak: Anda bukan guru pembimbing kelompok PKL ini")
			return
		}
		if errors.Is(err, errForbiddenMember) {
			utils.Forbidden(c, "Akses ditolak: Terdapat siswa yang bukan anggota kelompok PKL Anda")
			return
		}
		utils.InternalError(c, "Gagal menyimpan nilai PKL: "+err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     fmt.Sprintf("Berhasil menyimpan nilai PKL untuk %d siswa", savedCount),
		"saved_count": savedCount,
	})
}

func (ctrl *PklController) GeneratePklDescriptions(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	groupID := c.Param("id")

	group, ok := utils.VerifyPklGroupViewAccessLight(db, c, groupID)
	if !ok {
		return
	}

	var input struct {
		Items []struct {
			StudentID  string  `json:"student_id"`
			NilaiAkhir float64 `json:"nilai_akhir"`
			TpScores   []struct {
				PklLearningObjectiveID string  `json:"pkl_learning_objective_id"`
				Nilai                  float64 `json:"nilai"`
			} `json:"tp_scores"`
		} `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, "Format payload tidak valid")
		return
	}
	if len(input.Items) > 200 {
		utils.BadRequest(c, "Maksimal 200 siswa per permintaan generate deskripsi PKL")
		return
	}
	for _, it := range input.Items {
		if len(it.TpScores) > 100 {
			utils.BadRequest(c, "Maksimal 100 nilai TP per siswa")
			return
		}
	}

	var tps []models.PklLearningObjective
	db.Where("jurusan_kode = ?", group.JurusanKode).Order("urutan ASC, kode_tp ASC").Find(&tps)
	tpMap := make(map[string]models.PklLearningObjective, len(tps))
	for _, tp := range tps {
		tpMap[tp.ID] = tp
	}

	descriptions := make(map[string]string, len(input.Items))
	for _, it := range input.Items {
		details := make([]models.PklGradeDetail, 0, len(it.TpScores))
		for _, ts := range it.TpScores {
			details = append(details, models.PklGradeDetail{
				PklLearningObjectiveID: ts.PklLearningObjectiveID,
				Nilai:                  ts.Nilai,
			})
		}
		descriptions[it.StudentID] = ctrl.pklService.GeneratePklDeskripsiCapaian(it.NilaiAkhir, details, tpMap)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"descriptions": descriptions,
	})
}

// -------------------------------------------------------------
// 6. MONITORING & CERTIFICATE DATA EXPORT
// -------------------------------------------------------------

type PembimbingProgressItem struct {
	PembimbingID   string `json:"pembimbing_id"`
	PembimbingName string `json:"pembimbing_name"`
	GroupCount     int    `json:"group_count"`
	TotalStudents  int    `json:"total_students"`
	GradedStudents int    `json:"graded_students"`
}

func (ctrl *PklController) GetPklMonitoring(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	jurusanFilter := utils.NormalizeJurusanKode(c.Query("jurusan_kode"))
	if !isAdmin && jurusanFilter != "" && !utils.HasJurusanCode(k3Codes, jurusanFilter) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+jurusanFilter)
		return
	}

	// Count total active Kelas XII students in scope
	var rombels []models.Rombel
	db.Find(&rombels)
	scopeRombelIDs := make([]string, 0)
	for _, r := range rombels {
		if services.ResolveEffectiveTingkat(r.Tingkat, r.Name) != 12 {
			continue
		}
		if jurusanFilter != "" {
			if !utils.RombelMatchesJurusan(r.Name, jurusanFilter) {
				continue
			}
		} else if !isAdmin && !utils.RombelMatchesAnyJurusan(r.Name, k3Codes) {
			continue
		}
		scopeRombelIDs = append(scopeRombelIDs, r.ID)
	}

	var totalStudents int64
	if len(scopeRombelIDs) > 0 {
		db.Model(&models.Student{}).
			Where("rombel_id IN ? AND is_active = ?", scopeRombelIDs, true).
			Count(&totalStudents)
	}

	groupQuery := db.Preload("Pembimbing", func(tx *gorm.DB) *gorm.DB { return tx.Select("id, name") }).
		Where("semester_id = ?", sem.ID)
	if jurusanFilter != "" {
		groupQuery = groupQuery.Where("jurusan_kode = ?", jurusanFilter)
	} else if !isAdmin {
		groupQuery = groupQuery.Where("jurusan_kode IN ?", k3Codes)
	}

	var groups []models.PklGroup
	if err := groupQuery.Find(&groups).Error; err != nil {
		utils.InternalError(c, "Gagal memuat data kelompok PKL")
		return
	}
	enrichGroupCountsFromDB(db, groups, sem.ID)

	placedCount := 0
	gradedCount := 0
	pembMap := make(map[string]*PembimbingProgressItem)
	for _, grp := range groups {
		placedCount += grp.MemberCount
		gradedCount += grp.GradedCount
		pItem, exists := pembMap[grp.PembimbingID]
		if !exists {
			pName := "-"
			if grp.Pembimbing != nil {
				pName = grp.Pembimbing.Name
			}
			pItem = &PembimbingProgressItem{
				PembimbingID:   grp.PembimbingID,
				PembimbingName: pName,
			}
			pembMap[grp.PembimbingID] = pItem
		}
		pItem.GroupCount++
		pItem.TotalStudents += grp.MemberCount
		pItem.GradedStudents += grp.GradedCount
	}

	pembList := make([]PembimbingProgressItem, 0, len(pembMap))
	for _, p := range pembMap {
		pembList = append(pembList, *p)
	}
	sort.Slice(pembList, func(i, j int) bool {
		return pembList[i].PembimbingName < pembList[j].PembimbingName
	})

	unplaced := int(totalStudents) - placedCount
	if unplaced < 0 {
		unplaced = 0
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"summary": gin.H{
			"total_students_xii": totalStudents,
			"placed_students":    placedCount,
			"unplaced_students":  unplaced,
			"total_groups":       len(groups),
			"graded_students":    gradedCount,
		},
		"pembimbing_progress": pembList,
	})
}

func (ctrl *PklController) ExportPklCertificateCSV(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	isAdmin, k3Codes, ok := utils.VerifyAdminOrK3(db, c)
	if !ok {
		return
	}

	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	jurusanFilter := utils.NormalizeJurusanKode(c.Query("jurusan_kode"))
	if !isAdmin && jurusanFilter != "" && !utils.HasJurusanCode(k3Codes, jurusanFilter) {
		utils.Forbidden(c, "Akses ditolak untuk jurusan "+jurusanFilter)
		return
	}

	var allowed []string
	if !isAdmin {
		allowed = k3Codes
	}

	rows, err := ctrl.pklService.BuildCertificateExportRows(db, sem.ID, allowed, jurusanFilter)
	if err != nil {
		utils.InternalError(c, "Gagal menyusun data sertifikat PKL")
		return
	}

	suffix := "Semua_Jurusan"
	if jurusanFilter != "" {
		suffix = utils.SanitizeFilename(jurusanFilter)
	}
	filename := fmt.Sprintf("Data_Sertifikat_PKL_%s.csv", suffix)
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Status(http.StatusOK)

	streamWriter := utils.NewStreamingDeadlineWriter(c.Writer, 2*time.Minute)
	if err := ctrl.pklService.StreamCertificateCSV(streamWriter, rows); err != nil {
		_ = c.Error(err)
		return
	}
}

// -------------------------------------------------------------
// 7. SEPARATE PKL REPORT (RAPOR PKL) ENDPOINTS
// -------------------------------------------------------------

// GetPklReportRombels returns rombels eligible for PKL reporting according to caller's role.
func (ctrl *PklController) GetPklReportRombels(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	userRole, _ := c.Get("user_role")
	isAdmin := userRole == string(models.RoleAdmin)
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	var allRombels []models.Rombel
	db.Preload("WaliKelas").Order("tingkat DESC, name ASC").Find(&allRombels)

	// Count PKL members per rombel for this semester
	type rCount struct {
		RombelID string `gorm:"column:rombel_id"`
		Cnt      int64  `gorm:"column:cnt"`
	}
	var pklCounts []rCount
	db.Table("pkl_group_members").
		Select("students.rombel_id, COUNT(*) as cnt").
		Joins("JOIN students ON students.id = pkl_group_members.student_id").
		Where("pkl_group_members.semester_id = ?", sem.ID).
		Group("students.rombel_id").
		Scan(&pklCounts)
	pklCountMap := make(map[string]int64, len(pklCounts))
	for _, pc := range pklCounts {
		pklCountMap[pc.RombelID] = pc.Cnt
	}

	// Count total active students per rombel
	var stuCounts []rCount
	db.Model(&models.Student{}).
		Select("rombel_id, COUNT(*) as cnt").
		Where("is_active = ?", true).
		Group("rombel_id").
		Scan(&stuCounts)
	stuCountMap := make(map[string]int64, len(stuCounts))
	for _, sc := range stuCounts {
		stuCountMap[sc.RombelID] = sc.Cnt
	}

	// Skip K3 & pembimbing queries entirely for Admin
	var k3Codes []string
	pembRombelSet := make(map[string]bool)
	if !isAdmin {
		k3Codes = utils.GetUserK3JurusanCodes(db, userIDStr)

		var rIDs []string
		db.Table("pkl_group_members").
			Distinct("students.rombel_id").
			Joins("JOIN pkl_groups ON pkl_groups.id = pkl_group_members.pkl_group_id").
			Joins("JOIN students ON students.id = pkl_group_members.student_id").
			Where("pkl_groups.semester_id = ? AND pkl_groups.pembimbing_id = ? AND pkl_group_members.semester_id = ?", sem.ID, userIDStr, sem.ID).
			Pluck("students.rombel_id", &rIDs)
		for _, rid := range rIDs {
			pembRombelSet[rid] = true
		}
	}

	result := make([]models.Rombel, 0)
	for _, rb := range allRombels {
		rb.StudentCount = stuCountMap[rb.ID]
		if rb.StudentCount == 0 {
			continue
		}
		isXIIOrHasPkl := services.ResolveEffectiveTingkat(rb.Tingkat, rb.Name) == 12 || pklCountMap[rb.ID] > 0
		if !isXIIOrHasPkl {
			continue
		}

		if isAdmin || rb.WaliKelasID == userIDStr || utils.RombelMatchesAnyJurusan(rb.Name, k3Codes) || pembRombelSet[rb.ID] {
			result = append(result, rb)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"semester": sem,
		"rombels":  result,
	})
}

// GetPklReportRombelStudents returns only students the caller is authorized to view in PKL reports
// (all students for Admin/WaliKelas/K3; only supervised PKL students for Pembimbing PKL).
func (ctrl *PklController) GetPklReportRombelStudents(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	rombelID := c.Param("rombel_id")
	sem, err := services.ResolveSemester(db, c.Query("semester_id"))
	if err != nil {
		utils.BadRequest(c, "Semester aktif tidak ditemukan")
		return
	}

	var rombel models.Rombel
	if err := db.First(&rombel, "id = ?", rombelID).Error; err != nil {
		utils.NotFound(c, "Rombongan belajar tidak ditemukan")
		return
	}

	userRole, _ := c.Get("user_role")
	isAdmin := userRole == string(models.RoleAdmin)
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	hasFullRombelAccess := isAdmin || rombel.WaliKelasID == userIDStr
	if !hasFullRombelAccess {
		k3Codes := utils.GetUserK3JurusanCodes(db, userIDStr)
		hasFullRombelAccess = utils.RombelMatchesAnyJurusan(rombel.Name, k3Codes)
	}

	var students []models.Student
	if hasFullRombelAccess {
		if err := db.Where("rombel_id = ? AND is_active = ?", rombelID, true).Order("name ASC").Find(&students).Error; err != nil {
			utils.InternalError(c, "Gagal memuat daftar peserta didik rombel")
			return
		}
	} else {
		// Single joined query using idx_pkl_groups_sem_pembimbing + active student filter
		if err := db.Model(&models.Student{}).
			Distinct("students.*").
			Joins("JOIN pkl_group_members ON pkl_group_members.student_id = students.id").
			Joins("JOIN pkl_groups ON pkl_groups.id = pkl_group_members.pkl_group_id").
			Where("pkl_groups.semester_id = ? AND pkl_groups.pembimbing_id = ? AND pkl_group_members.semester_id = ? AND students.rombel_id = ? AND students.is_active = ?",
				sem.ID, userIDStr, sem.ID, rombelID, true).
			Order("students.name ASC").
			Find(&students).Error; err != nil {
			utils.InternalError(c, "Gagal memuat siswa bimbingan PKL")
			return
		}

		if len(students) == 0 {
			utils.Forbidden(c, "Akses ditolak: Anda tidak memiliki siswa bimbingan PKL di kelas ini")
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"rombel":   rombel,
		"students": students,
	})
}

func (ctrl *PklController) GetPklStudentReportPreview(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")

	if !utils.VerifyPklStudentReportAccess(db, c, studentID, semesterID) {
		return
	}

	data, err := ctrl.pklReportService.GetPklStudentReportData(db, studentID, semesterID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"report": data,
	})
}

func (ctrl *PklController) GetPklStudentReportHTML(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")

	if !utils.VerifyPklStudentReportAccess(db, c, studentID, semesterID) {
		return
	}

	data, err := ctrl.pklReportService.GetPklStudentReportData(db, studentID, semesterID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	html, err := ctrl.pklReportService.GeneratePklReportHTML(data)
	if err != nil {
		utils.InternalError(c, "Gagal menyusun HTML Rapor PKL")
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

func (ctrl *PklController) GetPklStudentReportPDF(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	studentID := c.Param("student_id")
	semesterID := c.Query("semester_id")

	if !utils.VerifyPklStudentReportAccess(db, c, studentID, semesterID) {
		return
	}

	data, err := ctrl.pklReportService.GetPklStudentReportData(db, studentID, semesterID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	html, err := ctrl.pklReportService.GeneratePklReportHTML(data)
	if err != nil {
		utils.InternalError(c, "Gagal menyusun HTML Rapor PKL")
		return
	}

	pdfBytes, err := ctrl.pklReportService.GeneratePklPDFWithContext(c.Request.Context(), html)
	if err != nil {
		utils.InternalError(c, "Gagal membuat PDF Rapor PKL: "+err.Error())
		return
	}

	filename := fmt.Sprintf("Rapor_PKL_%s_%s.pdf", utils.SanitizeFilename(data.Student.Nisn), utils.SanitizeFilename(data.Student.Name))

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func (ctrl *PklController) GetPklRombelReportZip(c *gin.Context) {
	db := config.DB.WithContext(c.Request.Context())
	rombelID := c.Param("rombel_id")
	semesterID := c.Query("semester_id")

	if !utils.VerifyPklRombelReportAccess(db, c, rombelID) {
		return
	}

	// Pre-validate semester, rombel, and active students BEFORE writing ZIP headers
	if _, err := services.ResolveSemester(db, semesterID); err != nil {
		utils.BadRequest(c, "Semester tidak ditemukan atau belum ada semester aktif")
		return
	}

	var rombel models.Rombel
	if err := db.Select("id, name").First(&rombel, "id = ?", rombelID).Error; err != nil {
		utils.NotFound(c, "Rombongan belajar tidak ditemukan")
		return
	}

	var hasStudent int
	if err := db.Raw("SELECT 1 FROM students WHERE rombel_id = ? AND is_active = true LIMIT 1", rombelID).Scan(&hasStudent).Error; err != nil {
		utils.InternalError(c, "Gagal memeriksa daftar siswa rombel")
		return
	}
	if hasStudent == 0 {
		utils.BadRequest(c, "Tidak ada siswa aktif di rombel ini untuk dicetak")
		return
	}

	zipFilename := fmt.Sprintf("Rapor_PKL_%s.zip", utils.SanitizeFilename(rombel.Name))
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", zipFilename))
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	streamWriter := utils.NewStreamingDeadlineWriter(c.Writer, 3*time.Minute)
	if _, err := ctrl.pklReportService.StreamPklRombelZipWithContext(c.Request.Context(), db, rombelID, semesterID, streamWriter); err != nil {
		_ = c.Error(err)
		return
	}
}
