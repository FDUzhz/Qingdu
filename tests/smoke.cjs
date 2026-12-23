const { chromium } = require('playwright-core'),
  fs = require('node:fs'),
  cp = require('node:child_process'),
  os = require('node:os'),
  path = require('node:path'),
  assert = require('node:assert/strict');
let procs = [],
  browser,
  errors = [];
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'qingdu-'));
async function launch(role) {
  const p = cp.spawn(
    process.argv[2],
    ['-headless', '-loopback', '-data', path.join(work, role), '-role', role],
    { stdio: ['ignore', 'pipe', 'inherit'] },
  );
  procs.push(p);
  let url = await new Promise((resolve, reject) => {
    p.stdout.once('data', (b) => resolve(b.toString().trim()));
    p.once('exit', () => reject(Error('failed ' + role)));
  });
  let t = await browser.newPage({ viewport: { width: 1280, height: 850 } });
  t.setDefaultTimeout(5500);
  t.on('pageerror', (e) => {
    console.log(e);
    errors.push(e);
  });
  t.on('console', (m) => {
    if (m.type() === 'error') console.log(m.text());
  });
  await t.goto(url);
  await t.locator('.hero').waitFor();
  return t;
}
const click = (t, a) =>
  t
    .locator('[data-act="' + a + '"]')
    .first()
    .click();
