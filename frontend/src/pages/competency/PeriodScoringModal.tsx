import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  InputNumber,
  Modal,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
  theme as antdTheme,
} from 'antd';
import { CommentOutlined, LeftOutlined, RightOutlined, StarFilled } from '@ant-design/icons';
import type { ColumnsType } from 'antd/es/table';
import { useQuery, useQueryClient } from '@tanstack/react-query';

import { formatPeriodRange } from '../../utils/period';
import { getPeriodResults, getPeriodWithScores, upsertScoresBulk } from '../../api/competency';
import type {
  AssessmentPeriod,
  AssessmentScore,
  ParticipantRole,
  PeriodCompetency,
  PeriodResultCell,
  Requirement,
  VoiceRole,
} from '../../types';
import { CampaignStatusLabel } from '../../types';
import { CommentModal } from './CommentModal';
import { criticalPurple } from '../../theme';
import { useThemeMode } from '../../theme/ThemeContext';
import { useAuth } from '../../auth/useAuth';
import { MarkTag, VoicesBreakdown } from '../../components/Mark';
import { VOICE_LABEL, fmtMark } from '../../utils/mark';

const { Text } = Typography;

// The four МК columns. «Ассессор» (HRA) is the assessor group as one voice:
// the average of the individual assessors' marks, or — when an assessment was
// held offline — the mark HR types in for them.
const COLUMNS: VoiceRole[] = ['HEAD', 'DEPT_HEAD', 'HRA', 'DCR_HEAD'];
const COLUMN_TITLE: Record<VoiceRole, string> = {
  HEAD: 'Рук. отдела',
  DEPT_HEAD: 'Рук. дпт',
  HRA: 'Ассессор',
  DCR_HEAD: 'Рук. ДЧР',
};

interface Props {
  period: AssessmentPeriod | null;
  deptId: string | null;
  /** Kept for the caller; requirements now come with the results. */
  requirements?: Requirement[];
  onClose: () => void;
}

/**
 * HR's view of one campaign on the matrix page: every evaluator's voice per
 * competency, the matrix mark («Итог») the system derived from them, and the
 * cells HR may fill in for an assessment held on paper. A column someone
 * actually scored in the system shows their voice read-only.
 */
