import { useState } from 'react';
import {
  Alert, Button, Card, Col, Collapse, Empty, Popconfirm, Result, Row, Select, Space, Table, Tabs, Tag,
  Timeline, Tooltip, Typography, message,
} from 'antd';
import { ArrowLeftOutlined, DeleteOutlined, ReloadOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import dayjs from 'dayjs';

import { confirmGroupSet, deleteGroupSet, getGroupSet, listGroupSetJournal, moveGroupMember } from '../../api/learningGroups';
import { isAdmin } from '../../auth/permissions';
import { useAuth } from '../../auth/useAuth';
import { PageHeader } from '../../components/PageHeader';
import { PageSkeleton } from '../../components/PageSkeleton';
import type { GroupCampaign, GroupJournalEntry, GroupMember, GroupSet, LearningGroup, UngroupedPerson } from '../../types';
import { CampaignStatusColor, CampaignStatusLabel } from '../../types';
import { formatPeriodRange } from '../../utils/period';
import { FormGroupSetModal } from './FormGroupSetModal';
import { GroupSetStatusTag } from './GroupSetsPage';

const { Text } = Typography;

const nf = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const fmt = (x: number | null | undefined) => (x == null ? '—' : nf.format(x));
const tabular = { fontVariantNumeric: 'tabular-nums' } as const;

const serverMessage = (e: any, fallback: string): string => e?.response?.data?.error?.message ?? fallback;

export function GroupSetPage() {
  const { setId } = useParams<{ setId: string }>();
  const id = setId!;
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { user } = useAuth();
  const admin = isAdmin(user);
  const [msg, ctx] = message.useMessage();
  const [forming, setForming] = useState(false);
  const [params, setParams] = useSearchParams();

  const { data: set, isLoading, error, refetch } = useQuery({
    queryKey: ['group-set', id],
    queryFn: () => getGroupSet(id),
  });

  const apply = (s: GroupSet) => {
    qc.setQueryData(['group-set', id], s);
    qc.invalidateQueries({ queryKey: ['group-sets'] });
    qc.invalidateQueries({ queryKey: ['group-set-journal', id] });
  };
  const move = useMutation({
    mutationFn: (v: { member: GroupMember; to: LearningGroup }) => moveGroupMember(id, v.member.user_id, v.to.id),
    onSuccess: (s, v) => { apply(s); msg.success(`${v.member.full_name}: группа ${v.to.group_no}`); },
    onError: (e) => { msg.error(serverMessage(e, 'Не удалось переместить')); refetch(); },
  });
  const confirm = useMutation({
    mutationFn: () => confirmGroupSet(id),
    onSuccess: (s) => { apply(s); msg.success('Группы подтверждены'); },
    onError: (e) => { msg.error(serverMessage(e, 'Не удалось подтвердить группы')); refetch(); },
  });
  const remove = useMutation({
    mutationFn: () => deleteGroupSet(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['group-sets'] });
      qc.invalidateQueries({ queryKey: ['group-campaigns'] });
      navigate('/learning-groups');
    },
    onError: (e) => msg.error(serverMessage(e, 'Не удалось удалить')),
  });

  if (isLoading) return <PageSkeleton type="profile" />;
  const back = <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/learning-groups')}>К списку</Button>;
  if (!set) {
    const missing = (error as any)?.response?.status === 404;
    return (
      <Result
        status={missing ? '404' : 'error'}
        title={missing ? 'Этих групп больше нет' : 'Не удалось загрузить группы'}
        extra={<Space>{!missing && <Button onClick={() => refetch()}>Повторить</Button>}{back}</Space>}
      />
    );
  }

  const unready = set.campaigns.filter((c) => !c.ready);
  const people = set.groups.reduce((n, g) => n + g.members.length, 0);

  return (
    <>
      {ctx}
      <PageHeader
        title={set.title}
        subtitle={
          <Space wrap size={[12, 4]}>
            <GroupSetStatusTag confirmedAt={set.confirmed_at} />
            <span>Сформированы {dayjs(set.formed_at).format('DD.MM.YYYY HH:mm')}</span>
            <span>Групп: {set.groups.length}, сотрудников: {people}</span>
          </Space>
        }
        extra={
          <Space wrap>
            {admin && !set.confirmed_at && (
              <Tooltip title={unready.length > 0 ? 'Сначала подтвердите результаты всех кампаний набора' : undefined}>
                <Popconfirm
                  title="Подтвердить распределение по группам?"
                  description={set.stale ? 'Оценки изменились после формирования, группы это не учитывают.' : undefined}
                  onConfirm={() => confirm.mutate()} okText="Подтвердить" cancelText="Отмена"
                  disabled={unready.length > 0}
                >
                  <Button type="primary" loading={confirm.isPending} disabled={unready.length > 0}>Подтвердить группы</Button>
                </Popconfirm>
              </Tooltip>
            )}
            {admin && <Button icon={<ReloadOutlined />} onClick={() => setForming(true)}>Сформировать заново</Button>}
            {admin && !set.confirmed_at && (
              <Popconfirm
                title="Удалить эти группы?" description="Оценки и кампании останутся."
                onConfirm={() => remove.mutate()} okText="Удалить" okButtonProps={{ danger: true }} cancelText="Отмена"
              >
                <Button danger icon={<DeleteOutlined />} aria-label="Удалить группы" loading={remove.isPending} />
              </Popconfirm>
            )}
            {back}
          </Space>
        }
      />

      {unready.length > 0 && (
        <Alert
          type="warning" showIcon style={{ marginBottom: 16 }}
          message={`Результаты снова на проверке: ${unready.map((c) => `«${c.title}»`).join(', ')}`}
          description="Пока их не подтвердят, группы нельзя ни подтвердить, ни сформировать с этими кампаниями."
        />
      )}
      {set.stale && (
        <Alert
          type="warning" showIcon style={{ marginBottom: 16 }}
          message="Оценки или участники изменились после формирования групп"
          description={admin ? 'Чтобы учесть изменения, сформируйте группы заново.' : undefined}
        />
      )}

      <Tabs
        activeKey={params.get('tab') ?? 'groups'}
        onChange={(tab) => setParams(tab === 'groups' ? {} : { tab }, { replace: true })}
        items={[
          {
            key: 'groups', label: 'Группы',
            children: (
              <Row gutter={[16, 16]}>
                {set.groups.map((g) => (
                  <Col xs={24} xl={12} key={g.id}>
                    <GroupCard
                      group={g} groups={set.groups}
                      onMove={admin ? (member, to) => move.mutate({ member, to }) : undefined}
                      moving={move.isPending ? move.variables?.member.user_id : undefined}
                    />
                  </Col>
                ))}
              </Row>
            ),
          },
          { key: 'ungrouped', label: `Не вошли в группы (${set.ungrouped.length})`, children: <UngroupedTab people={set.ungrouped} /> },
          { key: 'campaigns', label: `Кампании (${set.campaigns.length})`, children: <CampaignsTab campaigns={set.campaigns} linked={admin} /> },
          { key: 'journal', label: 'Журнал', children: <JournalTab setId={id} /> },
        ]}
      />
      {admin && (
        <FormGroupSetModal
          open={forming} set={set} onClose={() => setForming(false)}
          onFormed={() => { setForming(false); msg.success('Группы сформированы заново'); }}
        />
      )}
    </>
  );
}

