import { useState } from 'react';
import { Button, Card, Tooltip, Typography, theme as antdTheme } from 'antd';
import { LockOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';

import { getWorkerCPS } from '../../../api/workers';
import { Field } from '../../../components/Field';

const SHOWN = 5;

/** One block of the approved ЦПС: one item per line, long lists folded. */
function Items({ text }: { text: string | null }) {
  const { token } = antdTheme.useToken();
  const [open, setOpen] = useState(false);
  const items = (text ?? '').split('\n').map((s) => s.trim()).filter(Boolean);
  if (items.length === 0) return null;
  if (items.length === 1) return <span style={{ whiteSpace: 'pre-line', overflowWrap: 'anywhere' }}>{items[0]}</span>;
  const shown = open ? items : items.slice(0, SHOWN);
  return (
    <div>
      <ul style={{ margin: 0, paddingLeft: 18, color: token.colorText }}>
        {shown.map((it, i) => (
          <li key={i} style={{ marginBottom: 2, whiteSpace: 'pre-line', overflowWrap: 'anywhere' }}>{it}</li>
        ))}
      </ul>
      {items.length > SHOWN && (
        <Button type="link" size="small" style={{ padding: 0, height: 'auto' }} onClick={() => setOpen(!open)}>
          {open ? 'Свернуть' : `Показать все (${items.length})`}
        </Button>
      )}
    </div>
  );
}

/**
 * The approved ЦПС: ДЧР's view of the person — strengths, weaknesses,
 * artifacts, development notes. Read-only (the approved file is the master)
 * and rendered only for those the server lets see it: HR and the person's
 * leadership. For everyone else, and for people without a ЦПС, it is absent.
 */
export function CPSCard({ workerId }: { workerId: string }) {
  const { data: cps } = useQuery({
    queryKey: ['worker-cps', workerId],
    queryFn: () => getWorkerCPS(workerId),
  });
  if (!cps) return null;

  const approved = new Date(cps.approved_on + 'T00:00:00').toLocaleDateString('ru-RU');
  return (
    <Card
      title="ЦПС · утверждённый профиль"
      size="small"
      extra={
        <Tooltip title="Видят HR и руководители сотрудника. Сам сотрудник и коллеги этот блок не видят.">
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            <LockOutlined /> Ограниченный доступ
          </Typography.Text>
        </Tooltip>
      }
      styles={{ body: { paddingTop: 4 } }}
    >
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        Утверждено ДЧР {approved} · {cps.source_file}
      </Typography.Text>
      <Field label="Сильные стороны" editing={false} control={null} value={cps.strengths ? <Items text={cps.strengths} /> : null} />
      <Field label="Слабые стороны" editing={false} control={null} value={cps.weaknesses ? <Items text={cps.weaknesses} /> : null} />
      <Field label="Артефакты" editing={false} control={null} value={cps.artifacts ? <Items text={cps.artifacts} /> : null} />
      <Field label="Развитие" editing={false} control={null} value={cps.development_notes ? <Items text={cps.development_notes} /> : null} />
    </Card>
  );
}
