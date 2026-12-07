import { useState } from 'react';
import { Alert, Button, Collapse, Drawer, Space, Table, Tag, Tooltip, Typography, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { CloudSyncOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import dayjs from 'dayjs';

import {
  getOneFStatus,
  listOneFRuns,
  triggerOneFSync,
  type OneFIssue,
  type OneFSyncRun,
} from '../../api/onef';

const { Text } = Typography;

const runColumns: ColumnsType<OneFSyncRun> = [
  {
    title: 'Время',
    dataIndex: 'started_at',
    width: 140,
    render: (v: string) => dayjs(v).format('DD.MM.YYYY HH:mm'),
  },
  {
    title: 'Триггер',
    dataIndex: 'trigger_kind',
    width: 110,
    render: (v: string) => (v === 'manual' ? 'Вручную' : 'По расписанию'),
  },
  {
    title: 'Статус',
    dataIndex: 'status',
    width: 110,
    render: (v: string) => {
      if (v === 'success') return <Tag color="green">Успешно</Tag>;
      if (v === 'failed') return <Tag color="red">Ошибка</Tag>;
      return <Tag color="blue">В процессе</Tag>;
    },
  },
  { title: 'Получено',  dataIndex: 'fetched_count', width: 90 },
  { title: 'Создано',   dataIndex: 'created_count', width: 90 },
  { title: 'Обновлено', dataIndex: 'updated_count', width: 100 },
  { title: 'Пропущено', dataIndex: 'skipped_count', width: 100 },
  {
    title: 'Деактивировано',
    dataIndex: 'deactivated_count',
    width: 130,
    render: (v: number, r) => (
      <span>
        {v ?? 0}
        {r.reactivated_count > 0 && (
          <Tooltip title="Снова появились в 1Ф — карточки активированы">
            <Text type="secondary"> · +{r.reactivated_count}</Text>
          </Tooltip>
        )}
      </span>
    ),
  },
  {
    title: 'Замечания',
    dataIndex: 'issues',
    width: 120,
    render: (v: OneFIssue[] | undefined) => {
      const errors = (v ?? []).filter((i) => i.severity === 'error').length;
      const warnings = (v ?? []).filter((i) => i.severity === 'warning').length;
      if (!errors && !warnings) return <Text type="secondary">—</Text>;
      return (
        <Space size={4}>
          {errors > 0 && <Tag color="red">{errors}</Tag>}
          {warnings > 0 && <Tag color="orange">{warnings}</Tag>}
        </Space>
      );
    },
  },
  {
    title: 'Длительность',
    dataIndex: 'duration_ms',
    width: 120,
    render: (v?: number | null) => (v == null ? '—' : `${v} мс`),
  },
  {
    title: 'Ошибка',
    dataIndex: 'error_message',
    render: (v?: string | null) =>
      v ? (
        <Tooltip title={v}>
          <Text type="danger" style={{ fontSize: 12 }}>
            {v.length > 60 ? v.slice(0, 60) + '…' : v}
          </Text>
        </Tooltip>
      ) : (
        <Text type="secondary">—</Text>
      ),
  },
];

export function OneFSyncButton() {
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  const { data: status } = useQuery({
    queryKey: ['onef', 'status'],
    queryFn: getOneFStatus,
  });

  const { data: runs = [] } = useQuery<OneFSyncRun[]>({
    queryKey: ['onef', 'runs'],
    queryFn: () => listOneFRuns(20),
    enabled: open,
    refetchInterval: open ? 5_000 : false,
  });

  const syncMut = useMutation({
    mutationFn: triggerOneFSync,
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ['onef', 'runs'] });
      qc.invalidateQueries({ queryKey: ['workers'] });
      const problems = (res.issues ?? []).filter((i) => i.severity !== 'info').length;
      const text =
        `1F: получено ${res.fetched_count}, создано ${res.created_count}, обновлено ${res.updated_count}, ` +
        `деактивировано ${res.deactivated_count ?? 0}, пропущено ${res.skipped_count}`;
      if (problems > 0) {
        messageApi.warning(`${text}. Замечаний: ${problems} — см. список ниже`);
        setOpen(true);
      } else {
        messageApi.success(text);
      }
    },
    onError: (err: { response?: { data?: { error?: { message?: string } } } }) => {
      messageApi.error(err?.response?.data?.error?.message ?? 'Не удалось синхронизироваться с 1F');
    },
  });

  const lastRun = runs[0];

  return (
    <>
      {contextHolder}
      <Button icon={<CloudSyncOutlined />} onClick={() => setOpen(true)}>
        Синхронизация с 1F
        {status && !status.configured && (
          <Tag color="orange" style={{ marginLeft: 8 }}>Не настроено</Tag>
        )}
      </Button>

      <Drawer
        title={
          <Space>
            <CloudSyncOutlined />
            <span>Синхронизация с 1F (Первая форма)</span>
          </Space>
        }
        placement="right"
        width={Math.min(window.innerWidth - 64, 1100)}
        open={open}
        onClose={() => setOpen(false)}
        extra={
          <Button
            type="primary"
            icon={<CloudSyncOutlined />}
            loading={syncMut.isPending}
            disabled={!status?.configured}
            onClick={() => syncMut.mutate()}
          >
            Синхронизировать сейчас
          </Button>
        }
      >
        {!status?.configured && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            message="Адрес 1F не задан"
            description="Установите переменную окружения ONEF_BASE_URL в конфигурации сервера, чтобы включить автоматическую ежедневную синхронизацию."
          />
        )}

        {lastRun && (
          <div style={{ marginBottom: 16, fontSize: 13 }}>
            <Text type="secondary">Последний запуск: </Text>
            <Text>{dayjs(lastRun.started_at).format('DD.MM.YYYY HH:mm')}</Text>
            {' · '}
            {lastRun.status === 'success' && <Tag color="green">Успешно</Tag>}
            {lastRun.status === 'failed' && <Tag color="red">Ошибка</Tag>}
            {lastRun.status === 'running' && <Tag color="blue">В процессе</Tag>}
            {' · '}
            <Text type="secondary">
              получено {lastRun.fetched_count}, создано {lastRun.created_count}, обновлено{' '}
              {lastRun.updated_count}, пропущено {lastRun.skipped_count}
            </Text>
          </div>
        )}

        {lastRun && (lastRun.issues ?? []).length > 0 && <IssuesPanel issues={lastRun.issues} />}

        <Table
          dataSource={runs}
          columns={runColumns}
          rowKey="id"
          size="small"
          pagination={false}
          locale={{ emptyText: 'Запусков ещё не было' }}
          scroll={{ x: true }}
        />
      </Drawer>
    </>
  );
}

