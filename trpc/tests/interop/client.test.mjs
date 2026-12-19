// Runs the pinned @trpc/client against the server TestInterop (../interop_test.go) starts from
// the generated SessionService. TRPC_URL is the server's HTTP base. /trpc serves plain JSON and
// /sj serves superjson.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createTRPCUntypedClient,
  createWSClient,
  httpBatchLink,
  wsLink,
  TRPCClientError,
} from '@trpc/client';
import superjson from 'superjson';

const base = process.env.TRPC_URL;
assert.ok(base, 'TRPC_URL must be set; run this through go test -run TestInterop');

const session = {
  id: 's1',
  'llm-name': 'gpt',
  title: 'first',
  createdMs: 1767225600000,
  metadata: { source: 'web', tags: ['a', 1] },
  turns: 0,
  status: 'STATUS_ACTIVE',
  tags: [],
  counts: {},
  blob: '',
  score: 0,
  archived: false,
  quota: 5,
  size: 0,
  ratio: 0,
  viewers: [],
};

for (const [name, mount, transformer] of [
  ['json', '/trpc', undefined],
  ['superjson', '/sj', superjson],
]) {
  const client = createTRPCUntypedClient({
    links: [httpBatchLink({ url: base + mount, ...(transformer ? { transformer } : {}) })],
  });

  test(`${name}: a query`, async () => {
    const s = await client.query('get-session', { id: 's1' });
    assert.deepEqual(s, session);
    assert.equal('owner' in s, false, 'an unset message field is left out, so the client reads undefined');
    assert.equal(typeof s.createdMs, 'number', 'int64 arrives as a number');
  });

  test(`${name}: a mutation`, async () => {
    const s = await client.mutation('session.rename', { id: 's1', title: 'new' });
    assert.equal(s.id, 's1');
    assert.equal(s.title, 'new');
  });

  test(`${name}: a batch of a query and a query by type`, async () => {
    const [s, c] = await Promise.all([
      client.query('get-session', { id: 's2' }),
      client.query('count-sessions'),
    ]);
    assert.equal(s.id, 's2');
    assert.deepEqual(c, { count: 3 });
  });

  test(`${name}: bare array and object bodies`, async () => {
    assert.deepEqual(await client.query('list-sessions'), [
      { id: 's1', title: 'first' },
      { id: 's2', title: 'second' },
    ]);
    assert.deepEqual(await client.query('get-sessions', ['s1', 's2']), {
      s1: { id: 's1', title: 'title s1' },
      s2: { id: 's2', title: 'title s2' },
    });
    assert.deepEqual(await client.query('get-sessions'), {});
  });

  test(`${name}: errors carry the mapped tRPC code`, async () => {
    for (const [code, want, status] of [
      [5, 'NOT_FOUND', 404],
      [3, 'BAD_REQUEST', 400],
      [7, 'FORBIDDEN', 403],
      [16, 'UNAUTHORIZED', 401],
    ]) {
      await assert.rejects(client.mutation('fail', { code, message: 'nope' }), (err) => {
        assert.ok(err instanceof TRPCClientError);
        assert.equal(err.message, 'nope');
        assert.equal(err.data.code, want);
        assert.equal(err.data.httpStatus, status);
        return true;
      });
    }
    await assert.rejects(client.query('get-session', { id: 5 }), (err) => {
      assert.equal(err.data.code, 'BAD_REQUEST');
      assert.match(err.message, /id: want a string, got 5/);
      return true;
    });
  });

  test(`${name}: a subscription over wsLink`, async () => {
    const wsClient = createWSClient({ url: base.replace(/^http/, 'ws') + mount });
    const ws = createTRPCUntypedClient({
      links: [wsLink({ client: wsClient, ...(transformer ? { transformer } : {}) })],
    });
    try {
      const events = await new Promise((resolve, reject) => {
        const got = [];
        ws.subscription('ai-response', { sessionId: 's1', limit: 3 }, {
          onData: (ev) => got.push(ev),
          onError: reject,
          onComplete: () => resolve(got),
        });
      });
      assert.deepEqual(events, [
        { sessionId: 's1', kind: 'processing-begin', messageId: 'm0' },
        { sessionId: 's1', kind: 'message', messageId: 'm1', text: 'hi', partType: 'text', content: 'c' },
        { sessionId: 's1', kind: 'done' },
      ]);

      const stopped = await new Promise((resolve, reject) => {
        const got = [];
        const sub = ws.subscription('ai-response', { sessionId: 's2' }, {
          onData: (ev) => {
            got.push(ev);
            if (got.length === 2) {
              sub.unsubscribe();
              resolve(got);
            }
          },
          onError: reject,
        });
      });
      assert.deepEqual(stopped.map((e) => e.kind), ['processing-begin', 'message']);
    } finally {
      wsClient.close();
    }
  });

  test(`${name}: a tracked subscription resumes after a dropped socket`, { timeout: 5000 }, async () => {
    const session = `follow-${name}`;
    const control = (what, query = '') =>
      fetch(`${base}/control/${what}${query}`, { method: 'POST' }).then((r) => {
        assert.equal(r.status, 200, `control/${what}`);
        return r.text();
      });
    const wsClient = createWSClient({ url: base.replace(/^http/, 'ws') + mount, retryDelayMs: () => 200 });
    const ws = createTRPCUntypedClient({
      links: [wsLink({ client: wsClient, ...(transformer ? { transformer } : {}) })],
    });
    const got = [];
    let waiter;
    const received = (n) => new Promise((resolve) => {
      waiter = () => got.length >= n && resolve();
      waiter();
    });
    const sub = ws.subscription('follow', { sessionId: session }, {
      onData: (ev) => {
        got.push(ev);
        waiter?.();
      },
      onError: (err) => assert.fail(err),
    });
    try {
      await control('publish', `?session=${session}&n=3&wait`);
      await received(3);
      await control('drop');
      // The socket is gone, so e4 and e5 only reach the store. wsLink reconnects after 200ms
      // and resubscribes with lastEventId e3.
      await control('publish', `?session=${session}&n=2`);
      await received(5);
      await new Promise((r) => setTimeout(r, 100));
      assert.deepEqual(got.map((e) => e.id), ['e1', 'e2', 'e3', 'e4', 'e5']);
      assert.deepEqual(got[4].data, { sessionId: session, kind: 'processing-begin', messageId: 'e5' });
    } finally {
      sub.unsubscribe();
      wsClient.close();
    }
  });
}
