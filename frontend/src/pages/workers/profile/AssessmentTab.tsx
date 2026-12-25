import { useMemo } from 'react';
import { Alert, Card, Empty, Space, Table, Tag, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import dayjs from 'dayjs';

import { getWorkerResults } from '../../../api/competency';
import { CampaignStatusLabel, CompetencyKindLabel, type CompetencyKind, type WorkerResult } from '../../../types';
import { MarkTag, VoicesBreakdown } from '../../../components/Mark';
import { fmtMark } from '../../../utils/mark';

const { Text } = Typography;

function fmt(d?: string | null) {
  return d ? dayjs(d).format('DD.MM.YYYY') : '—';
}

/**
 * «Ассессмент» on the worker's profile: the end of the data path
 *   mark → consolidated matrix mark → profile.
 * One card per campaign, each competency set against the requirement of the
 * worker's current department and grade.
 */
export function AssessmentTab({
  workerId,
  departmentId,
  lastAssessmentAt,
}: {
  workerId: string;
  departmentId?: string | null;
  lastAssessmentAt?: string | null;
}) {
  const { data: rows = [], isLoading, error } = useQuery({
    queryKey: ['worker-results', workerId],
    queryFn: () => getWorkerResults(workerId),
  });

  const campaigns = useMemo(() => {
    const by = new Map<string, WorkerResult[]>();
    for (const r of rows) {
      if (!by.has(r.period_id)) by.set(r.period_id, []);
      by.get(r.period_id)!.push(r);
    }
    return [...by.values()];
  }, [rows]);

  if (error) {
    return <Alert type="info" showIcon message="Результаты ассессмента этого сотрудника вам недоступны" />;
  }

  const columns: ColumnsType<WorkerResult> = [
    {
      title: 'Компетенция',
      dataIndex: 'competency_name',
      render: (name: string, r) => (
        <Space size={6} wrap>
          <Text>{name}</Text>
          <Tag style={{ fontSize: 11 }}>{CompetencyKindLabel[r.kind as CompetencyKind] ?? r.kind}</Tag>
          {r.is_key && <Tag color="gold" style={{ fontSize: 11 }}>Ключевая</Tag>}
        </Space>
      ),
    },
    {
      title: 'Оценка',
      dataIndex: 'mark',
      width: 110,
      align: 'center',
      render: (m: number, r) => (
        <MarkTag
          mark={m}
          requiredMin={r.required_min}
          divergent={r.divergent}
          tooltip={<VoicesBreakdown voices={r.voices} mark={m} divergent={r.divergent} />}
        />
      ),
    },
    {
      title: 'Требование',
      dataIndex: 'required_min',
      width: 120,
      align: 'center',
      render: (v: number | null) => (v == null ? <Text type="secondary">—</Text> : v),
    },
    {
      title: 'Разрыв',
      dataIndex: 'gap',
      width: 110,
      align: 'center',
      render: (g: number | null) =>
        g == null ? (
          <Text type="secondary">—</Text>
        ) : (
          <Text type={g < 0 ? 'danger' : 'success'} style={{ fontVariantNumeric: 'tabular-nums' }}>
            {g > 0 ? '+' : ''}
            {fmtMark(g)}
          </Text>
        ),
    },
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Text type="secondary" style={{ fontSize: 13 }}>
        Итоговая оценка каждой компетенции — среднее голосов: ассессоры (одним голосом), руководитель отдела,
        руководитель департамента, руководитель ДЧР. Сравнивается с минимумом матрицы для текущего департамента и
        грейда сотрудника.
        {lastAssessmentAt && <> Последний ассессмент: {fmt(lastAssessmentAt)}.</>}
        {departmentId && (
          <>
            {' '}
            <Link to={`/competencies?tab=marks&dept=${departmentId}&worker=${workerId}`}>
              Открыть в матрице компетенций
            </Link>
          </>
        )}
      </Text>
      {isLoading ? null : campaigns.length === 0 ? (
        <Card size="small">
          <Empty description="Результатов ассессмента пока нет" />
        </Card>
      ) : (
        campaigns.map((list) => {
          const head = list[0];
          const below = list.filter((r) => r.gap != null && r.gap < 0).length;
          return (
            <Card
              key={head.period_id}
              size="small"
              title={
                <Space wrap>
                  <span>{head.period_title}</span>
                  {head.status !== 'published' && (
                    <Tag color="orange">{CampaignStatusLabel[head.status]} — сотруднику не видно</Tag>
                  )}
                </Space>
              }
              extra={
                <Text type="secondary" style={{ fontSize: 12 }}>
                  {head.published_at
                    ? `Опубликовано ${fmt(head.published_at)}`
                    : `${fmt(head.period_start)} — ${fmt(head.period_end)}`}
                </Text>
              }
            >
              {below > 0 && (
                <Text type="danger" style={{ display: 'block', marginBottom: 8, fontSize: 13 }}>
                  Ниже требования: {below} из {list.length}
                </Text>
              )}
              <Table rowKey="competency_id" size="small" pagination={false} columns={columns} dataSource={list} />
            </Card>
          );
        })
      )}
    </Space>
  );
}
