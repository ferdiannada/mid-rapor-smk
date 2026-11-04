import React from 'react';
import { Check } from 'lucide-react';
import { LearningObjective } from '../../types';

export interface LocalStudentGrade {
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  grade_id?: string;
  tp_scores: Record<string, number>;
  nilai_akhir: number;
  deskripsi_capaian: string;
}

export interface GradeStudentRowProps {
  index: number;
  student: LocalStudentGrade;
  tps: LearningObjective[];
  onToggleTp: (studentId: string, tpId: string) => void;
  onToggleAllForStudent: (studentId: string) => void;
  onNilaiAkhirChange: (studentId: string, value: string) => void;
  onDescriptionChange: (studentId: string, desc: string) => void;
}

const GradeStudentRowComponent: React.FC<GradeStudentRowProps> = ({
  index,
  student,
  tps,
  onToggleTp,
  onToggleAllForStudent,
  onNilaiAkhirChange,
  onDescriptionChange,
}) => {
  return (
    <tr className="hover:bg-m3-surface-container/30 transition-colors group">
      <td className="py-3.5 px-3 text-center text-m3-outline font-medium">{index + 1}</td>
      <td className="py-3.5 px-4">
        <p className="font-bold text-m3-on-surface truncate">{student.student_name}</p>
        <div className="flex items-center gap-2 mt-0.5">
          <span className="text-[10px] text-m3-outline font-mono">NISN: {student.nisn || '-'}</span>
          {tps.length > 0 && (
            <button
              type="button"
              onClick={() => onToggleAllForStudent(student.student_id)}
              className="text-[10px] text-m3-primary hover:underline font-semibold cursor-pointer"
              title="Centang / batalkan semua TP untuk siswa ini"
            >
              Tandai Semua
            </button>
          )}
        </div>
      </td>

      {/* TP Checkmarks */}
      {tps.map((tp) => {
        const isChecked = (student.tp_scores[tp.id] || 0) >= 1;
        return (
          <td key={tp.id} className="py-2 px-2 text-center border-l border-m3-outline-variant/20">
            <button
              type="button"
              onClick={() => onToggleTp(student.student_id, tp.id)}
              aria-label={`${student.student_name}: ${tp.kode_tp} ${isChecked ? 'Tercapai' : 'Belum Tercapai'}`}
              title={`${tp.kode_tp}: ${isChecked ? 'Sudah Tercapai (Klik untuk batalkan)' : 'Belum Tercapai (Klik untuk centang)'}`}
              className={`inline-flex items-center justify-center gap-1.5 px-2.5 py-1.5 rounded-xl text-xs font-bold transition-all min-h-[40px] min-w-[76px] cursor-pointer border ${
                isChecked
                  ? 'bg-emerald-50 text-emerald-800 border-emerald-300 hover:bg-emerald-100 shadow-xs ring-1 ring-emerald-400/30'
                  : 'bg-m3-surface text-m3-on-surface-variant/70 border-m3-outline-variant/60 hover:bg-m3-surface-container hover:text-m3-on-surface'
              }`}
            >
              {isChecked ? (
                <>
                  <Check className="w-4 h-4 text-emerald-700 stroke-[2.5]" />
                  <span className="text-[11px]">Tercapai</span>
                </>
              ) : (
                <>
                  <span className="w-3.5 h-3.5 rounded border border-m3-outline/40 flex items-center justify-center shrink-0" />
                  <span className="text-[11px] text-m3-on-surface-variant/80">Belum</span>
                </>
              )}
            </button>
          </td>
        );
      })}

      {/* Nilai Akhir (Input Angka 0 - 100) */}
      <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20">
        <div className="flex items-center justify-center gap-1.5">
          <input
            type="number"
            min="0"
            max="100"
            step="1"
            value={student.nilai_akhir > 0 ? student.nilai_akhir : ''}
            onChange={(e) => onNilaiAkhirChange(student.student_id, e.target.value)}
            placeholder="0"
            title="Input Nilai Akhir Rapor (0-100)"
            className="w-16 px-2.5 py-2 text-center font-black text-xs rounded-xl border border-m3-outline bg-m3-surface focus:outline-none focus:border-m3-primary focus:ring-1 focus:ring-m3-primary text-m3-on-surface min-h-[40px]"
          />
          {student.nilai_akhir > 0 && (
            <span
              className={`hidden xl:inline-block px-1.5 py-0.5 rounded text-[10px] font-black ${
                student.nilai_akhir >= 85
                  ? 'bg-emerald-100 text-emerald-950'
                  : student.nilai_akhir >= 75
                  ? 'bg-blue-100 text-blue-950'
                  : 'bg-amber-100 text-amber-950'
              }`}
            >
              {student.nilai_akhir >= 85 ? 'A' : student.nilai_akhir >= 75 ? 'B' : 'C'}
            </span>
          )}
        </div>
      </td>

      {/* Deskripsi Capaian Textarea */}
      <td className="py-2 px-3 border-l border-m3-outline-variant/20">
        <textarea
          rows={2}
          value={student.deskripsi_capaian}
          onChange={(e) => onDescriptionChange(student.student_id, e.target.value)}
          placeholder="Deskripsi capaian kompetensi siswa (isi manual atau gunakan tombol Auto Deskripsi)..."
          className="w-full px-3 py-2 text-xs leading-relaxed rounded-xl border border-m3-outline bg-m3-surface focus:outline-none focus:border-m3-primary focus:ring-1 focus:ring-m3-primary text-m3-on-surface"
        />
      </td>
    </tr>
  );
};

export const GradeStudentRow = React.memo(GradeStudentRowComponent, (prevProps, nextProps) => {
  // Re-render if index changed (e.g. search filter applied)
  if (prevProps.index !== nextProps.index) return false;

  // If student object and tps references are strictly equal, skip re-render
  if (prevProps.student === nextProps.student && prevProps.tps === nextProps.tps) {
    return true;
  }

  // Check scalar attributes of student
  if (
    prevProps.student.student_id !== nextProps.student.student_id ||
    prevProps.student.student_name !== nextProps.student.student_name ||
    prevProps.student.nisn !== nextProps.student.nisn ||
    prevProps.student.nilai_akhir !== nextProps.student.nilai_akhir ||
    prevProps.student.deskripsi_capaian !== nextProps.student.deskripsi_capaian
  ) {
    return false;
  }

  // Check TPs array
  if (prevProps.tps !== nextProps.tps) {
    if (prevProps.tps.length !== nextProps.tps.length) return false;
    for (let i = 0; i < prevProps.tps.length; i++) {
      if (prevProps.tps[i].id !== nextProps.tps[i].id) return false;
    }
  }

  // Check TP scores for this student
  for (const tp of nextProps.tps) {
    const prevScore = prevProps.student.tp_scores[tp.id] || 0;
    const nextScore = nextProps.student.tp_scores[tp.id] || 0;
    if (prevScore !== nextScore) {
      return false;
    }
  }

  return true;
});
