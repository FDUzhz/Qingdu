'use strict';

const qualities = {
  auto: '自动',
  native: '原生 · 最高 4K / 60',
  sharp: '清晰 · 2560 / 60',
  smooth: '流畅 · 1920 / 60',
  wan: '异地 · 1600 / 30',
  lite: '省流 · 1280 / 30',
  jpeg: '兼容 · JPEG',
};
const prefs = { Theme: 'system', TextSize: '', Compact: false, Quiet: false, Quality: 'auto' };
const appearance = matchMedia('(prefers-color-scheme: dark)');
function applyAppearance() {
  document.documentElement.dataset.theme =
    prefs.Theme === 'system' ? (appearance.matches ? 'dark' : 'light') : prefs.Theme;
  document.documentElement.dataset.size = prefs.TextSize;
  document.documentElement.classList.toggle('compact', prefs.Compact);
}
appearance.addEventListener('change', applyAppearance);
let saving = Promise.resolve();
function changePreference(name, value) {
  saving = saving
    .then(async () => {
      const next = await post('/preferences', { ...prefs, [name]: value });
      Object.assign(prefs, next);
      applyAppearance();
    })
    .catch((error) => {
      if (view === 'settings') settingsPage();
      toast(error.message);
    });
  return saving;
}
function options(values, chosen) {
  return Object.entries(values)
    .map(
      ([key, text]) =>
        '<option value="' +
        esc(key) +
        '" ' +
        (key === chosen ? 'selected' : '') +
        '>' +
        esc(text) +
        '</option>',
    )
    .join('');
}
function preferencesPanel() {
  return (
    '<section class="panel preferences"><h3>外观与使用习惯</h3>' +
    '<label>主题<select data-pref="Theme">' +
    options({ system: '跟随系统', light: '浅色', dark: '深色' }, prefs.Theme) +
    '</select></label>' +
    '<label>文字大小<select data-pref="TextSize">' +
    options({ '': '标准', large: '大号', largest: '特大' }, prefs.TextSize) +
    '</select></label>' +
    (mac
      ? ''
      : '<label>默认投屏画质<select data-pref="Quality">' +
        options(qualities, prefs.Quality) +
        '</select></label>') +
    '<label>紧凑列表<input type="checkbox" data-pref="Compact" ' +
    (prefs.Compact ? 'checked' : '') +
    '></label>' +
    '<label>关闭新消息弹窗<input type="checkbox" data-pref="Quiet" ' +
    (prefs.Quiet ? 'checked' : '') +
    '></label></section>'
  );
}
function downloadPanel() {
  if (mac) return '';
  const { directory, ask } = local.options || {};
  return (
    '<section class="panel download-panel"><div class="bar"><h3 class="grow">下载位置</h3>' +
    (directory ? button('openDownloads', '打开文件夹', 'folder', 'plain accent') : '') +
    '</div><div class="download-path">' +
    icon('drive') +
    '<div class="grow"><b class="wrap">' +
    esc(directory || (ask ? '每次下载时选择文件夹' : '跟随系统或浏览器')) +
    '</b><small>仅用于这台 Windows 电脑</small></div></div>' +
    '<div class="bar">' +
    button('location', directory ? '更改文件夹' : '选择文件夹', 'folder', 'primary', 'choose') +
    (ask ? '' : button('location', '每次询问', '', '', 'ask')) +
    (directory || ask ? button('location', '恢复默认', '', 'plain', 'default') : '') +
    '</div><p>适用于文件、批量打包、共享文件夹和截图。自选位置遇到同名文件时自动编号，已有文件保持不变。</p></section>'
  );
}

