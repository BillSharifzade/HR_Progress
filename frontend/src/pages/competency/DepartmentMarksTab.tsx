import { useEffect, useMemo, useState } from 'react';
import { Alert, Empty, Space, Spin, Switch, Table, Tooltip, Typography, theme } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import dayjs from 'dayjs';

import { getDepartmentMarks } from '../../api/competency';
import { CampaignStatusLabel, type Competency, type DeptMarksRow, type Requirement } from '../../types';
import { MarkTag } from '../../components/Mark';

const { Text } = Typography;

/**
 * «Оценки сотрудников»: the department's people × the competencies of its
 * matrix, each cell the person's latest matrix mark coloured against the
 * minimum for their grade. Heads see their own department (a section head
 * only their section); HR may include campaigns not yet published.
 */
export function DepartmentMarksTab({
  deptId,
  competencies,
  requirements,
  isAdmin,
  highlightWorkerId,
}: {
  deptId: string | null;
  competencies: Competency[];
  requirements: Requirement[];
  isAdmin: boolean;
  highlightWorkerId?: string | null;
}) {
  const { token } = theme.useToken();
  const [includeUnpublished, setIncludeUnpublished] = useState(false);
  const { data: rows = [], isLoading, error } = useQuery({
    queryKey: ['dept-marks', deptId, includeUnpublished],
    queryFn: () => getDepartmentMarks(deptId!, includeUnpublished),
    enabled: !!deptId,
  });

  // Requirement per (competency, grade level) for the colouring.
  const reqMin = useMemo(() => {
    const m = new Map<string, number | null>();
    for (const r of requirements) m.set(`${r.competency_id}:${r.grade_level}`, r.required_min);
    return m;
  }, [requirements]);

  // The department's matrix competencies, plus any other competency someone
  // here was assessed on.
  const cols = useMemo(() => {
    const inMatrix = new Set(requirements.map((r) => r.competency_id));
    const assessed = new Set(rows.flatMap((r) => Object.keys(r.marks)));
    return competencies.filter((c) => inMatrix.has(c.id) || assessed.has(c.id));
  }, [competencies, requirements, rows]);

  useEffect(() => {
    if (!highlightWorkerId || rows.length === 0) return;
    const el = document.querySelector(`[data-row-key="${highlightWorkerId}"]`);
    el?.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }, [highlightWorkerId, rows.length]);

  if (!deptId) return <Empty description="Выберите департамент" />;
  if (error) return <Alert type="info" showIcon message="Оценки сотрудников этого департамента вам недоступны" />;

  const assessedCount = rows.filter((r) => Object.keys(r.marks).length > 0).length;

  const columns: ColumnsType<DeptMarksRow> = [
    {
      title: 'Сотрудник',
      dataIndex: 'full_name',
      fixed: 'left',
      width: 240,
      render: (name: string, r) => (
        <div>
          <Link to={`/workers/${r.employee_id}`}>{name}</Link>
          <Text type="secondary" style={{ display: 'block', fontSize: 11 }}>
            {[r.grade_name, r.section_name].filter(Boolean).join(' · ') || '—'}
          </Text>
        </div>
      ),
    },
    ...cols.map((c) => ({
      title: (
        <Tooltip title={c.name}>
          <div style={{ fontSize: 11, lineHeight: 1.2, maxHeight: 42, overflow: 'hidden' }}>{c.name}</div>
        </Tooltip>
      ),
      key: c.id,
      width: 110,
      align: 'center' as const,
      render: (_: unknown, r: DeptMarksRow) => {
        const m = r.marks[c.id];
        if (!m) return <Text type="secondary">—</Text>;
        const min = r.grade_level != null ? reqMin.get(`${c.id}:${r.grade_level}`) ?? null : null;
        return (
          <MarkTag
            mark={m.mark}
            requiredMin={min}
            divergent={m.divergent}
            tooltip={
              <div>
                <div>{m.period_title}</div>
                <div>
                  {dayjs(m.period_end).format('DD.MM.YYYY')}
                  {m.status !== 'published' && ` · ${CampaignStatusLabel[m.status]}`}
                </div>
                <div>Требование для грейда: {min ?? '—'}</div>
                {m.divergent && <div>Голоса расходятся более чем на 4 балла</div>}
              </div>
            }
          />
        );
      },
    })),
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Space style={{ justifyContent: 'space-between', width: '100%' }} wrap>
        <Text type="secondary" style={{ fontSize: 13 }}>
          Последняя матричная оценка по каждой компетенции. Зелёный — не ниже требования для грейда, красный — ниже.
          Оценено: {assessedCount} из {rows.length}.
        </Text>
        {isAdmin && (
          <Space size={6}>
            <Switch size="small" checked={includeUnpublished} onChange={setIncludeUnpublished} />
            <Text style={{ fontSize: 13 }}>С неопубликованными кампаниями</Text>
          </Space>
        )}
      </Space>
      {isLoading ? (
        <div style={{ textAlign: 'center', padding: 40 }}>
          <Spin />
        </div>
      ) : (
        <Table
          rowKey="employee_id"
          size="small"
          dataSource={rows}
          columns={columns}
          pagination={false}
          scroll={{ x: 240 + cols.length * 110 }}
          onRow={(r) =>
            r.employee_id === highlightWorkerId
              ? { style: { background: token.colorPrimaryBg } }
              : {}
          }
          locale={{
            emptyText: (
              <Empty description="В департаменте нет активных сотрудников" />
            ),
          }}
        />
      )}
    </Space>
  );
}
