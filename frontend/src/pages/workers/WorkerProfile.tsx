import { useState } from 'react';
import type { Dayjs } from 'dayjs';
import dayjs from 'dayjs';
import {
  Alert, Avatar, Button, Card, DatePicker,
  Form, Input, InputNumber, Popconfirm, Select, Space, Tag, Tabs, Tooltip, Typography,
  theme as antdTheme,
} from 'antd';
import {
  CheckOutlined, CloseOutlined, EditOutlined,
  SafetyCertificateOutlined, UserOutlined,
} from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from 'react-router-dom';

import {
  getWorker, updateWorker, activateWorker, deactivateWorker,
  listSections,
  type UpdateWorkerPayload,
} from '../../api/workers';
import { listDepartments, listGrades } from '../../api/competency';
import type { UserRole } from '../../types';
import { UserRoleLabel } from '../../types';
import { useAuth } from '../../auth/useAuth';
import { canEditWorkers } from '../../auth/permissions';
import { PageSkeleton } from '../../components/PageSkeleton';
import { PageHeader } from '../../components/PageHeader';
import { Field } from '../../components/Field';
import { CPSCard } from './profile/CPSCard';
import { DigitalProfileCard } from './profile/DigitalProfileCard';
import { LanguagesCard } from './profile/LanguagesCard';
import { ExperienceTab } from './profile/ExperienceTab';
import { HistoryTab } from './profile/HistoryTab';
import { SurveyTab } from './profile/SurveyTab';
import { CertificationsTab } from './profile/CertificationsTab';
import { AssessmentTab } from './profile/AssessmentTab';

const GRADE_COLORS: Record<number, string> = {
  1: 'default', 2: 'geekblue', 3: 'cyan', 4: 'green', 5: 'orange',
};
function tenure(hiredAt: string) {
  const y = dayjs().diff(dayjs(hiredAt), 'year');
  const m = dayjs().diff(dayjs(hiredAt).add(y, 'year'), 'month');
  return [y > 0 && `${y} г.`, m > 0 && `${m} мес.`].filter(Boolean).join(' ') || '< 1 мес.';
}
function fmt(d?: string | null) { return d ? dayjs(d).format('DD.MM.YYYY') : '—'; }

/** Why a card is inactive, for the tag tooltip and the banner. */
function deactivationText(w: { deactivated_at?: string | null; deactivation_source?: string | null }) {
  const when = w.deactivated_at ? ` с ${fmt(w.deactivated_at)}` : '';
  if (w.deactivation_source === 'onef') {
    return `Карточка неактивна${when}: сотрудника нет в выгрузке 1Ф (уволен или переведён в организацию вне платформы). История и результаты сохранены; если сотрудник снова появится в 1Ф, карточка активируется автоматически.`;
  }
  return `Карточка деактивирована вручную${when}. История и результаты сохранены.`;
}

