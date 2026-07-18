import assert from "node:assert/strict";
import test from "node:test";

async function render(pathname) {
  const workerUrl = new URL("../dist/server/index.js", import.meta.url);
  workerUrl.searchParams.set("test", `${process.pid}-${Date.now()}-${pathname}`);
  const { default: worker } = await import(workerUrl.href);

  return worker.fetch(
    new Request(`http://localhost${pathname}`, {
      headers: { accept: "text/html" },
    }),
    {
      ASSETS: {
        fetch: async () => new Response("Not found", { status: 404 }),
      },
    },
    {
      waitUntil() {},
      passThroughOnException() {},
    },
  );
}

test("server-renders the AURA public studio", async () => {
  const response = await render("/");
  assert.equal(response.status, 200);
  assert.match(response.headers.get("content-type") ?? "", /^text\/html\b/i);

  const html = await response.text();
  assert.match(html, /<title>AURA \| Personalized Crystal Studio<\/title>/i);
  assert.match(html, /Personalized crystal bracelets/i);
  assert.match(html, /AURA STUDIO \/ LIVE/i);
  assert.match(html, /Build it bead by bead/i);
});

test("server-renders the admin operations surfaces", async () => {
  for (const pathname of ["/admin", "/admin/orders", "/admin/stones", "/admin/users", "/admin/shipping"]) {
    const response = await render(pathname);
    assert.equal(response.status, 200, pathname);
    const html = await response.text();
    assert.match(html, /AURA OPERATIONS/i, pathname);
    assert.match(html, /Payment provider offline/i, pathname);
  }
});