function removed(it) {
  return !!local.options?.removed?.[it.ID];
}
function confirmRemoval(ids, batch = false) {
  const items = ids.map(itemFor);
  if (!items.length || items.some((it) => !it?.ID)) return toast('记录已变更，请刷新后重试');
  const shared = mac || items.every((it) => it.From === 'pc');
  const key = ids.join(',');
  const title = items.length === 1 ? '删除这条记录？' : '删除选中的 ' + items.length + ' 条记录？';
  const summary =
    items.length === 1
      ? (items[0].Name || items[0].Text).slice(0, 100)
      : '共 ' + items.length + ' 项 · ' + size(items.reduce((sum, it) => sum + it.Size, 0));
  const localOnly = items.every(removed)
    ? ''
    : button('hideRecords', '仅本机移除', '', 'primary', key);
  return openBox(
    batch ? 'batchDelete' : 'remove',
    title,
    '<p class="record-summary wrap">' +
      esc(summary) +
      '</p>' +
      (localOnly
        ? '<p class="desc">仅本机移除后，可在「传输台 → 已移除」恢复。另一台电脑仍可正常查看。</p>'
        : '') +
      '<p class="desc">' +
      (shared
        ? '两端删除会永久清除两台电脑的记录和 Mac 上的轻渡副本。'
        : '含有 Mac 发来的记录，需在 Mac 上操作才能从两端删除。') +
      '源文件和已下载的文件都会保留。</p>' +
      '<div class="actions">' +
      button('close', '取消') +
      localOnly +
      (shared ? button(batch ? 'batchDelete' : 'delete', '两端删除', '', 'danger', key) : '') +
      '</div>',
  );
}
async function changeHistory(action, keys) {
  const ids = keys.split(',');
  const next = await post('/history', { Action: action, IDs: ids });
  local.options = next;
  if (modal.open) closeBox();
  resetSelection();
  if ($('#list')) renderList();
  toast((action === 'remove' ? '已从本机移除 ' : '已恢复 ') + ids.length + ' 条记录');
}
function queueDownload(link) {
  if (mac || (!local.options?.directory && !local.options?.ask)) return false;
  const url = new URL(link.href);
  if (
    url.origin !== location.origin ||
    !['/api/download', '/api/read', '/api/archive', '/api/zip', '/shot/image'].includes(
      url.pathname,
    )
  )
    return false;
  const source = url.pathname + url.search;
  const item = itemFor(url.searchParams.get('id') || url.searchParams.get('path'));
  const zip = ['/api/archive', '/api/zip'].includes(url.pathname);
  const name = zip ? '轻渡打包下载.zip' : link.download || item?.Name || '接收文件';
  jobs.push({
    id: String(++jobSerial),
    source,
    name,
    size: zip ? 0 : item?.Size || 0,
    percent: 0,
    status: 'waiting',
  });
  refreshJobs();
  drainJobs();
  return true;
}
async function receiveFile(job) {
  const controller = (job.request = new AbortController());
  const res = await fetch('/downloads/save', {
    method: 'POST',
    body: JSON.stringify({ Source: job.source }),
    signal: controller.signal,
  });
  if (!res.ok) throw Error((await res.json()).error || '下载失败');
  const reader = res.body.getReader(),
    decoder = new TextDecoder();
  let pending = '',
    started = 0;
  while (true) {
    const { done, value } = await reader.read();
    pending += decoder.decode(value, { stream: !done });
    const lines = pending.split('\n');
    pending = lines.pop();
    for (const line of lines) {
      if (!line) continue;
      const update = JSON.parse(line);
      if (update.cancelled) throw new DOMException('已取消', 'AbortError');
      if (update.error) throw Error(update.error);
      if (update.saved) {
        job.name = update.saved;
        job.directory = update.directory;
        job.dirKey = update.key;
        job.size = update.bytes;
        job.percent = 100;
        return;
      }
      if (!started) started = performance.now();
      job.size = update.total >= 0 ? update.total : update.loaded;
      job.percent =
        update.total > 0 ? Math.min(99, Math.round((update.loaded * 100) / update.total)) : 0;
      job.unknown = update.total < 0;
      const dt = performance.now() - started;
      job.speed = dt > 300 ? size(Math.round((update.loaded * 1000) / dt)) + '/s' : '正在下载';
      refreshJobs();
    }
    if (done) throw Error('下载中断，请重试');
  }
}

