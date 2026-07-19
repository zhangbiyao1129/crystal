import type { AuraApi } from '../../api/client';

export interface Cart {
  id: string;
  items: unknown[];
}

export async function getCart(api: AuraApi): Promise<Cart> {
  const response = await api.request<Cart>({
    method: 'GET',
    path: '/cart',
  });
  return response.data;
}

export async function replaceCart(
  api: AuraApi,
  quoteIds: string[],
  idempotencyKey: string,
): Promise<Cart> {
  const response = await api.request<Cart>({
    method: 'PUT',
    path: '/cart',
    idempotencyKey,
    body: { quote_ids: quoteIds },
  });
  return response.data;
}
