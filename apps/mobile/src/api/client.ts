import type { CreateDesign } from '../../../src/api/generated/models/CreateDesign';
import type { Design } from '../../../src/api/generated/models/Design';

import { UnauthenticatedError, type TokenProvider } from '../features/auth/session';

export interface DesignRequest {
  idempotencyKey: string;
  createDesign: CreateDesign;
}

export interface DesignResponse {
  data: Design;
  requestId: string;
}

export interface AuraApi {
  createDesign(request: DesignRequest): Promise<DesignResponse>;
  updateDesign(
    request: DesignRequest & { id: string },
  ): Promise<DesignResponse>;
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
  const request = async (
    path: string,
    method: 'POST' | 'PATCH',
    idempotencyKey: string,
    body: CreateDesign,
  ): Promise<DesignResponse> => {
    const token = await getToken();
    if (!token) {
      throw new UnauthenticatedError();
    }

    const response = await (fetchApi ?? fetch)(
      `${normalizeBaseUrl(baseUrl)}${path}`,
      {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          'Content-Type': 'application/json',
          'Idempotency-Key': idempotencyKey,
        },
        body: JSON.stringify({
          bead_size_mm: body.beadSizeMm,
          wrist_cm: body.wristCm,
          items: body.items.map((item) => ({
            stone_id: item.stoneId,
            position: item.position,
            bead_count: item.beadCount,
          })),
        }),
      },
    );

    if (!response.ok) {
      throw new Error(`API request failed with status ${response.status}`);
    }

    const envelope = (await response.json()) as {
      data: Design;
      request_id: string;
    };
    return {
      data: envelope.data,
      requestId: envelope.request_id,
    };
  };

  return {
    createDesign: (requestParameters) =>
      request('/designs', 'POST', requestParameters.idempotencyKey, requestParameters.createDesign),
    updateDesign: (requestParameters) =>
      request(
        `/designs/${encodeURIComponent(requestParameters.id)}`,
        'PATCH',
        requestParameters.idempotencyKey,
        requestParameters.createDesign,
      ),
  };
}
