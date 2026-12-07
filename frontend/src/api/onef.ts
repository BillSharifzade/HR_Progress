import { client } from './client';

export interface OneFStatus {
  configured: boolean;
}

export interface OneFIssue {
  one_f_user_id: number;
  full_name: string;
  kind:
    | 'failed'
    | 'email_conflict'
    | 'email_invalid'
    | 'missing_department'
    | 'deactivated'
    | 'reactivated'
    | 'deactivation_guard'
    | 'merged'
    | 'duplicate_suspect'
    | string;
  severity: 'error' | 'warning' | 'info';
  message: string;
}

export interface OneFSyncResult {
  run_id: string;
  status: 'running' | 'success' | 'failed';
  fetched_count: number;
  created_count: number;
  updated_count: number;
  skipped_count: number;
  deactivated_count: number;
  reactivated_count: number;
  issues: OneFIssue[];
  duration_ms: number;
  error?: string;
}

export interface OneFSyncRun {
  id: string;
  started_at: string;
  finished_at?: string | null;
  triggered_by?: string | null;
  trigger_kind: 'cron' | 'manual';
  status: 'running' | 'success' | 'failed';
  fetched_count: number;
  created_count: number;
  updated_count: number;
  skipped_count: number;
  deactivated_count: number;
  reactivated_count: number;
  issues: OneFIssue[];
  error_message?: string | null;
  duration_ms?: number | null;
}

export async function getOneFStatus(): Promise<OneFStatus> {
  const r = await client.get<OneFStatus>('/onef/status');
  return r.data;
}

export async function triggerOneFSync(): Promise<OneFSyncResult> {
  const r = await client.post<OneFSyncResult>('/onef/sync');
  return r.data;
}

export async function listOneFRuns(limit = 20): Promise<OneFSyncRun[]> {
  const r = await client.get<OneFSyncRun[]>('/onef/runs', { params: { limit } });
  return r.data;
}
