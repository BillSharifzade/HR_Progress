import { useState } from 'react';
import dayjs from 'dayjs';
import {
  Card, Empty, List, Popconfirm, Space, Spin, Tooltip, Typography, Upload, message,
  theme as antdTheme,
} from 'antd';
import type { RcFile } from 'antd/es/upload';
import {
  CloudUploadOutlined, DeleteOutlined, DownloadOutlined, FileImageOutlined,
  FilePdfOutlined, FileTextOutlined, FileWordOutlined, LinkOutlined,
} from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  deleteCertification, downloadCertificationFile, listCertifications,
  updateCertification, uploadCertification,
} from '../../../api/workers';
import type { WorkerCertification } from '../../../types';

/** Mirrors MAX_UPLOAD_MB on the server (20 MiB by default) — checked here only
 *  so an oversized file fails instantly instead of after the whole upload. */
const MAX_BYTES = 20 * 1024 * 1024;
const ACCEPT = '.pdf,.jpg,.jpeg,.png,.webp,.heic,.gif,.doc,.docx,.odt';

function humanSize(bytes?: number | null) {
  if (!bytes) return '';
  const units = ['Б', 'КБ', 'МБ'];
  let n = bytes; let i = 0;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i += 1; }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function extOf(name?: string | null) {
  const m = /\.([a-z0-9]+)$/i.exec(name ?? '');
  return m ? m[1].toLowerCase() : '';
}

/** File-type identity: one icon and one colour per family, so a wall of cards
 *  is scannable without reading a single name. */
function fileLook(cert: WorkerCertification, token: ReturnType<typeof antdTheme.useToken>['token']) {
  if (!cert.has_file) return { icon: <LinkOutlined />, color: token.colorTextTertiary };
  const ext = extOf(cert.file_name);
  if (ext === 'pdf') return { icon: <FilePdfOutlined />, color: token.colorError };
  if (['jpg', 'jpeg', 'png', 'webp', 'heic', 'gif'].includes(ext)) {
    return { icon: <FileImageOutlined />, color: token.colorSuccess };
  }
  if (['doc', 'docx', 'odt'].includes(ext)) return { icon: <FileWordOutlined />, color: token.colorPrimary };
  return { icon: <FileTextOutlined />, color: token.colorTextSecondary };
}

function uploadErrorText(e: unknown): string {
  const code = (e as { response?: { data?: { error?: { code?: string } } } })
    ?.response?.data?.error?.code;
  if (code === 'UNSUPPORTED_TYPE') return 'Неподдерживаемый формат файла';
  if (code === 'TOO_LARGE') return 'Файл слишком большой';
  if (code === 'NO_STORAGE') return 'Хранилище файлов не настроено';
  return 'Не удалось загрузить файл';
}

/** One certificate: the document itself, plus whatever the questionnaire import
 *  already knew about it. Renaming is inline — there is no form to open. */
function CertCard({
  cert, workerId, canEdit, onDelete,
}: {
  cert: WorkerCertification;
  workerId: string;
  canEdit: boolean;
  onDelete: (id: string) => void;
}) {
  const { token } = antdTheme.useToken();
  const qc = useQueryClient();
  const { icon, color } = fileLook(cert, token);

  const rename = useMutation({
    // PATCH replaces the whole record, so the untouched fields are echoed back —
    // a rename must not wipe an imported link or issue date.
    mutationFn: (title: string) => updateCertification(workerId, cert.id, {
      title,
      issued_by: cert.issued_by ?? null,
      issued_at: cert.issued_at ?? null,
      expires_at: cert.expires_at ?? null,
      source_url: cert.source_url ?? null,
    }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['certifications', workerId] }),
  });

  const subtitle = [
    cert.has_file ? humanSize(cert.file_size) : 'Ссылка',
    cert.issued_by,
    cert.issued_at ? `выдан ${dayjs(cert.issued_at).format('DD.MM.YYYY')}` : null,
    cert.expires_at ? `до ${dayjs(cert.expires_at).format('DD.MM.YYYY')}` : null,
  ].filter(Boolean).join(' · ');

  const open = cert.has_file ? (
    <Tooltip title="Скачать" key="open">
      <DownloadOutlined
        onClick={() => downloadCertificationFile(workerId, cert.id, cert.file_name ?? 'certificate')}
      />
    </Tooltip>
  ) : (
    <Tooltip title="Открыть ссылку" key="open">
      <a href={cert.source_url ?? undefined} target="_blank" rel="noopener noreferrer"
        style={{ color: 'inherit' }}>
        <LinkOutlined />
      </a>
    </Tooltip>
  );

  const actions = canEdit ? [open, (
    <Popconfirm key="del" title="Удалить сертификат?" okText="Да" cancelText="Нет"
      onConfirm={() => onDelete(cert.id)}>
      <Tooltip title="Удалить"><DeleteOutlined style={{ color: token.colorError }} /></Tooltip>
    </Popconfirm>
  )] : [open];

  return (
    <Card size="small" hoverable actions={actions} styles={{ body: { padding: 14 } }}>
      <Space align="start" size={12} style={{ width: '100%' }}>
        <div style={{
          width: 40, height: 40, borderRadius: 10, flexShrink: 0,
          display: 'flex', alignItems: 'center', justifyContent: 'center',
          background: `${color}1A`, color, fontSize: 19,
        }}>
          {icon}
        </div>
        <div style={{ minWidth: 0, flex: 1 }}>
          <Tooltip title={cert.file_name ?? cert.title}>
            <Typography.Text
              strong ellipsis style={{ display: 'block' }}
              editable={canEdit ? {
                onChange: (v) => { const t = v.trim(); if (t && t !== cert.title) rename.mutate(t); },
                tooltip: 'Переименовать',
                maxLength: 300,
              } : false}
            >
              {cert.title}
            </Typography.Text>
          </Tooltip>
          <Typography.Text type="secondary" ellipsis style={{ fontSize: 12 }}>
            {subtitle || dayjs(cert.created_at).format('DD.MM.YYYY')}
          </Typography.Text>
        </div>
      </Space>
    </Card>
  );
}

