import type { VoiceRole } from '../types';

// Rounds a fractional mark to an integer 0–10 for interpretation-template
// lookup. Half rounds DOWN per product rule: 5.5 → 5, 5.6 → 6.
export function roundMark(x: number): number {
  const floor = Math.floor(x);
  return x - floor > 0.5 ? floor + 1 : floor;
}

const nf = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 });

/** 7.75 → «7,75», 7 → «7». */
export function fmtMark(x: number | null | undefined): string {
  return x == null ? '—' : nf.format(x);
}

/** The voices of a matrix mark, in the order of the МК columns. */
export const VOICE_ORDER: VoiceRole[] = ['HEAD', 'DEPT_HEAD', 'HRA', 'DCR_HEAD'];

export const VOICE_LABEL: Record<VoiceRole, string> = {
  HEAD: 'Рук. отдела',
  DEPT_HEAD: 'Рук. департамента',
  HRA: 'Ассессоры (одним голосом)',
  DCR_HEAD: 'Рук. ДЧР',
};
