import { useState } from 'react';
import dayjs, { type Dayjs } from 'dayjs';
import {
  Button, Checkbox, DatePicker, Drawer, Empty, Form, Input, Popconfirm, Space, Table, Tooltip, Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, EditOutlined, InfoCircleOutlined, PlusOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  createExperience, deleteExperience, listExperience, updateExperience,
  type ExperiencePayload,
} from '../../../api/workers';
import type { WorkerExperience } from '../../../types';

/** A note that is nothing but years: «2012–2016», «10.2018–10.2019», «2020–н.в.». */
const YEARS_RE = /^\s*((?:\d{1,2}\.)?(?:19|20)\d\d)(?:\s*[–—-]\s*((?:\d{1,2}\.)?(?:19|20)\d\d|н\.?\s*в\.?|наст\S*(?:\s+вр\S*)?))?\s*$/i;

/**
 * The period and the note as the table shows them. The questionnaire gave
 * most periods only as years, which the importer keeps as the first line of
 * the note rather than inventing dates; those years belong in «Период».
 */
function periodAndNote(r: WorkerExperience): { period: string | null; note: string | null } {
  const note = r.description?.trim() || null;
  if (r.started_on || r.ended_on) {
    const fmt = r.date_precision === 'year' ? 'YYYY' : 'MM.YYYY';
    const from = r.started_on ? dayjs(r.started_on).format(fmt) : '…';
    const to = r.ended_on ? dayjs(r.ended_on).format(fmt) : 'по н.в.';
    // A one-year job («2025») is stored as 2025–2025.
    return { period: from === to ? from : `${from} — ${to}`, note };
  }
  if (!note) return { period: null, note: null };
  const [first, ...rest] = note.split('\n');
  const m = YEARS_RE.exec(first);
  if (!m) return { period: null, note };
  const end = m[2] ? (/^\d/.test(m[2]) ? m[2] : 'по н.в.') : null;
  return { period: end ? `${m[1]} — ${end}` : m[1], note: rest.join('\n').trim() || null };
}

function ExperienceDrawer({
  workerId, entry, onClose,
}: { workerId: string; entry: WorkerExperience | null; onClose: () => void }) {
  const [form] = Form.useForm();
  const qc = useQueryClient();
  const isEdit = !!entry;
  // A period the employee gave only as years is edited as years, so saving
  // the card does not turn «2012» into «01.2012».
  const yearsOnly = Form.useWatch('years_only', form) as boolean | undefined;
  const picker = yearsOnly ? 'year' : 'month';
  const fmt = yearsOnly ? 'YYYY' : 'MM.YYYY';

  const mut = useMutation({
    mutationFn: (v: ExperiencePayload) =>
      isEdit ? updateExperience(workerId, entry!.id, v) : createExperience(workerId, v),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['worker-experience', workerId] });
      onClose();
    },
  });

  const submit = async () => {
    const v = await form.validateFields();
    const day = (d: Dayjs | null) =>
      d ? (v.years_only ? d.startOf('year') : d.startOf('month')).format('YYYY-MM-DD') : null;
    mut.mutate({
      company: v.company,
      position: v.position || null,
      started_on: day(v.started_on),
      ended_on: day(v.ended_on),
      date_precision: v.years_only ? 'year' : 'month',
      description: v.description || null,
    });
  };

  return (
    <Drawer
      open width={460} onClose={onClose}
      title={isEdit ? 'Изменить место работы' : 'Добавить место работы'}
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
        initialValues={entry ? {
          company: entry.company,
          position: entry.position,
          started_on: entry.started_on ? dayjs(entry.started_on) : null,
          ended_on: entry.ended_on ? dayjs(entry.ended_on) : null,
          years_only: entry.date_precision === 'year',
          description: entry.description,
        } : { years_only: false }}
      >
        <Form.Item name="company" label="Компания" rules={[{ required: true, message: 'Укажите компанию' }]}>
          <Input placeholder='ЗАО "Пример"' />
        </Form.Item>
        <Form.Item name="position" label="Должность">
          <Input placeholder="Ведущий специалист" />
        </Form.Item>
        <Space size="middle" style={{ display: 'flex' }}>
          <Form.Item name="started_on" label="Начало" style={{ flex: 1 }}>
            <DatePicker picker={picker} format={fmt} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item
            name="ended_on" label="Окончание" style={{ flex: 1 }}
            dependencies={['started_on']}
            rules={[({ getFieldValue }) => ({
              validator(_, value: Dayjs | null) {
                const start = getFieldValue('started_on') as Dayjs | null;
                const unit = form.getFieldValue('years_only') ? 'year' : 'month';
                if (!value || !start || !value.isBefore(start, unit)) return Promise.resolve();
                return Promise.reject(new Error('Раньше начала'));
              },
            })]}
          >
            <DatePicker picker={picker} format={fmt} style={{ width: '100%' }} placeholder="по наст. время" />
          </Form.Item>
        </Space>
        <Form.Item name="years_only" valuePropName="checked" style={{ marginTop: -8 }}>
          <Checkbox>Известны только годы</Checkbox>
        </Form.Item>
        <Form.Item name="description" label="Примечание">
          <Input.TextArea rows={3} placeholder="Обязанности, достижения…" />
        </Form.Item>
        {entry?.raw_text && (
          <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginBottom: 0, whiteSpace: 'pre-line' }}>
            Исходный текст анкеты: «{entry.raw_text}»
          </Typography.Paragraph>
        )}
      </Form>
    </Drawer>
  );
}

