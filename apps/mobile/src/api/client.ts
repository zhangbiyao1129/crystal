import type { CreateDesign } from '../../../src/api/generated/models/CreateDesign';
import type { Design } from '../../../src/api/generated/models/Design';

import { UnauthenticatedError, type TokenProvider } from '../features/auth/session';

export interface DesignRequest {
  idempotencyKey: string;
  createDesign: CreateDesign;
}

export interface ApiResponse<T> {
  data: T;
  requestId: string;
}

export interface ApiRequestOptions {
  method: 'GET' | 'POST' | 'PUT' | 'PATCH';
  path: string;
  headers?: Record<string, string>;
  idempotencyKey?: string;
  body?: unknown;
}

export interface AuraApi {
  request<T>(options: ApiRequestOptions): Promise<ApiResponse<T>>;
  createDesign(request: DesignRequest): Promise<ApiResponse<Design>>;
  updateDesign(
    request: DesignRequest & { id: string },
  ): Promise<ApiResponse<Design>>;
}

export interface ApiClientOptions {
  baseUrl: string;
  getToken: TokenProvider;
  fetchApi?: typeof fetch;
}

function normalizeBaseUrl(baseUrl: string): string {
  const normalized = baseUrl.trim().replace(/\/+$/, '');
  if (!normalized) {
    throw new Error('API base URL is required');
  }
  return normalized;
}

export function createApiClient({ baseUrl, getToken, fetchApi }: ApiClientOptions): AuraApi {
  const request = async <T>({
    path,
    method,
    headers: extraHeaders,
    idempotencyKey,
    body,
  }: ApiRequestOptions): Promise<ApiResponse<T>> => {
    const token = await getToken();
    if (!token) {
      throw new UnauthenticatedError();
    }

    const headers: Record<string, string> = {
      Authorization: `Bearer ${token}`,
      ...extraHeaders,
    };
    if (idempotencyKey) {
      headers['Idempotency-Key'] = idempotencyKey;
    }
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }

    const response = await (fetchApi ?? fetch)(
      `${normalizeBaseUrl(baseUrl)}${path}`,
      {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
      },
    );

    if (!response.ok) {
      throw new Error(`API request failed with status ${response.status}`);
    }

    const envelope = (await response.json()) as {
      data: T;
      request_id: string;
    };
    return {
      data: envelope.data,
      requestId: envelope.request_id,
    };
  };

  return {
    request,
    createDesign: (requestParameters) =>
      request<Design>({
        path: '/designs',
        method: 'POST',
        idempotencyKey: requestParameters.idempotencyKey,
        body: {
          bead_size_mm: requestParameters.createDesign.beadSizeMm,
          wrist_cm: requestParameters.createDesign.wristCm,
          items: requestParameters.createDesign.items.map((item) => ({
            stone_id: item.stoneId,
            position: item.position,
            bead_count: item.beadCount,
          })),
        },
      }),
    updateDesign: (requestParameters) =>
      request<Design>({
        path: `/designs/${encodeURIComponent(requestParameters.id)}`,
        method: 'PATCH',
        idempotencyKey: requestParameters.idempotencyKey,
        body: {
          bead_size_mm: requestParameters.createDesign.beadSizeMm,
          wrist_cm: requestParameters.createDesign.wristCm,
          items: requestParameters.createDesign.items.map((item) => ({
            stone_id: item.stoneId,
            position: item.position,
            bead_count: item.beadCount,
          })),
        },
      }),
  };
}
