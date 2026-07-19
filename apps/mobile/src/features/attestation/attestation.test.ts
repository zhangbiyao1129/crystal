import { createApiClient } from '../../api/client';
import {
  createNativeAttestationChallenge,
  type NativeDeviceContext,
} from './service';

const context: NativeDeviceContext = {
  buildId: 'dev-build-1',
  platform: 'android',
  deviceIdSha256: 'a'.repeat(64),
  isPhysical: true,
};

describe('native attestation client', () => {
  it('sends the device binding headers and maps the challenge envelope', async () => {
    const fetchApi = jest.fn().mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({
        data: {
          id: '0198f2a0-3b2c-7d4e-8f90-123456789abc',
          challenge: 'challenge-secret',
          expires_at: '2026-07-19T00:05:00Z',
        },
        request_id: 'request-attestation-1',
      }),
    } as Response);
    const api = createApiClient({
      baseUrl: 'https://api.example.test/v1',
      getToken: async () => 'clerk-token',
      fetchApi,
    });

    const challenge = await createNativeAttestationChallenge(
      api,
      context,
      'attestation-key-1',
    );

    expect(challenge.challenge).toBe('challenge-secret');
    expect(fetchApi).toHaveBeenCalledWith(
      'https://api.example.test/v1/native/attestations/challenge',
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({
          Authorization: 'Bearer clerk-token',
          'Idempotency-Key': 'attestation-key-1',
          'X-Native-Build-Id': 'dev-build-1',
          'X-Native-Platform': 'android',
          'X-Native-Device-Id-SHA256': 'a'.repeat(64),
          'X-Native-Is-Physical': 'true',
        }),
      }),
    );
  });
});
