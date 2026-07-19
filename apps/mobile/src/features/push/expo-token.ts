import Constants from 'expo-constants';
import * as Device from 'expo-device';
import * as Notifications from 'expo-notifications';

export class NativePushUnavailableError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'NativePushUnavailableError';
  }
}

export function resolveExpoProjectId(explicitProjectId?: string): string | undefined {
  return (
    explicitProjectId ||
    Constants.easConfig?.projectId ||
    Constants.expoConfig?.extra?.eas?.projectId
  );
}

export async function getExpoPushToken(explicitProjectId?: string): Promise<string> {
  if (!Device.isDevice) {
    throw new NativePushUnavailableError('push token requires a physical device');
  }

  const permissions = await Notifications.getPermissionsAsync();
  let status = permissions.status;
  if (status !== Notifications.PermissionStatus.GRANTED) {
    const requested = await Notifications.requestPermissionsAsync();
    status = requested.status;
  }
  if (status !== Notifications.PermissionStatus.GRANTED) {
    throw new NativePushUnavailableError('push permission was not granted');
  }

  const projectId = resolveExpoProjectId(explicitProjectId);
  if (!projectId) {
    throw new NativePushUnavailableError('EAS project ID is not configured');
  }

  return (await Notifications.getExpoPushTokenAsync({ projectId })).data;
}
