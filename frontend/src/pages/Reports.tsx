import React, { useState, useEffect, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Printer,
  Download,
  Archive,
  Search,
  CheckCircle2,
  AlertCircle,
  TrendingUp,
  RefreshCw,
  Eye,
  FileText,
  BarChart3,
  History,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { masterService } from '../services/master.service';
import { reportService } from '../services/report.service';
import { isAbortError } from '../services/api';
import {
  Rombel,
  Student,
  StudentReportData,
  GradeProgressItem,
} from '../types';
import { SearchableRombelSelect } from '../components/common/SearchableRombelSelect';
import { M3Button, M3Card, M3TextField, M3Dialog } from '../components/m3';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';
import { getSemesterEventMeta, isFinalReportCode } from '../utils/semester';

const formatNisNisn = (st?: { nis?: string; nisn?: string }) => {
  if (!st) return '-';
  const nis = st.nis && st.nis.trim() !== '-' ? st.nis.trim() : '';
  const nisn = st.nisn && st.nisn.trim() !== '-' ? st.nisn.trim() : '';
  if (nis && nisn) return `${nis} / ${nisn}`;
  if (nis) return nis;
  if (nisn) return nisn;
  return '-';
};

const formatSchoolAddress = (data: StudentReportData) => {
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

const formatContactInfo = (data: StudentReportData) => {
  const parts: string[] = [];
  if (data.sekolah_telepon?.trim()) parts.push(`Telp: ${data.sekolah_telepon.trim()}`);
  if (data.sekolah_email?.trim()) parts.push(`Email: ${data.sekolah_email.trim()}`);
  if (data.sekolah_website?.trim()) parts.push(`Web: ${data.sekolah_website.trim()}`);
  if (data.sekolah_npsn?.trim()) parts.push(`NPSN: ${data.sekolah_npsn.trim()}`);
  if (data.sekolah_nss?.trim()) parts.push(`NSS: ${data.sekolah_nss.trim()}`);
  return parts.join(' • ');
};

const formatNip = (nip?: string) => {
  if (!nip || nip.trim() === '' || nip.trim() === '-') return '-';
  const clean = nip.trim();
  if (clean.length === 16 && /^\d+$/.test(clean)) return '-';
  return clean;
};

const sanitizeCssString = (val?: string) =>
  (val || '').replace(/[\\"\r\n]/g, ' ').trim();

export const Reports: React.FC = () => {
  const { user, activeSemester } = useAuth();
  const navigate = useNavigate();
  const isAdmin = user?.role === 'admin';

  const myWaliRombelIds = useMemo(() => {
    if (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0) {
      return user.wali_kelas_rombels.map((r) => r.id);
    }
    return user?.wali_kelas_rombel?.id ? [user.wali_kelas_rombel.id] : [];
  }, [user]);

  // Selection states
  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [selectedRombelId, setSelectedRombelId] = useState<string>('');

  const selectedRombel = useMemo(
    () => rombels.find((r) => r.id === selectedRombelId) || null,
    [rombels, selectedRombelId]
  );
  const semMeta = getSemesterEventMeta(activeSemester, selectedRombel);

  const availableRombels = useMemo(() => {
    if (isAdmin) return rombels;
    if (myWaliRombelIds.length > 0) {
      return rombels.filter((r) => myWaliRombelIds.includes(r.id));
    }
    return rombels;
  }, [rombels, myWaliRombelIds, isAdmin]);

  const [students, setStudents] = useState<Student[]>([]);
  const [selectedStudentId, setSelectedStudentId] = useState<string>('');

  // Report Preview Data
  const [reportData, setReportData] = useState<StudentReportData | null>(null);
  const isFinalReport = reportData
    ? isFinalReportCode(reportData.jenis_rapor_code || reportData.jenis_rapor)
    : semMeta.isFinal;
  const paperRef = React.useRef<HTMLDivElement>(null);
  const [estimatedPages, setEstimatedPages] = useState<number>(1);

  // Grade Progress Data
  const [progressList, setProgressList] = useState<GradeProgressItem[]>([]);
  const [showProgressModal, setShowProgressModal] = useState<boolean>(false);

  // States
  const [loadingReport, setLoadingReport] = useState<boolean>(false);
  const [downloadingPdf, setDownloadingPdf] = useState<boolean>(false);
  const [downloadingZip, setDownloadingZip] = useState<boolean>(false);
  const [isPrinting, setIsPrinting] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [studentSearch, setStudentSearch] = useState<string>('');

  // Estimate printed page count based on paper scrollHeight
  useEffect(() => {
    const calculatePages = () => {
      if (!paperRef.current) return;
      // Printable A4 page content inside web preview padding is ~1040px
      const h = paperRef.current.scrollHeight;
      const pages = Math.max(1, Math.ceil(h / 1040));
      setEstimatedPages(pages);
    };

    calculatePages();
    const timer = setTimeout(calculatePages, 250);

    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined' && paperRef.current) {
      ro = new ResizeObserver(() => calculatePages());
      ro.observe(paperRef.current);
    }

    return () => {
      clearTimeout(timer);
      if (ro) ro.disconnect();
    };
  }, [reportData]);

  // 1. Load Rombels on mount
  useEffect(() => {
    const controller = new AbortController();
    const fetchRombels = async () => {
      try {
        const res = await masterService.getRombels(controller.signal);
        if (controller.signal.aborted) return;
        const list = (res.rombels || []).filter(
          (r: Rombel) => (r.student_count || 0) > 0
        );
        setRombels(list);

        if (myWaliRombelIds.length > 0) {
          setSelectedRombelId((prev) => (prev && myWaliRombelIds.includes(prev) ? prev : myWaliRombelIds[0]));
        } else if (list.length > 0) {
          setSelectedRombelId((prev) => (prev && list.some((r) => r.id === prev) ? prev : list[0].id));
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat rombongan belajar');
        }
      }
    };

    fetchRombels();
    return () => controller.abort();
  }, [myWaliRombelIds]);

  // 2. Load Students when Rombel changes
  useEffect(() => {
    if (!selectedRombelId) return;
    const controller = new AbortController();

    const fetchStudents = async () => {
      try {
        const res = await masterService.getRombelStudents(selectedRombelId, false, controller.signal);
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

  // 3. Load Student Report Preview when Student changes
  useEffect(() => {
    if (!selectedStudentId) {
      setReportData(null);
      return;
    }
    const controller = new AbortController();

    const fetchReport = async () => {
      try {
        setLoadingReport(true);
        setError(null);
        const res = await reportService.getStudentReportPreview(selectedStudentId, undefined, controller.signal);
        if (!controller.signal.aborted) setReportData(res.report);
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat preview rapor');
        }
      } finally {
        if (!controller.signal.aborted) setLoadingReport(false);
      }
    };

    fetchReport();
    return () => {
      controller.abort();
    };
  }, [selectedStudentId, activeSemester?.id]);

  // 4. Load Grade Progress for monitoring (on mount or when active semester changes)
  useEffect(() => {
    const controller = new AbortController();
    const fetchProgress = async () => {
      try {
        const res = await reportService.getGradeProgress(undefined, controller.signal);
        if (!controller.signal.aborted) {
          setProgressList(isAdmin ? res.progress || [] : res.wali_progress ?? res.progress ?? []);
        }
      } catch (err) {
        if (!isAbortError(err)) {
          console.error('Failed to load grade progress', err);
        }
      }
    };

    fetchProgress();
    return () => controller.abort();
  }, [activeSemester?.id, isAdmin]);

  // Handle single PDF download
  const handleDownloadPDF = async () => {
    if (!reportData) return;
    try {
      setDownloadingPdf(true);
      setError(null);
      await reportService.downloadStudentPDF(
        reportData.student.id,
        reportData.student.name,
        reportData.student.nisn
      );
      setSuccessMessage('File PDF rapor berhasil diunduh!');
      setTimeout(() => setSuccessMessage(null), 3000);
    } catch (err: any) {
      setError(err.message || 'Gagal mengunduh file PDF');
    } finally {
      setDownloadingPdf(false);
    }
  };

  // Handle batch ZIP download
  const handleDownloadZip = async () => {
    const currentRombel = rombels.find((r) => r.id === selectedRombelId);
    const rombelName = currentRombel?.name || 'Kelas';

    try {
      setDownloadingZip(true);
      setError(null);
      await reportService.downloadRombelZip(selectedRombelId, rombelName);
      setSuccessMessage('Arsip ZIP seluruh rapor siswa berhasil diunduh!');
      setTimeout(() => setSuccessMessage(null), 4000);
    } catch (err: any) {
      setError(err.message || 'Gagal mengunduh file ZIP');
    } finally {
      setDownloadingZip(false);
    }
  };

  // Keep document.title clean during print so browser header stays blank
  useEffect(() => {
    let prevTitle = document.title;
    const handleBeforePrint = () => {
      prevTitle = document.title;
      document.title = '';
    };
    const handleAfterPrint = () => {
      document.title = prevTitle || 'Rapor SMK - Penilaian Tengah Semester (Kurikulum Merdeka)';
    };

    window.addEventListener('beforeprint', handleBeforePrint);
    window.addEventListener('afterprint', handleAfterPrint);

    return () => {
      window.removeEventListener('beforeprint', handleBeforePrint);
      window.removeEventListener('afterprint', handleAfterPrint);
    };
  }, []);

  // Direct print via isolated print-ready iframe matching server PDF layout
  const handlePrint = async () => {
    if (!reportData) return;
    let handedOffToIframe = false;
    try {
      setIsPrinting(true);
      setError(null);

      let html = '';
      try {
        html = await reportService.getStudentReportHTML(reportData.student.id);
      } catch (fetchErr) {
        console.warn('Gagal memuat HTML cetak dari server, fallback ke print jendela aktif', fetchErr);
      }

      if (html) {
        const iframe = document.createElement('iframe');
        iframe.setAttribute(
          'style',
          'position:fixed;top:0;left:0;width:0;height:0;border:0;visibility:hidden;z-index:-9999;'
        );
        document.body.appendChild(iframe);

        const iframeDoc = iframe.contentWindow?.document || iframe.contentDocument;
        if (iframeDoc && iframe.contentWindow) {
          handedOffToIframe = true;
          iframeDoc.open();
          iframeDoc.write(html);
          iframeDoc.close();

          const triggerPrint = () => {
            try {
              iframe.contentWindow?.focus();
              iframe.contentWindow?.print();
            } catch (pErr) {
              console.error('Error saat print iframe:', pErr);
              const originalTitle = document.title;
              document.title = '';
              window.print();
              document.title = originalTitle;
            } finally {
              setTimeout(() => {
                if (document.body.contains(iframe)) {
                  document.body.removeChild(iframe);
                }
                setIsPrinting(false);
              }, 1000);
            }
          };

          if (iframeDoc.readyState === 'complete') {
            setTimeout(triggerPrint, 300);
          } else {
            iframe.onload = () => setTimeout(triggerPrint, 300);
          }
          return;
        }
      }

      // Fallback direct window print
      const originalTitle = document.title;
      document.title = '';
      window.print();
      document.title = originalTitle;
    } catch (err: any) {
      setError(err.message || 'Gagal memproses cetak rapor');
    } finally {
      if (!handedOffToIframe) {
        setIsPrinting(false);
      }
    }
  };

  // Filter students for sidebar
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

  // Current rombel progress stats
  const rombelProgress = useMemo(() => {
    const currentItems = progressList.filter(
      (p) => p.rombel_id === selectedRombelId
    );
    if (currentItems.length === 0)
      return { totalMapel: 0, completedMapel: 0, percent: 0 };

    const totalMapel = currentItems.length;
    const completedMapel = currentItems.filter((p) => p.is_complete).length;
    const percent = Math.round((completedMapel / totalMapel) * 100);

    return { totalMapel, completedMapel, percent };
  }, [progressList, selectedRombelId]);

  // Grouped Grades for Kurikulum Merdeka Report Table
  const groupedGrades = useMemo(() => {
    if (!reportData) return [];
    if (reportData.grouped_grades && reportData.grouped_grades.length > 0) {
      return reportData.grouped_grades;
    }
    if (!reportData.grades || reportData.grades.length === 0) return [];

    const groupOrder = ['A', 'B', 'C', 'Muatan Lokal'];
    const titleMap: Record<string, string> = {
      A: 'A. Kelompok Mata Pelajaran Umum',
      B: 'B. Kelompok Mata Pelajaran Kejuruan',
      C: 'C. Kelompok Konsentrasi Keahlian',
      'Muatan Lokal': 'Muatan Lokal',
    };

    const map = new Map<string, typeof reportData.grades>();
    for (const g of reportData.grades) {
      const k = (g.kelompok || 'A').trim();
      const matchedKey =
        groupOrder.find((item) => item.toLowerCase() === k.toLowerCase()) || k;
      if (!map.has(matchedKey)) {
        map.set(matchedKey, []);
      }
      map.get(matchedKey)!.push(g);
    }

    const result: {
      kode_kelompok: string;
      nama_kelompok: string;
      grades: typeof reportData.grades;
    }[] = [];
    const processedKeys = new Set<string>();

    for (const key of groupOrder) {
      if (map.has(key)) {
        result.push({
          kode_kelompok: key,
          nama_kelompok: titleMap[key] || `Kelompok ${key}`,
          grades: map.get(key)!,
        });
        processedKeys.add(key);
      }
    }

    for (const [key, grades] of map.entries()) {
      if (!processedKeys.has(key)) {
        result.push({
          kode_kelompok: key,
          nama_kelompok:
            key === 'Lainnya' ? 'Mata Pelajaran Lainnya' : `Kelompok ${key}`,
          grades,
        });
      }
    }

    return result;
  }, [reportData]);

  return (
    <div className="space-y-6 max-w-full pb-16 print:p-0 print:m-0">
      {/* Print CSS styles */}
      <style>{`
        @page {
          size: A4 portrait;
          margin: 12mm 15mm 15mm 15mm;
          @top-left {
            content: "";
          }
          @top-center {
            content: "";
          }
          @top-right {
            content: "";
          }
          @bottom-left {
            content: "${sanitizeCssString(reportData?.student?.name)} • ${sanitizeCssString(reportData?.kelas)}";
            font-family: 'Times New Roman', Times, serif;
            font-size: 8.5pt;
            color: #555;
          }
          @bottom-center {
            content: "";
          }
          @bottom-right {
            content: "Halaman " counter(page) " dari " counter(pages);
            font-family: 'Times New Roman', Times, serif;
            font-size: 8.5pt;
            color: #555;
          }
        }
        @page :first {
          @top-left {
            content: "";
          }
          @top-center {
            content: "";
          }
          @top-right {
            content: none;
          }
        }
        @media print {
          html, body, #root, #root > div, .h-screen, main, [class*="overflow-"] {
            height: auto !important;
            min-height: 0 !important;
            max-height: none !important;
            overflow: visible !important;
            position: static !important;
            background: white !important;
          }
          html, body {
            color: black !important;
            margin: 0 !important;
            padding: 0 !important;
            font-family: 'Times New Roman', Times, serif !important;
            font-size: 10.5pt !important;
            line-height: 1.38 !important;
          }
          * {
            -webkit-print-color-adjust: exact !important;
            print-color-adjust: exact !important;
          }
          nav, aside, header, .no-print, [role="navigation"] {
            display: none !important;
          }
          main {
            padding: 0 !important;
            margin: 0 !important;
            width: 100% !important;
          }
          .rapor-paper {
            box-shadow: none !important;
            border: none !important;
            padding: 0 !important;
            margin: 0 !important;
            width: 100% !important;
            max-width: 100% !important;
            min-height: auto !important;
            font-family: 'Times New Roman', Times, serif !important;
          }
          table {
            page-break-inside: auto;
            break-inside: auto;
          }
          thead {
            display: table-header-group !important;
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
          tbody tr {
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
          .group-header-row {
            background-color: #f2f4f7 !important;
            -webkit-print-color-adjust: exact !important;
            print-color-adjust: exact !important;
            page-break-inside: avoid !important;
            break-inside: avoid !important;
            page-break-after: avoid !important;
            break-after: avoid !important;
          }
          .section-heading {
            page-break-after: avoid !important;
            break-after: avoid !important;
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
          .keep-together {
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
          .signatures-block {
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
          .signatures-block tr {
            page-break-inside: avoid !important;
            break-inside: avoid !important;
          }
        }
      `}</style>

      {/* Header Banner (Hidden on Print) */}
      <GreetingCard
        className="no-print"
        badge={
          <span className="flex items-center gap-1.5 flex-wrap">
            <span>
              {semMeta.hasSemester
                ? `${semMeta.eventName} • ${semMeta.semesterLabel} TA ${semMeta.tahunAjaran}`
                : 'Kurikulum Merdeka • A4 Standar Resmi'}
            </span>
            {reportData && <span>• Multi-Halaman ({estimatedPages} Halaman)</span>}
          </span>
        }
        title={isFinalReport ? 'Cetak Rapor Akhir Semester (SAS)' : 'Cetak Rapor Tengah Semester (STS)'}
        description="Format resmi rapor SMK: rapi dan proporsional antar halaman tanpa pemaksaan ke satu lembar."
        actions={
          <div className="flex flex-wrap items-center gap-2.5">
            {reportData?.student?.id && (
              <GreetingCardButton
                variant="secondary"
                onClick={() => navigate(`/students/${reportData.student.id}/history`)}
                icon={<History className="w-4 h-4 text-blue-200" />}
              >
                Riwayat Sem. 1-6
              </GreetingCardButton>
            )}

            <GreetingCardButton
              variant="secondary"
              onClick={() => setShowProgressModal(true)}
              icon={<BarChart3 className="w-4 h-4 text-blue-200" />}
            >
              Progres ({rombelProgress.percent}%)
            </GreetingCardButton>

            <GreetingCardButton
              variant="secondary"
              onClick={handleDownloadZip}
              disabled={downloadingZip || students.length === 0}
              icon={downloadingZip ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Archive className="w-4 h-4" />}
            >
              {downloadingZip ? 'Mengemas ZIP...' : 'Download ZIP'}
            </GreetingCardButton>

            <GreetingCardButton
              variant="secondary"
              onClick={handleDownloadPDF}
              disabled={downloadingPdf || !reportData}
              icon={downloadingPdf ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Download className="w-4 h-4" />}
            >
              {downloadingPdf ? 'Merender...' : 'Download PDF'}
            </GreetingCardButton>

            <GreetingCardButton
              variant="primary"
              onClick={handlePrint}
              disabled={!reportData || isPrinting}
              icon={isPrinting ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Printer className="w-4 h-4" />}
            >
              {isPrinting ? 'Menyiapkan...' : 'Cetak Rapor'}
            </GreetingCardButton>
          </div>
        }
      />

      {/* Alerts (Hidden on Print) */}
      {error && (
        <div
          role="alert"
          className="no-print p-4 rounded-2xl bg-m3-error-container text-m3-on-error-container border border-m3-error/20 text-xs flex items-center justify-between animate-fadeIn"
        >
          <div className="flex items-center gap-2.5">
            <AlertCircle className="w-4 h-4 text-m3-error shrink-0" />
            <span>{error}</span>
          </div>
          <button onClick={() => setError(null)} className="font-bold hover:underline cursor-pointer">
            Tutup
          </button>
        </div>
      )}

      {successMessage && (
        <div
          role="status"
          className="no-print p-4 rounded-2xl bg-emerald-50 text-emerald-950 border border-emerald-200 text-xs flex items-center justify-between animate-fadeIn"
        >
          <div className="flex items-center gap-2.5">
            <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0" />
            <span>{successMessage}</span>
          </div>
          <button onClick={() => setSuccessMessage(null)} className="font-bold hover:underline cursor-pointer">
            Tutup
          </button>
        </div>
      )}

      {/* Top Filter Bar (Hidden on Print) */}
      <M3Card variant="filled" className="no-print p-5">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 items-center">
          {/* Searchable Rombel Selector */}
          <div>
            <SearchableRombelSelect
              label="Pilih Rombongan Belajar (Kelas)"
              rombels={availableRombels}
              selectedRombelId={selectedRombelId}
              onSelect={(id) => setSelectedRombelId(id)}
              filterEmpty={true}
            />
          </div>

          {/* Quick Rombel Progress summary */}
          <div className="md:col-span-2 flex items-center justify-between p-3.5 rounded-2xl bg-m3-surface border border-m3-outline-variant/30 text-xs">
            <div className="flex items-center gap-3">
              <div className="w-8 h-8 rounded-xl bg-m3-primary-container flex items-center justify-center text-m3-primary shrink-0">
                <TrendingUp className="w-4 h-4" />
              </div>
              <div>
                <p className="font-bold text-m3-on-surface">
                  Status Pengisian Nilai Kelas: {rombelProgress.completedMapel} dari {rombelProgress.totalMapel} Mapel
                </p>
                <div className="w-48 bg-m3-surface-container-high h-2 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-m3-primary h-full rounded-full transition-all"
                    style={{ width: `${rombelProgress.percent}%` }}
                  ></div>
                </div>
              </div>
            </div>

            <span
              className={`px-3 py-1 rounded-full font-bold text-[11px] ${
                rombelProgress.percent === 100
                  ? 'bg-emerald-100 text-emerald-950 border border-emerald-300'
                  : 'bg-amber-100 text-amber-950 border border-amber-300'
              }`}
            >
              {rombelProgress.percent === 100
                ? 'Lengkap 100%'
                : `${rombelProgress.percent}% Selesai`}
            </span>
          </div>
        </div>
      </M3Card>

      {/* Main Content Layout: Sidebar Siswa + Paper Preview */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left: Student Selector List (Hidden on Print) */}
        <div className="no-print lg:col-span-4 space-y-3">
          <M3Card variant="elevated" className="p-4 space-y-3">
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold text-m3-on-surface uppercase tracking-wider">
                Daftar Peserta Didik ({students.length})
              </span>
            </div>

            <M3TextField
              placeholder="Cari siswa..."
              value={studentSearch}
              onChange={(e) => setStudentSearch(e.target.value)}
              leadingIcon={<Search className="w-3.5 h-3.5" />}
            />

            <div className="max-h-[620px] overflow-y-auto space-y-1.5 pr-1">
              {!filteredStudents || filteredStudents.length === 0 ? (
                <p className="text-xs text-m3-outline text-center py-6">
                  Tidak ada siswa ditemukan.
                </p>
              ) : (
                filteredStudents.map((st, idx) => (
                  <button
                    key={st.id}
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

        {/* Right: Digital A4 Paper Preview */}
        <div className="lg:col-span-8 flex justify-center w-full min-w-0">
          {loadingReport ? (
            <M3Card variant="elevated" className="w-full min-h-[500px] flex flex-col items-center justify-center p-12 text-center">
              <RefreshCw className="w-8 h-8 animate-spin text-m3-primary mb-3" />
              <p className="text-xs font-semibold text-m3-on-surface-variant">
                Menyiapkan pratinjau rapor siswa...
              </p>
            </M3Card>
          ) : !reportData ? (
            <M3Card variant="elevated" className="w-full min-h-[400px] flex flex-col items-center justify-center p-12 text-center">
              <FileText className="w-12 h-12 text-m3-outline mb-3" />
              <p className="text-sm font-bold text-m3-on-surface">
                Pilih Siswa untuk Melihat Rapor
              </p>
              <p className="text-xs text-m3-on-surface-variant mt-1">
                Silakan pilih salah satu siswa dari daftar di samping kiri untuk memuat pratinjau dokumen rapor.
              </p>
            </M3Card>
          ) : (
            <div className="w-full overflow-x-auto pb-4">
              {/* Informational banner when report spans > 1 page */}
              {estimatedPages > 1 && (
                <div className="no-print mb-4 p-3.5 rounded-2xl bg-blue-50/90 border border-blue-200 text-xs text-blue-950 flex items-center justify-between gap-3 animate-fadeIn">
                  <div className="flex items-center gap-2.5">
                    <div className="w-7 h-7 rounded-lg bg-blue-100 flex items-center justify-center text-blue-700 shrink-0 font-bold text-xs">
                      {estimatedPages}p
                    </div>
                    <div>
                      <p className="font-bold">
                        Rapor terformat {estimatedPages} halaman (Multi-Halaman Rapi)
                      </p>
                      <p className="text-[11px] text-blue-900 mt-0.5">
                        Judul kolom tabel otomatis berulang di halaman lanjutan, baris tidak terpotong canggung, dan kolom tanda tangan tetap utuh di halaman akhir.
                      </p>
                    </div>
                  </div>
                </div>
              )}

              <div
                ref={paperRef}
                className="rapor-paper relative min-w-[620px] max-w-[800px] bg-white text-black p-4 sm:p-8 md:p-12 text-sm leading-relaxed rounded-3xl shadow-m3-elevation-2 border border-slate-200 font-serif mx-auto"
              >
                {/* Visual Page Break Marker (Preview only, hidden on print) */}
                {estimatedPages > 1 && (
                  <div
                    className="no-print absolute left-0 right-0 pointer-events-none flex items-center justify-center z-10"
                    style={{ top: '1040px' }}
                    title="Perkiraan batas perpindahan ke Halaman 2 saat dicetak"
                  >
                    <div className="w-full border-t-2 border-dashed border-indigo-400/80"></div>
                    <span className="absolute px-3 py-0.5 bg-indigo-700 text-white text-[10px] font-bold rounded-full shadow-md tracking-wider flex items-center gap-1">
                      <span>Batas Halaman 1 • Berlanjut ke Halaman 2</span>
                    </span>
                  </div>
                )}

                {/* Kop Surat Sekolah */}
                <div className="border-b-4 border-double border-black pb-3 mb-4">
                  <div className="flex items-center justify-between gap-3">
                    {reportData.logo_kiri ? (
                      <div className="w-16 h-16 sm:w-20 sm:h-20 shrink-0 flex items-center justify-center">
                        <img
                          src={reportData.logo_kiri}
                          alt="Logo Sekolah"
                          className="max-h-full max-w-full object-contain"
                        />
                      </div>
                    ) : null}

                    <div className="flex-1 text-center min-w-0">
                      {reportData.kop_baris_1 && (
                        <h3 className="text-xs sm:text-sm font-bold uppercase tracking-wider m-0 leading-tight">
                          {reportData.kop_baris_1}
                        </h3>
                      )}
                      {reportData.kop_baris_2 && (
                        <h3 className="text-xs sm:text-sm font-bold uppercase tracking-wider m-0 leading-tight">
                          {reportData.kop_baris_2}
                        </h3>
                      )}
                      {reportData.kop_baris_3 && (
                        <h4 className="text-[11px] font-bold uppercase tracking-wider m-0 text-slate-800 leading-tight">
                          {reportData.kop_baris_3}
                        </h4>
                      )}
                      <h1 className="text-sm sm:text-base md:text-lg font-bold uppercase m-0.5 tracking-wide text-black leading-tight">
                        {reportData.sekolah_nama}
                      </h1>
                      <p className="text-[11px] sm:text-xs text-slate-800 m-0 leading-tight mt-1">
                        {formatSchoolAddress(reportData)}
                      </p>
                      {formatContactInfo(reportData) && (
                        <p className="text-[10px] sm:text-[11px] text-slate-700 m-0 leading-tight mt-0.5">
                          {formatContactInfo(reportData)}
                        </p>
                      )}
                    </div>

                    {reportData.logo_kanan ? (
                      <div className="w-16 h-16 sm:w-20 sm:h-20 shrink-0 flex items-center justify-center">
                        <img
                          src={reportData.logo_kanan}
                          alt="Logo Pemda"
                          className="max-h-full max-w-full object-contain"
                        />
                      </div>
                    ) : reportData.logo_kiri ? (
                      <div className="w-16 h-16 sm:w-20 sm:h-20 shrink-0 pointer-events-none opacity-0" aria-hidden="true" />
                    ) : null}
                  </div>
                </div>

                {/* Identitas Siswa */}
                <table className="w-full text-xs mb-5 border-collapse break-inside-avoid">
                  <tbody>
                    <tr>
                      <td className="w-[18%] py-0.5 align-top">Nama Peserta Didik</td>
                      <td className="w-[2%] py-0.5 align-top">:</td>
                      <td className="w-[42%] py-0.5 align-top font-bold uppercase">
                        {reportData.student.name}
                      </td>
                      <td className="w-[16%] py-0.5 align-top">Kelas</td>
                      <td className="w-[2%] py-0.5 align-top">:</td>
                      <td className="w-[20%] py-0.5 align-top">
                        {reportData.kelas}
                      </td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">Nomor Induk/NISN</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">
                        {formatNisNisn(reportData.student)}
                      </td>
                      <td className="py-0.5 align-top">Fase</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">
                        {reportData.fase ? reportData.fase.replace(/^Fase\s*/i, '').trim() : 'E'}
                      </td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">Sekolah</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">
                        {reportData.sekolah_nama}
                      </td>
                      <td className="py-0.5 align-top">Semester</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">
                        {reportData.semester}
                      </td>
                    </tr>
                    <tr>
                      <td className="py-0.5 align-top">Alamat</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top leading-snug">
                        {formatSchoolAddress(reportData)}
                      </td>
                      <td className="py-0.5 align-top">Tahun Pelajaran</td>
                      <td className="py-0.5 align-top">:</td>
                      <td className="py-0.5 align-top">
                        {reportData.tahun_ajaran}
                      </td>
                    </tr>
                  </tbody>
                </table>

                {/* A. Nilai Mata Pelajaran */}
                <div className="section-heading font-bold text-xs uppercase mb-1.5 break-after-avoid">
                  A. Capaian Hasil Belajar Mata Pelajaran
                </div>
                <table className="w-full text-xs border border-black border-collapse mb-5">
                  <thead className="bg-slate-100 print:bg-slate-100 break-inside-avoid">
                    <tr className="bg-slate-100">
                      <th className="border border-black p-1.5 w-[5%] text-center">
                        No
                      </th>
                      <th className="border border-black p-1.5 text-left w-[32%]">
                        Mata Pelajaran
                      </th>
                      <th className="border border-black p-1.5 w-[10%] text-center">
                        Nilai Akhir
                      </th>
                      <th className="border border-black p-1.5 text-left w-[53%]">
                        {isFinalReport ? 'Capaian Kompetensi Akhir Semester' : 'Capaian Kompetensi Tengah Semester'}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {groupedGrades.length > 0 ? (
                      groupedGrades.map((group) => (
                        <React.Fragment key={group.kode_kelompok}>
                          <tr className="group-header-row bg-slate-100 font-bold print:bg-slate-100 break-after-avoid break-inside-avoid">
                            <td
                              colSpan={4}
                              className="border border-black px-2.5 py-1 text-[11px] font-bold uppercase tracking-wider text-slate-800"
                            >
                              {group.nama_kelompok}
                            </td>
                          </tr>
                          {group.grades.map((g) => (
                            <tr key={g.subject_id} className="break-inside-avoid">
                              <td className="border border-black p-1.5 text-center">
                                {g.no}
                              </td>
                              <td className="border border-black p-1.5">
                                <p className="font-bold m-0">
                                  {g.subject_nama}
                                </p>
                                {g.guru_nama && (
                                  <p className="text-[10px] text-slate-600 m-0">
                                    Pengampu: {g.guru_nama}
                                  </p>
                                )}
                              </td>
                              <td className="border border-black p-1.5 text-center font-bold">
                                {g.nilai_akhir > 0 ? g.nilai_akhir : '-'}
                              </td>
                              <td className="border border-black p-1.5 text-[11px] text-justify leading-relaxed">
                                {g.deskripsi_capaian}
                              </td>
                            </tr>
                          ))}
                        </React.Fragment>
                      ))
                    ) : (
                      <tr>
                        <td
                          colSpan={4}
                          className="border border-black p-4 text-center text-slate-500 italic"
                        >
                          Belum ada data mata pelajaran atau nilai pada semester ini.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>

                {/* B. Ekstrakurikuler */}
                <div className="keep-together mb-5">
                  <div className="section-heading font-bold text-xs uppercase mb-1.5 break-after-avoid">
                    B. Kegiatan Ekstrakurikuler
                  </div>
                  <table className="w-full text-xs border border-black border-collapse">
                    <thead className="bg-slate-100 print:bg-slate-100 break-inside-avoid">
                      <tr className="bg-slate-100">
                        <th className="border border-black p-1.5 w-[5%] text-center">
                          No
                        </th>
                        <th className="border border-black p-1.5 text-left w-[35%]">
                          Kegiatan Ekstrakurikuler
                        </th>
                        <th className="border border-black p-1.5 w-[15%] text-center">
                          Predikat
                        </th>
                        <th className="border border-black p-1.5 text-left w-[45%]">
                          Keterangan
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {reportData.extracurricular &&
                      reportData.extracurricular.length > 0 ? (
                        reportData.extracurricular.map((ek, i) => (
                          <tr key={ek.id} className="break-inside-avoid">
                            <td className="border border-black p-1.5 text-center">
                              {i + 1}
                            </td>
                            <td className="border border-black p-1.5 font-bold">
                              {ek.nama_ekskul}
                            </td>
                            <td className="border border-black p-1.5 text-center font-bold">
                              {ek.predikat}
                            </td>
                            <td className="border border-black p-1.5">
                              {ek.keterangan || '-'}
                            </td>
                          </tr>
                        ))
                      ) : (
                        <tr className="break-inside-avoid">
                          <td className="border border-black p-1.5 text-center">
                            1
                          </td>
                          <td className="border border-black p-1.5 text-center">
                            -
                          </td>
                          <td className="border border-black p-1.5 text-center">
                            -
                          </td>
                          <td className="border border-black p-1.5 text-center">
                            -
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>

                {/* C & D: Presensi & Catatan */}
                <div className="keep-together mb-6">
                  <table className="w-full border-collapse">
                    <tbody>
                      <tr>
                        {/* Presensi */}
                        <td className="w-[40%] align-top pr-2">
                          <div className="section-heading font-bold text-xs uppercase mb-1.5 break-after-avoid">
                            C. Ketidakhadiran
                          </div>
                          <table className="w-full text-xs border border-black border-collapse">
                            <tbody>
                              <tr>
                                <td className="border border-black p-1.5 w-[65%]">
                                  Sakit
                                </td>
                                <td className="border border-black p-1.5 text-center font-bold w-[35%]">
                                  {reportData.attendance ? reportData.attendance.sakit : 0} hari
                                </td>
                              </tr>
                              <tr>
                                <td className="border border-black p-1.5">Izin</td>
                                <td className="border border-black p-1.5 text-center font-bold">
                                  {reportData.attendance ? reportData.attendance.izin : 0} hari
                                </td>
                              </tr>
                              <tr>
                                <td className="border border-black p-1.5">
                                  Tanpa Keterangan
                                </td>
                                <td className="border border-black p-1.5 text-center font-bold">
                                  {reportData.attendance ? reportData.attendance.tanpa_keterangan : 0} hari
                                </td>
                              </tr>
                            </tbody>
                          </table>
                        </td>

                        {/* Catatan Wali Kelas */}
                        <td className="w-[60%] align-top pl-2">
                          <div className="section-heading font-bold text-xs uppercase mb-1.5 break-after-avoid">
                            D. Catatan Wali Kelas
                          </div>
                          <table className="w-full text-xs border border-black border-collapse">
                            <tbody>
                              <tr>
                                <td className="border border-black p-2.5 text-[11px] italic text-justify align-top h-[90px]">
                                  {reportData.wali_note?.catatan
                                    ? `"${reportData.wali_note.catatan}"`
                                    : '"Tingkatkan kedisiplinan dan semangat belajar dalam mencapai kompetensi yang diharapkan."'}
                                </td>
                              </tr>
                            </tbody>
                          </table>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>

                {/* Kolom Tanda Tangan */}
                <div className="keep-together signatures-block">
                  <table className="w-full text-xs mt-6 border-collapse print:mt-4 break-inside-avoid">
                    <tbody>
                      <tr className="break-inside-avoid">
                        <td className="w-[45%] text-center align-top">
                          <p className="m-0">Orang Tua/Wali</p>
                          <div className="h-[55px]"></div>
                          <p className="m-0 tracking-widest text-slate-500">
                            ................................................
                          </p>
                        </td>
                        <td className="w-[10%]"></td>
                        <td className="w-[45%] text-center align-top">
                          <p className="m-0">
                            {reportData.kota_sekolah}, {reportData.tanggal_cetak}
                          </p>
                          <p className="m-0">Wali Kelas</p>
                          <div className="h-[55px]"></div>
                          <p className="font-bold underline uppercase m-0">
                            {reportData.wali_kelas_nama}
                          </p>
                          <p className="m-0 text-slate-800">
                            NIP. {formatNip(reportData.wali_kelas_nip)}
                          </p>
                        </td>
                      </tr>
                      <tr className="break-inside-avoid">
                        <td colSpan={3} className="text-center align-top pt-5">
                          <div className="inline-block min-w-[240px]">
                            <p className="m-0">Mengetahui,</p>
                            <p className="m-0">Kepala Sekolah</p>
                            <div className="h-[55px]"></div>
                            <p className="font-bold underline uppercase m-0">
                              {reportData.kepsek_nama}
                            </p>
                            <p className="m-0 text-slate-800">
                              NIP. {formatNip(reportData.kepsek_nip)}
                            </p>
                          </div>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Progress Monitoring Dialog */}
      <M3Dialog
        isOpen={showProgressModal}
        onClose={() => setShowProgressModal(false)}
        title="Monitoring Progres Penilaian Mata Pelajaran"
        maxWidth="max-w-2xl"
      >
        <div className="space-y-4">
          <div className="max-h-[60vh] overflow-y-auto space-y-3 pr-1">
            {!progressList || progressList.length === 0 ? (
              <p className="text-center text-m3-outline py-6 text-xs">
                Belum ada data penugasan mapel.
              </p>
            ) : (
              progressList.map((item, idx) => (
                <div
                  key={idx}
                  className="p-3.5 rounded-2xl bg-m3-surface border border-m3-outline-variant/30 flex items-center justify-between"
                >
                  <div>
                    <p className="font-bold text-xs text-m3-on-surface">
                      {item.subject_name} ({item.rombel_name})
                    </p>
                    <p className="text-[11px] text-m3-on-surface-variant">
                      Guru: {item.guru_name}
                    </p>
                  </div>

                  <div className="text-right">
                    <div className="flex items-center gap-2 mb-1 justify-end">
                      <span className="text-xs font-bold text-m3-on-surface">
                        {item.graded_students} / {item.total_students} Siswa
                      </span>
                      <span
                        className={`px-2 py-0.5 rounded-full text-[10px] font-bold ${
                          item.is_complete
                            ? 'bg-emerald-100 text-emerald-950 border border-emerald-300'
                            : 'bg-amber-100 text-amber-950 border border-amber-300'
                        }`}
                      >
                        {item.percentage}%
                      </span>
                    </div>
                    <div className="w-32 bg-m3-surface-container-high h-2 rounded-full overflow-hidden ml-auto">
                      <div
                        className={`h-full rounded-full ${
                          item.is_complete ? 'bg-emerald-600' : 'bg-amber-500'
                        }`}
                        style={{ width: `${item.percentage}%` }}
                      ></div>
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>

          <div className="pt-3 border-t border-m3-outline-variant/30 flex justify-end">
            <M3Button variant="text" onClick={() => setShowProgressModal(false)}>
              Tutup
            </M3Button>
          </div>
        </div>
      </M3Dialog>
    </div>
  );
};