export function PeriodScoringModal({ period, deptId, onClose }: Props) {
  const { mode } = useThemeMode();
  const CRITICAL_COLOR = criticalPurple(mode === 'dark');
  const { token } = antdTheme.useToken();
  const { user } = useAuth();
  const qc = useQueryClient();
  const [messageApi, contextHolder] = message.useMessage();

  const [pickedEmployeeId, setPickedEmployeeId] = useState<string | null>(null);
  const [draft, setDraft] = useState<Record<string, number | null>>({});
  const [draftText, setDraftText] = useState<Record<string, string>>({});
  const [commentCell, setCommentCell] = useState<{ competencyId: string; role: VoiceRole } | null>(null);
  const autoOpened = useRef<Record<string, number>>({});
  const [saving, setSaving] = useState(false);

  const pid = period?.id;
  const { data: results, isLoading: loadingResults } = useQuery({
    queryKey: ['period-results', pid],
    queryFn: () => getPeriodResults(pid!),
    enabled: !!pid,
  });
  const { data: pws, isLoading: loadingScores } = useQuery({
    queryKey: ['period', pid],
    queryFn: () => getPeriodWithScores(pid!),
    enabled: !!pid,
  });
  const allScores = useMemo(() => pws?.scores ?? [], [pws]);
  const status = results?.period.status ?? period?.status;
  const readOnly = status === 'published';

  const employees = useMemo(() => results?.rows.map((r) => r.employee) ?? [], [results]);
  const competencies: PeriodCompetency[] = results?.competencies ?? [];

  // Another campaign starts clean.
  const [draftsOf, setDraftsOf] = useState(pid);
  if (pid !== draftsOf) {
    setDraftsOf(pid);
    setPickedEmployeeId(null);
    setDraft({});
    setDraftText({});
  }

  // The first employee until another is picked.
  const selectedEmployee = employees.find((e) => e.id === pickedEmployeeId) ?? employees[0] ?? null;
  const selectedEmployeeId = selectedEmployee?.id ?? null;
  useEffect(() => {
    autoOpened.current = {};
  }, [selectedEmployeeId]);

  const cellsOf = useMemo(() => {
    const m = new Map<string, PeriodResultCell>();
    const row = results?.rows.find((r) => r.employee.id === selectedEmployeeId);
    for (const c of row?.cells ?? []) m.set(c.competency_id, c);
    return m;
  }, [results, selectedEmployeeId]);

  // Marks of the selected employee, by competency and column.
  const marksOf = (compId: string, col: VoiceRole) =>
    allScores.filter(
      (s) =>
        s.employee_id === selectedEmployeeId &&
        s.competency_id === compId &&
        s.score != null &&
        (col === 'HRA' ? s.assessor_role === 'ASSESSOR' : s.assessor_role === col) &&
        s.user_id !== user?.id,
    );
  const myMark = (compId: string, col: VoiceRole): AssessmentScore | undefined =>
    allScores.find(
      (s) =>
        s.employee_id === selectedEmployeeId &&
        s.competency_id === compId &&
        s.assessor_role === col &&
        s.user_id === user?.id,
    );

  const key = (compId: string, col: VoiceRole) => `${compId}:${col}`;
  const valueOf = (compId: string, col: VoiceRole) => {
    const k = key(compId, col);
    return k in draft ? draft[k] : myMark(compId, col)?.score ?? null;
  };
  const textOf = (compId: string, col: VoiceRole) => {
    const k = key(compId, col);
    return k in draftText ? draftText[k] : myMark(compId, col)?.feedback ?? '';
  };

  const pending = new Set([...Object.keys(draft), ...Object.keys(draftText)]);

  const handleSave = async () => {
    if (!selectedEmployeeId || !pid || pending.size === 0) return;
    setSaving(true);
    try {
      await upsertScoresBulk(
        pid,
        [...pending].map((k) => {
          const [competency_id, col] = k.split(':') as [string, VoiceRole];
          return {
            employee_id: selectedEmployeeId,
            competency_id,
            assessor_role: col,
            score: valueOf(competency_id, col),
            feedback: textOf(competency_id, col) || null,
          };
        }),
      );
      setDraft({});
      setDraftText({});
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['period-results', pid] }),
        qc.invalidateQueries({ queryKey: ['period', pid] }),
        qc.invalidateQueries({ queryKey: ['dept-marks'] }),
      ]);
      messageApi.success('Оценки сохранены');
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: { message?: string } } } };
      messageApi.error(`Не сохранено. ${err?.response?.data?.error?.message ?? ''}`);
    } finally {
      setSaving(false);
    }
  };

  const switchEmployee = (id: string) => {
    if (pending.size > 0) {
      Modal.confirm({
        title: 'Есть несохранённые оценки',
        content: 'Перейти к другому сотруднику без сохранения?',
        okText: 'Перейти',
        cancelText: 'Остаться',
        onOk: () => {
          setDraft({});
          setDraftText({});
          setPickedEmployeeId(id);
        },
      });
      return;
    }
    setPickedEmployeeId(id);
  };

  const empIdx = selectedEmployeeId ? employees.findIndex((e) => e.id === selectedEmployeeId) : -1;
  const hasPrevEmp = empIdx > 0;
  const hasNextEmp = empIdx >= 0 && empIdx < employees.length - 1;

  const columns: ColumnsType<PeriodCompetency> = [
    {
      title: 'Компетенция',
      dataIndex: 'name',
      render: (name: string, row) => {
        const cell = cellsOf.get(row.competency_id);
        const isKey = !!cell?.is_key;
        const min = row.min_score ?? cell?.required_min ?? null;
        return (
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            {isKey && (
              <Tooltip title="Ключевая компетенция">
                <StarFilled style={{ color: CRITICAL_COLOR, fontSize: 14, flexShrink: 0 }} />
              </Tooltip>
            )}
            <Text strong style={{ fontSize: 13, color: isKey ? CRITICAL_COLOR : undefined }}>
              {name}
            </Text>
            {min != null && (
              <Text type="secondary" style={{ fontSize: 11 }}>
                min {min}
              </Text>
            )}
          </div>
        );
      },
    },
    ...COLUMNS.map((col) => ({
      title: (
        <Tooltip title={col === 'HRA' ? 'Все ассессоры сотрудника — одним голосом (среднее их оценок)' : VOICE_LABEL[col]}>
          <div style={{ fontSize: 11, textAlign: 'center', lineHeight: 1.3 }}>{COLUMN_TITLE[col]}</div>
        </Tooltip>
      ),
      key: col,
      width: 112,
      align: 'center' as const,
      render: (_: unknown, row: PeriodCompetency) => {
        const others = marksOf(row.competency_id, col);
        const cell = cellsOf.get(row.competency_id);
        // Someone scored this column in the system: show their voice.
        if (others.length > 0) {
          const voice = cell?.voices[col];
          return (
            <Tooltip
              title={
                <div>
                  {others.map((s) => (
                    <div key={s.id} style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
                      <span>{s.assessor_name ?? '—'}</span>
                      <span>{fmtMark(s.score)}</span>
                    </div>
                  ))}
                  {col === 'HRA' && cell && cell.assessors_required > 0 && (
                    <div style={{ marginTop: 4 }}>
                      Оценили {cell.assessors_scored} из {cell.assessors_required} назначенных
                    </div>
                  )}
                </div>
              }
            >
              <Tag style={{ marginInlineEnd: 0, fontVariantNumeric: 'tabular-nums' }}>
                {fmtMark(voice ?? null)}
                {col === 'HRA' && others.length > 1 && (
                  <Text type="secondary" style={{ fontSize: 10 }}> ×{others.length}</Text>
                )}
              </Tag>
            </Tooltip>
          );
        }
        // Otherwise HR may enter the mark for this column.
        const k = key(row.competency_id, col);
        const v = valueOf(row.competency_id, col);
        const hasComment = !!textOf(row.competency_id, col);
        const openComment = () => setCommentCell({ competencyId: row.competency_id, role: col });
        return (
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 2 }}>
            <InputNumber
              value={v}
              onChange={(val) => setDraft((prev) => ({ ...prev, [k]: (val as number | null) ?? null }))}
              onBlur={() => {
                if (v != null && autoOpened.current[k] !== v) {
                  autoOpened.current[k] = v;
                  openComment();
                }
              }}
              controls={false}
              min={0}
              max={10}
              step={0.1}
              size="small"
              style={{ width: 52 }}
              placeholder="—"
              disabled={!selectedEmployeeId || readOnly}
            />
            <Tooltip title={hasComment ? 'Комментарий задан' : 'Добавить комментарий'}>
              <Button
                type="text"
                size="small"
                icon={<CommentOutlined style={{ color: hasComment ? token.colorPrimary : token.colorTextQuaternary }} />}
                onClick={openComment}
                disabled={!selectedEmployeeId || v == null}
              />
            </Tooltip>
          </div>
        );
      },
    })),
    {
      title: (
        <Tooltip title="Матричная оценка: среднее голосов. Пунктир — не все назначенные ассессоры оценили, в матрицу пока не попадает">
          <div style={{ fontSize: 11, textAlign: 'center', fontWeight: 600 }}>Итог</div>
        </Tooltip>
      ),
      key: 'total',
      width: 90,
      align: 'center' as const,
      render: (_: unknown, row: PeriodCompetency) => {
        const cell = cellsOf.get(row.competency_id);
        if (!cell || cell.mark == null) return <Text type="secondary">—</Text>;
        return (
          <MarkTag
            mark={cell.mark}
            requiredMin={row.min_score ?? cell.required_min}
            divergent={cell.divergent}
            provisional={!cell.final}
            tooltip={
              <VoicesBreakdown
                voices={cell.voices}
                mark={cell.mark}
                divergent={cell.divergent}
                extra={
                  !cell.final && (
                    <div style={{ marginTop: 4 }}>
                      Предварительно: оценили {cell.assessors_scored} из {cell.assessors_required} ассессоров
                    </div>
                  )
                }
              />
            }
          />
        );
      },
    },
  ];

  const loading = loadingResults || loadingScores;

  return (
    <>
      {contextHolder}
      <Modal
        title={period?.title}
        open={!!period}
        onCancel={onClose}
        width={960}
        centered
        destroyOnClose
        footer={
          <Space>
            <Button onClick={onClose}>Закрыть</Button>
            <Button
              type="primary"
              loading={saving}
              disabled={!selectedEmployeeId || pending.size === 0 || readOnly}
              onClick={handleSave}
            >
              Сохранить{pending.size > 0 ? ` (${pending.size})` : ''}
            </Button>
          </Space>
        }
      >
        {period && (
          <div style={{ marginBottom: 12 }}>
            <Space wrap>
              <Text type="secondary" style={{ fontSize: 12 }}>
                {formatPeriodRange(period.period_start, period.period_end)}
              </Text>
              {status && <Tag style={{ fontSize: 11 }}>{CampaignStatusLabel[status]}</Tag>}
              {results && (
                <Text type="secondary" style={{ fontSize: 12 }}>
                  В матрице: {results.cells_final} из {results.cells_total} оценок
                </Text>
              )}
            </Space>
          </div>
        )}

        {readOnly && (
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            message="Кампания опубликована — оценки только для просмотра"
          />
        )}

        {loading ? (
          <div style={{ textAlign: 'center', padding: 40 }}>
            <Spin />
          </div>
        ) : (
          <>
            <div style={{ marginBottom: 16 }}>
              <Space align="center">
                <Text>Сотрудник:</Text>
                <Select
                  placeholder="Выберите сотрудника"
                  style={{ width: 360 }}
                  value={selectedEmployeeId}
                  onChange={switchEmployee}
                  showSearch
                  optionFilterProp="label"
                  options={employees.map((e) => ({
                    value: e.id,
                    label: e.grade_name ? `${e.full_name} — ${e.grade_name}` : e.full_name,
                  }))}
                  notFoundContent="В кампании нет сотрудников"
                />
                <Tooltip title="Предыдущий сотрудник">
                  <Button
                    icon={<LeftOutlined />}
                    onClick={() => hasPrevEmp && switchEmployee(employees[empIdx - 1].id)}
                    disabled={!hasPrevEmp}
                  />
                </Tooltip>
                <Tooltip title="Следующий сотрудник">
                  <Button
                    icon={<RightOutlined />}
                    onClick={() => hasNextEmp && switchEmployee(employees[empIdx + 1].id)}
                    disabled={!hasNextEmp}
                  />
                </Tooltip>
              </Space>
            </div>

            {competencies.length === 0 ? (
              <Alert type="info" message="Для этого департамента не настроена матрица компетенций" />
            ) : (
              <>
                <style>{`
                  .scoring-row-divergent > td {
                    background: ${token.colorErrorBg} !important;
                  }
                  .scoring-row-divergent > td:first-child {
                    box-shadow: inset 3px 0 0 ${token.colorError};
                  }
                `}</style>
                <Table
                  dataSource={competencies}
                  rowKey="competency_id"
                  columns={columns}
                  pagination={false}
                  size="small"
                  scroll={{ x: 780 }}
                  rowClassName={(row) => (cellsOf.get(row.competency_id)?.divergent ? 'scoring-row-divergent' : '')}
                />
                <Text type="secondary" style={{ display: 'block', marginTop: 8, fontSize: 12 }}>
                  Поле ввода — оценка, которую вносит HR (например, по итогам очного ассессмента). Серая метка —
                  голос, выставленный в системе самим оценщиком; наведите, чтобы увидеть оценки.
                </Text>
              </>
            )}
          </>
        )}
      </Modal>

      {commentCell && selectedEmployeeId && (
        <CommentModal
          key={`${commentCell.competencyId}:${commentCell.role}`}
          onClose={() => setCommentCell(null)}
          isAdmin
          workerId={selectedEmployeeId}
          competencyId={commentCell.competencyId}
          competencyName={competencies.find((d) => d.competency_id === commentCell.competencyId)?.name ?? ''}
          deptId={selectedEmployee?.department_id ?? deptId}
          gradeId={selectedEmployee?.grade_id ?? null}
          initialRole={commentCell.role as ParticipantRole}
          entries={COLUMNS.filter((col) => marksOf(commentCell.competencyId, col).length === 0).map((col) => ({
            role: col as ParticipantRole,
            score: valueOf(commentCell.competencyId, col),
            feedback: textOf(commentCell.competencyId, col),
            editable: !readOnly,
          }))}
          onSave={(edits) => {
            setDraftText((prev) => {
              const next = { ...prev };
              for (const e of edits) next[key(commentCell.competencyId, e.role as VoiceRole)] = e.feedback;
              return next;
            });
          }}
        />
      )}
    </>
  );
}