/**
 * «Сертификаты» — a document drawer, nothing more: drop files in, they are
 * stored against the worker. Issue dates and issuing bodies are still held (the
 * questionnaire import fills them, and the XLSX export prints them), but HR is
 * not asked to type them — a scan of the certificate already says all of it.
 */
export function CertificationsTab({ workerId, canEdit }: { workerId: string; canEdit: boolean }) {
  const { token } = antdTheme.useToken();
  const qc = useQueryClient();
  // Uploads run in parallel; each one shows a placeholder card until its row
  // comes back from the server.
  const [pending, setPending] = useState<{ uid: string; name: string }[]>([]);

  const { data: rows = [] } = useQuery({
    queryKey: ['certifications', workerId],
    queryFn: () => listCertifications(workerId),
  });
  const invalidate = () => qc.invalidateQueries({ queryKey: ['certifications', workerId] });

  const remove = useMutation({
    mutationFn: (id: string) => deleteCertification(workerId, id),
    onSuccess: invalidate,
  });

  const accept = async (file: RcFile) => {
    if (file.size > MAX_BYTES) {
      message.error(`«${file.name}» больше 20 МБ`);
      return;
    }
    setPending((p) => [...p, { uid: file.uid, name: file.name }]);
    try {
      await uploadCertification(workerId, file);
      await invalidate();
    } catch (e) {
      message.error(`${file.name}: ${uploadErrorText(e)}`);
    } finally {
      setPending((p) => p.filter((f) => f.uid !== file.uid));
    }
  };

  const grid = { gutter: 16, xs: 1, sm: 2, md: 2, lg: 3, xl: 3, xxl: 4 };

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {canEdit && (
        <Upload.Dragger
          multiple accept={ACCEPT} showUploadList={false}
          beforeUpload={(file) => { void accept(file); return false; }}
          style={{ padding: '10px 0', background: token.colorFillQuaternary }}
        >
          <p className="ant-upload-drag-icon" style={{ marginBottom: 8 }}>
            <CloudUploadOutlined style={{ color: token.colorPrimary }} />
          </p>
          <p className="ant-upload-text">Перетащите файлы сюда или нажмите для выбора</p>
          <p className="ant-upload-hint" style={{ fontSize: 12 }}>
            PDF, JPG, PNG, WEBP, HEIC, DOC, DOCX, ODT — до 20 МБ. Можно выбрать несколько файлов.
          </p>
        </Upload.Dragger>
      )}

      {rows.length === 0 && pending.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={canEdit ? 'Ни одного документа пока не загружено' : 'Сертификаты не добавлены'}
        />
      ) : (
        <List
          grid={grid}
          dataSource={[
            ...pending.map((f) => ({ pending: true as const, ...f })),
            ...rows.map((cert) => ({ pending: false as const, cert })),
          ]}
          renderItem={(item) => (
            <List.Item style={{ marginBottom: 16 }}>
              {item.pending ? (
                <Card size="small" styles={{ body: { padding: 14 } }}>
                  <Space align="start" size={12} style={{ width: '100%' }}>
                    <div style={{
                      width: 40, height: 40, borderRadius: 10, flexShrink: 0,
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      background: token.colorFillSecondary,
                    }}>
                      <Spin size="small" />
                    </div>
                    <div style={{ minWidth: 0, flex: 1 }}>
                      <Typography.Text ellipsis style={{ display: 'block' }}>{item.name}</Typography.Text>
                      <Typography.Text type="secondary" style={{ fontSize: 12 }}>Загрузка…</Typography.Text>
                    </div>
                  </Space>
                </Card>
              ) : (
                <CertCard
                  cert={item.cert} workerId={workerId} canEdit={canEdit}
                  onDelete={(id) => remove.mutate(id)}
                />
              )}
            </List.Item>
          )}
        />
      )}
    </Space>
  );
}
