export class WebApiError extends Error {
  status?: number;
  code?: string;
  request?: unknown;
  retry?: () => Promise<unknown>;
}

export class GeneratedWebApiClient {
  constructor(options?: {
    baseUrl?: string;
    fetchApi?: typeof fetch;
    getToken?: () => string | undefined | Promise<string | undefined>;
  });
  createDesign(design: {
    beadSizeMm: number;
    wristCm: number;
    items: Array<{ stoneId: string; position: number }>;
  }, idempotencyKey?: string): Promise<{ data: { id: string }; requestId?: string }>;
}
