export type Role = 'HR_ADMIN' | 'DEPT_HEAD' | 'ASSESSOR' | 'PRECEPTOR' | 'SECTION_HEAD' | 'ATS' | 'BOOK_SPACE';

export interface User {
  id: string;
  personnel_number?: string | null;
  username: string;
  email?: string | null;
  full_name: string;
  birth_date?: string | null;
  department_id?: string | null;
  section_id?: string | null;
  grade_id?: string | null;
  position_id?: string | null;
  position_name?: string | null;
  position?: string | null;
  specialization?: string | null;
  telegram_id?: number | null;
  hired_at?: string | null;
  hobbies?: string | null;
  must_change_password: boolean;
  is_active: boolean;
  roles: Role[];
  scope_department_ids?: string[];
  scope_section_ids?: string[];
}

export interface Worker {
  id: string;
  username: string;
  employee_no: number;
  personnel_number?: string | null;
  one_f_user_id?: number | null;
  one_f_is_manager?: boolean;
  phone_number?: string | null;
  last_synced_at?: string | null;
  full_name: string;
  email?: string | null;
  birth_date?: string | null;
  department_id?: string | null;
  department_name?: string | null;
  section_id?: string | null;
  section_name?: string | null;
  grade_id?: string | null;
  grade_name?: string | null;
  grade_level?: number | null;
  position_id?: string | null;
  position_name?: string | null;
  position?: string | null;
  specialization?: string | null;
  telegram_id?: number | null;
  hired_at?: string | null;
  hobbies?: string | null;
  is_active: boolean;
  /** When and how the card was switched off: by HR ('manual') or because the
   *  person is no longer in 1F ('onef'). History is kept either way. */
  deactivated_at?: string | null;
  deactivation_source?: 'manual' | 'onef' | null;
  /** Set when an assessment campaign with results for this person is published. */
  last_assessment_at?: string | null;
  last_assessment_status?: string | null;
  /** Heads of the worker's section / department (FR-TP10), comma-joined. */
  section_head_names?: string | null;
  dept_head_names?: string | null;
  roles: string[];
}

export interface WorkerSummary {
  id: string;
  employee_no: number;
  personnel_number?: string | null;
  one_f_user_id?: number | null;
  full_name: string;
  department_name?: string | null;
  section_name?: string | null;
  grade_name?: string | null;
  grade_level?: number | null;
  position_name?: string | null;
  hired_at?: string | null;
  is_active: boolean;
}

export interface WorkerCertification {
  id: string;
  user_id: string;
  title: string;
  issued_by?: string | null;
  issued_at?: string | null;
  expires_at?: string | null;
  /** Link form — mutually exclusive with an uploaded document. */
  source_url?: string | null;
  file_name?: string | null;
  file_size?: number | null;
  content_type?: string | null;
  has_file: boolean;
  source: string;
  created_at: string;
  updated_at: string;
}

/** CEFR levels, strongest first — the order the UI presents them in. */
export const CEFR_LEVELS = ['C2', 'C1', 'B2', 'B1', 'A2', 'A1'] as const;
export type CefrLevel = (typeof CEFR_LEVELS)[number];

export interface WorkerLanguage {
  id: string;
  user_id: string;
  language: string;
  level: CefrLevel;
  source: string;
  created_at: string;
  updated_at: string;
}

export interface WorkerExperience {
  id: string;
  user_id: string;
  company: string;
  position?: string | null;
  started_on?: string | null;
  ended_on?: string | null;
  description?: string | null;
  sort_order: number;
  /** Original questionnaire fragment this row was split out of, if imported. */
  raw_text?: string | null;
  source: string;
  /** 'year': the period is known only as years; the dates hold 1 January. */
  date_precision: 'month' | 'year';
  created_at: string;
  updated_at: string;
}

export interface WorkerSurveyAnswer {
  id: string;
  user_id: string;
  form_key: string;
  question_code: string;
  question_text: string;
  answer_text: string;
  position: number;
  submitted_at?: string | null;
  source: string;
  created_at: string;
  updated_at: string;
}

export interface WorkerProfileData {
  user_id: string;
  education_levels: string[];
  institution?: string | null;
  specialty?: string | null;
  prior_experience_band?: string | null;
  career_goal?: string | null;
  development_directions: string[];
  mobility_readiness?: string | null;
  relocation_readiness?: string | null;
  internal_projects_readiness?: string | null;
  teaching_readiness?: string | null;
  professional_interests: string[];
  learning_formats: string[];
  learning_hours_band?: string | null;
  submitted_at?: string | null;
  source?: string;
  created_at?: string;
  updated_at?: string;
}

