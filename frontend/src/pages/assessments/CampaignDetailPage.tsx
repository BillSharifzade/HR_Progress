import { useMemo, useState } from 'react';
import {
  Alert, Button, Card, Col, InputNumber, Popconfirm, Row, Select, Space,
  Table, Tabs, Tag, Typography, message,
} from 'antd';
import { ArrowLeftOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router-dom';
import { formatPeriodRange } from '../../utils/period';
import { serverMessage } from '../../api/client';

import { PageHeader } from '../../components/PageHeader';
import { PageSkeleton } from '../../components/PageSkeleton';
import {
  getPeriodWithScores, setCriteria, listCompetencies, listAssessees, addAssessees, removeAssessee,
  listAssesseeAssessors, setAssesseeAssessors, listUsersWithRole, transitionPeriod,
  listAllDepartments,
} from '../../api/competency';
import { listWorkers, listSections } from '../../api/workers';
import type { Assessee, CampaignStatus, Criterion } from '../../types';
import { CampaignStatusColor, CampaignStatusLabel } from '../../types';
import { CampaignResultsTab } from './CampaignResultsTab';

const { Text } = Typography;

const TRANSITIONS: Record<CampaignStatus, { to: CampaignStatus; label: string; danger?: boolean }[]> = {
  draft:        [{ to: 'assigned', label: 'Назначить участников' }],
  assigned:     [{ to: 'in_progress', label: 'Запустить оценку' }, { to: 'draft', label: 'Вернуть в черновик' }],
  in_progress:  [{ to: 'admin_review', label: 'Отправить на проверку' }],
  admin_review: [{ to: 'confirmed', label: 'Подтвердить результаты' }, { to: 'in_progress', label: 'Вернуть на пересмотр', danger: true }],
  confirmed:    [{ to: 'published', label: 'Опубликовать' }, { to: 'admin_review', label: 'Вернуть на проверку', danger: true }],
  published:    [],
};

export function CampaignDetailPage() {
  const { periodId } = useParams<{ periodId: string }>();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [msg, ctx] = message.useMessage();

  const pid = periodId!;
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['period', pid] });
    qc.invalidateQueries({ queryKey: ['admin-periods'] });
    qc.invalidateQueries({ queryKey: ['period-results', pid] });
    // Which campaigns learning groups can be formed from depends on the status.
    qc.invalidateQueries({ queryKey: ['group-campaigns'] });
    qc.invalidateQueries({ queryKey: ['group-set'] });
  };

  const { data: pw, isLoading } = useQuery({ queryKey: ['period', pid], queryFn: () => getPeriodWithScores(pid) });
  const { data: competencies = [] } = useQuery({ queryKey: ['competencies'], queryFn: listCompetencies });

  const transition = useMutation({
    mutationFn: (to: CampaignStatus) => transitionPeriod(pid, to),
    onSuccess: () => { msg.success('Статус обновлён'); invalidate(); },
    onError: (e) => msg.error(serverMessage(e, 'Ошибка перехода')),
  });

  if (isLoading || !pw) return <PageSkeleton type="profile" />;
  const period = pw.period;
  const status = period.status;

  return (
    <>
      {ctx}
      <PageHeader
        title={period.title}
        subtitle={
          <Space wrap>
            <Tag color={CampaignStatusColor[status]}>{CampaignStatusLabel[status]}</Tag>
            <Text type="secondary">
              {formatPeriodRange(period.period_start, period.period_end)}
            </Text>
          </Space>
        }
        extra={
          <Space>
            {TRANSITIONS[status].map(t => (
              <Popconfirm
                key={t.to}
                title={`${t.label}?`}
                onConfirm={() => transition.mutate(t.to)}
                okText="Да"
                cancelText="Отмена"
              >
                <Button type={t.danger ? 'default' : 'primary'} danger={t.danger} loading={transition.isPending}>
                  {t.label}
                </Button>
              </Popconfirm>
            ))}
            {(status === 'confirmed' || status === 'published') && (
              <Button onClick={() => navigate('/learning-groups')}>Группы обучения</Button>
            )}
            <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/admin/assessments')}>К списку</Button>
          </Space>
        }
      />

      <Tabs
        defaultActiveKey={status === 'draft' || status === 'assigned' ? 'criteria' : 'results'}
        items={[
          { key: 'results', label: 'Результаты', children: <CampaignResultsTab pid={pid} /> },
          { key: 'criteria', label: 'Критерии', children: <CriteriaTab pid={pid} criteria={pw.criteria ?? []} competencies={competencies} onChange={invalidate} /> },
          { key: 'assessees', label: 'Участники', children: <AssesseesTab pid={pid} /> },
          { key: 'assessors', label: 'Асессоры', children: <AssessorsTab pid={pid} /> },
        ]}
      />
    </>
  );
}

