import type { GroupCampaign, GroupJournalEntry, GroupSet, GroupSetSummary } from '../types';
import { client } from './client';

// Learning groups formed across campaigns (FR-AS13).

export interface FormGroupSetPayload {
  title: string;
  group_size: number;
  period_ids: string[];
}

const BASE = '/learning-group-sets';

export async function listGroupSets(): Promise<GroupSetSummary[]> {
  return (await client.get<GroupSetSummary[]>(`${BASE}/`)).data ?? [];
}

export async function listGroupCampaigns(): Promise<GroupCampaign[]> {
  return (await client.get<GroupCampaign[]>(`${BASE}/campaigns`)).data ?? [];
}

export async function getGroupSet(id: string): Promise<GroupSet> {
  return (await client.get<GroupSet>(`${BASE}/${id}/`)).data;
}

/** Creates a set, or with an id forms that one again. */
export async function formGroupSet(payload: FormGroupSetPayload, id?: string): Promise<GroupSet> {
  return (await client.post<GroupSet>(id ? `${BASE}/${id}/form` : `${BASE}/`, payload)).data;
}

export async function moveGroupMember(id: string, userId: string, toGroupId: string): Promise<GroupSet> {
  return (await client.post<GroupSet>(`${BASE}/${id}/move`, { user_id: userId, to_group_id: toGroupId })).data;
}

export async function confirmGroupSet(id: string): Promise<GroupSet> {
  return (await client.post<GroupSet>(`${BASE}/${id}/confirm`, {})).data;
}

export async function deleteGroupSet(id: string): Promise<void> {
  await client.delete(`${BASE}/${id}/`);
}

export async function listGroupSetJournal(id: string): Promise<GroupJournalEntry[]> {
  return (await client.get<GroupJournalEntry[]>(`${BASE}/${id}/journal`)).data ?? [];
}
