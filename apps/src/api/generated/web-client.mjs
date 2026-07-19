const OPERATIONS = Object.freeze({
  createDesign: { method: "POST", path: "/designs" },
  replaceCart: { method: "PUT", path: "/cart" },
  repriceCheckout: { method: "POST", path: "/checkout/quote" },
});

export class WebApiError extends Error {
  constructor(message, { status, code, request, retry } = {}) {
    super(message);
    this.name = "WebApiError";
    this.status = status;
    this.code = code;
    this.request = request;
    this.retry = retry;
  }
}

export class GeneratedWebApiClient {
  constructor({ baseUrl = "", fetchApi = globalThis.fetch, getToken } = {}) {
    if (typeof fetchApi !== "function") {
      throw new TypeError("A fetch implementation is required");
    }
    this.baseUrl = baseUrl.replace(/\/+$/, "");
    this.fetchApi = fetchApi;
    this.getToken = getToken;
  }

  async createDesign(design, idempotencyKey) {
    return this.request("createDesign", {
      body: {
        bead_size_mm: design.beadSizeMm,
        wrist_cm: design.wristCm,
        items: design.items.map((item) => ({
          stone_id: item.stoneId,
          position: item.position,
        })),
      },
      idempotencyKey,
    });
  }

  async replaceCart(quoteIds, idempotencyKey) {
    return this.request("replaceCart", {
      body: { quote_ids: [...new Set(quoteIds)] },
      idempotencyKey,
    });
  }

  async repriceCheckout({ cartId, shippingAddressId }, idempotencyKey) {
    return this.request("repriceCheckout", {
      body: {
        cart_id: cartId,
        shipping_address_id: shippingAddressId,
      },
      idempotencyKey,
    });
  }

  async request(operationName, { body, idempotencyKey } = {}) {
    const operation = OPERATIONS[operationName];
    if (!operation) throw new TypeError(`Unknown API operation: ${operationName}`);

    const headers = {
      accept: "application/json",
      "content-type": "application/json",
    };
    if (idempotencyKey) headers["Idempotency-Key"] = idempotencyKey;
    const token = await this.getToken?.();
    if (token) headers.authorization = `Bearer ${token}`;

    const request = {
      method: operation.method,
      path: operation.path,
      headers,
      body,
    };
    let response;
    try {
      response = await this.fetchApi(`${this.baseUrl}${operation.path}`, {
        method: operation.method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
    } catch (cause) {
      throw new WebApiError(cause instanceof Error ? cause.message : "网络请求失败", {
        request,
      });
    }

    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new WebApiError(payload?.error?.message ?? "请求失败，请稍后重试", {
        status: response.status,
        code: payload?.error?.code,
        request,
      });
    }

    return {
      data: normalizeResponse(operationName, payload?.data ?? payload),
      requestId: payload?.request_id,
    };
  }
}

function normalizeResponse(operationName, data) {
  if (!data || typeof data !== "object") return data;
  if (operationName === "repriceCheckout") {
    return {
      ...data,
      checkoutQuoteId: data.checkout_quote_id,
      sourceQuoteIds: data.source_quote_ids,
      expiresAt: data.expires_at,
      subtotalCents: data.subtotal_cents,
      shippingCents: data.shipping_cents,
      taxCents: data.tax_cents,
      totalCents: data.total_cents,
      taxCalculationId: data.tax_calculation_id,
      taxBreakdown: data.tax_breakdown,
    };
  }
  if (operationName === "replaceCart") {
    return {
      ...data,
      items: Array.isArray(data.items)
        ? data.items.map((item) => ({
            ...item,
            quote: item.quote ? normalizeResponse("repriceCheckout", item.quote) : item.quote,
          }))
        : data.items,
    };
  }
  return data;
}

export { OPERATIONS };
