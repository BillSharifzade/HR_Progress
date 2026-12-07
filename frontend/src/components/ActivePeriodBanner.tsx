import { useEffect } from 'react';
import { App, Button, theme } from 'antd';
import { BellOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import dayjs from 'dayjs';

import { getMyAssessmentTodo } from '../api/competency';
import { useAuth } from '../auth/useAuth';

const SESSION_KEY_PREFIX = 'assessment-todo-toast-shown:';

/**
 * The assessor notification: once per session, if the user still has people
 * to score in a campaign that is collecting marks, a toast says how many and
 * by when. The «Оценка сотрудников» badge in AppShell keeps the live count.
 */
export function ActivePeriodNotifier() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const { notification } = App.useApp();
  const { token } = theme.useToken();

  const { data: todo } = useQuery({
    queryKey: ['assessment-todo'],
    queryFn: getMyAssessmentTodo,
    enabled: !!user,
  });

  const pending = (todo?.periods ?? []).filter((p) => p.pending_cells > 0);
  const people = pending.reduce((n, p) => n + p.pending_employees, 0);

  useEffect(() => {
    if (!user || pending.length === 0) return;
    const key = `${SESSION_KEY_PREFIX}${user.id}`;
    if (sessionStorage.getItem(key)) return;
    sessionStorage.setItem(key, '1');

    const first = pending[0];
    const lead =
      pending.length === 1
        ? `Ожидают вашей оценки: ${first.pending_employees} — «${first.title}»`
        : `Ожидают вашей оценки: ${people} в ${pending.length} кампаниях`;
    const due = `Срок — до ${dayjs(first.period_end).format('DD.MM.YYYY')}.`;

    notification.open({
      key: 'assessment-todo', // dedupe in case StrictMode double-fires
      message: lead,
      description: `Не выставлено оценок: ${pending.reduce((n, p) => n + p.pending_cells, 0)}. ${due}`,
      icon: <BellOutlined style={{ color: token.colorPrimary }} />,
      btn: (
        <Button
          type="primary"
          size="small"
          onClick={() => {
            notification.destroy('assessment-todo');
            navigate(pending.length === 1 ? `/assessments/${first.period_id}` : '/assessments');
          }}
        >
          Перейти к оценке
        </Button>
      ),
      duration: 8,
      placement: 'topRight',
    });
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id, pending.length]);

  return null;
}
