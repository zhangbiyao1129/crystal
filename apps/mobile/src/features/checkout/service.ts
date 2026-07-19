import type { AuraApi } from '../../api/client';

export class PaymentProviderUnavailableError extends Error {
  constructor() {
    super('payment provider is not configured');
    this.name = 'PaymentProviderUnavailableError';
  }
}

export interface PaymentIntentInput {
  paymentProviderConfigured: boolean;
  cartId: string;
  shippingAddressId: string;
  checkoutQuoteId: string;
  idempotencyKey: string;
}

export interface PaymentIntent {
  orderId: string;
  clientSecret: string;
}

export async function createPaymentIntent(
  api: AuraApi,
  input: PaymentIntentInput,
): Promise<PaymentIntent> {
  if (!input.paymentProviderConfigured) {
    throw new PaymentProviderUnavailableError();
  }

  const response = await api.request<{
    order_id: string;
    client_secret: string;
  }>({
    method: 'POST',
    path: '/checkout/payment-intent',
    idempotencyKey: input.idempotencyKey,
    body: {
      cart_id: input.cartId,
      shipping_address_id: input.shippingAddressId,
      checkout_quote_id: input.checkoutQuoteId,
    },
  });
  return {
    orderId: response.data.order_id,
    clientSecret: response.data.client_secret,
  };
}