(async () => {
  browser = await chromium.launch({ executablePath: process.env.CHROME });
  const mac = await launch('mac'),
    pc = await launch('pc');
  await mac.screenshot({ path: '/private/tmp/qd-home.png' });
  await click(mac, 'pair');
  await mac.locator('.ip').first().waitFor();
  await mac.screenshot({ path: '/private/tmp/qd-pair.png' });
  await mac
    .locator('.countdown')
    .filter({ hasText: /\d+:\d\d/ })
    .waitFor();
  await click(pc, 'pairSearch');
  await click(pc, 'useAddress');
  assert.equal(await mac.locator('.code').innerText(), await pc.locator('.code').innerText());
  await click(pc, 'cancel');
  await mac.locator('.code').waitFor({ state: 'hidden' });
  await pc.locator('#modal').waitFor({ state: 'hidden' });
  await click(pc, 'pair');
  await pc.fill('#address', 'http://127.0.0.1:47827/example');
  await click(pc, 'connect');
  await pc.locator('#pairError').filter({ hasText: '安装包下载链接' }).waitFor();
  await pc.fill('#address', '127.0.0.1:47836');
  await click(pc, 'connect');
  await mac.locator('.code').waitFor();
  await click(mac, 'cancel');
  await pc.locator('#pairError').filter({ hasText: '取消配对' }).waitFor();
  assert.equal(await pc.inputValue('#address'), '127.0.0.1:47836');
  await mac.locator('#modal').waitFor({ state: 'hidden' });
  await click(mac, 'pair');
  await mac.locator('.countdown').waitFor();
  console.log('Discovery, withdrawal and rejection passed');
  await click(pc, 'connect');
  assert.equal(await mac.locator('.code').innerText(), await pc.locator('.code').innerText());
  await click(mac, 'approve');
  await pc.waitForSelector('dialog', { state: 'hidden' });
  console.log('Paired');
  await click(pc, 'settings');
  await click(pc, 'diagnose');
  await pc.locator('#checks').filter({ hasText: '本次请求往返' }).waitFor();
  await pc.locator('#checks').filter({ hasText: '两端版本一致' }).waitFor();
  await click(pc, 'close');
  await pc.locator('nav [data-key=transfer]').click();
  await mac.evaluate(() => sync());
  await click(mac, 'settings');
  await click(mac, 'diagnose');
  await mac.locator('#checks').filter({ hasText: '两端版本一致' }).waitFor();
  await click(mac, 'close');
  await mac.locator('nav [data-key=transfer]').click();
  console.log('Connection checks passed');
  await click(pc, 'compose');
  await pc.fill('#message', 'draft');
  await pc.route('**/api/state?*', (r) => r.fulfill({ status: 503, json: { error: '测试断开' } }));
  await pc.evaluate(() => sync());
  await click(pc, 'send');
  await pc.locator('#draftStatus').filter({ hasText: '保留' }).waitFor();
  assert.equal(await pc.inputValue('#message'), 'draft');
  await pc.keyboard.press('Escape');
  await pc.getByText('暂时连不上 Mac').waitFor();
  await pc.unroute('**/api/state?*');
  await pc.evaluate(() => sync());
  await click(pc, 'compose');
  assert.equal(await pc.inputValue('#message'), 'draft');
  await click(pc, 'discardDraft');
  await pc.keyboard.press('Escape');
  console.log('Offline draft passed');
  await click(pc, 'show');
  await pc.locator('dialog.theater').waitFor();
  await click(mac, 'compose');
  await mac.fill('#message', '中文 <u>hello</u>');
  await click(mac, 'send');
  assert.equal(await pc.locator('dialog.theater pre').innerText(), '中文 <u>hello</u>');
  await click(pc, 'close');
  await pc.locator('#files').setInputFiles({
    name: '示例文档.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('来自拍档的内容'),
  });
  const previewBtn = mac.locator('.entry-main').filter({ hasText: '示例文档.txt' });
  await previewBtn.focus();
  await previewBtn.press('Enter');
  await mac.getByRole('dialog', { name: '示例文档.txt' }).waitFor();
  assert.equal(await mac.locator('pre').innerText(), '来自拍档的内容');
  await mac.keyboard.press('Escape');
  assert(await previewBtn.evaluate((b) => b === document.activeElement));
  await pc.locator('#files').setInputFiles({
    name: 'picture.png',
    mimeType: 'image/png',
    buffer: fs.readFileSync('/private/tmp/qd-home.png'),
  });
  await mac.getByText('picture.png', { exact: true }).waitFor();
  await click(mac, 'star');
  await mac.locator('.favorite').waitFor();
  await mac.screenshot({ path: '/private/tmp/qd-list.png', fullPage: true });
  await click(pc, 'show');
  await mac.locator('[data-act=project].accent').first().waitFor();
  await click(mac, 'project');
  await pc.locator('dialog.theater img').waitFor();
  await click(pc, 'close');
  await mac.locator('[data-key=star]').click();
  assert.equal(await mac.locator('.entry').count(), 1);
  await mac.locator('[data-key=remote]').click();
  await mac.locator('#mode').waitFor();
  await mac.screenshot({ path: '/private/tmp/qd-remote.png' });
  await mac.locator('.directions [data-key=pc]').click();
  await mac.getByText('等待 Windows 端授权').waitFor();
  assert.equal(await mac.locator('#mode').count(), 0);
  await mac.locator('.directions [data-key=mac]').click();
  await mac.route('**/screen', (route) =>
    route.fulfill({ status: 403, json: { error: '已取消授权' } }),
  );
  await click(mac, 'grant');
  await mac.getByText('已取消授权', { exact: true }).waitFor();
  await mac.unroute('**/screen');
  // Deliberately hold the Mac state request. A paired Windows client must
  // paint and signal readiness without a response from its peer.
  let releasePeer;
  const blocked = new Promise((resolve) => {
    releasePeer = resolve;
  });
  await pc.route(
    '**/api/state?*',
    async (route) => {
      await blocked;
      await route.continue();
    },
    { times: 1 },
  );
  const painted = pc.waitForResponse((r) => r.url().endsWith('/ready') && r.status() === 200);
  await pc.reload();
  try {
    await painted;
    await pc.locator('.hero').waitFor();
    await pc.locator('#capture').waitFor();
    assert(await pc.getByText('正在连接 Mac…', { exact: true }).isVisible());
    console.log('Windows UI ready before Mac responds');
  } finally {
    releasePeer();
  }
  await pc.getByText('picture.png', { exact: true }).waitFor();
  const [download] = await Promise.all([
    pc.waitForEvent('download'),
    pc.locator('a[download]').first().click(),
  ]);
  assert.deepEqual(
    fs.readFileSync(await download.path()),
    fs.readFileSync('/private/tmp/qd-home.png'),
  );
  // The local-only picker fixture chooses a directory in this run's isolated data root.
  await pc.locator('#age').selectOption('30');
  assert.equal(await pc.locator('.entry').count(), 0);
  await pc.locator('#age').selectOption('');
  await click(pc, 'showLocation');
  await pc.locator('[data-act=location][data-key=choose]').click();
  await pc.locator('.download-path b').filter({ hasText: 'test-downloads' }).waitFor();
  await pc.screenshot({ path: '/private/tmp/qd16-settings.png' });
  await pc.reload();
  const out = path.join(work, 'pc', 'test-downloads');
  const save = async (link) => {
    const complete = pc.waitForResponse((r) => r.url().endsWith('/downloads/save'));
    await link.click();
    const resp = await complete;
    const events = (await resp.text())
      .trim()
      .split('\n')
      .map((x) => JSON.parse(x));
    assert(events.at(-1).saved, JSON.stringify(events));
    return events.at(-1).saved;
  };
  const picture = pc.locator('.entry').filter({ hasText: 'picture.png' }).locator('a[download]');
  assert.equal(await save(picture), 'picture.png');
  assert.equal(await save(picture), 'picture (2).png');
  assert.deepEqual(
    fs.readFileSync(path.join(out, 'picture (2).png')),
    fs.readFileSync('/private/tmp/qd-home.png'),
  );
  await click(pc, 'jobs');
  await pc.locator('#jobList [data-act=openDownloads]').first().waitFor();
  await click(pc, 'close');
  await pc.locator('.entry').filter({ hasText: '中文' }).locator('[data-act=remove]').click();
  assert.equal(await pc.locator('#box [data-act=delete]').count(), 0);
  await click(pc, 'hideRecords');
  await pc.locator('#modal').waitFor({ state: 'hidden' });
  await pc.reload();
  await pc.getByText('picture.png', { exact: true }).waitFor();
  assert.equal(await pc.locator('.entry').filter({ hasText: '中文' }).count(), 0);
  await pc.getByRole('button', { name: '已移除', exact: true }).click();
  await click(pc, 'restoreRecords');
  await pc.locator('.entry').first().waitFor({ state: 'hidden' });
  await pc.getByRole('button', { name: '全部', exact: true }).click();
  await click(pc, 'selectMode');
  await click(pc, 'selectAll');
  await pc.locator('[data-act=skipStars]').click();
  assert.equal(await pc.locator('.entry.picked').count(), 2);
  await click(pc, 'selectAll');
  const zipPath = await save(pc.locator('#batch a'));
  assert.equal(fs.readFileSync(path.join(out, zipPath)).readUInt32LE(0), 0x04034b50);
  await click(pc, 'batchRemove');
  assert.equal(await pc.locator('[data-act=batchDelete]').count(), 0);
  await click(pc, 'hideRecords');
  await pc.locator('#modal').waitFor({ state: 'hidden' });
  assert.equal(await pc.locator('.entry').count(), 0);
  await mac.locator('nav [data-key=transfer]').click();
  assert.equal(await mac.locator('.entry').count(), 3);
  await pc.getByRole('button', { name: '已移除', exact: true }).click();
  await click(pc, 'selectMode');
  await click(pc, 'selectAll');
  await click(pc, 'restoreRecords');
  await pc.locator('.entry').first().waitFor({ state: 'hidden' });
  await pc.getByRole('button', { name: '全部', exact: true }).click();
  assert.equal(await pc.locator('.entry').count(), 3);
  await click(pc, 'settings');
  await pc.locator('[data-act=location][data-key=ask]').click();
  await pc.getByText('每次下载时选择文件夹', { exact: true }).waitFor();
  await pc.locator('nav [data-key=transfer]').click();
  assert.equal(await save(picture), 'picture (3).png');
  await click(pc, 'settings');
  await pc.locator('[data-act=location][data-key=default]').click();
  await pc.getByText('跟随系统或浏览器', { exact: true }).waitFor();
  await pc.locator('nav [data-key=transfer]').click();
  console.log('custom folder, collision handling, ZIP, reversible history and permissions passed');
  await click(pc, 'remove');
  await click(pc, 'delete');
  await pc.locator('#list').getByText('picture.png', { exact: true }).waitFor({ state: 'hidden' });
  assert(fs.existsSync(path.join(out, 'picture.png')));
  // Drive the viewer with a fixture. No host screen or real keyboard access.
  const inputs = [],
    until = Date.now() + 60000;
  await pc.route('**/api/state?*', async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    await route.fulfill({ response, json: { ...json, mode: 'control', until } });
  });
  await pc.route('**/api/video?*', (route) => route.fulfill({ status: 503 }));
  await pc.route('**/api/frame?*', (route) =>
    route.fulfill({ path: '/private/tmp/qd-home.png', contentType: 'image/png' }),
  );
  await pc.route('**/api/input', (route) => {
    inputs.push(route.request().postDataJSON());
    return route.fulfill({ json: true });
  });
  await pc.locator('[data-key=remote]').click();
  await pc
    .locator('#remaining')
    .filter({ hasText: /剩余 \d\d:\d\d:\d\d/ })
    .waitFor();
  await click(pc, 'watch');
  await pc.waitForFunction(() => document.querySelector('#screen')?.dataset.live === '1');
  await pc.locator('#screen').click();
  await pc.keyboard.press('Control+a');
  await pc.waitForTimeout(250);
  assert(
    inputs.some(
      (x) => x.Kind === 'down' && Math.abs(x.X - 0.5) < 0.02 && Math.abs(x.Y - 0.5) < 0.02,
    ),
  );
  assert(inputs.some((x) => x.Kind === 'up'));
  assert(inputs.some((x) => x.Kind === 'key' && x.Code === 'KeyA' && x.Flags === 1));
  await click(pc, 'leave');
  await pc.unrouteAll({ behavior: 'wait' });
  await pc.locator('[data-key=transfer]').click();
  await pc.getByText('示例文档.txt', { exact: true }).waitFor();
  // Reverse viewer exercises the Windows route and still capture without real input.
  let reverseMode = 'control';
  const keys = [],
    pictures = [];
  await mac.route('**/api/state?*', async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      response,
      json: { ...(await response.json()), reverseMode, reverseID: 'fixture', reverseUntil: until },
    });
  });
  await mac.route('**/reverse/frame?*', (route) => {
    pictures.push(new URL(route.request().url()).searchParams.get('quality'));
    return route.fulfill({ path: '/private/tmp/qd-home.png', contentType: 'image/png' });
  });
  await mac.route('**/reverse/input?*', (route) => {
    keys.push(route.request().postDataJSON());
    return route.fulfill({ json: true });
  });
  await mac.locator('[data-key=remote]').click();
  await click(mac, 'watch');
  await mac.waitForFunction(() => document.querySelector('#screen')?.dataset.live === '1');
  await mac.locator('#screen').click();
  await mac.keyboard.press('Meta+a');
  await click(mac, 'type');
  await mac.fill('#remoteText', '轻渡双向');
  await click(mac, 'typeSend');
  await mac.locator('#freeze').click();
  await mac.waitForTimeout(400);
  assert(keys.some((x) => x.Kind === 'key' && x.Code === 'KeyA' && x.Flags === 1));
  assert(keys.some((x) => x.Kind === 'text' && x.Text === '轻渡双向'));
  assert(pictures.includes('smooth') && pictures.includes('still'));
  assert(!(await mac.locator('#screen').getAttribute('data-live')));
  await click(mac, 'leave');
  reverseMode = 'view';
  await mac.getByText('Windows 正在只读共享', { exact: true }).waitFor();
  await click(mac, 'watch');
  await mac.waitForFunction(() => document.querySelector('#screen')?.dataset.live === '1');
  assert.equal(await mac.locator('[data-act=type]').count(), 0);
  await click(mac, 'leave');
  await mac.unrouteAll({ behavior: 'wait' });
  await mac.locator('[data-key=transfer]').click();
  console.log('bidirectional viewer, cancellation, read-only, text and freeze passed');
  // Supply a synthetic local screenshot, without touching the desktop or OS clipboard.
  fs.copyFileSync('/private/tmp/qd-home.png', path.join(work, 'pc', 'fixture-full.png'));
  const captures = [];
  pc.on('request', (request) => {
    if (request.url().endsWith('/shot/take')) captures.push(request.postDataJSON());
  });
  await pc.evaluate(() => {
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        async write(items) {
          window.copiedBytes = (await items[0].getType('image/png')).size;
        },
      },
    });
  });
  await click(pc, 'capture');
  await pc.screenshot({ path: '/private/tmp/qd-capture.png' });
  await pc.locator('[data-key=region]').click();
  await pc.waitForFunction(() => !document.querySelector('dialog').open && !takingShot);
  await click(pc, 'capture');
  await pc.uncheck('#hideShot');
  await pc.check('#delayShot');
  await pc.locator('[data-key=full]').click();
  await pc.waitForFunction(() => document.querySelector('#shotImage')?.naturalWidth === 1280);
  const shotName = await pc.locator('#box a[download]').getAttribute('download');
  assert.match(shotName, /^轻渡截图-.*\.png$/);
  assert.deepEqual(captures, [
    { Mode: 'region', Hide: true, Delay: false },
    { Mode: 'full', Hide: false, Delay: true },
  ]);
  await pc.screenshot({ path: '/private/tmp/qd-shot.png' });
  await click(pc, 'copyShot');
  await pc.waitForFunction(() => window.copiedBytes > 0);
  const [saved] = await Promise.all([
    pc.waitForEvent('download'),
    pc.locator('#box a[download]').click(),
  ]);
  assert.deepEqual(
    fs.readFileSync(await saved.path()),
    fs.readFileSync('/private/tmp/qd-home.png'),
  );
  assert.equal(
    await pc.evaluate(
      async (name) =>
        (await (await fetch('/api/state')).json()).items.some((it) => it.Name === name),
      shotName,
    ),
    false,
  );
  await mac.locator('[data-key=transfer]').click();
  await click(pc, 'sendShot');
  await mac.getByText(shotName, { exact: true }).waitFor();
  console.log('local screenshot preview, cancellation, copy, save and explicit transfer passed');
  await mac.locator('#fileType').selectOption('image');
  assert.equal(await mac.locator('.entry').count(), 1);
  await mac.locator('#fileType').selectOption('');
  await click(mac, 'selectMode');
  await click(mac, 'selectAll');
  assert.equal(await mac.locator('.entry.picked').count(), 3);
  const [bundle] = await Promise.all([
    mac.waitForEvent('download'),
    mac.locator('#batch a').click(),
  ]);
  assert.equal(fs.readFileSync(await bundle.path()).readUInt32LE(0), 0x04034b50);
  await click(mac, 'batchStar');
  await mac.locator('.favorite').first().waitFor();
  assert.equal(await mac.locator('.favorite').count(), 3);
  await pc.route('**/api/file?*', (r) => r.fulfill({ status: 503, json: { error: '模拟断线' } }), {
    times: 1,
  });
  await pc
    .locator('#files')
    .setInputFiles({ name: 'retry.txt', mimeType: 'text/plain', buffer: Buffer.from('retry') });
  await click(pc, 'jobs');
  await click(pc, 'retryJob');
  await pc
    .getByText(/已完成/)
    .first()
    .waitFor();
  await click(pc, 'close');
  await mac.getByText('retry.txt', { exact: true }).waitFor();
  await mac.fill('#search', 'retry');
  await click(mac, 'selectMode');
  await click(mac, 'selectAll');
  await click(mac, 'batchRemove');
  await click(mac, 'batchDelete');
  await mac.locator('#list').getByText('retry.txt', { exact: true }).waitFor({ state: 'hidden' });
  await click(mac, 'clearFilters');
  await click(mac, 'settings');
  await mac.locator('[data-pref=TextSize]').selectOption('largest');
  await mac.waitForFunction(() => document.documentElement.dataset.size === 'largest');
  await mac.locator('[data-pref=Theme]').selectOption('dark');
  await mac.waitForFunction(() => document.documentElement.dataset.theme === 'dark');
  await mac.reload();
  await mac.locator('.hero').waitFor();
  assert.equal(await mac.locator('html').getAttribute('data-theme'), 'dark');
  assert.equal(await mac.locator('html').getAttribute('data-size'), 'largest');
  for (const width of [560, 760, 800, 960, 1100]) {
    await mac.setViewportSize({ width, height: 720 });
    assert(
      await mac.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      '页面横向溢出 ' + width,
    );
  }
  await mac.setViewportSize({ width: 1280, height: 850 });
  await mac.screenshot({ path: '/private/tmp/qd-dark.png' });
  await mac.setViewportSize({ width: 850, height: 680 });
  await mac.evaluate(
    () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))),
  );
  await mac.screenshot({ path: '/private/tmp/qd-small.png' });
  await mac.setViewportSize({ width: 1280, height: 850 });
  console.log('batch, retry and preferences passed');
  await click(mac, 'settings');
  await click(mac, 'recoverClient');
  await mac.locator('details[open] [data-act=installer]').waitFor();
  await click(mac, 'close');
  if (fs.existsSync(path.resolve(path.dirname(process.argv[2]), '../Resources/Qingdu.exe'))) {
    await click(mac, 'sendClient');
    await pc.getByText('Qingdu-1.7.0.exe', { exact: true }).waitFor();
    const [installer] = await Promise.all([
      pc.waitForEvent('download'),
      pc.locator('a[download]').first().click(),
    ]);
    assert.deepEqual(
      fs.readFileSync(await installer.path()),
      fs.readFileSync(path.resolve(path.dirname(process.argv[2]), '../Resources/Qingdu.exe')),
    );
  }
  await click(mac, 'forget');
  await click(mac, 'confirmForget');
  await pc.getByText('示例文档.txt', { exact: true }).waitFor({ state: 'hidden' });
  assert.equal(errors.length, 0);
  console.log('smoke passed');
})()
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  })
  .finally(async () => {
    procs.forEach((p) => p.kill());
    if (browser) await browser.close();
    fs.rmSync(work, { recursive: true, force: true });
  });
