import type { AuraApi } from '../../api/client';
import type { NativeDeviceContext } from '../attestation/service';

export interface PushTokenInput {
  token: string;
  platform: NativeDeviceContext['platform'];
}

export interface PushToken {
  id: string;
  platform: PushTokenInput['platform'];
  enabled: boolean;
}

function nativeHeaders(context: NativeDeviceContext): Record<string, string> {
  return {
    'X-Native-Build-Id': context.buildId,
    'X-Native-Platform': context.platform,
    'X-Native-Device-Id-SHA256': context.deviceIdSha256,
    'X-Native-Is-Physical': 'true',
  };
}

export async function registerPushToken(
  api: AuraApi,
  context: NativeDeviceContext,
  input: PushTokenInput,
  idempotencyKey: string,
): Promise<PushToken> {
  const response = await api.request<PushToken>({
    method: 'POST',
    path: '/devices/push-tokens',
    idempotencyKey,
    headers: nativeHeaders(context),
    body: input,
  });
  return response.data;
}

export async function verifyPushToken(
  api: AuraApi,
  context: NativeDeviceContext,
): Promise<PushToken> {
  const response = await api.request<PushToken>({
    method: 'GET',
    path: '/devices/push-tokens/verification',
    headers: nativeHeaders(context),
  });
  return response.data;
}