const SEVERITY: Record<OneFIssue['severity'], { label: string; color: string; hint: string }> = {
  error: {
    label: 'Ошибки',
    color: 'red',
    hint: 'Карточка не создана и не обновлена — нужно исправить данные в 1Ф или в платформе.',
  },
  warning: {
    label: 'Предупреждения',
    color: 'orange',
    hint: 'Карточка синхронизирована, но часть данных не принята, или найден возможный дубль карточки.',
  },
  info: {
    label: 'Для сведения',
    color: 'blue',
    hint: 'Деактивации, повторные активации, объединённые дубли и сотрудники без департамента в 1Ф.',
  },
};

const issueColumns: ColumnsType<OneFIssue> = [
  { title: 'Сотрудник', dataIndex: 'full_name', width: 260, render: (v: string) => v || '—' },
  { title: 'ID в 1Ф', dataIndex: 'one_f_user_id', width: 90, render: (v?: number) => v || '—' },
  { title: 'Что произошло', dataIndex: 'message' },
];

/** The last run's problems, grouped by severity: errors and warnings open. */
function IssuesPanel({ issues }: { issues: OneFIssue[] }) {
  const order: OneFIssue['severity'][] = ['error', 'warning', 'info'];
  const groups = order
    .map((sev) => ({ sev, items: issues.filter((i) => i.severity === sev) }))
    .filter((g) => g.items.length > 0);
  return (
    <div style={{ marginBottom: 16 }}>
      <Text strong>Замечания последнего запуска</Text>
      <Collapse
        size="small"
        style={{ marginTop: 8 }}
        defaultActiveKey={groups.filter((g) => g.sev !== 'info').map((g) => g.sev)}
        items={groups.map((g) => ({
          key: g.sev,
          label: (
            <Space>
              <Tag color={SEVERITY[g.sev].color}>{g.items.length}</Tag>
              <span>{SEVERITY[g.sev].label}</span>
              <Text type="secondary" style={{ fontSize: 12 }}>{SEVERITY[g.sev].hint}</Text>
            </Space>
          ),
          children: (
            <Table
              dataSource={g.items}
              columns={issueColumns}
              rowKey={(r, i) => `${r.kind}-${r.one_f_user_id}-${i}`}
              size="small"
              pagination={g.items.length > 10 ? { pageSize: 10, size: 'small' } : false}
            />
          ),
        }))}
      />
    </div>
  );
}