export type HistoryEventKind =
  | 'HIRED' | 'PROMOTED' | 'TRANSFERRED' | 'EXTERNAL_EXPERIENCE' | 'COMMENT' | 'OTHER';

/**
 * Where the person sat after the movement. A snapshot, not a live reference:
 * ids point at today's org tree when the unit still exists, names are what the
 * entry renders as and outlive a rename or a dissolved department.
 */
export interface WorkerHistoryMeta {
  company_name?: string | null;
  department_id?: string | null;
  department_name?: string | null;
  section_id?: string | null;
  section_name?: string | null;
  grade_id?: string | null;
  grade_name?: string | null;
  position_name?: string | null;
  /** How exactly event_date is known. The ЦПС records some moves only to the
   *  year ("2018") or month; event_date is then the first day of it. Absent
   *  means a day. */
  date_precision?: 'day' | 'month' | 'year' | null;
}

/** The approved ЦПС blocks (GET /workers/{id}/cps). Read-only: the approved
 *  file is the master, cmd/cpsimport the only writer. Each text holds one
 *  item per line. */
export interface WorkerCPSProfile {
  user_id: string;
  strengths: string | null;
  weaknesses: string | null;
  artifacts: string | null;
  development_notes: string | null;
  approved_on: string; // YYYY-MM-DD
  source_file: string;
  imported_at: string;
}

export interface WorkerHistory {
  id: string;
  user_id: string;
  event_kind: HistoryEventKind | string;
  event_date: string;
  title: string;
  description?: string | null;
  meta?: WorkerHistoryMeta | null;
  /** manual — entered by HR; onef — recorded by the 1F sync; card — recorded
   *  when the worker's card was edited; cps — imported from the ЦПС; merge —
   *  a duplicate card was merged into this one. */
  source?: 'manual' | 'onef' | 'card' | 'cps' | 'merge' | string;
  created_at: string;
}

export interface Position {
  id: string;
  name: string;
  is_active: boolean;
}

export interface Section {
  id: string;
  department_id: string;
  code?: string | null;
  name: string;
  description?: string | null;
  is_active: boolean;
}

export interface LoginResponse {
  access_token: string;
  expires_at: string;
  user: User;
}

export interface ApiError {
  error: { code: string; message: string };
}

export interface Department {
  id: string;
  code: string;
  name: string;
  description?: string;
  is_active: boolean;
}

export interface Employee {
  id: string;
  full_name: string;
  grade_id?: string | null;
  grade_name?: string | null;
  grade_level?: number | null;
  section_id?: string | null;
}

export interface Grade {
  id: string;
  name: string;
  level: number;
  description?: string | null;
  is_active: boolean;
}

export type CompetencyKind = 'LK' | 'UK' | 'PK';

export const CompetencyKindLabel: Record<CompetencyKind, string> = {
  LK: 'Личностные',
  UK: 'Управленческие',
  PK: 'Профессиональные',
};