// ─── Main ────────────────────────────────────────────────────────────────────
export function WorkerProfile() {
  const { token } = antdTheme.useToken();
  const { id } = useParams<{ id: string }>();
  const qc = useQueryClient();
  const { user } = useAuth();
  const canEdit = canEditWorkers(user);
  const [form] = Form.useForm();
  const [isEditing, setIsEditing] = useState(false);
  const [editDeptId, setEditDeptId] = useState<string | undefined>();
  const [tab, setTab] = useState('profile');
  const navigate = useNavigate();

  const { data: worker, isLoading } = useQuery({
    queryKey: ['worker', id], queryFn: () => getWorker(id!), enabled: !!id,
  });
  const { data: departments = [] } = useQuery({ queryKey: ['departments'], queryFn: listDepartments });
  const { data: grades = [] } = useQuery({ queryKey: ['grades'], queryFn: listGrades });
  const { data: sections = [] } = useQuery({
    queryKey: ['sections', editDeptId],
    queryFn: () => listSections(editDeptId),
    enabled: isEditing && !!editDeptId,
  });

  const saveMut = useMutation({
    mutationFn: (payload: UpdateWorkerPayload) => updateWorker(id!, payload),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['worker', id] });
      qc.invalidateQueries({ queryKey: ['workers'] });
      setIsEditing(false);
    },
  });

  const toggleActive = useMutation({
    mutationFn: () => (worker?.is_active ? deactivateWorker(id!) : activateWorker(id!)),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['worker', id] });
      qc.invalidateQueries({ queryKey: ['workers'] });
    },
  });

  const startEdit = () => {
    if (!worker) return;
    form.setFieldsValue({
      full_name: worker.full_name,
      email: worker.email,
      personnel_number: worker.personnel_number,
      birth_date: worker.birth_date ? dayjs(worker.birth_date) : null,
      hired_at: worker.hired_at ? dayjs(worker.hired_at) : null,
      department_id: worker.department_id,
      section_id: worker.section_id,
      grade_id: worker.grade_id,
      position: worker.position,
      specialization: worker.specialization,
      telegram_id: worker.telegram_id,
      hobbies: worker.hobbies,
    });
    setEditDeptId(worker.department_id ?? undefined);
    setIsEditing(true);
  };

  const cancelEdit = () => { form.resetFields(); setIsEditing(false); };

  const handleSave = async () => {
    const v = await form.validateFields();
    saveMut.mutate({
      full_name: v.full_name,
      email: v.email || null,
      personnel_number: v.personnel_number || null,
      birth_date: v.birth_date ? (v.birth_date as Dayjs).format('YYYY-MM-DD') : null,
      department_id: v.department_id || null,
      section_id: v.section_id || null,
      grade_id: v.grade_id || null,
      position: v.position || null,
      specialization: v.specialization || null,
      telegram_id: v.telegram_id || null,
      hired_at: v.hired_at ? (v.hired_at as Dayjs).format('YYYY-MM-DD') : null,
      hobbies: v.hobbies || null,
    });
  };

  if (isLoading) return <PageSkeleton type="profile" />;
  if (!worker) return null;

  const subtitle = (
    <Space size={4} split={<span style={{ color: token.colorTextQuaternary }}>·</span>}>
      <Link to="/workers" style={{ color: 'inherit' }}>Сотрудники</Link>
      <span>{worker.full_name}</span>
    </Space>
  );

  const titleNode = isEditing ? (
    <Form.Item name="full_name" noStyle rules={[{ required: true }]}>
      <Input style={{ fontSize: 22, fontWeight: 600, width: 360 }} size="large" />
    </Form.Item>
  ) : (
    <Space align="center" wrap size={8}>
      <span>{worker.full_name}</span>
      {worker.is_active ? (
        <Tag color="success">Активен</Tag>
      ) : (
        <Tooltip title={deactivationText(worker)}>
          <Tag>Неактивен{worker.deactivation_source === 'onef' ? ' · нет в 1Ф' : ''}</Tag>
        </Tooltip>
      )}
      {worker.grade_name && (
        <Tag color={GRADE_COLORS[worker.grade_level ?? 0] ?? 'default'}>{worker.grade_name}</Tag>
      )}
    </Space>
  );

  const headerExtra = !canEdit ? null : isEditing ? (
    <Space className="edit-btn-group">
      <Button onClick={cancelEdit} icon={<CloseOutlined />}>Отмена</Button>
      <Button type="primary" icon={<CheckOutlined />} loading={saveMut.isPending} onClick={handleSave}>
        Сохранить
      </Button>
    </Space>
  ) : (
    <Space className="edit-btn-group">
      <Button icon={<EditOutlined />} onClick={startEdit}>Редактировать</Button>
      <Popconfirm
        title={worker.is_active ? 'Деактивировать сотрудника?' : 'Активировать сотрудника?'}
        onConfirm={() => toggleActive.mutate()}
        okText="Да" cancelText="Нет"
      >
        <Button danger={worker.is_active} type={worker.is_active ? 'default' : 'primary'} loading={toggleActive.isPending}>
          {worker.is_active ? 'Деактивировать' : 'Активировать'}
        </Button>
      </Popconfirm>
    </Space>
  );

  return (
    <Form form={form} component={false}>
      <PageHeader title={titleNode} subtitle={subtitle} extra={headerExtra} />
      <Space direction="vertical" size="large" style={{ width: '100%' }}>
        {!worker.is_active && !isEditing && (
          <Alert type="warning" showIcon message={deactivationText(worker)} />
        )}
        {/* Profile summary card (no duplicate name; shows avatar + meta + roles) */}
        <Card size="small">
          <div style={{ display: 'flex', alignItems: 'center', gap: 16, flexWrap: 'wrap' }}>
            <Avatar size={64} icon={<UserOutlined />} style={{ flexShrink: 0 }} />
            <div style={{ flex: 1, minWidth: 0 }}>
              {!isEditing && (
                <Typography.Text type="secondary" style={{ display: 'block', fontSize: 13 }}>
                  {[worker.position ?? worker.position_name, worker.department_name, worker.section_name].filter(Boolean).join(' · ')}
                  {` · № ${worker.employee_no}`}
                  {worker.one_f_user_id != null && ` · 1F: ${worker.one_f_user_id}`}
                </Typography.Text>
              )}
              {!isEditing && (worker.roles ?? []).length > 0 && (
                <Space style={{ marginTop: 6 }} wrap>
                  {(worker.roles ?? []).map((r) => <Tag key={r} color="geekblue">{UserRoleLabel[r as UserRole] ?? r}</Tag>)}
                </Space>
              )}
            </div>
          </div>
        </Card>

        {/* Tabs */}
        <Tabs activeKey={tab} onChange={setTab} items={[
          {
            key: 'profile',
            label: 'Профиль',
            children: (
              <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                <Card title="Личные данные" size="small">
                  <Field label="ID сотрудника" value={`№ ${worker.employee_no}`} editing={false} control={null} />
                  {worker.one_f_user_id != null && (
                    <Field
                      label="ID в 1F"
                      value={
                        <span>
                          {worker.one_f_user_id}
                          {worker.last_synced_at && (
                            <Typography.Text type="secondary" style={{ marginLeft: 8, fontSize: 12 }}>
                              синхр.: {fmt(worker.last_synced_at)}
                            </Typography.Text>
                          )}
                        </span>
                      }
                      editing={false}
                      control={null}
                    />
                  )}
                  {worker.phone_number && (
                    <Field label="Телефон" value={worker.phone_number} editing={false} control={null} />
                  )}
                  <Field label="Дата рождения" value={fmt(worker.birth_date)} editing={isEditing}
                    control={<Form.Item name="birth_date" noStyle><DatePicker format="DD.MM.YYYY" size="small" /></Form.Item>} />
                  <Field label="Email" value={worker.email} editing={isEditing}
                    control={<Form.Item name="email" noStyle><Input type="email" size="small" style={{ maxWidth: 280 }} /></Form.Item>} />
                  <Field label="Дата приёма" value={fmt(worker.hired_at)} editing={isEditing}
                    control={<Form.Item name="hired_at" noStyle><DatePicker format="DD.MM.YYYY" size="small" /></Form.Item>} />
                  <Field
                    label="Стаж"
                    value={worker.hired_at ? tenure(worker.hired_at) : null}
                    editing={false}
                    control={null}
                  />
                  <Field label="Специализация" value={worker.specialization} editing={isEditing}
                    control={<Form.Item name="specialization" noStyle><Input size="small" style={{ maxWidth: 320 }} /></Form.Item>} />
                  <Field label="Telegram ID" value={worker.telegram_id} editing={isEditing}
                    control={<Form.Item name="telegram_id" noStyle><InputNumber size="small" style={{ width: 180 }} /></Form.Item>} />
                  <Field label="Хобби и увлечения" value={worker.hobbies} editing={isEditing}
                    control={
                      <Form.Item name="hobbies" noStyle>
                        <Input.TextArea rows={2} size="small" style={{ maxWidth: 420 }} />
                      </Form.Item>
                    } />
                </Card>

                <Card title="Организационная структура" size="small">
                  <Field label="Департамент" value={worker.department_name} editing={isEditing}
                    control={
                      <Form.Item name="department_id" noStyle>
                        <Select
                          allowClear size="small" style={{ width: 260 }}
                          options={departments.map((d) => ({ value: d.id, label: d.name }))}
                          onChange={(v) => {
                            setEditDeptId(v);
                            form.setFieldValue('section_id', undefined);
                          }}
                        />
                      </Form.Item>
                    } />
                  <Field label="Отдел" value={worker.section_name} editing={isEditing}
                    control={
                      <Form.Item name="section_id" noStyle>
                        <Select
                          allowClear size="small" style={{ width: 260 }}
                          disabled={!editDeptId}
                          options={sections.map((s) => ({ value: s.id, label: s.name }))}
                          placeholder={editDeptId ? 'Выберите отдел' : 'Сначала выберите департамент'}
                        />
                      </Form.Item>
                    } />
                  <Field label="Грейд" value={worker.grade_name} editing={isEditing}
                    control={
                      <Form.Item name="grade_id" noStyle>
                        <Select allowClear size="small" style={{ width: 260 }}
                          options={grades.map((g) => ({ value: g.id, label: g.name }))} />
                      </Form.Item>
                    } />
                  <Field label="Должность" value={worker.position ?? worker.position_name} editing={isEditing}
                    control={
                      <Form.Item name="position" noStyle>
                        <Input size="small" style={{ maxWidth: 260 }} placeholder="Введите должность" />
                      </Form.Item>
                    } />
                  {!isEditing && (
                    <>
                      <Field label="Руководитель отдела" value={worker.section_head_names} editing={false} control={null} />
                      <Field label="Руководитель департамента" value={worker.dept_head_names} editing={false} control={null} />
                      <Field
                        label="Последний ассессмент"
                        value={worker.last_assessment_at ? fmt(worker.last_assessment_at) : null}
                        editing={false}
                        control={null}
                      />
                    </>
                  )}
                </Card>

                <LanguagesCard workerId={id!} canEdit={canEdit} />

                <DigitalProfileCard workerId={id!} canEdit={canEdit} />

                <CPSCard workerId={id!} />

                {!isEditing && (
                  <Space>
                    <Button icon={<SafetyCertificateOutlined />} onClick={() => setTab('assessment')}>
                      Результаты ассессмента
                    </Button>
                    <Button
                      disabled={!worker.department_id}
                      onClick={() => navigate(`/competencies?tab=marks&dept=${worker.department_id}&worker=${worker.id}`)}
                    >
                      Матрица компетенций
                    </Button>
                    <Tooltip title="Индивидуальный план развития — в разработке">
                      <Button disabled>ПИР</Button>
                    </Tooltip>
                  </Space>
                )}
              </Space>
            ),
          },
          {
            key: 'assessment',
            label: 'Ассессмент',
            children: (
              <AssessmentTab
                workerId={id!}
                departmentId={worker.department_id}
                lastAssessmentAt={worker.last_assessment_at}
              />
            ),
          },
          {
            key: 'history',
            label: 'История перемещений',
            children: <HistoryTab workerId={id!} canEdit={canEdit} />,
          },
          {
            key: 'experience',
            label: 'Опыт работы',
            children: <ExperienceTab workerId={id!} canEdit={canEdit} />,
          },
          {
            key: 'certifications',
            label: 'Сертификаты',
            children: <CertificationsTab workerId={id!} canEdit={canEdit} />,
          },
          {
            key: 'survey',
            label: 'Результаты опросов',
            children: <SurveyTab workerId={id!} canEdit={canEdit} />,
          },
        ]} />
      </Space>
    </Form>
  );
}