// ── Criteria tab (FR-AS3) ────────────────────────────────────────────────────
function CriteriaTab({ pid, criteria, competencies, onChange }: {
  pid: string; criteria: Criterion[]; competencies: { id: string; name: string; kind: string }[]; onChange: () => void;
}) {
  const [msg, ctx] = message.useMessage();
  const [rows, setRows] = useState(() => criteria.map(c => ({ competency_id: c.competency_id, min_score: c.min_score ?? null })));
  const [selected, setSelected] = useState<string[]>(criteria.map(c => c.competency_id));

  const save = useMutation({
    mutationFn: () => setCriteria(pid, selected.map(cid => ({
      competency_id: cid,
      min_score: rows.find(r => r.competency_id === cid)?.min_score ?? null,
    }))),
    onSuccess: () => { msg.success('Критерии сохранены'); onChange(); },
    onError: () => msg.error('Не удалось сохранить'),
  });

  const compName = (id: string) => competencies.find(c => c.id === id)?.name ?? id;

  return (
    <Card>
      {ctx}
      <Space direction="vertical" style={{ width: '100%' }}>
        <Select
          mode="multiple" allowClear style={{ width: '100%' }} placeholder="Выберите компетенции-критерии"
          value={selected}
          onChange={(v) => {
            setSelected(v);
            setRows(prev => v.map(cid => prev.find(r => r.competency_id === cid) ?? { competency_id: cid, min_score: null }));
          }}
          options={competencies.map(c => ({ value: c.id, label: `${c.name} (${c.kind})` }))}
          optionFilterProp="label"
        />
        <Table
          rowKey="competency_id" size="small" pagination={false}
          dataSource={selected.map(cid => ({ competency_id: cid }))}
          columns={[
            { title: 'Критерий', key: 'name', render: (_: unknown, r: { competency_id: string }) => compName(r.competency_id) },
            {
              title: 'Проходной балл (1–10)', key: 'min', width: 200,
              render: (_: unknown, r: { competency_id: string }) => (
                <InputNumber
                  min={1} max={10}
                  value={rows.find(x => x.competency_id === r.competency_id)?.min_score ?? undefined}
                  onChange={(v) => setRows(prev => prev.map(x => x.competency_id === r.competency_id ? { ...x, min_score: v ?? null } : x))}
                />
              ),
            },
          ]}
        />
        <Button type="primary" onClick={() => save.mutate()} loading={save.isPending} disabled={selected.length === 0}>
          Сохранить критерии
        </Button>
      </Space>
    </Card>
  );
}