function PersonName({ id, name, active }: { id: string; name: string; active: boolean }) {
  return (
    <Space size={6} wrap>
      <Link to={`/workers/${id}`}>{name}</Link>
      {!active && <Tag style={{ marginInlineEnd: 0 }}>не работает</Tag>}
    </Space>
  );
}

function Department({ code, name }: { code?: string; name?: string }) {
  return code ? <Tooltip title={name}><Text type="secondary">{code}</Text></Tooltip> : <Text type="secondary">—</Text>;
}

function GroupCard({ group, groups, onMove, moving }: {
  group: LearningGroup;
  groups: LearningGroup[];
  onMove?: (m: GroupMember, to: LearningGroup) => void;
  moving?: string;
}) {
  return (
    <Card
      size="small"
      title={`Группа ${group.group_no}`}
      extra={
        <Text type="secondary" style={tabular}>
          {group.members.length} чел.
          {group.members.length > 0 && `, баллы ${fmt(group.score_min)}–${fmt(group.score_max)}`}
        </Text>
      }
    >
      <dl style={{ display: 'grid', gridTemplateColumns: 'max-content 1fr', gap: '6px 12px', margin: '0 0 12px' }}>
        <dt><Text type="secondary">Сильная сторона</Text></dt>
        <dd style={{ margin: 0 }}>
          {group.strength_name ? <Tag color="green">{group.strength_name} {fmt(group.strength_score)}</Tag> : '—'}
        </dd>
        <dt><Text type="secondary">Зоны развития</Text></dt>
        <dd style={{ margin: 0 }}>
          {group.dev_zones.length === 0 ? '—' : (
            <Space size={[0, 4]} wrap>
              {group.dev_zones.map((z) => (
                <Tag color="orange" key={z.competency_id}>{z.competency_name} {fmt(z.avg_score)}</Tag>
              ))}
            </Space>
          )}
        </dd>
      </dl>

      <Table<GroupMember>
        rowKey="id" size="small" pagination={false} dataSource={group.members} scroll={{ x: 460 }}
        locale={{ emptyText: 'В группе никого нет' }}
        columns={[
          { title: '№', dataIndex: 'position', key: 'pos', width: 44, align: 'right', render: (p: number) => <Text type="secondary" style={tabular}>{p}</Text> },
          { title: 'Сотрудник', key: 'name', render: (_, m) => <PersonName id={m.user_id} name={m.full_name} active={m.is_active} /> },
          { title: 'Деп.', key: 'dept', width: 64, render: (_, m) => <Department code={m.department_code} name={m.department_name} /> },
          { title: 'Балл', dataIndex: 'avg_score', key: 'avg', width: 60, align: 'right', render: (a: number) => <span style={tabular}>{fmt(a)}</span> },
          ...(onMove ? [{
            title: 'Группа', key: 'move', width: 84,
            render: (_: unknown, m: GroupMember) => (
              <Select
                size="small" style={{ width: 64 }} value={group.id} aria-label={`Группа: ${m.full_name}`}
                loading={moving === m.user_id} disabled={!!moving}
                options={groups.map((g) => ({ value: g.id, label: String(g.group_no) }))}
                onChange={(to) => { const g = groups.find((x) => x.id === to); if (g && g.id !== group.id) onMove(m, g); }}
              />
            ),
          }] : []),
        ]}
      />

      {group.competencies.length > 0 && (
        <Collapse
          ghost size="small" style={{ marginTop: 8 }}
          items={[{
            key: 'c', label: 'Баллы по компетенциям',
            children: (
              <Table
                rowKey="competency_id" size="small" pagination={false} dataSource={group.competencies}
                columns={[
                  { title: 'Компетенция', dataIndex: 'competency_name', key: 'name' },
                  { title: 'Средний', dataIndex: 'avg_score', key: 'avg', width: 84, align: 'right', render: (x: number) => <span style={tabular}>{fmt(x)}</span> },
                  { title: 'Мин.', dataIndex: 'min_score', key: 'min', width: 72, align: 'right', render: (x: number) => <span style={tabular}>{fmt(x)}</span> },
                  { title: 'Макс.', dataIndex: 'max_score', key: 'max', width: 72, align: 'right', render: (x: number) => <span style={tabular}>{fmt(x)}</span> },
                ]}
              />
            ),
          }]}
        />
      )}
    </Card>
  );
}