/**
 * «Опыт работы» — employment before the company, from the questionnaire's
 * free-text answer. Rows split out by the importer keep their original
 * fragment in `raw_text`, so a wrong split is visible and fixable.
 */
export function ExperienceTab({ workerId, canEdit }: { workerId: string; canEdit: boolean }) {
  const qc = useQueryClient();
  const [drawer, setDrawer] = useState<{ open: boolean; entry: WorkerExperience | null }>({
    open: false, entry: null,
  });

  const { data: rows = [] } = useQuery({
    queryKey: ['worker-experience', workerId],
    queryFn: () => listExperience(workerId),
  });

  const remove = useMutation({
    mutationFn: (id: string) => deleteExperience(workerId, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['worker-experience', workerId] }),
  });

  const columns: ColumnsType<WorkerExperience> = [
    {
      title: 'Компания', dataIndex: 'company', key: 'company',
      render: (v: string, r) => (
        <Space size={6}>
          <span style={{ fontWeight: 500 }}>{v}</span>
          {(r.source === 'form' || r.source === 'reviewed') && r.raw_text && (
            <Tooltip
              title={<span style={{ whiteSpace: 'pre-line' }}>{`Из анкеты: «${r.raw_text}»`}</span>}
              styles={{ root: { maxWidth: 520 } }}
            >
              <InfoCircleOutlined style={{ opacity: 0.45 }} />
            </Tooltip>
          )}
        </Space>
      ),
    },
    {
      title: 'Должность', dataIndex: 'position', key: 'position',
      render: (v) => v ?? <Typography.Text type="secondary">—</Typography.Text>,
    },
    {
      title: 'Период', key: 'period', width: 170,
      render: (_, r) => periodAndNote(r).period ?? <Typography.Text type="secondary">—</Typography.Text>,
    },
    {
      title: 'Примечание', key: 'description',
      render: (_, r) => {
        const note = periodAndNote(r).note;
        return note
          ? <span style={{ whiteSpace: 'pre-line' }}>{note}</span>
          : <Typography.Text type="secondary">—</Typography.Text>;
      },
    },
    ...(canEdit ? [{
      key: 'actions', width: 88,
      render: (_: unknown, r: WorkerExperience) => (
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
            Добавить место работы
          </Button>
        </div>
      )}
      <Table
        rowKey="id" size="small" columns={columns} dataSource={rows} pagination={false}
        locale={{ emptyText: <Empty description="Опыт работы не указан" /> }}
      />
      {drawer.open && (
        <ExperienceDrawer
          workerId={workerId} entry={drawer.entry}
          onClose={() => setDrawer({ open: false, entry: null })}
        />
      )}
    </Space>
  );
}
