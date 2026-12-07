import { Space, Tag, Tooltip, Typography } from 'antd';
import { WarningFilled } from '@ant-design/icons';

import type { VoiceRole } from '../types';

const { Text } = Typography;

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

/** Tooltip body: how the matrix mark was made. */
export function VoicesBreakdown({
  voices,
  mark,
  divergent,
  extra,
}: {
  voices: Partial<Record<VoiceRole, number>>;
  mark?: number | null;
  divergent?: boolean;
  extra?: React.ReactNode;
}) {
  const present = VOICE_ORDER.filter((v) => voices[v] != null);
  return (
    <div style={{ minWidth: 200 }}>
      {present.map((v) => (
        <div key={v} style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
          <span>{VOICE_LABEL[v]}</span>
          <span style={{ fontVariantNumeric: 'tabular-nums' }}>{fmtMark(voices[v])}</span>
        </div>
      ))}
      {mark != null && present.length > 0 && (
        <div style={{ borderTop: '1px solid rgba(255,255,255,0.25)', marginTop: 4, paddingTop: 4 }}>
          Итог = среднее {present.length} {present.length === 1 ? 'голоса' : 'голосов'}: <b>{fmtMark(mark)}</b>
        </div>
      )}
      {divergent && <div style={{ marginTop: 4 }}>Голоса расходятся более чем на 4 балла</div>}
      {extra}
    </div>
  );
}

/**
 * A matrix mark set against the required minimum: green when it meets the
 * requirement, red when below (a development zone), neutral when the matrix
 * sets no minimum for this grade.
 */
export function MarkTag({
  mark,
  requiredMin,
  divergent,
  tooltip,
  provisional,
}: {
  mark: number | null | undefined;
  requiredMin?: number | null;
  divergent?: boolean;
  tooltip?: React.ReactNode;
  /** Not every required assessor has scored yet. */
  provisional?: boolean;
}) {
  if (mark == null) return <Text type="secondary">—</Text>;
  const color = provisional
    ? 'default'
    : requiredMin == null
      ? 'blue'
      : mark >= requiredMin
        ? 'green'
        : 'red';
  const tag = (
    <Space size={2}>
      <Tag
        color={color}
        style={{
          marginInlineEnd: 0,
          fontVariantNumeric: 'tabular-nums',
          borderStyle: provisional ? 'dashed' : undefined,
        }}
      >
        {fmtMark(mark)}
      </Tag>
      {divergent && <WarningFilled style={{ color: '#d48806', fontSize: 12 }} aria-label="Расхождение оценок" />}
    </Space>
  );
  return tooltip ? <Tooltip title={tooltip}>{tag}</Tooltip> : tag;
}
