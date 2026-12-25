import { useEffect, useMemo, useState } from 'react';
import { Alert, Form, Input, InputNumber, Modal, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { serverMessage } from '../../api/client';
import { formGroupSet, listGroupCampaigns } from '../../api/learningGroups';
import type { GroupCampaign, GroupSet } from '../../types';
import { CampaignStatusColor, CampaignStatusLabel } from '../../types';

const { Text } = Typography;

/** Creates a set of groups, or forms the given one again. */
export function FormGroupSetModal({ open, set, onClose, onFormed }: {
  open: boolean;
  set?: GroupSet;
  onClose: () => void;
  onFormed: (s: GroupSet) => void;
}) {
  const qc = useQueryClient();
  const [msg, ctx] = message.useMessage();
  const [form] = Form.useForm<{ title: string; group_size: number }>();
  // null until HR touches the checkboxes: the default selection applies.
  const [picked, setPicked] = useState<string[] | null>(null);

  const { data: campaigns = [], isLoading, isError } = useQuery({
    queryKey: ['group-campaigns'],
    queryFn: listGroupCampaigns,
    enabled: open,
    staleTime: 0,
  });

  const isTaken = (c: GroupCampaign) => !!c.set_id && c.set_id !== set?.id;
  const selected = useMemo(() => {
    const available = campaigns.filter((c) => c.ready && !(c.set_id && c.set_id !== set?.id));
    if (picked) return available.filter((c) => picked.includes(c.id));
    return set ? available.filter((c) => c.set_id === set.id) : available;
  }, [campaigns, picked, set]);

  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    setPicked(null);
  }
  useEffect(() => {
    if (!open) return;
    form.setFieldsValue({ title: set?.title ?? '', group_size: set?.group_size ?? 12 });
    // Only on opening: a refetch of the set must not wipe what is being typed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const save = useMutation({
    mutationFn: (v: { title: string; group_size: number }) =>
      formGroupSet({ ...v, period_ids: selected.map((c) => c.id) }, set?.id),
    onSuccess: (s) => {
      qc.setQueryData(['group-set', s.id], s);
      qc.invalidateQueries({ queryKey: ['group-sets'] });
      qc.invalidateQueries({ queryKey: ['group-campaigns'] });
      qc.invalidateQueries({ queryKey: ['group-set-journal', s.id] });
      onFormed(s);
    },
    onError: (e) => msg.error(serverMessage(e, 'Не удалось сформировать группы')),
  });

  // Campaigns of the set that went back under review: forming now leaves them out.
  const dropped = campaigns.filter((c) => !!set && c.set_id === set.id && !c.ready);
  const people = selected.reduce((n, c) => n + c.ranked, 0);

  return (
    <Modal
      open={open}
      title={set ? 'Сформировать группы заново' : 'Новые группы обучения'}
      onCancel={onClose}
      onOk={() => form.submit()}
      okText={set ? 'Сформировать заново' : 'Сформировать группы'}
      okButtonProps={{ disabled: people === 0 }}
      confirmLoading={save.isPending}
      cancelText="Отмена"
      width={760}
      forceRender
    >
      {ctx}
      {set && (
        <Alert
          type="warning" showIcon style={{ marginBottom: 16 }}
          message={set.confirmed_at
            ? 'Распределение сбросится: перемещения вручную и подтверждение групп пропадут.'
            : 'Распределение сбросится: перемещения вручную пропадут.'}
          description={dropped.length > 0
            && `Участники не попадут в группы, пока результаты не подтверждены: ${dropped.map((c) => `«${c.title}»`).join(', ')}`}
        />
      )}
      <Form form={form} layout="vertical" requiredMark={false} onFinish={(v) => save.mutate(v)}>
        <div style={{ display: 'flex', gap: 16 }}>
          <Form.Item
            name="title" label="Название" style={{ flex: 1 }}
            rules={[{ required: true, whitespace: true, message: 'Укажите название' }]}
          >
            <Input placeholder="Например: Головной офис, весна 2026" maxLength={200} />
          </Form.Item>
          <Form.Item name="group_size" label="Человек в группе" rules={[{ required: true, message: 'Укажите размер' }]}>
            <InputNumber min={1} max={100} precision={0} style={{ width: 140 }} />
          </Form.Item>
        </div>
      </Form>

      <Text strong style={{ display: 'block', marginBottom: 8 }}>Кампании ассессмента</Text>
      <Table<GroupCampaign>
        rowKey="id" size="small" loading={isLoading} dataSource={campaigns}
        pagination={false} scroll={{ y: 320 }}
        locale={{ emptyText: isError ? 'Не удалось загрузить кампании' : 'Кампаний с участниками пока нет' }}
        rowSelection={{
          selectedRowKeys: selected.map((c) => c.id),
          onChange: (keys) => setPicked(keys as string[]),
          getCheckboxProps: (c) => ({ disabled: !c.ready || isTaken(c), 'aria-label': c.title }),
        }}
        columns={[
          {
            title: 'Кампания', key: 'title',
            render: (_, c) => (
              <>
                <Text type={!c.ready || isTaken(c) ? 'secondary' : undefined}>{c.title}</Text>
                {!c.ready && <Reason>Сначала подтвердите результаты</Reason>}
                {isTaken(c) && <Reason>Уже входит в «{c.set_title}»</Reason>}
              </>
            ),
          },
          {
            title: 'Статус', key: 'status', width: 140,
            render: (_, c) => <Tag color={CampaignStatusColor[c.status]}>{CampaignStatusLabel[c.status]}</Tag>,
          },
          {
            title: 'С оценками асессоров', key: 'ranked', width: 180, align: 'right',
            render: (_, c) => <span style={{ fontVariantNumeric: 'tabular-nums' }}>{c.ranked} из {c.people}</span>,
          },
        ]}
      />
      <Text type="secondary" style={{ display: 'block', marginTop: 12 }}>
        В группы попадут {people} чел. Порядок — по среднему баллу асессоров, от низкого к высокому.
      </Text>
    </Modal>
  );
}

function Reason({ children }: { children: React.ReactNode }) {
  return <Text type="secondary" style={{ display: 'block', fontSize: 12 }}>{children}</Text>;
}
