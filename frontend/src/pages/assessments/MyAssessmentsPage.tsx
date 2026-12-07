import { Card, Empty, Progress, Space, Table, Tag, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import dayjs from 'dayjs';

import { PageHeader } from '../../components/PageHeader';
import { PageSkeleton } from '../../components/PageSkeleton';
import { getMyAssessmentTodo, listMyAssessmentPeriods } from '../../api/competency';
import type { MyAssessmentPeriod, ParticipantRole } from '../../types';
import { CampaignStatusColor, CampaignStatusLabel, ParticipantRoleLabel } from '../../types';

const { Text } = Typography;

const ROLE_COLOR: Record<ParticipantRole, string> = {
  HEAD:      'geekblue',
  DEPT_HEAD: 'purple',
  HRA:       'cyan',
  DCR_HEAD:  'orange',
  ASSESSOR:  'green',
};

export function MyAssessmentsPage() {
  const navigate = useNavigate();
  const { data: periods = [], isLoading } = useQuery({
    queryKey: ['my-assessment-periods'],
    queryFn: listMyAssessmentPeriods,
  });

  const { data: todo } = useQuery({ queryKey: ['assessment-todo'], queryFn: getMyAssessmentTodo });
  const todoOf = (id: string) => todo?.periods.find(p => p.period_id === id);

  if (isLoading) return <PageSkeleton type="list" />;

  const columns: ColumnsType<MyAssessmentPeriod> = [
    {
      title: 'Период',
      dataIndex: 'title',
      render: (title: string, row) => (
        <div>
          <Text strong>{title}</Text>
          {row.department && (
            <Text type="secondary" style={{ fontSize: 11, marginLeft: 8 }}>
              {row.department}
            </Text>
          )}
        </div>
      ),
    },
    {
      title: 'Даты',
      width: 220,
      render: (_, row) => (
        <Text type="secondary" style={{ fontSize: 12 }}>
          {dayjs(row.period_start).format('DD.MM.YYYY')}
          {' — '}
          {dayjs(row.period_end).format('DD.MM.YYYY')}
        </Text>
      ),
    },
    {
      title: 'Моя роль',
      width: 240,
      render: (_, row) => (
        <Space size={4} wrap>
          {row.roles.map(role => (
            <Tag key={role} color={ROLE_COLOR[role]}>{ParticipantRoleLabel[role]}</Tag>
          ))}
        </Space>
      ),
    },
    {
      title: 'Мой прогресс',
      width: 200,
      render: (_, row) => {
        const t = todoOf(row.period_id);
        if (!t) return <Text type="secondary" style={{ fontSize: 12 }}>—</Text>;
        const done = t.total_cells - t.pending_cells;
        return (
          <div>
            <Progress percent={Math.round((done / t.total_cells) * 100)} size="small" />
            <Text type="secondary" style={{ fontSize: 11 }}>
              {t.pending_employees > 0 ? `Осталось сотрудников: ${t.pending_employees}` : 'Все оценки выставлены'}
            </Text>
          </div>
        );
      },
    },
    {
      title: 'Статус',
      width: 130,
      render: (_, row) => (
        <Tag color={CampaignStatusColor[row.status] ?? 'default'}>
          {CampaignStatusLabel[row.status] ?? row.status}
        </Tag>
      ),
    },
  ];

  return (
    <>
      <PageHeader
        title="Оценка сотрудников"
        subtitle="Кампании, в которых вы оцениваете коллег — как ассессор или руководитель. Свои результаты смотрите в разделе «Мои результаты»."
      />
      <Card size="small">
        {periods.length === 0 ? (
          <Empty description="Вы пока не оцениваете ни в одной кампании" />
        ) : (
          <Table
            dataSource={periods}
            columns={columns}
            rowKey="period_id"
            size="small"
            pagination={false}
            onRow={(row) => ({
              style: { cursor: 'pointer' },
              onClick: () => navigate(`/assessments/${row.period_id}`),
            })}
          />
        )}
      </Card>
    </>
  );
}
