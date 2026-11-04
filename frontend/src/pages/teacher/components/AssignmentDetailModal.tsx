import React from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { Modal } from '../../../components/Modal';
import { TeachingAssignment } from '../../../types';
import { TeacherAssignmentGroup } from './AssignmentsTab';

interface AssignmentDetailModalProps {
  isOpen: boolean;
  group: TeacherAssignmentGroup | null;
  onClose: () => void;
  onAddClassForTeacher: (guruId: string) => void;
  onDeleteAssignment: (assignment: TeachingAssignment) => void;
}

export const AssignmentDetailModal: React.FC<AssignmentDetailModalProps> = ({
  isOpen,
  group,
  onClose,
  onAddClassForTeacher,
  onDeleteAssignment,
}) => {
  if (!group) return null;

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title="Detail Penugasan Mengajar"
      maxWidth="max-w-3xl"
    >
      <div className="space-y-4">
        {/* Profil Guru & Rangkuman */}
        <div className="p-4 rounded-2xl bg-slate-50 border border-slate-200/80 flex flex-col sm:flex-row items-start sm:items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-2xl bg-m3-primary text-white flex items-center justify-center font-black text-sm shrink-0 shadow-xs">
              {group.guru?.name ? group.guru.name.substring(0, 2).toUpperCase() : 'G'}
            </div>
            <div>
              <h3 className="font-bold text-slate-900 text-sm sm:text-base leading-tight">
                {group.guru?.name}
              </h3>
              <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500 mt-1">
                <span className="font-mono">{(group.guru as { nip_nik?: string })?.nip_nik || 'Tanpa NIP'}</span>
                <span>•</span>
                <span>{group.guru?.email}</span>
              </div>
            </div>
          </div>

          <div className="flex items-center gap-3 w-full sm:w-auto justify-between sm:justify-end">
            <button
              type="button"
              onClick={() => onAddClassForTeacher(group.guru_id)}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-m3-primary hover:bg-blue-700 text-white text-xs font-bold transition-colors cursor-pointer shadow-2xs min-h-[38px]"
            >
              <Plus className="w-3.5 h-3.5" />
              <span>Tambah Kelas</span>
            </button>
          </div>
        </div>

        {/* Sub-table Rincian Mapel & Kelas */}
        <div className="border border-slate-200 rounded-xl overflow-hidden shadow-2xs">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse min-w-[560px]">
              <thead>
                <tr className="bg-slate-100/80 border-b border-slate-200 text-[11px] font-bold uppercase tracking-wider text-slate-600">
                  <th scope="col" className="py-2.5 px-3.5">Mata Pelajaran</th>
                  <th scope="col" className="py-2.5 px-3.5">Kelas / Rombel</th>
                  <th scope="col" className="py-2.5 px-3.5">Sumber Data</th>
                  <th scope="col" className="py-2.5 px-3.5 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 text-xs">
                {group.assignments.map((assign) => (
                  <tr key={assign.id} className="hover:bg-slate-50/80 transition-colors">
                    <td className="py-3 px-3.5">
                      <p className="font-bold text-slate-900">{assign.subject?.nama || 'Mata Pelajaran'}</p>
                      <span className="inline-block mt-0.5 px-1.5 py-0.5 rounded text-[10px] font-bold bg-slate-100 text-slate-600">
                        {assign.subject?.kelompok ? `Kelompok ${assign.subject.kelompok}` : 'Umum'}
                      </span>
                    </td>
                    <td className="py-3 px-3.5">
                      <div className="flex items-center gap-2">
                        <span className="w-6 h-6 rounded-md bg-blue-50 text-m3-primary flex items-center justify-center font-bold text-[11px] border border-blue-100">
                          {assign.rombel?.tingkat || '-'}
                        </span>
                        <span className="font-bold text-slate-800">{assign.rombel?.name || '-'}</span>
                      </div>
                    </td>
                    <td className="py-3 px-3.5">
                      {assign.is_manual_override ? (
                        <span className="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-bold bg-amber-50 text-amber-800 border border-amber-200">
                          Manual
                        </span>
                      ) : (
                        <span className="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                          Dapodik
                        </span>
                      )}
                    </td>
                    <td className="py-3 px-3.5 text-right">
                      <button
                        type="button"
                        onClick={() => onDeleteAssignment(assign)}
                        className="p-1.5 rounded-lg text-slate-400 hover:text-rose-600 hover:bg-rose-50 transition-colors cursor-pointer inline-flex items-center justify-center min-h-[32px] min-w-[32px]"
                        title="Hapus penugasan di kelas ini"
                        aria-label={`Hapus penugasan ${assign.subject?.nama} di kelas ${assign.rombel?.name}`}
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {/* Footer */}
        <div className="pt-2 border-t border-slate-100 flex items-center justify-between">
          <span className="text-xs text-slate-500 font-medium">
            Total {group.assignments.length} kelas/rombel diampu
          </span>
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2 rounded-xl text-xs font-bold text-slate-600 hover:bg-slate-100 transition-colors cursor-pointer min-h-[38px]"
          >
            Tutup
          </button>
        </div>
      </div>
    </Modal>
  );
};
