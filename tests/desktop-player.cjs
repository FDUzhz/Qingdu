// Run with node --test tests/desktop-player.cjs. No network, display or input access.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const playerSource = fs.readFileSync(require.resolve('../web/video.js'), 'utf8');
const flush = () => new Promise((resolve) => setImmediate(resolve));

function viewer(fetch, reverseID = '', extra = {}) {
  const timeouts = new Map(),
    frames = [],
    stats = {},
    freeze = {};
  const noop = () => {};
  const canvas = {
    dataset: {},
    parentElement: { clientWidth: 640, clientHeight: 400, classList: { toggle: noop } },
    style: {},
    getContext: () => ({ drawImage: (frame) => frames.push(frame.id), clearRect: noop }),
  };
  const context = {
    performance,
    AbortController,
    fetch,
    window: extra,
    document: { addEventListener: noop, removeEventListener: noop },
    ResizeObserver: class {
      observe() {}
      disconnect() {}
    },
    setTimeout: (fn, ms) => {
      timeouts.set(fn, ms);
      return fn;
    },
    clearTimeout: (fn) => timeouts.delete(fn),
    setInterval: noop,
    clearInterval: noop,
    cancelAnimationFrame: noop,
    ...extra,
  };
  const play = vm.runInNewContext(playerSource + '\ndesktopPlayer', context);
  let releases = 0;
  const stop = play(
    canvas,
    { value: 'auto' },
    stats,
    freeze,
    {},
    () => releases++,
    reverseID,
    reverseID ? undefined : 1234,
  );
  return {
    frames,
    stats,
    freeze,
    stop,
    canvas,
    timeouts,
    releases: () => releases,
    async tick(ms) {
      const timer = [...timeouts].find(([, delay]) => delay === ms);
      assert.ok(timer, 'missing timer ' + ms);
      timeouts.delete(timer[0]);
      timer[0]();
      await flush();
    },
  };
}

test('stalled JPEG releases drag, reconnects and discards late pixels, including after freeze', async () => {
  let n = 0,
    finishLate;
  const closed = [];
  const fetch = async () => {
    const id = ++n;
    return { ok: true, blob: async () => ({ id, size: 256 }) };
  };
  const p = viewer(fetch, 'fixture', {
    createImageBitmap({ id }) {
      const frame = { id, width: 640, height: 400, close: () => closed.push(id) };
      if (id === 2)
        return new Promise((resolve) => {
          finishLate = () => resolve(frame);
        });
      if (id > 3) return new Promise(() => {});
      return frame;
    },
  });
  await flush();
  assert.equal(p.canvas.dataset.live, '1');
  await p.tick(5000);
  assert.equal(p.canvas.dataset.live, '');
  assert.equal(p.releases(), 1);
  await p.tick(1500);
  assert.equal(p.canvas.dataset.live, '1');
  finishLate();
  await flush();
  assert.deepEqual(p.frames, [1, 3]);
  assert.deepEqual(closed, [1, 3, 2]);
  p.freeze.onclick();
  await flush();
  assert.equal(p.releases(), 2);
  await p.tick(15000);
  assert.match(p.stats.textContent, /定格失败/);
  assert.equal(p.canvas.dataset.live, '');
  p.stop();
  assert.equal(p.timeouts.size, 0);
});

test('a silent H.264 decoder times out even with a connected stream', async () => {
  const urls = [];
  const fetch = async (url, { signal }) => {
    urls.push(url);
    const packet = new Uint8Array(24);
    packet[3] = 8;
    packet[7] = 7;
    let first = true;
    const reader = {
      async read() {
        if (first) {
          first = false;
          return { value: packet };
        }
        return new Promise((_, reject) =>
          signal.addEventListener('abort', () => reject(signal.reason)),
        );
      },
      async cancel() {},
    };
    return { ok: true, body: { getReader: () => reader } };
  };
  const p = viewer(fetch, '', {
    VideoDecoder: class {
      configure() {}
      decode() {}
      close() {
        this.state = 'closed';
      }
    },
    EncodedVideoChunk: class {},
  });
  await flush();
  await p.tick(3500);
  await p.tick(260);
  assert.deepEqual(urls, [
    '/api/video?until=1234&profile=sharp',
    '/api/video?until=1234&profile=smooth',
  ]);
  p.stop();
  await flush();
  assert.equal(p.releases(), 0);
  assert.equal(p.timeouts.size, 0);
});