// ── Assessees tab (FR-AS2) ───────────────────────────────────────────────────
function AssesseesTab({ pid }: { pid: string }) {
  const qc = useQueryClient();
  const [msg, ctx] = message.useMessage();
  const { data: assessees = [] } = useQuery({ queryKey: ['assessees', pid], queryFn: () => listAssessees(pid) });
  const { data: departments = [] } = useQuery({ queryKey: ['all-departments'], queryFn: listAllDepartments });
  const { data: sections = [] } = useQuery({ queryKey: ['sections'], queryFn: () => listSections() });
  const { data: workers = [] } = useQuery({ queryKey: ['workers'], queryFn: () => listWorkers() });

  const [deptIds, setDeptIds] = useState<string[]>([]);
  const [sectionIds, setSectionIds] = useState<string[]>([]);
  const [userIds, setUserIds] = useState<string[]>([]);

  const add = useMutation({
    mutationFn: () => addAssessees(pid, { department_ids: deptIds, section_ids: sectionIds, user_ids: userIds }),
    onSuccess: (r) => {
      msg.success(`Добавлено участников: ${r.added}`);
      setDeptIds([]); setSectionIds([]); setUserIds([]);
      qc.invalidateQueries({ queryKey: ['assessees', pid] });
      qc.invalidateQueries({ queryKey: ['period-results', pid] });
    },
    onError: () => msg.error('Не удалось добавить'),
  });
  const remove = useMutation({
    mutationFn: (userId: string) => removeAssessee(pid, userId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['assessees', pid] });
      qc.invalidateQueries({ queryKey: ['period-results', pid] });
    },
  });

  return (
    <Row gutter={16}>
      {ctx}
      <Col span={10}>
        <Card title="Назначить участников" size="small">
          <Space direction="vertical" style={{ width: '100%' }}>
            <Select mode="multiple" allowClear placeholder="По департаментам" style={{ width: '100%' }}
              value={deptIds} onChange={setDeptIds}
              options={departments.map(d => ({ value: d.id, label: d.name }))} optionFilterProp="label" />
            <Select mode="multiple" allowClear placeholder="По отделам" style={{ width: '100%' }}
              value={sectionIds} onChange={setSectionIds}
              options={sections.map(s => ({ value: s.id, label: s.name }))} optionFilterProp="label" />
            <Select mode="multiple" allowClear placeholder="Индивидуально" style={{ width: '100%' }}
              value={userIds} onChange={setUserIds}
              options={workers.map(w => ({ value: w.id, label: w.full_name }))} optionFilterProp="label" />
            <Button type="primary" onClick={() => add.mutate()} loading={add.isPending}
              disabled={!deptIds.length && !sectionIds.length && !userIds.length}>
              Добавить
            </Button>
          </Space>
        </Card>
      </Col>
      <Col span={14}>
        <Card title={`Участники (${assessees.length})`} size="small">
          <Table rowKey="id" size="small" dataSource={assessees} pagination={{ pageSize: 10 }}
            columns={[
              { title: 'ФИО', dataIndex: 'full_name', key: 'name' },
              { title: 'Грейд', dataIndex: 'grade_name', key: 'grade', render: (g?: string) => g ?? '—' },
              { title: 'Статус', dataIndex: 'status', key: 'status', render: () => <Tag color="blue">Участник</Tag> },
              {
                title: '', key: 'x', width: 60,
                render: (_: unknown, r: Assessee) => (
                  <Popconfirm title="Убрать?" onConfirm={() => remove.mutate(r.user_id)} okText="Да" cancelText="Нет">
                    <Button type="link" danger size="small">Убрать</Button>
                  </Popconfirm>
                ),
              },
            ]}
          />
        </Card>
      </Col>
    </Row>
  );
}

// ── Assessors tab (FR-AS4) ───────────────────────────────────────────────────
function AssessorsTab({ pid }: { pid: string }) {
  const qc = useQueryClient();
  const [msg, ctx] = message.useMessage();
  const { data: assessees = [] } = useQuery({ queryKey: ['assessees', pid], queryFn: () => listAssessees(pid) });
  const { data: mappings = [] } = useQuery({ queryKey: ['assessee-assessors', pid], queryFn: () => listAssesseeAssessors(pid) });
  const { data: assessors = [] } = useQuery({ queryKey: ['assessor-users'], queryFn: () => listUsersWithRole('ASSESSOR') });

  const byAssessee = useMemo(() => {
    const m: Record<string, string[]> = {};
    for (const x of mappings) (m[x.assessee_user_id] ??= []).push(x.assessor_user_id);
    return m;
  }, [mappings]);

  const save = useMutation({
    mutationFn: (p: { assesseeId: string; ids: string[] }) => setAssesseeAssessors(pid, p.assesseeId, p.ids),
    onSuccess: () => {
      msg.success('Сохранено');
      qc.invalidateQueries({ queryKey: ['assessee-assessors', pid] });
      qc.invalidateQueries({ queryKey: ['period-results', pid] });
    },
    onError: () => msg.error('Не удалось сохранить'),
  });

  return (
    <Card>
      {ctx}
      {assessors.length === 0 && (
        <Alert type="warning" showIcon style={{ marginBottom: 12 }}
          message="Нет пользователей с ролью «Ассессор». Назначьте роль в разделе сотрудников." />
      )}
      <Table rowKey="id" size="small" dataSource={assessees} pagination={{ pageSize: 12 }}
        columns={[
          { title: 'Участник', dataIndex: 'full_name', key: 'name', width: 260 },
          {
            title: 'Асессоры', key: 'assessors',
            render: (_: unknown, r: Assessee) => (
              <Select
                mode="multiple" allowClear style={{ width: '100%' }} placeholder="Назначить асессоров"
                value={byAssessee[r.user_id] ?? []}
                onChange={(ids) => save.mutate({ assesseeId: r.user_id, ids })}
                options={assessors.map(a => ({ value: a.id, label: a.full_name }))}
                optionFilterProp="label"
              />
            ),
          },
        ]}
      />
    </Card>
  );
}
