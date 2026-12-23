import { useState } from 'react';
import { Button, Card, Empty, Result, Table, Tag, Typography } from 'antd';
import { PlusOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router-dom';
import dayjs from 'dayjs';

import { listGroupSets } from '../../api/learningGroups';
import { isAdmin } from '../../auth/permissions';
import { useAuth } from '../../auth/useAuth';
import { PageHeader } from '../../components/PageHeader';
import { PageSkeleton } from '../../components/PageSkeleton';
import type { GroupSetSummary } from '../../types';
import { FormGroupSetModal } from './FormGroupSetModal';

export function GroupSetStatusTag({ confirmedAt }: { confirmedAt?: string | null }) {
  return confirmedAt
    ? <Tag color="green">Подтверждены</Tag>
    : <Tag color="gold">Предварительные</Tag>;
}

export function GroupSetsPage() {
  const navigate = useNavigate();
  const { user } = useAuth();
  const admin = isAdmin(user);
  const [open, setOpen] = useState(false);
  const { data: sets = [], isLoading, isError, refetch } = useQuery({ queryKey: ['group-sets'], queryFn: listGroupSets });

  if (isLoading) return <PageSkeleton type="list" />;

  const create = (
    <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>Сформировать группы</Button>
  );

  return (
    <>
      <PageHeader
        title="Группы обучения"
        subtitle="Общие для всех департаментов, по подтверждённым результатам ассессмента"
        extra={admin && sets.length > 0 ? create : undefined}
      />
      <Card>
        {isError ? (
          <Result status="error" title="Не удалось загрузить группы" extra={<Button onClick={() => refetch()}>Повторить</Button>} />
        ) : sets.length === 0 ? (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={admin
              ? 'Групп пока нет. Подтвердите результаты кампаний и сформируйте группы.'
              : 'Групп пока нет.'}
          >
            {admin && create}
          </Empty>
        ) : (
          <Table<GroupSetSummary>
            rowKey="id" dataSource={sets} pagination={{ pageSize: 15, hideOnSinglePage: true }} scroll={{ x: 760 }}
            columns={[
              {
                title: 'Название', key: 'title',
                render: (_, s) => (
                  <>
                    <Link to={`/learning-groups/${s.id}`}>{s.title}</Link>
                    <Typography.Text type="secondary" style={{ display: 'block', fontSize: 12 }}>
                      {s.campaigns.join(' · ')}
                    </Typography.Text>
                  </>
                ),
              },
              { title: 'Статус', key: 'status', width: 160, render: (_, s) => <GroupSetStatusTag confirmedAt={s.confirmed_at} /> },
              { title: 'Групп', dataIndex: 'groups', key: 'groups', width: 90, align: 'right' },
              { title: 'Сотрудников', dataIndex: 'people', key: 'people', width: 130, align: 'right' },
              { title: 'Сформированы', key: 'formed', width: 150, render: (_, s) => dayjs(s.formed_at).format('DD.MM.YYYY') },
            ]}
          />
        )}
      </Card>
      {admin && (
        <FormGroupSetModal open={open} onClose={() => setOpen(false)} onFormed={(s) => navigate(`/learning-groups/${s.id}`)} />
      )}
    </>
  );
}
