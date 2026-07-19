import type { ApiRequestOptions, AuraApi } from '../../api/client';
import { replaceCart } from '../cart/service';
import {
  PaymentProviderUnavailableError,
  createPaymentIntent,
} from '../checkout/service';
import { listOrders } from './service';
import { registerPushToken } from '../push/service';

const context = {
  buildId: 'preview-build-1',
  platform: 'ios' as const,
  deviceIdSha256: 'b'.repeat(64),
  isPhysical: true as const,
};

function createApi(): jest.Mocked<AuraApi> {
  return {
    request: jest.fn().mockResolvedValue({
      data: { id: 'cart-1', items: [] },
      requestId: 'request-1',
    }),
    createDesign: jest.fn(),
    updateDesign: jest.fn(),
  };
}

describe('native checkout and order boundaries', () => {
  it('replaces the cart with an idempotent quote list', async () => {
    const api = createApi();

    await replaceCart(api, ['quote-1', 'quote-2'], 'cart-key-1');

    expect(api.request).toHaveBeenCalledWith({
      method: 'PUT',
      path: '/cart',
      idempotencyKey: 'cart-key-1',
      body: { quote_ids: ['quote-1', 'quote-2'] },
    });
  });

  it('lists native orders with all persisted device association headers', async () => {
    const api = createApi();

    await listOrders(api, context, 'orders-cursor-1');

    expect(api.request).toHaveBeenCalledWith({
      method: 'GET',
      path: '/orders?cursor=orders-cursor-1',
      headers: {
        'X-Native-Build-Id': 'preview-build-1',
        'X-Native-Platform': 'ios',
        'X-Native-Device-Id-SHA256': 'b'.repeat(64),
        'X-Native-Is-Physical': 'true',
      },
    } satisfies ApiRequestOptions);
  });

  it('does not start a payment intent without an explicitly configured provider', async () => {
    const api = createApi();

    await expect(
      createPaymentIntent(api, {
        paymentProviderConfigured: false,
        cartId: 'cart-1',
        shippingAddressId: 'address-1',
        checkoutQuoteId: 'quote-1',
        idempotencyKey: 'payment-key-1',
      }),
    ).rejects.toBeInstanceOf(PaymentProviderUnavailableError);
    expect(api.request).not.toHaveBeenCalled();
  });

  it('registers a push token against the same native device binding', async () => {
    const api = createApi();

    await registerPushToken(
      api,
      context,
      { token: 'ExponentPushToken[offline-test]', platform: 'ios' },
      'push-key-1',
    );

    expect(api.request).toHaveBeenCalledWith({
      method: 'POST',
      path: '/devices/push-tokens',
      idempotencyKey: 'push-key-1',
      headers: {
        'X-Native-Build-Id': 'preview-build-1',
        'X-Native-Platform': 'ios',
        'X-Native-Device-Id-SHA256': 'b'.repeat(64),
        'X-Native-Is-Physical': 'true',
      },
      body: {
        token: 'ExponentPushToken[offline-test]',
        platform: 'ios',
      },
    } satisfies ApiRequestOptions);
  });
});
