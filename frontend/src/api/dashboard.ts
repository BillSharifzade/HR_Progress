import { client } from './client';

export interface DashboardKPIs {
  active_workers: number;
  departments: number;
  competencies: number;
  active_campaigns: number;
  /** Active employees with at least one published mark. */
  assessed_workers: number;
  /** Mean of the current marks (latest published campaign per person × competency). */
  avg_score: number | null;
  marks_with_requirement: number;
  marks_below_requirement: number;
  workers_below_requirement: number;
}

export interface DashboardBucket {
  label: string;
  value: number;
}

export interface CompetencyGap {
  competency_id: string;
  name: string;
  kind: string;
  avg_score: number;
  required_min: number;
  delta: number;
  assessed: number;
  /** People whose mark is below their own department/grade minimum. */
  below: number;
}

export interface CampaignProgress {
  period_id: string;
  title: string;
  status: string;
  assessees: number;
  criteria: number;
  done: number;
  expected: number;
}

export interface TrendPoint {
  month: string;
  hired: number;
  left: number;
  total: number;
}

export interface DashboardOverview {
  kpis: DashboardKPIs;
  headcount_by_department: DashboardBucket[];
  headcount_by_grade: DashboardBucket[];
  competency_gaps: CompetencyGap[];
  score_distribution: DashboardBucket[];
  campaign_progress: CampaignProgress[];
  hiring_trend: TrendPoint[];
}

export async function getDashboardOverview(): Promise<DashboardOverview> {
  const r = await client.get<DashboardOverview>('/dashboard/overview');
  return r.data;
}
