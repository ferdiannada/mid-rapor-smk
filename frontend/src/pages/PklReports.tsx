import React, { useState, useEffect, useMemo } from 'react';
import {
  Printer,
  Download,
  Archive,
  Search,
  RefreshCw,
  Eye,
  FileText,
  AlertCircle,
  CheckCircle2,
  Briefcase,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { pklService } from '../services/pkl.service';
import { isAbortError } from '../services/api';
import { Rombel, Student, PklStudentReportData } from '../types';
import { SearchableRombelSelect } from '../components/common/SearchableRombelSelect';
import { M3Button, M3Card, M3TextField } from '../components/m3';
import { ActiveSemesterBanner } from '../components/common/ActiveSemesterBanner';

const formatNisNisn = (st?: { nis?: string; nisn?: string }) => {
  if (!st) return '-';
  const nis = st.nis && st.nis.trim() !== '-' ? st.nis.trim() : '';
  const nisn = st.nisn && st.nisn.trim() !== '-' ? st.nisn.trim() : '';
  if (nis && nisn) return `${nis} / ${nisn}`;
  if (nis) return nis;
  if (nisn) return nisn;
  return '-';
};

const formatSchoolAddress = (data: PklStudentReportData) => {
  let addr = (data.sekolah_alamat || '').replace(/,\s*Indonesia$/i, '').trim();
  if (!addr) return '-';
  const lower = addr.toLowerCase();
  if (data.sekolah_kecamatan && !lower.includes(data.sekolah_kecamatan.toLowerCase())) {
    addr += `, Kec. ${data.sekolah_kecamatan}`;
  }
  if (data.sekolah_kabupaten && !lower.includes(data.sekolah_kabupaten.toLowerCase())) {
    addr += `, ${data.sekolah_kabupaten}`;
  }
  if (data.sekolah_provinsi && !lower.includes(data.sekolah_provinsi.toLowerCase())) {
    addr += `, ${data.sekolah_provinsi}`;
  }
  if (data.sekolah_kode_pos && !addr.includes(data.sekolah_kode_pos)) {
    addr += ` ${data.sekolah_kode_pos}`;
  }
  return addr;
};

export const PklReports: React.FC = () => {
  const { user, activeSemester } = useAuth();
  const canDownloadZip =
    user?.role === 'admin' ||
    Boolean(user?.wali_kelas_rombel || (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0)) ||
    Boolean(user?.is_k3);

  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [selectedRombelId, setSelectedRombelId] = useState<string>('');
  const selectedRombel = useMemo(
    () => rombels.find((r) => r.id === selectedRombelId) || null,
    [rombels, selectedRombelId]
  );
  const [students, setStudents] = useState<Student[]>([]);
  const [selectedStudentId, setSelectedStudentId] = useState<string>('');
  const [reportData, setReportData] = useState<PklStudentReportData | null>(null);

  const [studentSearch, setStudentSearch] = useState('');
  const [loadingReport, setLoadingReport] = useState(false);
  const [downloadingPdf, setDownloadingPdf] = useState(false);
  const [downloadingZip, setDownloadingZip] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const fetchRombels = async () => {
      try {
        const res = await pklService.getReportRombels(undefined, controller.signal);
        if (controller.signal.aborted) return;
        const list = res.rombels || [];
        setRombels(list);
        if (list.length > 0) {
          setSelectedRombelId((prev) => (prev && list.some((r) => r.id === prev) ? prev : list[0].id));
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat daftar rombel Rapor PKL');
        }
      }
    };
    fetchRombels();
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (!selectedRombelId) return;
    const controller = new AbortController();
    const fetchStudents = async () => {
      try {
        const res = await pklService.getReportRombelStudents(selectedRombelId, undefined, controller.signal);
        if (controller.signal.aborted) return;
        const stList = res.students || [];
        setStudents(stList);
        if (stList.length > 0) {
          setSelectedStudentId(stList[0].id);
        } else {
          setSelectedStudentId('');
          setReportData(null);
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat siswa rombel');
        }
      }
    };
    fetchStudents();
    return () => {
      controller.abort();
    };
  }, [selectedRombelId]);

  useEffect(() => {
    if (!selectedStudentId) {
      setReportData(null);
      return;
    }
    const controller = new AbortController();
    const fetchPreview = async () => {
      setLoadingReport(true);
      setError(null);
      try {
        const res = await pklService.getStudentReportPreview(selectedStudentId, undefined, controller.signal);
        if (!controller.signal.aborted) setReportData(res.report);
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setReportData(null);
          setError(err.message || 'Gagal memuat pratinjau Rapor PKL');
        }
      } finally {
        if (!controller.signal.aborted) setLoadingReport(false);
      }
    };
    fetchPreview();
    return () => {
      controller.abort();
    };
  }, [selectedStudentId]);

  const filteredStudents = useMemo(() => {
    if (!studentSearch.trim()) return students;
    const q = studentSearch.toLowerCase();
    return students.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.nisn?.toLowerCase().includes(q) ||
        s.nis?.toLowerCase().includes(q)
    );
  }, [students, studentSearch]);

  const handleDownloadPDF = async () => {
    if (!reportData) return;
    setDownloadingPdf(true);
    setError(null);
    try {
      await pklService.downloadStudentPDF(
        reportData.student.id,
        reportData.student.name,
        reportData.student.nisn
      );
      setSuccessMsg('File PDF Rapor PKL berhasil diunduh.');
      setTimeout(() => setSuccessMsg(null), 4000);
    } catch (err: any) {
      setError(err.message || 'Gagal mengunduh PDF Rapor PKL');
    } finally {
      setDownloadingPdf(false);
    }
  };

  const handleDownloadZip = async () => {
    const rb = rombels.find((r) => r.id === selectedRombelId);
    setDownloadingZip(true);
    setError(null);
    try {
      await pklService.downloadRombelZip(selectedRombelId, rb?.name || 'Kelas_PKL');
      setSuccessMsg('Arsip ZIP Rapor PKL satu kelas berhasil diunduh.');
      setTimeout(() => setSuccessMsg(null), 4000);
    } catch (err: any) {
      setError(err.message || 'Gagal mengunduh ZIP Rapor PKL');
    } finally {
      setDownloadingZip(false);
    }
  };

  return (
    <div className="space-y-6 max-w-7xl mx-auto pb-12">
      {/* Header */}
      <div className="no-print flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <div className="w-11 h-11 rounded-2xl bg-m3-primary/10 text-m3-primary flex items-center justify-center shrink-0">
            <Briefcase className="w-5 h-5" />
          </div>
          <div>
            <h1 className="text-xl sm:text-2xl font-black text-m3-on-surface tracking-tight">
              Cetak Rapor PKL
            </h1>
            <p className="text-xs text-m3-on-surface-variant">
              Dokumen Laporan Hasil Belajar Praktik Kerja Lapangan (terpisah dari Rapor Akademik).
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <M3Button
            variant="outlined"
            size="sm"
            onClick={() => window.print()}
            disabled={!reportData}
            icon={<Printer className="w-4 h-4" />}
          >
            Cetak
          </M3Button>
          <M3Button
            variant="filled"
            size="sm"
            onClick={handleDownloadPDF}
            disabled={!reportData || downloadingPdf}
            icon={downloadingPdf ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Download className="w-4 h-4" />}
          >
            {downloadingPdf ? 'Membuat PDF...' : 'Unduh PDF'}
          </M3Button>
          {canDownloadZip && (
            <M3Button
              variant="tonal"
              size="sm"
              onClick={handleDownloadZip}
              disabled={!selectedRombelId || downloadingZip}
              icon={downloadingZip ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Archive className="w-4 h-4" />}
            >
              {downloadingZip ? 'Membuat ZIP...' : 'Unduh ZIP Kelas'}
            </M3Button>
          )}
        </div>
      </div>

      <ActiveSemesterBanner semester={activeSemester} rombel={selectedRombel} context="pkl" className="no-print" />

      {error && (
        <div role="alert" className="no-print p-3.5 rounded-2xl bg-rose-50 border border-rose-200 text-rose-900 text-xs font-semibold flex items-center gap-2">
          <AlertCircle className="w-4 h-4 text-rose-600 shrink-0" />
          <span>{error}</span>
        </div>
      )}
      {successMsg && (
        <div role="status" className="no-print p-3.5 rounded-2xl bg-emerald-50 border border-emerald-200 text-emerald-900 text-xs font-semibold flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0" />
          <span>{successMsg}</span>
        </div>
      )}

      {/* Rombel Selector */}
      <M3Card variant="filled" className="no-print p-4">
        <div className="max-w-md">
          <SearchableRombelSelect
            rombels={rombels}
            selectedRombelId={selectedRombelId}
            onSelect={(id: string) => setSelectedRombelId(id)}
            label="Pilih Kelas / Rombel PKL"
          />
        </div>
      </M3Card>

      {/* Main Layout */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Student List */}
        <div className="no-print lg:col-span-4 space-y-3">
          <M3Card variant="elevated" className="p-4 space-y-3">
            <span className="text-xs font-bold text-m3-on-surface uppercase tracking-wider block">
              Daftar Peserta Didik ({students.length})
            </span>

            <M3TextField
              placeholder="Cari nama, NIS, atau NISN..."
              value={studentSearch}
              onChange={(e) => setStudentSearch(e.target.value)}
              leadingIcon={<Search className="w-3.5 h-3.5" />}
            />

            <div className="max-h-[600px] overflow-y-auto space-y-1.5 pr-1">
              {filteredStudents.length === 0 ? (
                <p className="text-xs text-m3-outline text-center py-6">
                  Tidak ada siswa ditemukan.
                </p>
              ) : (
                filteredStudents.map((st, idx) => (
                  <button
                    key={st.id}
                    type="button"
                    onClick={() => setSelectedStudentId(st.id)}
                    className={`w-full text-left p-3 rounded-2xl flex items-center justify-between transition-all cursor-pointer min-h-[44px] ${
                      selectedStudentId === st.id
                        ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs font-bold'
                        : 'hover:bg-m3-surface-container text-m3-on-surface'
                    }`}
                  >
                    <div className="min-w-0 pr-2">
                      <p className="text-xs font-bold truncate">
                        {idx + 1}. {st.name}
                      </p>
                      <p className="text-[10px] text-m3-outline font-mono">
                        NIS/NISN: {formatNisNisn(st)}
                      </p>
                    </div>
                    <Eye className="w-3.5 h-3.5 shrink-0 opacity-70" />
                  </button>
                ))
              )}
            </div>
          </M3Card>
        </div>

        {/* Paper Preview (Format Rapor PKL) */}
        <div className="lg:col-span-8 flex justify-center w-full min-w-0">
          {loadingReport ? (
            <M3Card variant="elevated" className="w-full min-h-[480px] flex flex-col items-center justify-center p-12 text-center">
              <RefreshCw className="w-8 h-8 animate-spin text-m3-primary mb-3" />
              <p className="text-xs font-semibold text-m3-on-surface-variant">
                Menyiapkan pratinjau Rapor PKL...
              </p>
            </M3Card>
          ) : !reportData ? (
            <M3Card variant="elevated" className="w-full min-h-[400px] flex flex-col items-center justify-center p-12 text-center">
              <FileText className="w-12 h-12 text-m3-outline mb-3" />
              <p className="text-sm font-bold text-m3-on-surface">Pilih Siswa untuk Melihat Rapor PKL</p>
              <p className="text-xs text-m3-on-surface-variant mt-1">
                Pilih salah satu siswa dari daftar sebelah kiri untuk menampilkan dokumen Rapor PKL.
              </p>
            </M3Card>
          ) : (
            <div className="w-full overflow-x-auto pb-4">
              <div className="rapor-paper min-w-[620px] max-w-[800px] bg-white text-black p-6 sm:p-10 rounded-3xl shadow-m3-elevation-2 border border-slate-200 font-sans leading-relaxed text-xs mx-auto">
                {/* Identitas Siswa */}
                <table className="w-full text-xs mb-5 border-collapse">
                  <tbody>
                    <tr>
                      <td className="w-[15%] py-0.5 align-top">Nama Murid</td>
                      <td className="w-[2%] py-0.5 align-top">:</td>
                      <td className="w-[47%] py-0.5 align-top uppercase">{reportData.student.name}</td>
                      <td className="w-[15%] py-0.5 align-top">Kelas</td>
                      <td className="w-[2%] py-0.5 align-top">:</td>
                      <td className="w-[19%] py-0.5 align-top">{reportData.kelas}</td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">NIS/NISN</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{formatNisNisn(reportData.student)}</td>
                      <td className="py-0.5 align-top">Fase</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{reportData.fase}</td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">Sekolah</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{reportData.sekolah_nama}</td>
                      <td className="py-0.5 align-top">Semester</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{reportData.semester}</td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">Alamat</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{formatSchoolAddress(reportData)}</td>
                      <td className="py-0.5 align-top">Tahun Ajaran</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">{reportData.tahun_ajaran}</td>
                    </tr>
                  </tbody>
                </table>

                <h2 className="text-center text-sm font-bold uppercase tracking-wide my-4">
                  LAPORAN HASIL BELAJAR
                </h2>

                {/* Tabel PKL */}
                <table className="w-full border-collapse border border-black text-xs mb-4">
                  <thead>
                    <tr className="bg-slate-100">
                      <th className="border border-black py-1.5 px-2 w-[6%] text-center">No</th>
                      <th className="border border-black py-1.5 px-2 w-[26%] text-center">Mata Pelajaran</th>
                      <th className="border border-black py-1.5 px-2 w-[12%] text-center">Nilai Akhir</th>
                      <th className="border border-black py-1.5 px-2 w-[56%] text-center">Capaian Kompetensi</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td colSpan={4} className="border border-black py-1.5 px-2 font-bold">
                        Mata Pelajaran Kejuruan
                      </td>
                    </tr>
                    <tr>
                      <td className="border border-black py-2 px-2 text-center align-middle">1</td>
                      <td className="border border-black py-2 px-2 align-middle">
                        <div>Praktik Kerja Lapangan</div>
                        {reportData.dudika_nama && (
                          <div className="text-[10px] text-slate-600 mt-1">
                            DUDIKA: {reportData.dudika_nama}
                            {reportData.tutor_dudika_nama && (
                              <>
                                <br />
                                Tutor: {reportData.tutor_dudika_nama}
                              </>
                            )}
                          </div>
                        )}
                      </td>
                      <td className="border border-black py-2 px-2 text-center align-middle font-semibold">
                        {reportData.nilai_akhir > 0 ? reportData.nilai_akhir : '-'}
                      </td>
                      <td className="border border-black py-2 px-2 text-justify align-top">
                        {reportData.deskripsi_capaian}
                      </td>
                    </tr>
                  </tbody>
                </table>

                {/* Kokurikuler */}
                {reportData.kokurikuler && (
                  <div className="mb-4">
                    <div className="border border-black border-b-0 bg-slate-100 text-center font-bold py-1.5 px-2">
                      Kokurikuler
                    </div>
                    <div className="border border-black p-2.5 text-justify whitespace-pre-line">
                      {reportData.kokurikuler}
                    </div>
                  </div>
                )}

                {/* Ekstrakurikuler */}
                <table className="w-full border-collapse border border-black text-xs mb-4">
                  <thead>
                    <tr className="bg-slate-100">
                      <th className="border border-black py-1.5 px-2 w-[6%] text-center">No</th>
                      <th className="border border-black py-1.5 px-2 w-[38%] text-center">Ekstrakurikuler</th>
                      <th className="border border-black py-1.5 px-2 w-[56%] text-center">Keterangan</th>
                    </tr>
                  </thead>
                  <tbody>
                    {reportData.extracurricular && reportData.extracurricular.length > 0 ? (
                      reportData.extracurricular.map((e, i) => (
                        <tr key={e.id || i}>
                          <td className="border border-black py-1.5 px-2 text-center">{i + 1}</td>
                          <td className="border border-black py-1.5 px-2">{e.nama_ekskul}</td>
                          <td className="border border-black py-1.5 px-2">
                            {e.predikat ? `(${e.predikat}) ` : ''}
                            {e.keterangan}
                          </td>
                        </tr>
                      ))
                    ) : (
                      <>
                        <tr>
                          <td className="border border-black py-1.5 px-2 text-center">1</td>
                          <td className="border border-black py-1.5 px-2">&nbsp;</td>
                          <td className="border border-black py-1.5 px-2">&nbsp;</td>
                        </tr>
                        <tr>
                          <td className="border border-black py-1.5 px-2 text-center">2</td>
                          <td className="border border-black py-1.5 px-2">&nbsp;</td>
                          <td className="border border-black py-1.5 px-2">&nbsp;</td>
                        </tr>
                      </>
                    )}
                  </tbody>
                </table>

                {/* Ketidakhadiran & Catatan Wali Kelas */}
                <div className="grid grid-cols-12 gap-3 mb-4">
                  <div className="col-span-5">
                    <table className="w-full border-collapse border border-black text-xs">
                      <thead>
                        <tr className="bg-slate-100">
                          <th colSpan={2} className="border border-black py-1.5 px-2 text-center">
                            Ketidakhadiran
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr>
                          <td className="border border-black py-1 px-2">Sakit</td>
                          <td className="border border-black py-1 px-2">: {reportData.attendance?.sakit || 0} hari</td>
                        </tr>
                        <tr>
                          <td className="border border-black py-1 px-2">Izin</td>
                          <td className="border border-black py-1 px-2">: {reportData.attendance?.izin || 0} hari</td>
                        </tr>
                        <tr>
                          <td className="border border-black py-1 px-2">Tanpa Keterangan</td>
                          <td className="border border-black py-1 px-2">
                            : {reportData.attendance?.tanpa_keterangan || 0} hari
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                  <div className="col-span-7">
                    <table className="w-full h-full border-collapse border border-black text-xs">
                      <thead>
                        <tr className="bg-slate-100">
                          <th className="border border-black py-1.5 px-2 text-center">Catatan Wali Kelas</th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr>
                          <td className="border border-black p-2.5 align-middle">
                            {reportData.wali_note?.catatan || '\u00A0'}
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </div>

                {/* Tanggapan Orang Tua */}
                <div className="mb-5">
                  <div className="border border-black border-b-0 bg-slate-100 text-center font-bold py-1.5 px-2">
                    Tanggapan Orang Tua/Wali Murid
                  </div>
                  <div className="border border-black min-h-[56px] p-2.5">&nbsp;</div>
                </div>

                {/* Tanda Tangan */}
                <div className="flex justify-end mt-6">
                  <div className="w-[44%]">
                    <p>{reportData.kota_sekolah}, {reportData.tanggal_cetak}</p>
                    <p>Wali Kelas,</p>
                    <div className="h-14" />
                    <p className="font-bold underline">{reportData.wali_kelas_nama}</p>
                    <p>NIP. {reportData.wali_kelas_nip || ''}</p>
                  </div>
                </div>

                {/* Footer */}
                <div className="mt-6 pt-1.5 border-t border-black flex items-center justify-between text-[10px] font-mono">
                  <span>
                    {reportData.kelas} | {reportData.student.name}
                    {reportData.student.nis ? ` | ${reportData.student.nis}` : ''}
                  </span>
                  <span>Halaman : 1</span>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
