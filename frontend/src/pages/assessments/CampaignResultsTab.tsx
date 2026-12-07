import { useMemo, useState } from 'react';
import { Button, Card, Empty, Progress, Segmented, Space, Spin, Statistic, Table, Tooltip, Typography, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ReloadOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router-dom';

import { getPeriodResults, recomputePeriod } from '../../api/competency';
import type { PeriodResultCell, PeriodResults } from '../../types';
import { MarkTag, VoicesBreakdown } from '../../components/Mark';

const { Text } = Typography;

type Row = PeriodResults['rows'][number];
type Filter = 'all' | 'incomplete' | 'divergent' | 'below';

/**
 * «Результаты» of a campaign: what HR checks before confirming. Every assessee
 * × criterion with its matrix mark (dashed = not every assigned assessor has
 * scored yet), the voices behind it and the divergence flag.
 */
export function CampaignResultsTab({ pid }: { pid: string }) {
  const qc = useQueryClient();
  const [msg, ctx] = message.useMessage();
  const [filter, setFilter] = useState<Filter>('all');
  const { data, isLoading } = useQuery({ queryKey: ['period-results', pid], queryFn: () => getPeriodResults(pid) });

  const recompute = useMutation({
    mutationFn: () => recomputePeriod(pid),
    onSuccess: (r) => {
      msg.success(`Пересчитано: в матрице ${r.consolidated} оценок`);
      qc.invalidateQueries({ queryKey: ['period-results', pid] });
    },
    onError: () => msg.error('Не удалось пересчитать'),
  });

  const rows = useMemo(() => {
    const all = data?.rows ?? [];
    const below = (c: PeriodResultCell) => {
      const min = data?.competencies.find((x) => x.competency_id === c.competency_id)?.min_score ?? c.required_min;
      return c.final && c.mark != null && min != null && c.mark < min;
    };
    switch (filter) {
      case 'incomplete':
        return all.filter((r) => r.cells.some((c) => !c.final));
      case 'divergent':
        return all.filter((r) => r.cells.some((c) => c.divergent));
      case 'below':
        return all.filter((r) => r.cells.some(below));
    }
    return all;
  }, [data, filter]);

  if (isLoading || !data) {
    return (
      <div style={{ textAlign: 'center', padding: 40 }}>
        <Spin />
      </div>
    );
  }

  const peopleDone = data.rows.filter((r) => r.cells.length > 0 && r.cells.every((c) => c.final)).length;
  const divergentCells = data.rows.reduce((n, r) => n + r.cells.filter((c) => c.divergent).length, 0);
  const pct = data.cells_total ? Math.round((data.cells_final / data.cells_total) * 100) : 0;

  const columns: ColumnsType<Row> = [
    {
      title: 'Сотрудник',
      key: 'name',
      fixed: 'left',
      width: 240,
      render: (_, r) => (
        <div>
          <Link to={`/workers/${r.employee.id}`}>{r.employee.full_name}</Link>
          <Text type="secondary" style={{ display: 'block', fontSize: 11 }}>
            {[r.employee.grade_name, r.employee.department_name].filter(Boolean).join(' · ')}
          </Text>
        </div>
      ),
    },
    {
      title: 'Готово',
      key: 'done',
      width: 80,
      align: 'center',
      render: (_, r) => {
        const done = r.cells.filter((c) => c.final).length;
        return (
          <Text type={done === r.cells.length ? 'success' : 'secondary'} style={{ fontVariantNumeric: 'tabular-nums' }}>
            {done}/{r.cells.length}
          </Text>
        );
      },
    },
    ...data.competencies.map((comp) => ({
      title: (
        <Tooltip title={comp.name}>
          <div style={{ fontSize: 11, lineHeight: 1.2, maxHeight: 42, overflow: 'hidden' }}>{comp.name}</div>
        </Tooltip>
      ),
      key: comp.competency_id,
      width: 104,
      align: 'center' as const,
      render: (_: unknown, r: Row) => {
        const c = r.cells.find((x) => x.competency_id === comp.competency_id);
        if (!c || c.mark == null) {
          return c && c.assessors_required > 0 ? (
            <Tooltip title={`Оценили ${c.assessors_scored} из ${c.assessors_required} ассессоров`}>
              <Text type="secondary" style={{ fontSize: 12 }}>
                0/{c.assessors_required}
              </Text>
            </Tooltip>
          ) : (
            <Text type="secondary">—</Text>
          );
        }
        return (
          <MarkTag
            mark={c.mark}
            requiredMin={comp.min_score ?? c.required_min}
            divergent={c.divergent}
            provisional={!c.final}
            tooltip={
              <VoicesBreakdown
                voices={c.voices}
                mark={c.mark}
                divergent={c.divergent}
                extra={
                  c.assessors_required > 0 && (
                    <div style={{ marginTop: 4 }}>
                      Ассессоры: оценили {c.assessors_scored} из {c.assessors_required}
                      {!c.final && ' — оценка предварительная'}
                    </div>
                  )
                }
              />
            }
          />
        );
      },
    })),
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {ctx}
      <Card size="small">
        <Space size={40} wrap align="center">
          <Statistic title="Оценок в матрице" value={data.cells_final} suffix={`/ ${data.cells_total}`} />
          <div style={{ width: 200 }}>
            <Text type="secondary" style={{ fontSize: 12 }}>
              Готовность
            </Text>
            <Progress percent={pct} size="small" />
          </div>
          <Statistic title="Сотрудников оценено полностью" value={peopleDone} suffix={`/ ${data.rows.length}`} />
          <Statistic title="Расхождений > 4 баллов" value={divergentCells} />
          <Tooltip title="Заново вывести итоговые оценки из выставленных — после смены ассессоров, участников или критериев это происходит автоматически">
            <Button icon={<ReloadOutlined />} loading={recompute.isPending} onClick={() => recompute.mutate()}>
              Пересчитать
            </Button>
          </Tooltip>
        </Space>
      </Card>
      <Segmented<Filter>
        value={filter}
        onChange={setFilter}
        options={[
          { value: 'all', label: 'Все' },
          { value: 'incomplete', label: 'Не завершены' },
          { value: 'divergent', label: 'С расхождениями' },
          { value: 'below', label: 'Ниже минимума' },
        ]}
      />
      <Table
        rowKey={(r) => r.employee.id}
        size="small"
        dataSource={rows}
        columns={columns}
        pagination={rows.length > 50 ? { pageSize: 50 } : false}
        scroll={{ x: 320 + data.competencies.length * 104 }}
        locale={{ emptyText: <Empty description={filter === 'all' ? 'В кампании нет участников' : 'Таких нет'} /> }}
      />
      <Text type="secondary" style={{ fontSize: 12 }}>
        Итог = среднее голосов: ассессоры сотрудника (одним голосом — среднее их оценок), руководитель отдела,
        руководитель департамента, руководитель ДЧР. Оценка попадает в матрицу, когда её выставили все назначенные
        сотруднику ассессоры; пунктир — пока нет. Цвет — сравнение с проходным баллом критерия или минимумом матрицы
        для грейда.
      </Text>
    </Space>
  );
}
