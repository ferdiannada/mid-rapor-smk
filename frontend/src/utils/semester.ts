import { Semester } from '../types';

export interface RombelTierLike {
  tingkat?: number;
  name?: string;
}

export interface SemesterEventMeta {
  hasSemester: boolean;
  isFinal: boolean;
  shortCode: 'STS' | 'SAS' | '-';
  eventName: string;
  eventTitle: string;
  semesterName: string;
  semesterLabel: string;
  tieredMapping: string;
  tieredShort: string;
  rombelSemesterLabel: string | null;
  rombelSemesterNumber: number | null;
  tahunAjaran: string;
  periodShort: string;
  fullLabel: string;
  pillClasses: string;
  dotClasses: string;
  bannerClasses: string;
  badgeClasses: string;
}

export const resolveEffectiveTingkat = (tingkat?: number, rombelName?: string): number | null => {
  if (tingkat && tingkat >= 10 && tingkat <= 12) return tingkat;
  if (rombelName) {
    const upper = rombelName.trim().toUpperCase();
    if (upper.startsWith('XII') || upper.startsWith('12')) return 12;
    if (upper.startsWith('XI') || upper.startsWith('11')) return 11;
    if (upper.startsWith('X') || upper.startsWith('10')) return 10;
  }
  return null;
};

export const getTieredSemesterNumber = (semesterNum: number, tingkat: number): number => {
  const offset = semesterNum === 2 ? 2 : 1;
  return (tingkat - 10) * 2 + offset;
};

export const getTieredSemesterMapping = (semesterNum: number): string => {
  return semesterNum === 2
    ? 'Kelas X: Sem. 2 • XI: Sem. 4 • XII: Sem. 6'
    : 'Kelas X: Sem. 1 • XI: Sem. 3 • XII: Sem. 5';
};

export const getTieredSemesterShort = (semesterNum: number): string => {
  return semesterNum === 2 ? 'Genap (Sem. 2 / 4 / 6)' : 'Ganjil (Sem. 1 / 3 / 5)';
};

export const isFinalSemester = (semester?: Pick<Semester, 'jenis_rapor'> | null): boolean => {
  const kind = (semester?.jenis_rapor || '').trim().toLowerCase();
  return kind === 'final' || kind === 'akhir';
};

export const isFinalReportCode = (code?: string | null): boolean => {
  const kind = (code || '').trim().toLowerCase();
  return kind === 'final' || kind === 'akhir' || kind.includes('akhir') || kind.includes('sas') || kind.includes('pas');
};

export const getSemesterEventMeta = (
  semester?: Semester | null,
  rombel?: RombelTierLike | null
): SemesterEventMeta => {
  if (!semester || !semester.tahun_ajaran) {
    return {
      hasSemester: false,
      isFinal: false,
      shortCode: '-',
      eventName: 'Periode Belum Diaktifkan',
      eventTitle: 'Rapor Semester',
      semesterName: '-',
      semesterLabel: '-',
      tieredMapping: '-',
      tieredShort: '-',
      rombelSemesterLabel: null,
      rombelSemesterNumber: null,
      tahunAjaran: '-',
      periodShort: 'Belum aktif',
      fullLabel: 'Periode Semester Belum Diaktifkan',
      pillClasses: 'bg-amber-500/15 text-amber-900 border-amber-500/35',
      dotClasses: 'bg-amber-500',
      bannerClasses: 'bg-amber-50/90 border-amber-300 text-amber-950',
      badgeClasses: 'bg-amber-200/80 text-amber-950 border-amber-400',
    };
  }

  const isFinal = isFinalSemester(semester);
  const semesterName = semester.semester === 2 ? 'Genap' : 'Ganjil';
  const tieredMapping = getTieredSemesterMapping(semester.semester);
  const tieredShort = getTieredSemesterShort(semester.semester);

  const effectiveTingkat = rombel ? resolveEffectiveTingkat(rombel.tingkat, rombel.name) : null;
  const rombelSemesterNumber =
    effectiveTingkat !== null ? getTieredSemesterNumber(semester.semester, effectiveTingkat) : null;
  const rombelSemesterLabel =
    rombelSemesterNumber !== null ? `Semester ${rombelSemesterNumber} (${semesterName})` : null;

  const semesterLabel = rombelSemesterLabel || tieredShort;
  const shortCode = isFinal ? 'SAS' : 'STS';
  const eventName = isFinal ? 'Akhir Semester (SAS)' : 'Tengah Semester (STS)';
  const eventTitle = isFinal ? 'Rapor Akhir Semester (SAS)' : 'Rapor Tengah Semester (STS)';
  const periodShort = `${semester.tahun_ajaran} ${semesterName}`;
  const fullLabel = rombelSemesterLabel
    ? `${eventTitle} • ${rombelSemesterLabel} TA ${semester.tahun_ajaran}`
    : `${eventTitle} • ${tieredShort} TA ${semester.tahun_ajaran}`;

  if (isFinal) {
    return {
      hasSemester: true,
      isFinal: true,
      shortCode,
      eventName,
      eventTitle,
      semesterName,
      semesterLabel,
      tieredMapping,
      tieredShort,
      rombelSemesterLabel,
      rombelSemesterNumber,
      tahunAjaran: semester.tahun_ajaran,
      periodShort,
      fullLabel,
      pillClasses: 'bg-violet-50 text-violet-950 border-violet-300',
      dotClasses: 'bg-violet-600',
      bannerClasses: 'bg-violet-50/90 border-violet-300 text-violet-950',
      badgeClasses: 'bg-violet-700 text-white border-violet-700',
    };
  }

  return {
    hasSemester: true,
    isFinal: false,
    shortCode,
    eventName,
    eventTitle,
    semesterName,
    semesterLabel,
    tieredMapping,
    tieredShort,
    rombelSemesterLabel,
    rombelSemesterNumber,
    tahunAjaran: semester.tahun_ajaran,
    periodShort,
    fullLabel,
    pillClasses: 'bg-sky-50 text-sky-950 border-sky-300',
    dotClasses: 'bg-sky-600',
    bannerClasses: 'bg-sky-50/90 border-sky-300 text-sky-950',
    badgeClasses: 'bg-sky-700 text-white border-sky-700',
  };
};
