import type { AuraApi } from '../../api/client';

export type NativePlatform = 'ios' | 'android';

export interface NativeDeviceContext {
  buildId: string;
  platform: NativePlatform;
  deviceIdSha256: string;
  isPhysical: true;
}

export interface NativeAttestationChallenge {
  id: string;
  challenge: string;
  expiresAt: string;
}

export interface NativeAttestationToken {
  attestation: string;
  expiresAt: string;
}

function nativeHeaders(context: NativeDeviceContext): Record<string, string> {
  if (!context.buildId || !/^[a-f0-9]{64}$/.test(context.deviceIdSha256)) {
    throw new Error('native device context is invalid');
  }
  return {
    'X-Native-Build-Id': context.buildId,
    'X-Native-Platform': context.platform,
    'X-Native-Device-Id-SHA256': context.deviceIdSha256,
    'X-Native-Is-Physical': 'true',
  };
}

export async function createNativeAttestationChallenge(
  api: AuraApi,
  context: NativeDeviceContext,
  idempotencyKey: string,
): Promise<NativeAttestationChallenge> {
  const response = await api.request<{
    id: string;
    challenge: string;
    expires_at: string;
  }>({
    method: 'POST',
    path: '/native/attestations/challenge',
    headers: nativeHeaders(context),
    idempotencyKey,
  });
  return {
    id: response.data.id,
    challenge: response.data.challenge,
    expiresAt: response.data.expires_at,
  };
}

export async function verifyNativeAttestation(
  api: AuraApi,
  context: NativeDeviceContext,
  challengeId: string,
  proof: string,
  idempotencyKey: string,
): Promise<NativeAttestationToken> {
  const response = await api.request<{
    attestation: string;
    expires_at: string;
  }>({
    method: 'POST',
    path: '/native/attestations/verify',
    headers: nativeHeaders(context),
    idempotencyKey,
    body: { challenge_id: challengeId, proof },
  });
  return {
    attestation: response.data.attestation,
    expiresAt: response.data.expires_at,
  };
}
