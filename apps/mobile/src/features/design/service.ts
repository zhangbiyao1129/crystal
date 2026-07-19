import type { CreateDesign } from '../../../../src/api/generated/models/CreateDesign';
import type { Design } from '../../../../src/api/generated/models/Design';

import { UnauthenticatedError, type TokenProvider } from '../auth/session';
import type { ApiResponse, DesignRequest } from '../../api/client';

export type DesignApi = {
  createDesign(request: DesignRequest): Promise<ApiResponse<Design>>;
  updateDesign(request: DesignRequest & { id: string }): Promise<ApiResponse<Design>>;
};
export { UnauthenticatedError } from '../auth/session';
export type { TokenProvider } from '../auth/session';

export interface SaveDesignOptions {
  idempotencyKey?: () => string;
}

function defaultIdempotencyKey(): string {
  if (globalThis.crypto?.randomUUID) {
    return globalThis.crypto.randomUUID();
  }
  return `design-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

export async function saveDesign(
  api: DesignApi,
  getToken: TokenProvider,
  input: CreateDesign,
  existingDesignId?: string,
  options: SaveDesignOptions = {},
): Promise<Design> {
  const token = await getToken();
  if (!token) {
    throw new UnauthenticatedError();
  }

  const idempotencyKey = options.idempotencyKey?.() ?? defaultIdempotencyKey();
  const response = existingDesignId
    ? await api.updateDesign({
        id: existingDesignId,
        idempotencyKey,
        createDesign: input,
      })
    : await api.createDesign({
        idempotencyKey,
        createDesign: input,
      });

  return response.data;
}
