import { useMemo, useState } from 'react';
import dayjs, { type Dayjs } from 'dayjs';
import {
  Button, DatePicker, Divider, Drawer, Empty, Form, Input,
  Popconfirm, Select, Space, Table, Tag, Tooltip, Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  createHistory, deleteHistory, listHistory, listSections, updateHistory,
  type HistoryPayload,
} from '../../../api/workers';
import { listDepartments, listGrades } from '../../../api/competency';
import type { WorkerHistory, WorkerHistoryMeta } from '../../../types';

const EVENT_OPTIONS = [
  { value: 'HIRED', label: 'Принят', color: 'success' },
  { value: 'PROMOTED', label: 'Повышение', color: 'gold' },
  { value: 'TRANSFERRED', label: 'Перевод', color: 'blue' },
  { value: 'EXTERNAL_EXPERIENCE', label: 'Внешний опыт', color: 'purple' },
  { value: 'COMMENT', label: 'Комментарий', color: 'default' },
  { value: 'OTHER', label: 'Другое', color: 'default' },
];
const EVENT = Object.fromEntries(EVENT_OPTIONS.map((o) => [o.value, o]));

/** Where an entry came from. Entries typed in by HR carry no label. */
const SOURCE: Record<string, { label: string; hint: string }> = {
  onef: {
    label: 'Авто · 1Ф',
    hint: 'Записано автоматически: синхронизация с 1Ф изменила департамент, отдел, грейд или должность',
  },
  card: {
    label: 'Авто · карточка',
    hint: 'Записано автоматически при изменении карточки сотрудника',
  },
  cps: { label: 'ЦПС', hint: 'Загружено из цифрового профиля сотрудника (ЦПС)' },
  merge: {
    label: 'Авто · объединение',
    hint: 'Записано при объединении дублирующей карточки (созданной вне 1Ф) с карточкой из 1Ф',
  },
};

function fmt(d?: string | null) { return d ? dayjs(d).format('DD.MM.YYYY') : '—'; }

/** The date as exactly as it is known: the ЦПС records some moves only to the
 *  year or month, stored as the first day of it. */
function EventDate({ r }: { r: WorkerHistory }) {
  const p = r.meta?.date_precision;
  if (p === 'year' || p === 'month') {
    return (
      <Tooltip title={p === 'year' ? 'В ЦПС указан только год' : 'В ЦПС указаны только месяц и год'}>
        <span>{dayjs(r.event_date).format(p === 'year' ? 'YYYY' : 'MM.YYYY')}</span>
      </Tooltip>
    );
  }
  return <>{fmt(r.event_date)}</>;
}

/** Dimmed em dash for the many optional columns, so blanks read as blanks. */
function Muted() { return <Typography.Text type="secondary">—</Typography.Text>; }
function cell(v?: string | null) { return v ? <span>{v}</span> : <Muted />; }

type OrgOption = { value: string; label: string };

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Keeps a stored placement selectable after the unit it names has left the
 * catalogue — merged away, or dissolved. The snapshot's own label is offered as
 * an option, keyed by the id when there still is one and by the label itself
 * when there is not, so an old entry can be edited without losing where the
 * person actually sat.
 */
function withSnapshot(options: OrgOption[], id?: string | null, name?: string | null): OrgOption[] {
  if (id) {
    return options.some((o) => o.value === id)
      ? options
      : [{ value: id, label: name ?? 'Вне текущей структуры' }, ...options];
  }
  if (name && !options.some((o) => o.label === name)) {
    return [{ value: name, label: name }, ...options];
  }
  return options;
}

/** Splits a select's value back into the id/name pair the API stores. */
function orgRef(value: string | undefined, options: OrgOption[]) {
  if (!value) return { id: null, name: null };
  const label = options.find((o) => o.value === value)?.label ?? value;
  return UUID_RE.test(value)
    ? { id: value, name: label }
    : { id: null, name: label };
}

/**
 * Titles an entry from what was actually filled in. `title` is required by the
 * API and is what the XLSX export prints, so an entry described purely by its
 * placement still needs a readable one.
 */
function composeTitle(kind: string, meta: WorkerHistoryMeta): string {
  const label = EVENT[kind]?.label ?? kind;
  const where = [
    meta.position_name,
    meta.section_name ?? meta.department_name,
    meta.company_name,
  ].filter(Boolean).join(' · ');
  return where ? `${label}: ${where}` : label;
}

