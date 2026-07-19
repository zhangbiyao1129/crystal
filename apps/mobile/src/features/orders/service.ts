import type { AuraApi } from '../../api/client';
import type { NativeDeviceContext } from '../attestation/service';

export interface Order {
  id: string;
  status: string;
  items: unknown[];
}

export interface OrderList {
  items: Order[];
  nextCursor?: string;
}

function nativeHeaders(context: NativeDeviceContext): Record<string, string> {
  return {
    'X-Native-Build-Id': context.buildId,
    'X-Native-Platform': context.platform,
    'X-Native-Device-Id-SHA256': context.deviceIdSha256,
    'X-Native-Is-Physical': 'true',
  };
}

export async function listOrders(
  api: AuraApi,
  context: NativeDeviceContext,
  cursor?: string,
): Promise<OrderList> {
  const response = await api.request<OrderList>({
    method: 'GET',
    path: cursor ? `/orders?cursor=${encodeURIComponent(cursor)}` : '/orders',
    headers: nativeHeaders(context),
  });
  return response.data;
}

export async function getOrder(
  api: AuraApi,
  context: NativeDeviceContext,
  orderId: string,
): Promise<Order> {
  const response = await api.request<Order>({
    method: 'GET',
    path: `/orders/${encodeURIComponent(orderId)}`,
    headers: nativeHeaders(context),
  });
  return response.data;
}
