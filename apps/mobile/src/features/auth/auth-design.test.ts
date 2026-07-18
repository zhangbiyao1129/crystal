import type { CreateDesign } from '../../../../src/api/generated/models/CreateDesign';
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
});
