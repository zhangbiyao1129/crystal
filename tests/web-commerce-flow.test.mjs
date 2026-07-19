import assert from "node:assert/strict";
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import test from "node:test";

import {
  GeneratedWebApiClient,
  WebApiError,
} from "../apps/src/api/generated/web-client.mjs";
import {
  createWebCommerceWorkflow,
  createMemoryRouter,
} from "../apps/src/api/web-commerce.mjs";

function startMockServer(handler) {
  const requests = [];
  const server = createServer(async (request, response) => {
    const chunks = [];
    for await (const chunk of request) chunks.push(chunk);
    const body = chunks.length ? JSON.parse(Buffer.concat(chunks).toString("utf8")) : undefined;
    requests.push({
      method: request.method,
      pathname: new URL(request.url, "http://127.0.0.1").pathname,
      headers: request.headers,
      body,
    });

    try {
      const result = await handler(request, body);
      response.writeHead(result.status ?? 200, { "content-type": "application/json" });
      response.end(JSON.stringify(result.body ?? {}));
    } catch (error) {
      response.writeHead(500, { "content-type": "application/json" });
      response.end(JSON.stringify({ error: { message: error.message } }));
    }
  });

  return new Promise((resolve) => {
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      resolve({
        requests,
        origin: `http://127.0.0.1:${port}`,
        close: () => new Promise((done) => server.close(done)),
      });
    });
  });
}

test("unauthenticated design save redirects to login and restores the current route", async () => {
  const router = createMemoryRouter("/studio?stone=aqua");
  const client = new GeneratedWebApiClient({ baseUrl: "http://127.0.0.1:1" });
  const workflow = createWebCommerceWorkflow({
    client,
    isAuthenticated: () => false,
    router,
  });

  const result = await workflow.saveDesign({ beadSizeMm: 8, wristCm: 16, items: [] });

  assert.deepEqual(result, { status: "login_required" });
  assert.equal(router.location, "/signin-with-chatgpt?return_to=%2Fstudio%3Fstone%3Daqua");
  assert.equal(router.restoredPath, "/studio?stone=aqua");
});

test("authenticated design save uses the shared client and restores the route", async (t) => {
  const mock = await startMockServer(async (request) => {
    assert.equal(request.method, "POST");
    assert.equal(new URL(request.url, "http://localhost").pathname, "/designs");
    assert.equal(request.headers.authorization, "Bearer test-token");
    assert.match(request.headers["idempotency-key"], /^design:/);
    return { status: 201, body: { data: { id: "design-1" }, request_id: "req-1" } };
  });
  t.after(mock.close);

  const router = createMemoryRouter("/studio");
  const client = new GeneratedWebApiClient({
    baseUrl: mock.origin,
    getToken: () => "test-token",
  });
  const workflow = createWebCommerceWorkflow({
    client,
    isAuthenticated: () => true,
    router,
  });

  const result = await workflow.saveDesign({
    beadSizeMm: 8,
    wristCm: 16,
    items: [{ stoneId: "stone-1", position: 0 }],
  });

  assert.equal(result.status, "saved");
  assert.equal(result.data.id, "design-1");
  assert.equal(router.restoredPath, "/studio");
  assert.equal(mock.requests.length, 1);
});

test("cart and checkout quote use generated operations, server totals, and one idempotency key per retry", async (t) => {
  const mock = await startMockServer(async (request, body) => {
    const pathname = new URL(request.url, "http://localhost").pathname;
    if (pathname === "/cart") {
      assert.equal(request.method, "PUT");
      assert.deepEqual(body, { quote_ids: ["quote-1", "quote-2"] });
      return { body: { data: { id: "cart-1", items: [] }, request_id: "req-cart" } };
    }
    assert.equal(pathname, "/checkout/quote");
    assert.equal(request.method, "POST");
    assert.deepEqual(body, {
      cart_id: "cart-1",
      shipping_address_id: "address-1",
    });
    return {
      body: {
        data: {
          id: "checkout-quote-1",
          kind: "checkout",
          subtotal_cents: 1000,
          shipping_cents: 500,
          tax_cents: 125,
          total_cents: 1625,
          currency: "USD",
        },
        request_id: "req-checkout",
      },
    };
  });
  t.after(mock.close);

  const client = new GeneratedWebApiClient({ baseUrl: mock.origin });
  const workflow = createWebCommerceWorkflow({
    client,
    isAuthenticated: () => true,
    router: createMemoryRouter("/studio"),
  });

  const cart = await workflow.replaceCart(["quote-1", "quote-2"]);
  const first = await workflow.repriceCheckout({
    cartId: cart.data.id,
    shippingAddressId: "address-1",
  });
  const second = await workflow.repriceCheckout({
    cartId: cart.data.id,
    shippingAddressId: "address-1",
    retry: true,
  });

  assert.equal(first.data.totalCents, 1625);
  assert.deepEqual(first.display, {
    shippingCents: 500,
    taxCents: 125,
    totalCents: 1625,
  });
  assert.equal(second.idempotencyKey, first.idempotencyKey);
  assert.equal(mock.requests[1].headers["idempotency-key"], mock.requests[2].headers["idempotency-key"]);
});

test("server error exposes error.message and a retry entry point", async (t) => {
  const mock = await startMockServer(async () => ({
    status: 503,
    body: { error: { code: "TAX_UNAVAILABLE", message: "税费服务暂时不可用" } },
  }));
  t.after(mock.close);

  const client = new GeneratedWebApiClient({ baseUrl: mock.origin });
  const workflow = createWebCommerceWorkflow({
    client,
    isAuthenticated: () => true,
    router: createMemoryRouter("/studio"),
  });

  await assert.rejects(
    workflow.repriceCheckout({ cartId: "cart-1", shippingAddressId: "address-1" }),
    (error) => {
      assert.ok(error instanceof WebApiError);
      assert.equal(error.message, "税费服务暂时不可用");
      assert.equal(typeof error.retry, "function");
      return true;
    },
  );
});

test("business API paths stay inside the shared generated client", async () => {
  const source = await readFile(new URL("../app/page.tsx", import.meta.url), "utf8");
  assert.doesNotMatch(source, /fetch\s*\(/);
  assert.doesNotMatch(source, /["'`]\/(?:designs|cart|checkout)\b/);
});
