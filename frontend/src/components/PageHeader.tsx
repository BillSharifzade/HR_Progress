import type { ReactNode } from 'react';
import { Typography, theme } from 'antd';

export function PageHeader({
  title,
  subtitle,
  extra,
}: {
  title: ReactNode;
  subtitle?: ReactNode;
  extra?: ReactNode;
}) {
  const { token } = theme.useToken();
  return (
    <div
      style={{
        display: 'flex',
        flexWrap: 'wrap',
        justifyContent: 'space-between',
        alignItems: 'flex-start',
        gap: 16,
        marginBottom: 24,
        minHeight: 40,
      }}
    >
      <div style={{ minWidth: 0, flex: '1 1 320px' }}>
        <Typography.Title level={3} style={{ margin: 0, lineHeight: '32px' }}>
          {title}
        </Typography.Title>
        {subtitle && (
          <div style={{ marginTop: 2, fontSize: 13, color: token.colorTextSecondary }}>
            {subtitle}
          </div>
        )}
      </div>
      {extra && <div style={{ maxWidth: '100%' }}>{extra}</div>}
    </div>
  );
}