export interface Competency {
  id: string;
  code: string;
  kind: CompetencyKind;
  name: string;
  description?: string | null;
  why_important?: string | null;
  sort_order: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Requirement {
  id: string;
  department_id: string;
  competency_id: string;
  competency_code: string;
  competency_name: string;
  competency_kind: CompetencyKind;
  grade_id: string;
  grade_level: number;
  grade_name: string;
  required_min: number | null;
  is_key: boolean;
  description?: string | null;
}

export type AssessorRole = 'HEAD' | 'DEPT_HEAD' | 'HRA' | 'DCR_HEAD';

export const AssessorRoleLabel: Record<AssessorRole, string> = {
  HEAD:      'Рук. отдела',
  DEPT_HEAD: 'Рук. дпт',
  HRA:       'Ассессор',
  DCR_HEAD:  'Рук. ДЧР',
};

export interface AssessmentScore {
  id: string;
  period_id: string;
  employee_id: string;
  competency_id: string;
  /** ASSESSOR rows are individual assessors' marks; the others are the four
   *  МК columns (HRA = «Ассессор» entered by HR). */
  assessor_role: AssessorRole | 'ASSESSOR';
  score: number | null;
  feedback?: string | null;
  auto_interpretation?: string | null;
  assessed_by?: string | null;
  assessed_at?: string | null;
  updated_at: string;
  /** Whose mark it is (for HR typing in an offline assessment: HR itself). */
  user_id?: string | null;
  assessor_name?: string | null;
}

export type CampaignStatus =
  | 'draft'
  | 'assigned'
  | 'in_progress'
  | 'admin_review'
  | 'confirmed'
  | 'published';

export const CampaignStatusLabel: Record<CampaignStatus, string> = {
  draft:        'Черновик',
  assigned:     'Назначена',
  in_progress:  'В процессе',
  admin_review: 'На проверке',
  confirmed:    'Подтверждена',
  published:    'Опубликована',
};

export const CampaignStatusColor: Record<CampaignStatus, string> = {
  draft:        'default',
  assigned:     'blue',
  in_progress:  'processing',
  admin_review: 'gold',
  confirmed:    'cyan',
  published:    'green',
};

export interface AssessmentPeriod {
  id: string;
  title: string;
  department_id?: string | null;
  period_start: string;
  period_end: string;
  is_active: boolean;
  status: CampaignStatus;
  group_size: number;
  confirmed_at?: string | null;
  published_at?: string | null;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
  department_ids?: string[];
  section_ids?: string[];
}

export interface Criterion {
  id: string;
  period_id: string;
  competency_id: string;
  competency_code?: string;
  name: string;
  description?: string | null;
  min_score?: number | null;
  sort_order: number;
}

export interface Assessee {
  id: string;
  period_id: string;
  user_id: string;
  full_name?: string;
  status: string;
  grade_id?: string | null;
  grade_name?: string | null;
  department_id?: string | null;
  added_at: string;
}

export interface AssesseeAssessor {
  id: string;
  period_id: string;
  assessee_user_id: string;
  assessor_user_id: string;
  assessor_name?: string;
}

export interface Interpretation {
  id: string;
  department_id: string;
  department_name?: string;
  grade_id: string;
  grade_name?: string;
  competency_id: string;
  competency_name?: string;
  score: number;
  text: string;
  version: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface InterpretationHistoryEntry {
  id: string;
  interpretation_id?: string | null;
  score: number;
  text: string;
  version: number;
  action: string;
  changed_by?: string | null;
  changed_at: string;
}

export interface InterpretationLookup {
  found: boolean;
  text?: string;
}

export interface GroupMember {
  id: string;
  group_id: string;
  user_id: string;
  full_name: string;
  is_active: boolean;
  department_code?: string;
  department_name?: string;
  avg_score: number;
  /** Place in the ranking of the whole set, lowest mean first. */
  position: number;
}

export interface DevZone {
  competency_id: string;
  competency_name?: string;
  avg_score: number;
  rank: number;
}

export interface GroupCompetency {
  competency_id: string;
  competency_name: string;
  avg_score: number;
  min_score: number;
  max_score: number;
}

export interface LearningGroup {
  id: string;
  group_no: number;
  score_min?: number | null;
  score_max?: number | null;
  strength_competency_id?: string | null;
  strength_name?: string;
  strength_score?: number | null;
  members: GroupMember[];
  dev_zones: DevZone[];
  /** Weakest first. */
  competencies: GroupCompetency[];
}

/** A campaign as a source of learning groups. */
export interface GroupCampaign {
  id: string;
  title: string;
  status: CampaignStatus;
  period_start: string;
  period_end: string;
  people: number;
  /** People with assessor marks: only they are grouped. */
  ranked: number;
  /** Results are confirmed, so groups can be formed from them. */
  ready: boolean;
  set_id?: string | null;
  set_title?: string | null;
}

export interface UngroupedPerson {
  user_id: string;
  full_name: string;
  is_active: boolean;
  department_code?: string;
  department_name?: string;
  campaign_title: string;
}

export interface GroupSetSummary {
  id: string;
  title: string;
  group_size: number;
  formed_at: string;
  confirmed_at?: string | null;
  groups: number;
  people: number;
  campaigns: string[];
}

export interface GroupSet {
  id: string;
  title: string;
  group_size: number;
  formed_at: string;
  confirmed_at?: string | null;
  campaigns: GroupCampaign[];
  groups: LearningGroup[];
  ungrouped: UngroupedPerson[];
  /** Marks or assessees changed after the groups were formed. */
  stale: boolean;
}

export interface GroupJournalEntry {
  id: string;
  action: string;
  detail?: {
    group_size?: number;
    groups?: number;
    ranked?: number;
    campaigns?: string[];
    user?: string;
    from?: number | string;
    to?: number | string;
  };
  actor_name?: string;
  at: string;
}

export interface EmployeeResult {
  period_id: string;
  period_title: string;
  competency_id: string;
  competency_name: string;
  avg_score: number;
  published_at?: string | null;
  divergent: boolean;
}

export type UserRole =
  | 'HR_ADMIN'
  | 'DEPT_HEAD'
  | 'SECTION_HEAD'
  | 'ASSESSOR'
  | 'PRECEPTOR'
  | 'ATS'
  | 'BOOK_SPACE';

export const UserRoleLabel: Record<UserRole, string> = {
  HR_ADMIN:     'HR-администратор',
  DEPT_HEAD:    'Руководитель департамента',
  SECTION_HEAD: 'Руководитель отдела',
  ASSESSOR:     'Ассессор',
  PRECEPTOR:    'Наставник',
  ATS:          'Центр обучения (AtS)',
  BOOK_SPACE:   'Библиотека материалов',
};

export interface RoleAssignment {
  id: string;
  user_id: string;
  role: UserRole;
  scope_department_id?: string | null;
  scope_department?: string | null;
  scope_section_id?: string | null;
  scope_section?: string | null;
  granted_by_id?: string | null;
  granted_by_name?: string | null;
  granted_at: string;
}

export type ParticipantRole = 'HEAD' | 'DEPT_HEAD' | 'HRA' | 'DCR_HEAD' | 'ASSESSOR';

export const ParticipantRoleLabel: Record<ParticipantRole, string> = {
  HEAD:      'Рук. отдела',
  DEPT_HEAD: 'Рук. дпт',
  HRA:       'Ассессор',
  DCR_HEAD:  'Рук. ДЧР',
  ASSESSOR:  'Ассессор',
};

export interface AssessmentParticipant {
  id: string;
  period_id: string;
  user_id: string;
  role: ParticipantRole;
  user_name?: string;
  full_name?: string;
  added_at: string;
}

export interface MyAssessmentPeriod {
  period_id: string;
  title: string;
  period_start: string;
  period_end: string;
  is_active: boolean;
  status: CampaignStatus;
  roles: ParticipantRole[];
  department?: string | null;
  department_id?: string | null;
}

export interface ConsolidatedScore {
  id: string;
  period_id: string;
  employee_id: string;
  competency_id: string;
  avg_score: number;
  finalized_at: string;
}

export interface PeriodWithScores {
  period: AssessmentPeriod;
  scores: AssessmentScore[];
  criteria?: Criterion[];
  assessees?: Assessee[];
}

// ── Assessment flow (worklist, results, matrix marks, to-do) ────────────────

/** Voice keys: 'HRA' is the assessor group as one voice («Ассессор»). */
export type VoiceRole = 'HRA' | 'HEAD' | 'DEPT_HEAD' | 'DCR_HEAD';

export interface WorkEmployee {
  id: string;
  full_name: string;
  grade_id?: string | null;
  grade_name?: string | null;
  grade_level?: number | null;
  department_id?: string | null;
  department_name?: string | null;
  section_id?: string | null;
}

export interface PeriodCompetency {
  competency_id: string;
  name: string;
  kind: string;
  code: string;
  min_score?: number | null;
}

export interface RequirementLite {
  department_id: string;
  grade_level: number;
  competency_id: string;
  required_min: number | null;
  is_key: boolean;
}

export interface Worklist {
  period: AssessmentPeriod;
  roles: ParticipantRole[];
  by_role: Partial<Record<ParticipantRole, WorkEmployee[]>>;
  competencies: PeriodCompetency[];
  requirements: RequirementLite[];
  accepts_marks: boolean;
}

export interface PeriodResultCell {
  competency_id: string;
  mark: number | null;
  final: boolean;
  voices: Partial<Record<VoiceRole, number>>;
  assessors_scored: number;
  assessors_required: number;
  divergent: boolean;
  required_min: number | null;
  is_key: boolean;
}

export interface PeriodResults {
  period: AssessmentPeriod;
  competencies: PeriodCompetency[];
  rows: { employee: WorkEmployee; cells: PeriodResultCell[] }[];
  cells_total: number;
  cells_final: number;
}

export interface WorkerResult {
  period_id: string;
  period_title: string;
  status: CampaignStatus;
  period_start: string;
  period_end: string;
  published_at?: string | null;
  competency_id: string;
  competency_name: string;
  kind: string;
  mark: number;
  voices: Partial<Record<VoiceRole, number>>;
  divergent: boolean;
  required_min: number | null;
  is_key: boolean;
  gap: number | null;
}

export interface DeptMark {
  mark: number;
  divergent: boolean;
  period_id: string;
  period_title: string;
  status: CampaignStatus;
  period_end: string;
}

export interface DeptMarksRow {
  employee_id: string;
  full_name: string;
  grade_level?: number | null;
  grade_name?: string | null;
  section_name?: string | null;
  marks: Record<string, DeptMark>;
}

export interface AssessmentTodo {
  pending_cells: number;
  pending_periods: number;
  periods: {
    period_id: string;
    title: string;
    status: CampaignStatus;
    period_end: string;
    pending_employees: number;
    pending_cells: number;
    total_cells: number;
  }[];
}
