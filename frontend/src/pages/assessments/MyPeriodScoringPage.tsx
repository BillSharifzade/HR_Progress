import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert, Button, Card, Empty, Input, InputNumber, List, Space, Spin, Tabs, Tag, Tooltip,
  Typography, message, theme,
} from 'antd';
import { ArrowLeftOutlined, SaveOutlined, StarFilled, CommentOutlined } from '@ant-design/icons';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router-dom';
import { formatPeriodRange } from '../../utils/period';

import { PageHeader } from '../../components/PageHeader';
import { PageSkeleton } from '../../components/PageSkeleton';
import { getMyWorklist, listMyScoresIn, upsertScoresBulk } from '../../api/competency';
import { CommentModal } from '../competency/CommentModal';
import type { ParticipantRole, WorkEmployee } from '../../types';
import { CampaignStatusLabel, ParticipantRoleLabel } from '../../types';
import { useAuth } from '../../auth/useAuth';
import { criticalPurple } from '../../theme';
import { useThemeMode } from '../../theme/ThemeContext';

const { Text } = Typography;

const ROLE_COLOR: Record<ParticipantRole, string> = {
  HEAD:      'geekblue',
  DEPT_HEAD: 'purple',
  HRA:       'cyan',
  DCR_HEAD:  'orange',
  ASSESSOR:  'green',
};

const ROLE_EMPTY: Record<ParticipantRole, string> = {
  ASSESSOR:  'Вам не назначены сотрудники для оценки',
  HEAD:      'В этой кампании нет сотрудников вашего отдела',
  DEPT_HEAD: 'В этой кампании нет сотрудников вашего департамента',
  DCR_HEAD:  'В кампании нет участников',
  HRA:       'Список пуст',
};

/**
 * «Оценка сотрудников» for one campaign: the evaluator's work queue. Who is
 * listed under each role, and on which competencies, comes from the server
 * (worklist) — the same rules it applies when a mark is saved.
 */