function showShortcuts() {
  const mod = mac ? '⌘' : 'Ctrl';
  const shortcuts = [
    ['搜索当前列表', mod + ' + F'],
    ['选择文件', mod + ' + O'],
    ['发送文本', mod + ' + Enter'],
    ['粘贴并发送', mod + ' + V'],
    ['全选筛选结果（多选时）', mod + ' + A'],
    ['删除选中的记录', 'Delete / ⌫'],
    ['关闭弹窗或退出多选', 'Esc'],
    ['快捷键帮助', '?'],
  ];
  if (local.hotkey) shortcuts.unshift(['全局框选截图', mac ? '⌃ + ⌥ + A' : 'Ctrl + Alt + A']);
  openBox(
    'shortcuts',
    '快捷键',
    '<div class="keymap">' +
      shortcuts.map(([t, key]) => '<div>' + t + '<kbd>' + key + '</kbd></div>').join('') +
      '</div>',
  );
}
function renderStatus() {
  const items = state.items || [],
    files = items.filter((it) => !it.Text);
  $('#usage').innerHTML = connected
    ? '<div>' +
      icon('drive') +
      '<span>Mac 文件副本</span></div><b>' +
      size(files.reduce((sum, it) => sum + it.Size, 0)) +
      '</b><small>共 ' +
      files.length +
      ' 个文件</small>'
    : '';
  $('#connection').classList.toggle('online', online);
  const bar = $('#sharing');
  const { mode, host, here, reverse } = desktopSession();
  bar.hidden = !mode;
  if (mode) {
    if (bar.dataset.mode === host + mode) return;
    bar.dataset.mode = host + mode;
    bar.innerHTML =
      icon('remote') +
      '<strong>' +
      (reverse ? 'Windows · ' : 'Mac · ') +
      (mode === 'control' ? '已授权键鼠控制' : '只读投屏已开启') +
      '</strong><span class="grow" id="remaining"></span>' +
      (here ? button('stop', '停止共享', '', 'danger') : button('viewRemote', '远程桌面'));
    countdown();
  } else {
    delete bar.dataset.mode;
    bar.replaceChildren();
  }
}
function countdown() {
  const node = $('#remaining');
  if (!node) return;
  const seconds = Math.max(0, Math.ceil((desktopSession().until - Date.now()) / 1000));
  node.textContent =
    '剩余 ' +
    [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
      .map((n) => String(n).padStart(2, '0'))
      .join(':');
}
setInterval(countdown, 1000);

const categories = {
  '': '所有类型',
  doc: '文档',
  image: '图片',
  media: '音视频',
  text: '文字与链接',
  zip: '压缩包',
  other: '其他文件',
};
let age = '',
  fileType = '',
  order = 'recent',
  selecting = false,
  shown = [],
  limit = 60;
const selected = new Set();
function resetSelection() {
  selecting = false;
  selected.clear();
}
function resetList() {
  resetSelection();
  fileType = '';
  age = '';
  order = 'recent';
  limit = 60;
}
function category(it) {
  const k = kind(it);
  if (it.Text) return 'text';
  if (k === 'image' || k === 'zip') return k;
  if (k === 'audio' || k === 'video') return 'media';
  if (
    ['pdf', 'source'].includes(k) ||
    /\.(docx?|xlsx?|pptx?|pages|numbers|key|rtf|odt)$/i.test(it.Name)
  )
    return 'doc';
  return 'other';
}
function fileTile(it) {
  const k = kind(it);
  const ext = (it.Name || '').split('.').pop().toUpperCase();
  let type = k,
    symbol = icon(k);
  if (!it.Text && !it.Dir && /^(PDF|DOCX?|XLSX?|PPTX?|EXE|ZIP|RAR|CSV|MD|TXT|KEY)$/.test(ext)) {
    type = /^PPT|^KEY/.test(ext) ? 'slides' : /^XLS|CSV/.test(ext) ? 'sheet' : k;
    symbol = '<span class="ext">' + ext + '</span>';
  }
  return '<div class="tile ' + type + '">' + symbol + '</div>';
}
function listHeader() {
  return (
    '<div class="heading"><h2>' +
    (view === 'transfer' ? '传输记录' : view === 'clip' ? '文字与图片' : '我的收藏') +
    ' <span id="total"></span></h2>' +
    '<div class="tabs" id="tabs"></div><label class="search">' +
    icon('search') +
    '<input type="search" aria-label="搜索记录" placeholder="搜索文件或文字" id="search" value="' +
    esc(query) +
    '"></label></div>' +
    '<div class="filters"><select id="fileType" aria-label="筛选类型">' +
    options(categories, fileType) +
    '</select>' +
    '<select id="sort" aria-label="排序">' +
    options({ recent: '最新优先', old: '最早优先', large: '大小降序', name: '名称顺序' }, order) +
    '</select><select id="age" aria-label="时间范围">' +
    options(
      { '': '全部时间', recent: '最近 7 天', 7: '7 天以前', 30: '30 天以前', 90: '90 天以前' },
      age,
    ) +
    '</select><span class="grow"></span>' +
    (!mac && view === 'transfer'
      ? button('showLocation', '下载位置', 'folder', 'plain accent')
      : '') +
    '<span id="selectionMode"></span></div>' +
    '<div id="removedHint" hidden></div><div id="batch" hidden></div><div id="list"></div>'
  );
}
function updateFilters() {
  limit = 60;
  selected.clear();
  renderList();
}
function renderList() {
  const restore = focusBookmark(page);
  const trash = tab === '已移除';
  const tabs = ['全部', '已发送', '已接收'];
  if (view === 'transfer') tabs.push('已移除');
  $('#removedHint').hidden = !trash;
  $('#removedHint').textContent =
    '这些记录仅在本机移除。恢复后会回到原来的列表，另一端永久删除的记录无法恢复。';
  $('#tabs').innerHTML = tabs
    .map((t) => button('tab', t, '', tab === t ? 'current' : '', t))
    .join('');
  for (const btn of document.querySelectorAll('#tabs button'))
    btn.setAttribute('aria-pressed', String(btn.dataset.key === tab));
  const search = query.toLowerCase().trim();
  const cutoff = Date.now() - (age === 'recent' ? 7 : Number(age)) * 86400000;
  shown = (state.items || []).filter(
    (it) =>
      (view !== 'star' || it.Star) &&
      (view !== 'clip' || it.Text || kind(it) === 'image') &&
      (!age || (age === 'recent' ? it.Time >= cutoff : it.Time < cutoff)) &&
      removed(it) === trash &&
      (trash || tab === '全部' || (it.From === local.role) === (tab === '已发送')) &&
      (!fileType || category(it) === fileType) &&
      (it.Text || it.Name).toLowerCase().includes(search),
  );
  if (order === 'large') shown.sort((a, b) => b.Size - a.Size);
  if (order === 'old') shown.reverse();
  if (order === 'name')
    shown.sort((a, b) =>
      (a.Name || a.Text).localeCompare(b.Name || b.Text, 'zh', { numeric: true }),
    );
  $('#total').textContent = shown.length;
  if (!state.batch) resetSelection();
  $('#selectionMode').innerHTML = state.batch
    ? button(
        'selectMode',
        selecting ? '退出多选' : '多选',
        'select',
        selecting ? 'plain accent' : 'plain',
      )
    : '';
  const ids = new Set(shown.map((it) => it.ID));
  for (const id of selected) if (!ids.has(id)) selected.delete(id);
  $('#list').innerHTML = shown.length
    ? shown.slice(0, limit).map(row).join('') +
      (shown.length > limit
        ? '<div class="more">' +
          button('more', '加载更多 · 剩余 ' + (shown.length - limit)) +
          '</div>'
        : '')
    : trash && !search && !fileType && !age
      ? empty('delete', '暂无已移除的记录')
      : search || tab !== '全部' || fileType || age
        ? empty('search', '没有匹配的记录') +
          '<div class="more">' +
          button('clearFilters', '清除筛选', '', 'plain accent') +
          '</div>'
        : view === 'star'
          ? empty('star', '还没有收藏', '点击记录旁的星标，常用内容会出现在这里')
          : view === 'clip'
            ? empty('clip', '暂无剪贴板记录', '发送过的文字与图片会出现在这里')
            : empty('inbox', '还没有传输记录', '发送文件或文字后，可以在这里预览和下载');
  renderBatch();
  restore();
}
function renderBatch() {
  const bar = $('#batch');
  bar.hidden = !selecting;
  if (!selecting) {
    bar.replaceChildren();
    return;
  }
  const items = shown.filter((it) => selected.has(it.ID));
  const trash = tab === '已移除';
  const allStarred = items.every((it) => it.Star);
  const params = new URLSearchParams();
  items.forEach((it) => params.append('id', it.ID));
  bar.innerHTML =
    button(
      'selectAll',
      items.length === Math.min(shown.length, 100) && items.length
        ? '取消全选'
        : shown.length > 100
          ? '选前 100 条'
          : '全选',
      '',
      'plain accent',
    ) +
    (items.some((it) => it.Star) && view !== 'star'
      ? button('skipStars', '排除收藏', '', 'plain accent')
      : '') +
    '<span class="grow">已选 ' +
    items.length +
    ' 项 · ' +
    size(items.reduce((s, it) => s + it.Size, 0)) +
    '</span>' +
    (items.length
      ? '<a class="btn" href="/api/archive?' +
        esc(params.toString()) +
        '" download>' +
        icon('download') +
        '打包下载</a>' +
        button(
          'batchStar',
          allStarred ? '取消收藏' : '收藏',
          'star',
          '',
          allStarred ? 'unstar' : 'star',
        ) +
        (trash
          ? button('restoreRecords', '恢复', 'refresh', 'primary', [...selected].join(','))
          : '') +
        (!trash || mac || items.every((it) => it.From === 'pc')
          ? button('batchRemove', trash ? '两端删除' : '删除', 'delete', 'danger')
          : '')
      : '');
}
function toggleSelection(key) {
  if (selected.has(key)) selected.delete(key);
  else if (selected.size < 100) selected.add(key);
  else return toast('一次最多可选择 100 条');
  const node = document.querySelector(
    '#list [data-act="toggleItem"][data-key="' + CSS.escape(key) + '"]',
  );
  if (node) {
    node.closest('.entry').classList.toggle('picked', selected.has(key));
    node.setAttribute('aria-checked', String(selected.has(key)));
  }
  renderBatch();
}
async function submitBatch(action, ids) {
  const result = await post('/api/batch', { Action: action, IDs: ids });
  if (dialog === 'batchDelete') closeBox();
  resetSelection();
  await sync();
  if ($('#list')) renderList();
  toast(
    result.cleanupFailed
      ? '记录已移除，有 ' + result.cleanupFailed + ' 个磁盘副本清理失败'
      : (action === 'delete' ? '已删除' : action === 'star' ? '已收藏' : '已取消收藏') +
          ' ' +
          ids.length +
          ' 项',
  );
}
function selectAll() {
  const unselect = selected.size === Math.min(shown.length, 100);
  selected.clear();
  if (!unselect) shown.slice(0, 100).forEach((it) => selected.add(it.ID));
  renderList();
}

// Only queued and failed tasks retain the File object for retry.
let jobs = [],
  jobSerial = 0,
  runningJob = null,
  paused = false;
const statusLabel = {
  waiting: '等待发送',
  sending: '正在发送',
  done: '已完成',
  failed: '失败',
  cancelled: '已取消',
};
function jobRow(job) {
  const label =
    job.source && job.status === 'sending'
      ? '正在下载'
      : job.source && job.status === 'waiting'
        ? '等待下载'
        : statusLabel[job.status];
  return (
    '<div class="row">' +
    fileTile({ Name: job.name }) +
    '<div class="grow"><div class="ell">' +
    esc(job.name) +
    '</div><small class="' +
    (job.status === 'failed' ? 'danger' : '') +
    '">' +
    (job.source ? '下载 · ' : '发送 · ') +
    size(job.size) +
    ' · ' +
    label +
    (job.directory ? ' · <span class="wrap">' + esc(job.directory) + '</span>' : '') +
    (job.status === 'sending' && job.speed ? ' · ' + job.speed : '') +
    (job.error ? ' · ' + esc(job.error) : '') +
    '</small>' +
    (job.status === 'sending'
      ? '<progress max="100" ' + (job.unknown ? '' : 'value="' + job.percent + '"') + '></progress>'
      : '') +
    '</div>' +
    (job.dirKey
      ? tool('openDownloads', 'folder', '打开保存文件夹', job.dirKey)
      : job.status === 'failed'
        ? button('retryJob', '重试', 'refresh', '', job.id)
        : ['sending', 'waiting'].includes(job.status)
          ? tool('cancelJob', 'close', job.source ? '取消下载' : '取消发送', job.id)
          : '') +
    '</div>'
  );
}
function refreshJobs() {
  const waiting = jobs.filter((job) => job.status === 'waiting').length;
  const failed = jobs.filter((job) => job.status === 'failed').length;
  const active = waiting + Number(!!runningJob);
  $('#jobs').innerHTML =
    icon('queue') +
    (active || failed ? '<span class="counter">' + (active || failed) + '</span>' : '');
  const mini = $('#uploads');
  mini.hidden = !runningJob || dialog === 'jobs';
  if (runningJob)
    mini.innerHTML =
      '<div class="bar"><b class="ell grow">' +
      (runningJob.source ? '下载 · ' : '发送 · ') +
      esc(runningJob.name) +
      '</b>' +
      button('jobs', '查看任务', '', 'plain accent') +
      '</div><progress max="100" ' +
      (runningJob.unknown ? '' : 'value="' + runningJob.percent + '"') +
      '></progress><small>' +
      (runningJob.unknown ? '已接收 ' : runningJob.percent + '% · ') +
      size(runningJob.size) +
      ' · ' +
      (runningJob.speed || '准备中') +
      ' · 等待 ' +
      waiting +
      ' 项</small>';
  else mini.replaceChildren();
  if (dialog === 'jobs') {
    $('#jobList').innerHTML = jobs.length
      ? [...jobs]
          .sort(
            (a, b) =>
              Number(['done', 'cancelled'].includes(a.status)) -
              Number(['done', 'cancelled'].includes(b.status)),
          )
          .map(jobRow)
          .join('')
      : empty('queue', '暂无任务', '本次打开轻渡后选择或拖入的文件会显示在这里');
    $('#jobActions').innerHTML =
      (waiting || paused ? button('pauseJobs', paused ? '继续队列' : '暂停后续任务') : '') +
      (failed ? button('retryAll', '重试失败项', 'refresh') : '') +
      (jobs.some((job) => job !== runningJob && job.status !== 'waiting')
        ? button('clearJobs', '清除已结束任务', '', 'plain')
        : '');
  }
}
function upload(files) {
  if (!files.length || !needConnection()) return;
  for (const file of files)
    jobs.push({
      id: String(++jobSerial),
      uploadID: crypto.randomUUID(),
      file,
      name: file.name,
      size: file.size,
      percent: 0,
      status: 'waiting',
    });
  refreshJobs();
  return drainJobs();
}
function sendFile(job) {
  return new Promise((resolve, reject) => {
    const xhr = (job.request = new XMLHttpRequest());
    xhr.open('POST', '/api/file?name=' + encodeURIComponent(job.name));
    xhr.setRequestHeader('X-Qingdu-Upload', job.uploadID);
    const started = performance.now();
    let updated = started;
    xhr.upload.onprogress = (e) => {
      const percent = Math.round((100 * e.loaded) / (e.total || 1));
      const now = performance.now();
      if (now - updated >= 350 || percent === 100) {
        updated = now;
        const rate = (1000 * e.loaded) / Math.max(1, now - started);
        job.speed = percent === 100 ? '正在确认' : size(Math.round(rate)) + '/s';
        job.percent = percent;
        refreshJobs();
      }
    };
    xhr.onerror = () => reject(Error('连接中断或无法读取文件'));
    xhr.onabort = () => reject(new DOMException('已取消', 'AbortError'));
    xhr.onload = () => {
      if (xhr.status === 200) return resolve();
      let message;
      try {
        message = JSON.parse(xhr.responseText).error;
      } catch {}
      reject(Error(message || '发送失败'));
    };
    xhr.send(job.file);
  });
}
async function drainJobs() {
  if (runningJob || paused) return;
  let count = 0,
    received = 0,
    lastName = '',
    failures = 0;
  while (!paused) {
    const job = jobs.find((j) => j.status === 'waiting');
    if (!job) break;
    runningJob = job;
    job.status = 'sending';
    refreshJobs();
    try {
      if (job.source) {
        await receiveFile(job);
        received++;
        lastName = job.name;
      } else {
        await sendFile(job);
        count++;
      }
      job.status = 'done';
    } catch (error) {
      if (error.name === 'AbortError') job.status = 'cancelled';
      else {
        job.status = 'failed';
        job.error = error.message;
        failures++;
      }
    } finally {
      job.request = null;
      if (job.status !== 'failed') job.file = null;
      runningJob = null;
      refreshJobs();
    }
  }
  if (count) await sync();
  if (failures) toast(failures + ' 个任务失败，可在传输任务中重试');
  else if (received)
    toast(
      (count ? '已发送 ' + count + ' 项，' : '') +
        (received === 1 ? '已保存 ' + lastName : '已下载 ' + received + ' 项') +
        ' · 在传输任务中打开文件夹',
    );
  else if (count)
    toast(
      mac && !local.paired
        ? '文件已存入这台 Mac，配对后可在 Windows 查看'
        : mac && !online
          ? '已存入传输台，Windows 连接后可查看'
          : '已发送 ' + count + ' 个文件',
    );
}
function jobAction(name, key) {
  if (name === 'jobs') {
    openBox(
      'jobs',
      '传输任务',
      '<div id="jobList"></div><div class="actions" id="jobActions"></div>',
    );
  } else if (name === 'cancelJob') {
    const job = jobs.find((j) => j.id === key);
    if (job?.status === 'sending') job.request.abort();
    else if (job?.status === 'waiting') {
      job.status = 'cancelled';
      job.file = null;
    }
  } else if (name === 'pauseJobs') paused = !paused;
  else if (name === 'clearJobs')
    jobs = jobs.filter((j) => j === runningJob || j.status === 'waiting');
  else
    for (const job of jobs) {
      if (job.status === 'failed' && (name === 'retryAll' || job.id === key)) {
        job.error = '';
        job.percent = 0;
        job.speed = '';
        job.status = 'waiting';
      }
    }
  refreshJobs();
  if (name !== 'jobs') return drainJobs();
}
document.addEventListener('change', (e) => {
  const t = e.target;
  if (t.dataset.pref) changePreference(t.dataset.pref, t.type === 'checkbox' ? t.checked : t.value);
  if (t.id === 'fileType') {
    fileType = t.value;
    updateFilters();
  }
  if (t.id === 'age') {
    age = t.value;
    updateFilters();
  }
  if (t.id === 'sort') {
    order = t.value;
    renderList();
  }
});
document.addEventListener('keydown', (e) => {
  if (modal.open || e.target.closest('textarea,select,#screen,[contenteditable=true]')) return;
  if (['Delete', 'Backspace'].includes(e.key) && !e.target.closest('input') && tab !== '已移除') {
    const key = e.target.closest('.entry-main[data-act=preview]')?.dataset.key;
    if ((selecting && selected.size) || (key && itemFor(key)?.ID)) {
      e.preventDefault();
      confirmRemoval(selecting ? [...selected] : [key], selecting);
      return;
    }
  }
  if (e.key === 'Escape' && selecting) {
    resetSelection();
    renderList();
    return;
  }
  if (e.key === '?' && !e.target.closest('input')) {
    e.preventDefault();
    showShortcuts();
    return;
  }
  if (!(e.metaKey || e.ctrlKey)) return;
  const k = e.key.toLowerCase();
  if (k === 'f' && ($('#search') || $('#folderSearch'))) {
    e.preventDefault();
    ($('#search') || $('#folderSearch')).select();
  } else if (k === 'a' && selecting && !e.target.closest('input')) {
    e.preventDefault();
    selected.clear();
    selectAll();
  } else if (k === 'o' && !e.target.closest('input')) {
    e.preventDefault();
    if (needConnection()) $('#files').click();
  }
});
