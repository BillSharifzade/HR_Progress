import { Card, Empty, Tabs, Typography } from 'antd';

import { PageHeader } from '../../components/PageHeader';
import { useAuth } from '../../auth/useAuth';
import { AssessmentTab } from '../workers/profile/AssessmentTab';

const { Text } = Typography;

/**
 * «Мои результаты» — everything the employee RECEIVED, kept apart by source
 * (as agreed with ДЧР, 01.12.2026):
 *   - competency marks from published assessment campaigns (this platform);
 *   - feedback on training and learning-test results — they come from AtS
 *     Digital and appear here once that integration exists.
 * Marks the user GIVES are in «Оценка сотрудников».
 */
export function MyResultsPage() {
  const { user } = useAuth();
  if (!user) return null;

  return (
    <>
      <PageHeader
        title="Мои результаты"
        subtitle="Ваши итоги: оценка компетенций, обратная связь по обучению, результаты тестирования"
      />
      <Tabs
        items={[
          {
            key: 'competencies',
            label: 'Оценка компетенций',
            children: (
              <AssessmentTab workerId={user.id} departmentId={null} lastAssessmentAt={null} />
            ),
          },
          {
            key: 'training',
            label: 'Обратная связь по обучению',
            children: (
              <Card size="small">
                <Empty
                  description={
                    <Text type="secondary">
                      Отзывы тренеров и наставников о пройденном обучении будут приходить из AtS Digital. Раздел
                      заработает после интеграции.
                    </Text>
                  }
                />
              </Card>
            ),
          },
          {
            key: 'tests',
            label: 'Результаты тестирования',
            children: (
              <Card size="small">
                <Empty
                  description={
                    <Text type="secondary">
                      Баллы учебных тестов будут приходить из AtS Digital и показываться отдельно от оценки
                      компетенций — они не входят в матрицу. Раздел заработает после интеграции.
                    </Text>
                  }
                />
              </Card>
            ),
          },
        ]}
      />
    </>
  );
}