export function MyPeriodScoringPage() {
  const { periodId } = useParams<{ periodId: string }>();
  const navigate = useNavigate();
  const { user } = useAuth();
  const [msg, ctx] = message.useMessage();
  const { token } = theme.useToken();
  const { mode } = useThemeMode();
  const qc = useQueryClient();

  const { data: worklist, isLoading: loadingWorklist, error: worklistError } = useQuery({
    queryKey: ['worklist', periodId],
    queryFn: () => getMyWorklist(periodId!),
    enabled: !!periodId,
    retry: false,
  });
  const period = worklist?.period ?? null;
  const readOnly = worklist ? !worklist.accepts_marks : false;

  const { data: myScores = [], isLoading: loadingScores, refetch: refetchScores } = useQuery({
    queryKey: ['my-scores', periodId],
    queryFn: () => listMyScoresIn(periodId!),
    enabled: !!periodId,
  });

  const myRoles = useMemo(() => worklist?.roles ?? [], [worklist]);
  const [activeRole, setActiveRole] = useState<ParticipantRole | null>(null);
  useEffect(() => {
    if (!activeRole && myRoles.length > 0) setActiveRole(myRoles[0]);
  }, [myRoles, activeRole]);

  // Whom this role evaluates — decided by the server. Nobody scores themselves.
  const visibleWorkers = useMemo<WorkEmployee[]>(
    () => (activeRole ? worklist?.by_role[activeRole] ?? [] : []),
    [activeRole, worklist],
  );

  const [search, setSearch] = useState('');
  const filteredWorkers = useMemo(
    () => visibleWorkers.filter(e => e.full_name.toLowerCase().includes(search.toLowerCase())),
    [visibleWorkers, search],
  );

  const [selectedWorkerId, setSelectedWorkerId] = useState<string | null>(null);
  useEffect(() => {
    if (filteredWorkers.length > 0 && !filteredWorkers.find(w => w.id === selectedWorkerId)) {
      setSelectedWorkerId(filteredWorkers[0].id);
    }
    if (filteredWorkers.length === 0) setSelectedWorkerId(null);
  }, [filteredWorkers, selectedWorkerId]);

  const selectedWorker = filteredWorkers.find(w => w.id === selectedWorkerId) ?? null;

  // The campaign's criteria (or, for a campaign without criteria, its
  // department's matrix competencies), in campaign order.
  const competencyRows = useMemo(
    () => (worklist?.competencies ?? []).map(c => ({
      competency_id: c.competency_id,
      competency_name: c.name,
      kind: c.kind,
      min_score: c.min_score ?? null,
    })),
    [worklist],
  );

  // Matrix requirement per department × grade × competency: a campaign may
  // span several departments.
  const reqLookup = useMemo(() => {
    const m = new Map<string, { required_min: number | null; is_key: boolean }>();
    for (const r of worklist?.requirements ?? []) {
      m.set(`${r.department_id}:${r.grade_level}:${r.competency_id}`, { required_min: r.required_min, is_key: r.is_key });
    }
    return m;
  }, [worklist]);

  // Pending edits: { `${worker_id}:${competency_id}:${role}`: value }
  const [draft, setDraft] = useState<Record<string, number | null>>({});
  // Final interpretation text edits (FR-AS7.2.2), keyed like scores.
  const [draftText, setDraftText] = useState<Record<string, string>>({});

  const scoreKey = (wid: string, cid: string, role: ParticipantRole) => `${wid}:${cid}:${role}`;

  // Competency whose comment modal is open (role = activeRole), and auto-open
  // tracking so the modal pops once per committed mark value.
  const [commentComp, setCommentComp] = useState<string | null>(null);
  const autoOpened = useRef<Record<string, number>>({});

  const currentText = (cid: string): string => {
    if (!selectedWorker || !activeRole) return '';
    const k = scoreKey(selectedWorker.id, cid, activeRole);
    if (k in draftText) return draftText[k];
    const existing = myScores.find(s =>
      s.employee_id === selectedWorker.id && s.competency_id === cid && s.assessor_role === activeRole,
    );
    return existing?.feedback ?? '';
  };

  const currentScore = (cid: string): number | null => {
    if (!selectedWorker || !activeRole) return null;
    const k = scoreKey(selectedWorker.id, cid, activeRole);
    if (k in draft) return draft[k];
    const existing = myScores.find(s =>
      s.employee_id === selectedWorker.id &&
      s.competency_id === cid &&
      s.assessor_role === activeRole,
    );
    return existing?.score ?? null;
  };

  const dirtyKeys = Object.keys(draft);
  const pendingCount = new Set([...dirtyKeys, ...Object.keys(draftText)]).size;
  const [saving, setSaving] = useState(false);

  const existingScore = (wid: string, cid: string, role: string) =>
    myScores.find(s => s.employee_id === wid && s.competency_id === cid && s.assessor_role === role);

  const handleSave = async () => {
    if (!periodId) return;
    // Union of keys that changed score or comment text.
    const keys = [...new Set<string>([...dirtyKeys, ...Object.keys(draftText)])];
    if (keys.length === 0) return;
    setSaving(true);
    // One request, all or nothing: the server checks every mark before it
    // writes any. A cell whose mark changed keeps its saved comment, and one
    // whose comment changed keeps its saved mark.
    const payload = keys.map(k => {
      const [wid, cid, role] = k.split(':');
      const prev = existingScore(wid, cid, role);
      return {
        employee_id: wid,
        competency_id: cid,
        assessor_role: role,
        score: k in draft ? draft[k] : prev?.score ?? null,
        feedback: k in draftText ? draftText[k] : prev?.feedback ?? null,
      };
    });
    try {
      await upsertScoresBulk(periodId, payload);
      setDraft({});
      setDraftText({});
      await refetchScores();
      qc.invalidateQueries({ queryKey: ['assessment-todo'] });
      msg.success(`Сохранено: ${keys.length}`);
    } catch (e: any) {
      msg.error(`Не сохранено. ${e?.response?.data?.error?.message ?? 'Неизвестная ошибка'}`);
    } finally {
      setSaving(false);
    }
  };

  // Progress of the active role: cells with a saved mark.
  const progress = useMemo(() => {
    if (!activeRole) return { done: 0, total: 0 };
    const total = visibleWorkers.length * competencyRows.length;
    let done = 0;
    for (const w of visibleWorkers) {
      for (const c of competencyRows) {
        if (existingScore(w.id, c.competency_id, activeRole)?.score != null) done++;
      }
    }
    return { done, total };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeRole, visibleWorkers, competencyRows, myScores]);

  const workerIdx = selectedWorker
    ? filteredWorkers.findIndex(w => w.id === selectedWorker.id)
    : -1;
  const hasPrevWorker = workerIdx > 0;
  const hasNextWorker = workerIdx >= 0 && workerIdx < filteredWorkers.length - 1;

  const goPrevWorker = () => {
    if (hasPrevWorker) setSelectedWorkerId(filteredWorkers[workerIdx - 1].id);
  };
  const goNextWorker = () => {
    if (hasNextWorker) setSelectedWorkerId(filteredWorkers[workerIdx + 1].id);
  };

  if (loadingWorklist) return <PageSkeleton type="profile" />;
  if (!period || worklistError) {
    return (
      <Card>
        <Empty description="Кампания не найдена или вы не участвуете в её оценке" />
        <div style={{ textAlign: 'center', marginTop: 16 }}>
          <Button onClick={() => navigate('/assessments')}>Назад к списку</Button>
        </div>
      </Card>
    );
  }

  const dataReady = !loadingScores;

  return (
    <>
      {ctx}
      <PageHeader
        title={period.title}
        subtitle={
          <Space size={6} wrap>
            <Text type="secondary" style={{ fontSize: 12 }}>
              {formatPeriodRange(period.period_start, period.period_end)}
            </Text>
            <Tag color={readOnly ? 'default' : 'green'}>{CampaignStatusLabel[period.status]}</Tag>
          </Space>
        }
        extra={
          <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/assessments')}>
            К списку периодов
          </Button>
        }
      />

      {myRoles.length === 0 && (
        <Alert type="warning" message="У вас нет ролей в этой кампании" />
      )}
      {readOnly && (
        <Alert
          type="info" showIcon style={{ marginBottom: 16 }}
          message="Кампания закрыта для оценок"
          description="Результаты подтверждены или опубликованы — оценки можно только просматривать."
        />
      )}

      {myRoles.length > 0 && (
        <Tabs
          activeKey={activeRole ?? undefined}
          onChange={(k) => { setActiveRole(k as ParticipantRole); setDraft({}); }}
          items={myRoles.map(role => ({
            key: role,
            label: (
              <Space size={4}>
                <Tag color={ROLE_COLOR[role]}>{ParticipantRoleLabel[role]}</Tag>
                <Text type="secondary" style={{ fontSize: 12 }}>
                  {(worklist?.by_role[role] ?? []).length}
                </Text>
              </Space>
            ),
            children: dataReady ? (
              <div style={{ display: 'flex', gap: 16, alignItems: 'flex-start' }}>
                {/* Worker list */}
                <Card
                  size="small"
                  style={{ width: 320, flexShrink: 0 }}
                  styles={{ body: { padding: 0 } }}
                  title={
                    <Input.Search
                      placeholder="Поиск сотрудника"
                      value={search}
                      onChange={(e) => setSearch(e.target.value)}
                      allowClear
                      size="small"
                    />
                  }
                >
                  {filteredWorkers.length === 0 ? (
                    <Empty
                      style={{ margin: 24 }}
                      description={search ? 'Никого не найдено' : ROLE_EMPTY[role]}
                    />
                  ) : (
                    <List
                      size="small"
                      dataSource={filteredWorkers}
                      style={{ maxHeight: '60vh', overflowY: 'auto' }}
                      renderItem={(w) => {
                        const sel = w.id === selectedWorkerId;
                        return (
                          <List.Item
                            onClick={() => setSelectedWorkerId(w.id)}
                            style={{
                              cursor: 'pointer',
                              padding: '8px 12px',
                              background: sel ? token.controlItemBgActive : 'transparent',
                              borderInlineStart: `3px solid ${sel ? token.colorPrimary : 'transparent'}`,
                            }}
                          >
                            <div style={{ width: '100%' }}>
                              <div style={{ fontWeight: sel ? 600 : 400, fontSize: 13 }}>{w.full_name}</div>
                              <Text type="secondary" style={{ fontSize: 11 }}>
                                {[w.grade_name, w.department_name].filter(Boolean).join(' · ')}
                              </Text>
                            </div>
                          </List.Item>
                        );
                      }}
                    />
                  )}
                </Card>

                {/* Score grid for selected worker */}
                {/* minWidth 0 lets the card shrink inside the flex row; the
                    toolbar wraps instead of pushing the buttons out of it. */}
                <Card size="small" style={{ flex: 1, minWidth: 0 }}>
                  {selectedWorker && (
                    <div
                      style={{
                        display: 'flex', flexWrap: 'wrap', alignItems: 'center',
                        justifyContent: 'space-between', gap: 8, marginBottom: 12,
                      }}
                    >
                      <Space size={8} style={{ minWidth: 0 }}>
                        <Text strong ellipsis style={{ maxWidth: 380 }}>{selectedWorker.full_name}</Text>
                        {selectedWorker.grade_name && (
                          <Tag style={{ marginInlineEnd: 0 }}>{selectedWorker.grade_name}</Tag>
                        )}
                      </Space>
                      <Space size={8} wrap>
                        <Text type="secondary" style={{ fontSize: 12 }}>
                          Оценено {progress.done} из {progress.total}
                        </Text>
                        <Button
                          type="primary"
                          size="small"
                          icon={<SaveOutlined />}
                          loading={saving}
                          disabled={pendingCount === 0 || readOnly}
                          onClick={handleSave}
                        >
                          Сохранить ({pendingCount})
                        </Button>
                        <Button size="small" onClick={goPrevWorker} disabled={!hasPrevWorker}>
                          ← Предыдущий
                        </Button>
                        <Button size="small" onClick={goNextWorker} disabled={!hasNextWorker}>
                          Следующий →
                        </Button>
                      </Space>
                    </div>
                  )}
                  {!selectedWorker ? (
                    <Empty description="Нет выбранного сотрудника" />
                  ) : competencyRows.length === 0 ? (
                    <Empty description="В кампании не заданы критерии оценки" />
                  ) : (
                    <div style={{ maxHeight: '60vh', overflowY: 'auto' }}>
                      <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                        <thead>
                          <tr style={{ borderBottom: `1px solid ${token.colorBorder}`, fontSize: 12 }}>
                            <th style={{ textAlign: 'left', padding: '8px 4px' }}>Компетенция</th>
                            <th style={{ width: 100, textAlign: 'center', padding: '8px 4px' }}>Мин.</th>
                            <th style={{ width: 140, textAlign: 'center', padding: '8px 4px' }}>Моя оценка</th>
                          </tr>
                        </thead>
                        <tbody>
                          {competencyRows.map((c) => {
                            const req = reqLookup.get(
                              `${selectedWorker.department_id}:${selectedWorker.grade_level ?? 0}:${c.competency_id}`,
                            );
                            // The campaign's own minimum wins over the matrix's.
                            const minShown = c.min_score ?? req?.required_min ?? null;
                            const sc = currentScore(c.competency_id);
                            const wid = selectedWorker.id;
                            const hasComment = !!currentText(c.competency_id);
                            const key = activeRole ? scoreKey(wid, c.competency_id, activeRole) : '';
                            const openComment = () => setCommentComp(c.competency_id);
                            return (
                              <tr key={c.competency_id} style={{ borderBottom: `1px solid ${token.colorBorderSecondary}` }}>
                                <td style={{ padding: '8px 4px' }}>
                                  <Space size={4}>
                                    <Tag color={c.kind === 'LK' ? 'blue' : c.kind === 'UK' ? 'purple' : 'gold'} style={{ fontSize: 10 }}>
                                      {c.kind}
                                    </Tag>
                                    <Text>{c.competency_name}</Text>
                                    {req?.is_key && (
                                      <Tooltip title="Ключевая компетенция">
                                        <StarFilled style={{ color: criticalPurple(mode === 'dark'), fontSize: 12 }} />
                                      </Tooltip>
                                    )}
                                  </Space>
                                </td>
                                <td style={{ textAlign: 'center', padding: '8px 4px' }}>
                                  {minShown != null ? (
                                    <Text>{minShown}</Text>
                                  ) : (
                                    <Text type="secondary">—</Text>
                                  )}
                                </td>
                                <td style={{ textAlign: 'center', padding: '8px 4px' }}>
                                  <Space size={2}>
                                    <InputNumber
                                      min={0}
                                      max={10}
                                      step={0.1}
                                      precision={1}
                                      controls={false}
                                      disabled={readOnly}
                                      value={sc ?? undefined}
                                      placeholder="0–10"
                                      style={{ width: 64 }}
                                      onChange={(v) => {
                                        if (!selectedWorker || !activeRole) return;
                                        setDraft(d => ({
                                          ...d,
                                          [scoreKey(selectedWorker.id, c.competency_id, activeRole)]: v ?? null,
                                        }));
                                      }}
                                      onBlur={() => {
                                        if (sc != null && key && autoOpened.current[key] !== sc) {
                                          autoOpened.current[key] = sc;
                                          openComment();
                                        }
                                      }}
                                    />
                                    <Tooltip title={hasComment ? 'Комментарий задан' : 'Добавить комментарий'}>
                                      <Button
                                        type="text" size="small"
                                        icon={<CommentOutlined style={{ color: hasComment ? token.colorPrimary : token.colorTextQuaternary }} />}
                                        onClick={openComment}
                                        disabled={sc == null}
                                      />
                                    </Tooltip>
                                  </Space>
                                </td>
                              </tr>
                            );
                          })}
                        </tbody>
                      </table>
                    </div>
                  )}
                </Card>
              </div>
            ) : (
              <div style={{ textAlign: 'center', padding: 40 }}><Spin /></div>
            ),
          }))}
        />
      )}

      {commentComp && selectedWorker && activeRole && (
        <CommentModal
          open={!!commentComp}
          onClose={() => setCommentComp(null)}
          isAdmin={user?.roles.includes('HR_ADMIN') ?? false}
          workerId={selectedWorker.id}
          competencyId={commentComp}
          competencyName={competencyRows.find(c => c.competency_id === commentComp)?.competency_name ?? ''}
          deptId={selectedWorker.department_id ?? null}
          gradeId={selectedWorker.grade_id ?? null}
          initialRole={activeRole}
          entries={[{
            role: activeRole,
            score: currentScore(commentComp),
            feedback: currentText(commentComp),
            editable: !readOnly,
          }]}
          onSave={(edits) => {
            setDraftText(d => {
              const next = { ...d };
              for (const e of edits) next[scoreKey(selectedWorker.id, commentComp, e.role)] = e.feedback;
              return next;
            });
          }}
        />
      )}
    </>
  );
}
