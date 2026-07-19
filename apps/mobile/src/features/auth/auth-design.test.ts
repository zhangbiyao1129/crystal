import type { CreateDesign } from '../../../../src/api/generated/models/CreateDesign';
import { createApiClient } from '../../api/client';
import {
  saveDesign,
  UnauthenticatedError,
  type DesignApi,
  type TokenProvider,
} from '../design/service';

const design: CreateDesign = {
  beadSizeMm: 8,
  wristCm: 16,
  items: [
    {
      stoneId: '0198f2a0-3b2c-7d4e-8f90-123456789abc',
      position: 1,
      beadCount: 20,
    },
  ],
};

function createApi(): jest.Mocked<DesignApi> {
  return {
    createDesign: jest.fn().mockResolvedValue({
      data: {
        id: '0198f2a0-3b2c-7d4e-8f90-123456789abd',
        status: 'saved',
        ...design,
      },
      requestId: 'request-1',
    }),
    updateDesign: jest.fn(),
  };
}

describe('authenticated design save', () => {
  it('fails before making a request when the session has no token', async () => {
    const api = createApi();
    const tokenProvider: TokenProvider = async () => null;

    await expect(saveDesign(api, tokenProvider, design)).rejects.toBeInstanceOf(
      UnauthenticatedError,
    );
    expect(api.createDesign).not.toHaveBeenCalled();
  });

  it('sends a stable idempotency key after the session is authenticated', async () => {
    const api = createApi();
    const tokenProvider: TokenProvider = async () => 'clerk-token';

    const saved = await saveDesign(api, tokenProvider, design, undefined, {
      idempotencyKey: () => 'design-save-1',
    });

    expect(saved.status).toBe('saved');
    expect(api.createDesign).toHaveBeenCalledWith({
      idempotencyKey: 'design-save-1',
      createDesign: design,
    });
  });

  it('does not send a request without a token and maps the authenticated API envelope', async () => {
    const fetchApi = jest.fn().mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({
        data: {
          id: '0198f2a0-3b2c-7d4e-8f90-123456789abd',
          status: 'saved',
          ...design,
        },
        request_id: 'request-2',
      }),
    } as Response);

    const unauthenticatedClient = createApiClient({
      baseUrl: 'https://api.example.test/v1/',
      getToken: async () => null,
      fetchApi,
    });
    await expect(
      unauthenticatedClient.createDesign({
        idempotencyKey: 'design-save-2',
        createDesign: design,
      }),
    ).rejects.toBeInstanceOf(UnauthenticatedError);
    expect(fetchApi).not.toHaveBeenCalled();

    const authenticatedClient = createApiClient({
      baseUrl: 'https://api.example.test/v1/',
      getToken: async () => 'clerk-token',
      fetchApi,
    });
    const response = await authenticatedClient.createDesign({
      idempotencyKey: 'design-save-3',
      createDesign: design,
    });

    expect(response.requestId).toBe('request-2');
    expect(fetchApi).toHaveBeenCalledWith(
      'https://api.example.test/v1/designs',
      expect.objectContaining({
        headers: {
          Authorization: 'Bearer clerk-token',
          'Content-Type': 'application/json',
          'Idempotency-Key': 'design-save-3',
        },
        body: JSON.stringify({
          bead_size_mm: 8,
          wrist_cm: 16,
          items: [
            {
              stone_id: '0198f2a0-3b2c-7d4e-8f90-123456789abc',
              position: 1,
              bead_count: 20,
            },
          ],
        }),
      }),
    );
  });
});
