package controllers

// AdminMasterController mengorkestrasi penanganan rute administrasi data master sekolah.
// Implementasi method-method spesifik didekomposisi ke dalam sub-controller domain:
// - admin_student_controller.go       : Manajemen Peserta Didik (Siswa)
// - admin_teacher_controller.go       : Manajemen Guru & Tenaga Kependidikan (PTK)
// - admin_rombel_controller.go        : Manajemen Rombel & Penetapan Wali Kelas
// - admin_assignment_controller.go    : Manajemen Penugasan Mengajar
// - admin_subject_controller.go       : Manajemen Mata Pelajaran (Manual Override & Reorder)
// - admin_subject_group_controller.go : Manajemen Kelompok Mata Pelajaran
type AdminMasterController struct{}

// NewAdminMasterController membuat instance baru AdminMasterController
func NewAdminMasterController() *AdminMasterController {
	return &AdminMasterController{}
}
