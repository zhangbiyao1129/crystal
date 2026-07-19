function createIdempotencyKey(prefix) {
  const uuid = globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  return `${prefix}:${uuid}`;
}

export function createMemoryRouter(initialPath) {
  let location = initialPath;
  return {
    get location() {
      return location;
    },
    restoredPath: undefined,
    login(returnTo) {
      this.restoredPath = returnTo;
      location = `/signin-with-chatgpt?return_to=${encodeURIComponent(returnTo)}`;
    },
    restore() {
      location = this.restoredPath ?? location;
    },
  };
}

export function createWebCommerceWorkflow({ client, isAuthenticated, router }) {
  const idempotencyKeys = new Map();

  function keyFor(operation, providedKey) {
    if (providedKey) return providedKey;
    if (!idempotencyKeys.has(operation)) {
      idempotencyKeys.set(operation, createIdempotencyKey(operation));
    }
    return idempotencyKeys.get(operation);
  }

  return {
    async saveDesign(design) {
      if (!isAuthenticated()) {
        router.login(router.location);
        return { status: "login_required" };
      }
      const idempotencyKey = keyFor("design");
      const result = await client.createDesign(design, idempotencyKey);
      router.restoredPath = router.location;
      router.restore();
      return { ...result, status: "saved", idempotencyKey };
    },

    async replaceCart(quoteIds) {
      const idempotencyKey = keyFor("cart");
      const result = await client.replaceCart(quoteIds, idempotencyKey);
      return { ...result, idempotencyKey };
    },

    async repriceCheckout(input) {
      const idempotencyKey = keyFor("checkout", input.idempotencyKey);
      try {
        const result = await client.repriceCheckout(input, idempotencyKey);
        return {
          ...result,
          idempotencyKey,
          display: {
            shippingCents: result.data.shipping_cents ?? result.data.shippingCents,
            taxCents: result.data.tax_cents ?? result.data.taxCents,
            totalCents: result.data.total_cents ?? result.data.totalCents,
          },
        };
      } catch (error) {
        if (error && typeof error === "object") {
          error.retry = () => this.repriceCheckout({ ...input, retry: true, idempotencyKey });
        }
        throw error;
      }
    },
  };
}