function HistoryDrawer({
  workerId, entry, onClose,
}: { workerId: string; entry: WorkerHistory | null; onClose: () => void }) {
  const [form] = Form.useForm();
  const qc = useQueryClient();
  const isEdit = !!entry;
  const meta = entry?.meta ?? {};

  const departmentId = Form.useWatch<string | undefined>('department_id', form);

  const { data: departments = [] } = useQuery({ queryKey: ['departments'], queryFn: listDepartments });
  const { data: grades = [] } = useQuery({ queryKey: ['grades'], queryFn: listGrades });
  // A department kept only as a label has no id to list sections for.
  const departmentUUID = departmentId && UUID_RE.test(departmentId) ? departmentId : undefined;
  const { data: sections = [] } = useQuery({
    queryKey: ['sections', departmentUUID],
    queryFn: () => listSections(departmentUUID),
    enabled: !!departmentUUID,
  });

  const deptOptions = useMemo(
    () => withSnapshot(departments.map((d) => ({ value: d.id, label: d.name })),
      meta.department_id, meta.department_name),
    [departments, meta.department_id, meta.department_name],
  );
  const sectionOptions = useMemo(
    () => withSnapshot(sections.map((s) => ({ value: s.id, label: s.name })),
      meta.section_id, meta.section_name),
    [sections, meta.section_id, meta.section_name],
  );
  const gradeOptions = useMemo(
    () => withSnapshot(grades.map((g) => ({ value: g.id, label: g.name })),
      meta.grade_id, meta.grade_name),
    [grades, meta.grade_id, meta.grade_name],
  );

  const mut = useMutation({
    mutationFn: (v: HistoryPayload) =>
      isEdit ? updateHistory(workerId, entry!.id, v) : createHistory(workerId, v),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['history', workerId] });
      onClose();
    },
  });

  const submit = async () => {
    const v = await form.validateFields();
    // Names travel with the ids: the server prefers the catalogue, and keeps
    // the label when the id no longer resolves.
    const dept = orgRef(v.department_id, deptOptions);
    const section = orgRef(v.section_id, sectionOptions);
    const grade = orgRef(v.grade_id, gradeOptions);
    const nextMeta: WorkerHistoryMeta = {
      company_name: v.company_name?.trim() || null,
      department_id: dept.id,
      department_name: dept.name,
      section_id: section.id,
      section_name: section.name,
      grade_id: grade.id,
      grade_name: grade.name,
      position_name: v.position_name?.trim() || null,
    };
    mut.mutate({
      event_kind: v.event_kind,
      event_date: (v.event_date as Dayjs).format('YYYY-MM-DD'),
      title: v.title?.trim() || composeTitle(v.event_kind, nextMeta),
      description: v.description?.trim() || null,
      meta: nextMeta,
    });
  };

  return (
    <Drawer
      open width={520} onClose={onClose}
      title={isEdit ? 'Изменить запись' : 'Добавить запись'}
      footer={
        <Space style={{ justifyContent: 'flex-end', width: '100%' }}>
          <Button onClick={onClose}>Отмена</Button>
          <Button type="primary" onClick={submit} loading={mut.isPending}>
            {isEdit ? 'Сохранить' : 'Добавить'}
          </Button>
        </Space>
      }
    >
      <Form
        form={form} layout="vertical"
        initialValues={{
          event_kind: entry?.event_kind ?? 'TRANSFERRED',
          event_date: entry?.event_date ? dayjs(entry.event_date) : dayjs(),
          title: entry?.title,
          description: entry?.description,
          company_name: meta.company_name,
          department_id: meta.department_id ?? meta.department_name ?? undefined,
          section_id: meta.section_id ?? meta.section_name ?? undefined,
          grade_id: meta.grade_id ?? meta.grade_name ?? undefined,
          position_name: meta.position_name,
        }}
      >
        <div style={{ display: 'flex', gap: 16 }}>
          <Form.Item name="event_kind" label="Тип события" style={{ flex: 1 }} rules={[{ required: true }]}>
            <Select options={EVENT_OPTIONS.map(({ value, label }) => ({ value, label }))} />
          </Form.Item>
          <Form.Item name="event_date" label="Дата" style={{ flex: 1 }} rules={[{ required: true, message: 'Укажите дату' }]}>
            <DatePicker format="DD.MM.YYYY" style={{ width: '100%' }} />
          </Form.Item>
        </div>

        <Divider orientation="left" plain style={{ marginTop: 0 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>Расположение после события</Typography.Text>
        </Divider>

        <Form.Item name="company_name" label="Компания">
          <Input placeholder='ЗАО "КОИНОТИ НАВ"' maxLength={200} />
        </Form.Item>
        <Form.Item name="department_id" label="Департамент">
          <Select
            allowClear showSearch optionFilterProp="label" options={deptOptions}
            placeholder="Выберите департамент"
            onChange={() => form.setFieldValue('section_id', undefined)}
          />
        </Form.Item>
        <Form.Item name="section_id" label="Отдел">
          <Select
            allowClear showSearch optionFilterProp="label" options={sectionOptions}
            disabled={!departmentId}
            placeholder={departmentId ? 'Выберите отдел' : 'Сначала выберите департамент'}
          />
        </Form.Item>
        <div style={{ display: 'flex', gap: 16 }}>
          <Form.Item name="grade_id" label="Грейд" style={{ flex: 1 }}>
            <Select allowClear showSearch optionFilterProp="label" options={gradeOptions} placeholder="Выберите грейд" />
          </Form.Item>
          <Form.Item name="position_name" label="Должность" style={{ flex: 1 }}>
            <Input placeholder="Ведущий специалист" maxLength={200} />
          </Form.Item>
        </div>

        <Form.Item
          name="title" label="Описание"
          tooltip="Если оставить пустым, запись будет названа по типу события и должности"
        >
          <Input.TextArea rows={2} maxLength={500} placeholder="Перевод по итогам аттестации" />
        </Form.Item>
        <Form.Item name="description" label="Примечание">
          <Input.TextArea rows={2} placeholder="Основание, номер приказа…" />
        </Form.Item>
      </Form>
    </Drawer>
  );
}

/**
 * «История перемещений» — movements INSIDE the company: hiring, promotions,
 * rotations. Each entry carries the placement it moved the person to, kept as a
 * snapshot on the entry itself rather than read from the worker's current card.
 */
export function HistoryTab({ workerId, canEdit }: { workerId: string; canEdit: boolean }) {
  const qc = useQueryClient();
  const [drawer, setDrawer] = useState<{ open: boolean; entry: WorkerHistory | null }>({
    open: false, entry: null,
  });

  const { data: rows = [] } = useQuery({
    queryKey: ['history', workerId], queryFn: () => listHistory(workerId),
  });

  const remove = useMutation({
    mutationFn: (id: string) => deleteHistory(workerId, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['history', workerId] }),
  });

  const columns: ColumnsType<WorkerHistory> = [
    { title: 'Дата', dataIndex: 'event_date', key: 'date', width: 110, render: (_, r) => <EventDate r={r} /> },
    {
      title: 'Событие', dataIndex: 'event_kind', key: 'kind', width: 140,
      render: (v: string, r) => (
        <div>
          <Tag color={EVENT[v]?.color ?? 'default'}>{EVENT[v]?.label ?? v}</Tag>
          {r.source && SOURCE[r.source] && (
            <Tooltip title={SOURCE[r.source].hint}>
              <Typography.Text type="secondary" style={{ display: 'block', fontSize: 11, marginTop: 2 }}>
                {SOURCE[r.source].label}
              </Typography.Text>
            </Tooltip>
          )}
        </div>
      ),
    },
    { title: 'Компания', key: 'company', width: 150, ellipsis: true, render: (_, r) => cell(r.meta?.company_name) },
    { title: 'Департамент', key: 'department', width: 200, ellipsis: true, render: (_, r) => cell(r.meta?.department_name) },
    { title: 'Отдел', key: 'section', width: 180, ellipsis: true, render: (_, r) => cell(r.meta?.section_name) },
    { title: 'Грейд', key: 'grade', width: 160, ellipsis: true, render: (_, r) => cell(r.meta?.grade_name) },
    { title: 'Должность', key: 'position', width: 190, ellipsis: true, render: (_, r) => cell(r.meta?.position_name) },
    {
      title: 'Описание', key: 'title', width: 260,
      render: (_, r) => (
        <Tooltip title={r.description ? <span style={{ whiteSpace: 'pre-line' }}>{r.description}</span> : undefined}>
          <div>
            <div>{r.title}</div>
            {r.description && (
              <Typography.Text type="secondary" ellipsis style={{ fontSize: 12 }}>
                {r.description}
              </Typography.Text>
            )}
          </div>
        </Tooltip>
      ),
    },
    ...(canEdit ? [{
      key: 'actions', width: 88, fixed: 'right' as const,
      render: (_: unknown, r: WorkerHistory) => (
        <Space size={0}>
          <Button type="text" size="small" icon={<EditOutlined />}
            onClick={() => setDrawer({ open: true, entry: r })} />
          <Popconfirm title="Удалить запись?" okText="Да" cancelText="Нет"
            onConfirm={() => remove.mutate(r.id)}>
            <Button type="text" size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    }] : []),
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {canEdit && (
        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <Button icon={<PlusOutlined />} onClick={() => setDrawer({ open: true, entry: null })}>
            Добавить запись
          </Button>
        </div>
      )}
      <Table
        rowKey="id" size="small" columns={columns} dataSource={rows} pagination={false}
        scroll={{ x: 1300 }}
        locale={{ emptyText: <Empty description="История пуста" /> }}
      />
      {drawer.open && (
        <HistoryDrawer
          workerId={workerId} entry={drawer.entry}
          onClose={() => setDrawer({ open: false, entry: null })}
        />
      )}
    </Space>
  );
}
