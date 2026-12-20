// Replay a production VideoToolbox fixture at the original timestamps over loopback.
// No system capture or input permissions required.
const { chromium } = require('playwright-core');
const fs = require('node:fs'),
  http = require('node:http'),
  path = require('node:path'),
  assert = require('node:assert/strict');
const dir = process.argv[2],
  fixture = fs.readFileSync(path.join(dir, 'test.qdv')),
  frames = [];
for (let off = 0; off < fixture.length; ) {
  const end = off + 16 + fixture.readUInt32BE(off);
  frames.push({
    ms: Number(fixture.readBigUInt64BE(off + 8)) / 1000,
    packet: fixture.subarray(off, end),
  });
  off = end;
}
let connections = 0;
const server = http.createServer((req, res) => {
  res.on('error', () => {});
  if (req.url === '/video.js')
    return res.end(fs.readFileSync(path.join(__dirname, '../web/video.js')));
  if (req.url.startsWith('/api/frame?')) {
    res.setHeader('Content-Type', 'image/png');
    return res.end(fs.readFileSync(path.join(dir, 'source.png')));
  }
  if (req.url.startsWith('/api/video?')) {
    connections++;
    const start = performance.now();
    let i = 0;
    res.writeHead(200, { 'content-type': 'application/octet-stream' });
    function pump() {
      if (res.destroyed) return;
      const f = frames[i++];
      res.write(f.packet.subarray(0, 7));
      res.write(f.packet.subarray(7));
      if (i < frames.length)
        setTimeout(pump, Math.max(0, start + frames[i].ms - performance.now()));
    }
    pump();
    return;
  }
  res.setHeader('Content-Type', 'text/html');
  res.end(
    '<meta charset="utf-8"><style>div{display:flex;width:1000px;height:625px;overflow:auto}canvas{flex:none}</style><select id="q"><option value="auto">auto</option></select><span id="fps"></span><button id="freeze">freeze</button><button id="zoom">zoom</button><div><canvas id="canvas"></canvas></div><script src="/video.js"></script>',
  );
});
let browser;
(async () => {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  browser = await chromium.launch({ executablePath: process.env.CHROME, headless: true });
  const t = await browser.newPage();
  t.setDefaultTimeout(6000);
  t.on('pageerror', console.error);
  await t.goto('http://127.0.0.1:' + server.address().port);
  await t.evaluate(() => {
    const canvas = document.querySelector('canvas'),
      ctx = canvas.getContext('2d', { alpha: false, desynchronized: true });
    const orig = ctx.drawImage.bind(ctx);
    window.samples = [];
    window.begin = performance.now();
    ctx.drawImage = (frame, ...args) => {
      orig(frame, ...args);
      samples.push({ t: performance.now() - begin, pts: frame.timestamp / 1000 });
      if (!window.copyOfFirst) {
        window.copyOfFirst = document.createElement('canvas');
        copyOfFirst.width = canvas.width;
        copyOfFirst.height = canvas.height;
        copyOfFirst.getContext('2d').drawImage(canvas, 0, 0);
      }
    };
    window.stopPlayer = desktopPlayer(canvas, q, fps, freeze, zoom, () => {});
  });
  await t.waitForFunction(() => window.samples.length > 0);

  await t.waitForFunction(() => samples.at(-1)?.pts > 2920);
  const m = await t.evaluate(() => ({
    samples,
    stats: fps.textContent,
    w: canvas.width,
    h: canvas.height,
  }));
  const motion = m.samples.filter((x) => x.pts >= 550);
  const lag = motion.map((s) => s.t - s.pts).sort((a, b) => a - b);
  console.log({
    connections,
    resolution: [m.w, m.h],
    presented: m.samples.length,
    firstMs: m.samples[0].t,
    drawFPS: ((motion.length - 1) * 1000) / (motion.at(-1).t - motion[0].t),
    medianPlaybackMs: lag[Math.floor(lag.length * 0.5)],
    p95PlaybackMs: lag[Math.floor(lag.length * 0.95)],
    stats: m.stats,
  });
  assert.match(m.stats, /H.264/);
  const png = await t.evaluate(() => copyOfFirst.toDataURL().split(',')[1]);
  fs.writeFileSync(path.join(dir, 'decoded.png'), Buffer.from(png, 'base64'));
  await t.click('#freeze');
  await t.waitForFunction(() => fps.textContent.includes('PNG'));
  assert.equal(await t.evaluate(() => canvas.dataset.live), '');
  await t.click('#zoom');
  assert.equal(await t.evaluate(() => canvas.clientWidth), m.w);
  await t.click('#freeze');
  await t.waitForFunction(() => canvas.dataset.live === '1');
  await t.evaluate(() => window.stopPlayer());
})()
  .catch((err) => {
    console.error(err);
    process.exitCode = 1;
  })
  .finally(async () => {
    await browser?.close();
    server.closeAllConnections();
    server.close();
  });