function UngroupedTab({ people }: { people: UngroupedPerson[] }) {
  return (
    <Card>
      {people.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Все участники кампаний распределены по группам" />
      ) : (
        <>
          <Text type="secondary" style={{ display: 'block', marginBottom: 12 }}>
            У этих участников нет оценок асессоров. Оценки руководителей в расчёте групп не участвуют.
          </Text>
          <Table<UngroupedPerson>
            rowKey="user_id" size="small" dataSource={people} pagination={false} scroll={{ x: 560 }}
            columns={[
              { title: 'Сотрудник', key: 'name', render: (_, p) => <PersonName id={p.user_id} name={p.full_name} active={p.is_active} /> },
              { title: 'Департамент', key: 'dept', render: (_, p) => p.department_name || '—' },
              { title: 'Кампания', dataIndex: 'campaign_title', key: 'campaign' },
            ]}
          />
        </>
      )}
    </Card>
  );
}

function CampaignsTab({ campaigns, linked }: { campaigns: GroupCampaign[]; linked: boolean }) {
  return (
    <Card>
      <Table<GroupCampaign>
        rowKey="id" size="small" dataSource={campaigns} pagination={false} scroll={{ x: 640 }}
        columns={[
          { title: 'Кампания', key: 'title', render: (_, c) => (linked ? <Link to={`/admin/assessments/${c.id}`}>{c.title}</Link> : c.title) },
          { title: 'Статус', key: 'status', width: 150, render: (_, c) => <Tag color={CampaignStatusColor[c.status]}>{CampaignStatusLabel[c.status]}</Tag> },
          { title: 'Период', key: 'period', width: 210, render: (_, c) => formatPeriodRange(c.period_start, c.period_end) },
          { title: 'С оценками асессоров', key: 'ranked', width: 190, align: 'right', render: (_, c) => <span style={tabular}>{c.ranked} из {c.people}</span> },
        ]}
      />
    </Card>
  );
}

function journalText(e: GroupJournalEntry): { title: string; detail?: string } {
  const d = e.detail ?? {};
  switch (e.action) {
    case 'form_groups':
      return {
        title: `Группы сформированы: ${d.groups ?? '—'}, сотрудников ${d.ranked ?? '—'}, по ${d.group_size ?? '—'} в группе`,
        detail: d.campaigns?.join(' · '),
      };
    case 'move_member':
      // Entries made before groups spanned campaigns hold no name or numbers.
      return { title: d.user ? `${d.user}: из группы ${d.from} в группу ${d.to}` : 'Сотрудник перемещён в другую группу' };
    case 'confirm_groups':
      return { title: 'Группы подтверждены' };
    default:
      return { title: e.action };
  }
}

function JournalTab({ setId }: { setId: string }) {
  const { data: entries = [], isLoading, isError } = useQuery({
    queryKey: ['group-set-journal', setId],
    queryFn: () => listGroupSetJournal(setId),
  });
  return (
    <Card loading={isLoading}>
      {isError ? <Alert type="error" showIcon message="Не удалось загрузить журнал" /> : entries.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Журнал пуст" />
      ) : (
        <Timeline
          items={entries.map((e) => {
            const t = journalText(e);
            return {
              key: e.id,
              children: (
                <>
                  <div>{t.title}</div>
                  {t.detail && <Text type="secondary" style={{ display: 'block', fontSize: 12 }}>{t.detail}</Text>}
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    {dayjs(e.at).format('DD.MM.YYYY HH:mm')}{e.actor_name && `, ${e.actor_name}`}
                  </Text>
                </>
              ),
            };
          })}
        />
      )}
    </Card>
  );
}
