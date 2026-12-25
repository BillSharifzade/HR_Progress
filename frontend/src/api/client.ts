import axios, { AxiosError, AxiosRequestConfig } from 'axios';

const API_BASE = `${import.meta.env.BASE_URL.replace(/\/+$/, '')}/api/v1`;

let accessToken: string | null = null;
let onUnauthorized: (() => void) | null = null;

export function setAccessToken(token: string | null) {
  accessToken = token;
}

export function getAccessToken(): string | null {
  return accessToken;
}

export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

export const client = axios.create({
  baseURL: API_BASE,
  withCredentials: true,
});

client.interceptors.request.use((config) => {
  if (accessToken) {
    config.headers.Authorization = `Bearer ${accessToken}`;
  }
  return config;
});

/** The server's own words about a failed request, or the given text. */
export function serverMessage(e: unknown, fallback: string): string {
  return (axios.isAxiosError<{ error?: { message?: string } }>(e) && e.response?.data?.error?.message) || fallback;
}

export function responseStatus(e: unknown): number | undefined {
  return axios.isAxiosError(e) ? e.response?.status : undefined;
}

let refreshing: Promise<string | null> | null = null;

async function refreshAccessToken(): Promise<string | null> {
  try {
    const r = await axios.post<{ access_token: string }>(
      `${API_BASE}/auth/refresh`,
      null,
      { withCredentials: true },
    );
    accessToken = r.data.access_token;
    return accessToken;
  } catch {
    accessToken = null;
    return null;
  }
}

client.interceptors.response.use(
  (resp) => resp,
  async (error: AxiosError) => {
    const original = error.config as (AxiosRequestConfig & { _retry?: boolean }) | undefined;
    if (
      error.response?.status === 401 &&
      original &&
      !original._retry &&
      !original.url?.includes('/auth/login') &&
      !original.url?.includes('/auth/refresh')
    ) {
      original._retry = true;
      if (!refreshing) refreshing = refreshAccessToken().finally(() => (refreshing = null));
      const newToken = await refreshing;
      if (newToken) {
        original.headers = { ...original.headers, Authorization: `Bearer ${newToken}` };
        return client(original);
      }
      onUnauthorized?.();
    }
    return Promise.reject(error);
  },
);
