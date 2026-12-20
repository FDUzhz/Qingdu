'use strict';
const $ = (s) => document.querySelector(s),
  page = $('#page'),
  modal = $('#modal'),
  box = $('#box');
const paths = {
  queue: 'M3 5h18M3 12h10M3 19h8m6-10v12m-4-4 4 4 4-4',
  drive: 'M3 14l3-10h12l3 10v5H3ZM3 14h18M7 17h.5M11 17h.5',
  select: 'M4 4h16v16H4zM8 12l3 3 6-7',
  keys: 'M2 5h20v14H2ZM6 9h.3M10 9h.3M14 9h.3M18 9h.3M6 12h.3M10 12h.3M14 12h.3M18 12h.3M8 15h8',
  audio: 'M9 17V5l11-2v12M9 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0m11-2a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  video: 'M3 5h18v14H3ZM10 9l5 3-5 3z',

  camera:
    'M3 7h4l2-3h6l2 3h4a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V8q0-1 1-1ZM16 13a4 4 0 1 1-8 0 4 4 0 1 1 8 0',
  region: 'M3 9V4h5M16 4h5v5M3 15v5h5M21 15v5h-5M8 12h8m-4-4v8',
  transfer: 'M3 7h17m-5-5 5 5-5 5M21 17H4m5-5-5 5 5 5',
  clip: 'M8 5H6a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2M9 2h6q1 0 1 1v3H8V3q0-1 1-1M8 11h8m-8 5h6',
  folder: 'M2 7V5a2 2 0 0 1 2-2h5l3 3h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7Zm0 2h20',
  remote: 'M4 3h16q2 0 2 2v11q0 2-2 2H4q-2 0-2-2V5q0-2 2-2M8 21h8m-4-3v3m-4-8 8-6m-4 0h4v4',
  star: 'm12 2 3.1 6.4 7.1 1-5.1 5 1.2 7L12 18l-6.3 3.4 1.2-7-5.1-5 7.1-1Z',
  settings:
    'm9 4 1-2h4l1 2 2 1 2.5-.2 2 3.5-1.5 2v3.4l1.5 2-2 3.5L17 19l-2 1-1 2h-4l-1-2-2-1-2.5.2-2-3.5 1.5-2v-3.4l-1.5-2 2-3.5L7 5Zm6.5 8a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0',
  mac: 'M4 17V5q0-1 1-1h14q1 0 1 1v12M2 17h20l-1 2H3z',
  pc: 'M4 3h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V5q0-2 2-2M8 21h8m-4-4v4',
  add: 'M14 17H4q-2 0-2-2V5q0-2 2-2h15q2 0 2 2v5M8 21h6m-3-4v4m8-8v8m-4-4h8',
  text: 'M5 3h14q2 0 2 2v11q0 2-2 2H9l-6 4V5q0-2 2-2M7 8h10M7 13h6',
  file: 'M14 2H6q-2 0-2 2v16q0 2 2 2h12q2 0 2-2V8l-6-6Zm0 0v6h6M8 13h8m-8 4h5',
  image:
    'M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2M4 18l5-5 3 3 5-6 4 5M10 8a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
  search: 'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0M16 16l5 5',
  inbox: 'M3 13 7 4h10l4 9v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Zm0 0h5a4 4 0 0 0 8 0h5',
  close: 'm6 6 12 12M6 18 18 6',
  copy: 'M10 8h9q2 0 2 2v9q0 2-2 2h-9q-2 0-2-2v-9q0-2 2-2M15 5q0-2-2-2H5q-2 0-2 2v8q0 2 2 2',
  download: 'M12 3v12m-5-5 5 5 5-5M3 15v4q0 2 2 2h14q2 0 2-2v-4',
  delete: 'M3 6h18M6 6l1 15h10l1-15M9 6V3h6v3m-5 4v7m4-7v7',
  link: 'M9 15l6-6m-6 1 5-5a4 4 0 0 1 6 6l-3 3m-2 0-5 5a4 4 0 0 1-6-6l3-3',
  expand: 'M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6',
  refresh: 'M20 5v6h-6m6 0a8 8 0 1 0-1 6',
  send: 'm2 10 20-8-8 20-3-9zM11 13 22 2',
};
const icon = (k) =>
  '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="' + (paths[k] || paths.file) + '"/></svg>';
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';');
const button = (act, label, k = '', style = '', data = '') =>
  '<button data-act="' +
  act +
  '" class="' +
  style +
  '" data-key="' +
  esc(data) +
  '">' +
  (k ? icon(k) : '') +
  label +
  '</button>';
const tool = (act, k, label, data = '', extra = '') =>
  '<button class="plain ' +
  extra +
  '" data-act="' +
  act +
  '" title="' +
  label +
  '" aria-label="' +
  label +
  '" data-key="' +
  esc(data) +
  '">' +
  icon(k) +
  '</button>';
const nav = {
  transfer: '传输台',
  clip: '剪贴板',
  folder: '共享文件夹',
  remote: '远程桌面',
  star: '我的收藏',
};
$('#nav').innerHTML = Object.entries(nav)
  .map(
    ([k, v]) =>
      '<button title="' +
      v +
      '" data-act="nav" data-key="' +
      k +
      '">' +
      icon(k) +
      '<span class="navlabel">' +
      v +
      '</span></button>',
  )
  .join('');
$('#shortcuts').innerHTML = icon('keys') + '<span class="navlabel">快捷键</span>';
$('#jobs').innerHTML = icon('queue');
$('#settings').innerHTML = icon('settings') + '<span class="navlabel">设置</span>';
$('#capture').innerHTML = icon('camera') + '截图';
let local = {},
  state = {},
  mac = true,
  view = 'transfer',
  tab = '全部',
  query = '',
  online = false,
  dialog = '',
  folder = '',
  entries = [],
  prev = '',
  prevLocal = '',
  toastTimer,
  connected = false;
function toast(text) {
  let t = $('#toast');
  (modal.open ? modal : document.body).append(t);
  t.textContent = text;
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), 3900);
}
function openBox(type, title, html, wide = false) {
  dialog = type;
  $('#toast').hidden = true;
  modal.className = wide ? 'wide' : '';
  box.innerHTML =
    '<div class="bar"><h2 class="ell">' +
    esc(title) +
    '</h2>' +
    tool('close', 'close', '关闭') +
    '</div>' +
    html;
  if (!modal.open) modal.showModal();
}
function closeBox() {
  if (dialog === 'shot') discardShot();
  endShow();
  const wasJobs = dialog === 'jobs';
  dialog = '';
  if (wasJobs) refreshJobs();
  modal.close();
  box.innerHTML = '';
}
modal.addEventListener('cancel', (e) => {
  e.preventDefault();
  closeBox();
});
modal.addEventListener('click', (e) => {
  if (e.target === modal) {
    let b = modal.getBoundingClientRect();
    if (e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom)
      closeBox();
  }
});
async function api(url, obj, headers = {}) {
  let res = await fetch(url, {
    method: obj === undefined ? 'GET' : 'POST',
    headers,
    body: obj === undefined ? undefined : JSON.stringify(obj),
  });
  let v = await res.json().catch(() => ({}));
  if (!res.ok) throw Error(v.error || '请求失败，请重试');
  return v;
}
const post = (url, obj = {}) => api(url, obj);
const size = (n) => {
  let i = 0;
  while (n >= 1024 && i < 4) {
    i++;
    n /= 1024;
  }
  return +n.toFixed(1) + ' ' + ['B', 'KB', 'MB', 'GB', 'TB'][i];
};
const time = (t) =>
  new Date(t).toLocaleString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
function empty(k, t, d = '') {
  return '<div class="empty">' + icon(k) + esc(t) + '<small>' + esc(d) + '</small></div>';
}
function notice(s) {
  $('#notice').hidden = !s;
  $('#notice').textContent = s;
}
let presenting = false,
  shownID = '',
  previewVersion = 0;
function endShow() {
  if (!presenting) return;
  presenting = false;
  shownID = '';
  previewVersion++;
  modal.classList.remove('theater');
  if (document.fullscreenElement && modal.contains(document.fullscreenElement))
    document.exitFullscreen().catch(() => {});
  post('/api/leave').catch(() => {});
}
function startShow() {
  if (!connected || mac) return;
  presenting = true;
  openBox(
    'show',
    '大屏模式',
    empty('send', '等待 Mac 发送内容', '在 Mac 上发送新文件或文字，或点击传输记录旁的显示器图标。'),
    true,
  );
  modal.classList.add('theater');
  sync();
}
let queue = Promise.resolve();
function sync() {
  queue = queue.then(refresh, refresh);
  return queue;
}
async function refresh() {
  try {
    const lastOptions = JSON.stringify(local.options);
    local = await api('/local');
    const optionsChanged = lastOptions !== JSON.stringify(local.options);
    mac = local.role === 'mac';
    if (!prev) {
      Object.assign(prefs, local.prefs);
      applyAppearance();
    }
    if (!prev && !mac) {
      // Files and the screenshot controls must be usable while the Mac is offline.
      if (view === 'transfer') render();
      if (local.paired) notice('正在连接 Mac…');
      requestAnimationFrame(() => requestAnimationFrame(() => post('/ready').catch(() => {})));
    }
    if (!takingShot) presentShot(local.shot);
    let msg = local.err,
      was = online;
    let nextConnected = mac;
    if (mac || local.paired || local.pending) {
      try {
        let result = await api(
          '/api/state?rev=' +
            encodeURIComponent(state.revision || '') +
            (presenting ? '&show=1' : ''),
        );
        if (!('items' in result)) result.items = state.items;
        state = result;
        nextConnected = true;
        if (!mac && !local.paired) local = await api('/local');
      } catch (e) {
        state = {};
        if (local.paired) msg = e.message + '。可在「连接设备」中更新地址。';
      }
    } else state = {};
    if (!mac) {
      state.reverseMode = local.localMode;
      state.reverseUntil = local.localUntil;
    }
    connected = nextConnected;
    online = !!state.online;
    if (!mac && !connected && !local.paired && !local.pending)
      msg = '点击「连接设备」，输入 Mac 上显示的地址，完成首次配对。';
    notice(msg);
    $('#show').hidden = mac || !connected || (view === 'remote' && !!$('#viewer'));
    $('#show').innerHTML = icon('expand') + '大屏模式';
    renderStatus();
    if (presenting) {
      if (!connected) {
        closeBox();
      } else if (state.showID !== shownID) {
        shownID = state.showID;
        if (shownID) preview(itemFor(shownID), true).catch((e) => toast(e.message));
        else {
          previewVersion++;
          openBox('show', '大屏模式', empty('send', '等待 Mac 发送内容'), true);
          modal.classList.add('theater');
        }
      }
    }
    let loc = JSON.stringify([local, online, connected]);
    let data = JSON.stringify([
      { ...state, items: undefined },
      local.paired,
      local.peer,
      local.address,
      connected,
    ]);
    if (loc !== prevLocal) {
      $('#device').innerHTML =
        '<span class="tile">' +
        icon(local.role) +
        '</span><div class="grow"><div class="ell" title="' +
        esc(local.name) +
        '">' +
        esc(local.name) +
        '</div><small><i class="dot green"></i>本机 · ' +
        (mac ? 'Mac' : 'Windows') +
        '</small></div>';
      $('#connection').innerHTML = online
        ? '<span class="dot green"></span>' + esc(mac ? 'Windows 已连接' : 'Mac 已连接')
        : local.paired && mac
          ? '<span class="dot"></span>Windows 离线'
          : icon('add') + (local.pending ? '核对配对码' : '连接设备');
      if (dialog === 'pair' && (document.activeElement?.id !== 'address' || local.pending))
        pairBox();
      if (local.pending && mac && !modal.open) pairBox();
      if (dialog === 'pair' && !mac && connected && online !== was) {
        closeBox();
        toast('已连接到 Mac');
      }
      prevLocal = loc;
    }
    if (optionsChanged && prev && view === 'settings') settingsPage();
    if (data !== prev || optionsChanged) {
      if (
        prev &&
        !presenting &&
        !prefs.Quiet &&
        online &&
        state.items?.[0] &&
        (!latest || state.items.some((it) => it.ID === latest)) &&
        state.items[0].From !== local.role &&
        state.items[0].ID !== latest
      )
        toast('收到' + (state.items[0].Text ? '新消息' : '文件 · ' + state.items[0].Name));
      latest = state.items?.[0]?.ID;
      const old = prev ? JSON.parse(prev) : [];
      if ((!connected || !desktopSession().mode) && $('#viewer')) stopViewer();
      if (
        !prev ||
        (['settings', 'remote'].includes(view) &&
          JSON.stringify([
            old[0].mode,
            old[0].until,
            old[0].reverseMode,
            old[0].reverseUntil,
            old[0].reverseID,
            ...old.slice(1),
          ]) !==
            JSON.stringify([
              state.mode,
              state.until,
              state.reverseMode,
              state.reverseUntil,
              state.reverseID,
              local.paired,
              local.peer,
              local.address,
              connected,
            ])) ||
        (view === 'folder' && (old[0].folder !== state.folder || connected !== old[4]))
      )
        render();
      else if ($('#list')) renderList();
      prev = data;
    }
  } catch (e) {
    notice('轻渡服务未连接，请从应用重新打开。');
    online = false;
    connected = false;
    if (presenting) closeBox();
    if ($('#viewer')) {
      stopViewer();
      $('#viewer').remove();
    }
  }
}
let latest;
async function poll() {
  await sync();
  setTimeout(
    poll,
    presenting ? 700 : local.pending || dialog === 'pair' ? 1000 : document.hidden ? 5500 : 2400,
  );
}
function navigate(v) {
  $('#show').hidden = mac || !connected;
  stopViewer();
  resetList();
  view = v;
  query = '';
  tab = '全部';
  folder = '';
  render();
  window.scrollTo(0, 0);
}
function render() {
  document
    .querySelectorAll('nav button,#settings')
    .forEach((b) => b.classList.toggle('selected', (b.dataset.key || 'settings') === view));
  $('#title').textContent = nav[view] || '设置';
  if (view === 'folder') return folderPage();
  if (view === 'remote') return remotePage();
  if (view === 'settings') return settingsPage();
  const cmd = mac ? '⌘' : 'Ctrl';

  const hero =
    '<div class="hero"><div class="hero-copy"><h2>拖放文件到这里</h2><p>按 <kbd>' +
    cmd +
    ' V</kbd> 粘贴截图、文字或链接</p><div class="actions">' +
    button('files', '选择文件', 'folder', 'primary') +
    button('compose', '发送文本', 'text') +
    '</div></div><img draggable="false" alt="Mac 与 Windows 互传" src="/art.svg"></div>';
  let clip =
    '<div class="panel"><h3>跨设备粘贴</h3><p>在任意应用复制后，回到这里按 ' +
    cmd +
    ' + V 即可发送。点击记录旁的复制按钮，在另一台电脑粘贴使用。</p><div class="bar">' +
    button('paste', '读取剪贴板', 'clip', 'primary') +
    button('compose', '发送文本', 'text') +
    '</div></div>';
  page.innerHTML = (view === 'transfer' ? hero : view === 'clip' ? clip : '') + listHeader();
  $('#search').oninput = (e) => {
    query = e.target.value;
    updateFilters();
  };
  renderList();
}
function kind(it) {
  if (it.Dir) return 'folder';
  if (it.Text) return /^https?:\/\/[^\s]+$/i.test(it.Text) ? 'link' : 'text';
  const ext = it.Name.split('.').pop().toLowerCase();
  return (
    Object.entries({
      image: 'png jpg jpeg bmp gif webp avif',
      video: 'mp4 webm mov',
      audio: 'm4a mp3 ogg wav',
      pdf: 'pdf',
      zip: 'zip rar 7z gz tar',
      source: 'md txt json js css html py log csv go xml yaml yml ts srt ini java sql rs tex',
    }).find(([k, v]) => v.split(' ').includes(ext))?.[0] || 'file'
  );
}
const urlOf = (it) =>
  it.ID
    ? '/api/download?id=' + encodeURIComponent(it.ID)
    : '/api/read?path=' + encodeURIComponent(it.Path);
const down = (it, full = false) =>
  '<a class="' +
  (full ? 'btn primary' : 'plain btn') +
  '" title="下载" aria-label="下载" href="' +
  esc(urlOf(it)) +
  '" download>' +
  icon('download') +
  (full ? '下载文件' : '') +
  '</a>';
function row(it) {
  let k = kind(it),
    key = it.ID || it.Path,
    title = it.Text || it.Name;

  const choosing = it.ID && selecting;
  const checked = selected.has(key);
  const detail = it.Dir ? '文件夹' : it.Text ? (k === 'link' ? '链接' : '文本') : size(it.Size);
  const direction = it.ID ? (it.From === local.role ? '已发送' : '已接收') : '';
  const mark = choosing ? '<span class="check"></span>' : '';
  const attributes = choosing ? 'role="checkbox" aria-checked="' + checked + '"' : 'role="button"';
  const label =
    '<div class="grow"><div class="ell" title="' +
    esc(title.slice(0, 300)) +
    '"><b>' +
    esc(title.slice(0, 180)) +
    '</b></div><small class="ell">' +
    detail +
    '<span class="shorttime"> · ' +
    time(it.Time) +
    '</span></small></div>';
  const badge = it.ID
    ? '<span class="direction ' +
      (it.From === local.role ? 'out' : 'in') +
      '">' +
      direction +
      '</span>'
    : '';
  return (
    '<div class="row entry ' +
    (choosing && checked ? 'picked' : '') +
    '" ' +
    attributes +
    ' tabindex="0" data-act="' +
    (choosing ? 'toggleItem' : 'preview') +
    '" data-key="' +
    esc(key) +
    '">' +
    mark +
    fileTile(it) +
    label +
    badge +
    '<span class="rowtime">' +
    time(it.Time) +
    '</span>' +
    (choosing
      ? ''
      : '<div class="actions">' +
        (it.ID && mac && local.paired
          ? tool(
              'project',
              'pc',
              state.presenting ? '在 Windows 大屏显示' : '如何在 Windows 大屏显示',
              key,
              state.presenting ? 'accent' : '',
            )
          : '') +
        (it.ID
          ? tool('star', 'star', it.Star ? '取消收藏' : '收藏', key, it.Star ? 'favorite' : '')
          : '') +
        (it.Dir ? '' : it.Text ? tool('copy', 'copy', '复制', key) : down(it)) +
        (it.ID
          ? removed(it)
            ? tool('restoreRecords', 'refresh', '恢复记录', key) +
              (mac || it.From === 'pc' ? tool('remove', 'delete', '两端删除', key) : '')
            : tool('remove', 'delete', '删除记录', key)
          : '') +
        '</div>') +
    '</div>'
  );
}
const itemFor = (key) =>
  (state.items || []).find((it) => it.ID === key) || entries.find((it) => it.Path === key);
async function preview(it, theater = false) {
  const version = ++previewVersion;
  if (!it) return toast('记录已变更，请刷新');
  if (it.Dir) {
    folder = it.Path;
    return folderPage();
  }
  let k = kind(it),
    src = esc(urlOf(it)) + '&amp;preview=1',
    s = '';
  if (it.Text) s = '<pre class="wrap">' + esc(it.Text) + '</pre>';
  else if (k === 'image') s = '<img alt="图片预览" src="' + src + '">';
  else if (k === 'audio' || k === 'video') s = '<' + k + ' controls src="' + src + '"></' + k + '>';
  else if (k === 'pdf') s = '<iframe title="PDF 预览" src="' + src + '"></iframe>';
  else if (k === 'source') {
    const res = await fetch(urlOf(it), { headers: { Range: 'bytes=0-524287' } });
    if (!res.ok && it.Size) throw Error('文件无法读取');
    s =
      '<pre class="wrap">' +
      esc(it.Size ? await res.text() : '空文件') +
      (it.Size > 524288 ? '\n… 仅预览前 512 KB' : '') +
      '</pre>';
  } else s = empty('file', '暂不支持直接预览', '请下载后打开，或使用远程桌面在 Mac 中查看');
  if (theater && (!presenting || version !== previewVersion)) return;
  let key = it.ID || it.Path;
  openBox(
    theater ? 'show' : 'preview',
    it.Name || '内容详情',
    '<div class="preview">' +
      s +
      '</div><div class="actions">' +
      (theater ? button('fullPreview', '全屏', 'expand') + button('close', '退出大屏') : '') +
      (k === 'link'
        ? '<a class="btn" href="' +
          esc(it.Text) +
          '" target="_blank" rel="noopener noreferrer">打开链接</a>'
        : '') +
      (k === 'image' || it.Text ? button('copy', '复制', 'copy', '', key) : '') +
      (it.ID && !theater
        ? removed(it)
          ? button('restoreRecords', '恢复记录', 'refresh', '', key)
          : button('remove', '删除记录', 'delete', 'plain danger', key)
        : '') +
      (it.Text ? '' : down(it, true)) +
      '</div>',
    theater || !it.Text,
  );
  if (theater) modal.classList.add('theater');
}
const tailLink =
  '<a target="_blank" rel="noopener" href="https://tailscale.com/download">下载 Tailscale ↗</a>';
function pairBox() {
  let s = '';
  if (local.pending)
    s =
      '<p class="desc">请确认两台设备上的配对码完全一致。' +
      (mac
        ? '请求来自 ' + esc(local.pending.Name) + ' · ' + esc(local.pending.Address)
        : '一致后请在 Mac 上允许配对。') +
      '</p><div class="code">' +
      esc(local.pending.Code) +
      '</div><p class="sub">配对后，Windows 可查看传输历史、收藏及已共享的目录。屏幕与控制需要额外授权。</p><div class="actions">' +
      button('cancel', '拒绝或取消') +
      (mac ? button('approve', '允许配对', '', 'primary', local.pending.Code) : '') +
      '</div>';
  else if (mac) {
    s =
      '<p class="desc">' +
      (local.paired
        ? '在 Windows 连接窗口可切换到下方任一可达地址。'
        : '在 Windows 上运行 Qingdu.exe，输入下方地址，然后核对两端的配对码。') +
      '</p>';
    s +=
      (local.ips || [])
        .map(
          (ip) =>
            '<div class="bar ip"><strong>' +
            esc(ip) +
            '</strong><small>' +
            (ip.startsWith('100.') ? '虚拟专网' : '局域网') +
            '</small>' +
            tool('copystr', 'copy', '复制地址', ip) +
            '</div>',
        )
        .join('') || '<div class="tip">未检测到可用地址，请检查网络。</div>';
    if (!local.paired)
      s +=
        '<div class="bar" style="margin-top:12px">' +
        (local.pairing
          ? '<span class="sub grow"><i class="dot green"></i>等待连接 · 开放 3 分钟</span>' +
            button('cancel', '停止配对')
          : button('pair', '开启配对', '', 'primary')) +
        '</div>';
    if (local.ips?.length)
      s +=
        '<details ' +
        (local.download ? 'open' : '') +
        '><summary>从浏览器下载 Windows 1.6.0</summary><p class="desc">可用 U 盘拷贝 Qingdu.exe，或在可信家庭网络临时提供安装包。此 HTTP 链接未加密，仅包含程序，请勿在公共网络使用。</p>' +
        (local.download
          ? '<div class="ip wrap">' +
            esc(local.download) +
            '</div><small>在 Windows 浏览器输入此地址，5 分钟内有效。</small>' +
            button('cancel', '停止下载与配对', '', 'plain')
          : '<div class="bar"><select id="ip">' +
            local.ips.map((ip) => '<option>' + esc(ip) + '</option>').join('') +
            '</select>' +
            button('installer', '生成下载地址') +
            '</div>') +
        '</details>';
  } else
    s =
      '<p class="desc">打开 Mac 上的轻渡，点击「连接设备」，在下方输入 Mac 的 IPv4 地址。</p><input id="address" placeholder="例如 192.168.1.20" value="' +
      esc(local.address?.split(':')[0]) +
      '"><div class="actions">' +
      button('connect', local.paired ? '更新地址并连接' : '请求配对', '', 'primary') +
      '</div>';
  if (!local.pending)
    s +=
      '<details><summary>异地连接</summary><p class="desc">两端安装 Tailscale，登录同一个私人网络，填写 Mac 的 100.x 地址。请保持 Mac 唤醒且轻渡运行。无需配置公网端口。</p>' +
      tailLink +
      '</details>';
  openBox('pair', local.pending ? '核对配对码' : mac ? '连接 Windows' : '连接 Mac', s);
}
function settingsPage() {
  page.innerHTML =
    '<div class="panel"><h3>配对设备</h3><p>' +
    (local.paired
      ? esc(mac ? local.peer || 'Windows' : local.address) + (online ? ' · 已连接' : ' · 离线')
      : '尚未配对') +
    '</p><div class="bar">' +
    button('pair', local.paired ? '连接详情' : '连接设备', 'add', 'primary') +
    (mac && local.paired ? button('sendClient', '发送 Windows 1.6.0 更新包', 'send') : '') +
    (mac && local.paired
      ? button('recoverClient', 'Windows 端打不开？', 'download', 'plain accent')
      : '') +
    (local.paired ? button('forget', '解除配对', '', 'danger') : '') +
    '</div></div>' +
    downloadPanel() +
    preferencesPanel() +
    '<div class="panel"><h3>异地使用</h3><p>两端加入同一个 Tailscale 私人网络。在 Windows 的连接窗口填写 Mac 的 100.x 地址，即可从外网访问。出门前请保持 Mac 唤醒，并按需在远程桌面中限时授权。</p>' +
    tailLink +
    '</div><div class="panel"><h3>本地数据</h3><p>文件副本和消息记录保存在 Mac 上。解除配对会保留历史，新配对的设备也能看到这些记录。已下载的文件保存在本机。</p><small class="wrap">本机数据目录　' +
    esc(local.dir) +
    '</small></div><small>轻渡 1.6.0 · 设备间 TLS 加密传输 · <a download href="/notices.txt">第三方许可</a></small>';
}
async function folderPage() {
  let root = state.folder;
  page.innerHTML =
    '<div class="panel"><h3>' +
    (root ? '只读共享 · ' + esc(root) : '在 Windows 上浏览 Mac 文件') +
    '</h3><p>' +
    (root
      ? '目录内容随 Mac 更新。选择文件可预览或下载。'
      : '在 Mac 上选择一个文件夹，配对后即可浏览其中的内容，无需逐个发送。') +
    '</p><div class="bar">' +
    (mac
      ? button('folder', root ? '更换文件夹' : '选择文件夹', 'folder', 'primary') +
        (root ? button('unshare', '停止共享', '', 'danger') : '')
      : '') +
    (root
      ? button('refresh', '刷新', 'refresh') +
        '<a class="btn" download href="/api/zip?path=' +
        encodeURIComponent(folder) +
        '">下载当前目录 ZIP</a>'
      : '') +
    '</div></div><div id="directory"></div>';
  if (!root) {
    folder = '';
    entries = [];
    return;
  }
  let node = $('#directory');
  node.textContent = '正在读取…';
  try {
    let data = await api('/api/browse?path=' + encodeURIComponent(folder));
    if (node !== $('#directory')) return;
    entries = data.sort(
      (a, b) => Number(b.Dir) - Number(a.Dir) || a.Name.localeCompare(b.Name, 'zh'),
    );
    let crumbs = button('crumb', esc(root), 'folder', 'plain crumb', ''),
      parts = folder.split('/').filter(Boolean);
    parts.forEach(
      (v, i) =>
        (crumbs +=
          ' / ' + button('crumb', esc(v), '', 'plain crumb', parts.slice(0, i + 1).join('/'))),
    );
    node.innerHTML =
      '<div class="bar">' +
      crumbs +
      '<label class="search folder-search">' +
      icon('search') +
      '<input type="search" id="folderSearch" aria-label="搜索当前目录" placeholder="搜索当前目录"></label></div><div class="list"></div>';
    const search = $('#folderSearch');
    search.oninput = () => {
      const term = search.value.toLowerCase().trim();
      node.querySelector('.list').innerHTML =
        entries
          .filter((it) => it.Name.toLowerCase().includes(term))
          .map(row)
          .join('') || empty('folder', term ? '没有匹配的文件' : '空文件夹');
    };
    search.oninput();
  } catch (e) {
    node.textContent = e.message;
  }
}
let disposeDesktop,
  inputQueue = [],
  sending = false,
  control = false;
let selectedHost = '',
  inputURL = '';
function desktopSession() {
  const host = state.reverseMode ? 'pc' : state.mode ? 'mac' : selectedHost || local.role;
  const reverse = host === 'pc';
  const mode = reverse ? state.reverseMode : state.mode;
  return {
    host,
    reverse,
    mode,
    here: host === local.role,
    until: reverse ? state.reverseUntil : state.until,
  };
}
const windowsQualities = {
  native: '超清 · 最高 4K',
  sharp: '清晰 · 2560',
  smooth: '均衡 · 1920',
  wan: '异地 · 1600',
  lite: '省流 · 1280',
};
function remotePage() {
  $('#show').hidden = mac || !connected;
  stopViewer();
  const { host, reverse, mode, here, until } = desktopSession();
  const target = reverse ? 'Windows' : 'Mac',
    viewer = reverse ? 'Mac' : 'Windows';
  const direction = (id, label) =>
    '<button data-act="direction" data-key="' +
    id +
    '" aria-pressed="' +
    (host === id) +
    '" ' +
    (mode ? 'disabled' : '') +
    '>' +
    icon(id) +
    label +
    '</button>';
  let title,
    body,
    actions = '';
  if (mode) {
    title = target + (mode === 'control' ? ' 已允许键鼠控制' : ' 正在只读共享');
    body =
      '授权至 ' +
      time(until) +
      '。' +
      (here
        ? '在 ' + viewer + ' 上打开「远程桌面」，点击「打开大屏」。'
        : '退出画面后，授权仍保留至到期或手动停止。');
    actions = here
      ? button('stop', '立即停止共享', '', 'danger')
      : button('watch', '打开大屏', 'expand', 'primary');
  } else if (!local.paired) {
    title = '先连接另一台电脑';
    body = '完成配对后，就可以在两台电脑之间切换控制方向。';
    actions = button('pair', '连接设备', 'remote', 'primary');
  } else if (here) {
    title = '将这台 ' + target + ' 共享给 ' + viewer;
    body = reverse
      ? '确认后，Mac 可以查看 Windows 主屏幕。选择键鼠控制后，还可以操作这台电脑。'
      : '确认后，在系统选择器中点选要共享的屏幕。键鼠控制还需要「辅助功能」权限。';
    actions =
      '<div class="bar"><select id="mode" aria-label="共享权限"><option value="view">只读投屏</option><option value="control">投屏与键鼠控制</option></select><select id="hours" aria-label="授权时长"><option value="1">1 小时</option><option value="4">4 小时</option><option value="8">8 小时</option><option value="24">24 小时</option></select>' +
      button('grant', '开始授权', 'remote', 'primary') +
      '</div><p id="grantNote" role="status" hidden></p>';
    if (reverse && connected && !state.bidirectional) {
      body = '请先将 Mac 端更新至轻渡 1.5.0 或更高版本。';
      actions = '';
    }
  } else {
    title = '等待 ' + target + ' 端授权';
    body =
      '在 ' +
      target +
      ' 上打开轻渡 → 远程桌面 → ' +
      viewer +
      ' 控制 ' +
      target +
      '，选择「投屏与键鼠控制」并开始授权。完成后，这里会出现「打开大屏」。';
    if (reverse) actions = button('sendClient', '发送 Windows 1.6.0 更新包', 'send');
  }
  const tip = here
    ? (reverse
        ? '共享期间，点击屏幕顶部的「停止共享」可立即撤销授权。断开连接后本次共享会结束。'
        : '点击菜单栏纸飞机可立即停止。共享期间会阻止 Mac 自动睡眠。') +
      ' 对方可见屏幕上的私人信息。投屏不包含声音。切换方向前请先停止共享。'
    : (reverse
        ? 'Windows 端需使用 1.5.0 或更高版本。点击画面开始操作，⌘ 对应 Windows 的 Ctrl。'
        : '点击画面开始操作，Ctrl 对应 Mac 的 ⌘。') +
      ' 系统保留的快捷键可能无法转发。可通过「输入文字」发送中文。「原画定格」会暂停操作。';
  page.innerHTML =
    '<div class="directions" role="group" aria-label="控制方向">' +
    direction('mac', 'Windows 控制 Mac') +
    direction('pc', 'Mac 控制 Windows') +
    '</div><div class="panel remote-panel"><div class="remote-copy"><h3>' +
    title +
    '</h3><p>' +
    body +
    '</p>' +
    actions +
    '</div><img src="/art.svg" alt=""></div><div id="display"></div><div class="tip blue">' +
    tip +
    '</div>';
}
function stopViewer() {
  if (dialog === 'remoteText') closeBox();
  disposeDesktop?.();
  disposeDesktop = null;
  if (control) {
    inputQueue = [];
    sendInput({ Kind: 'release' });
  }
  control = false;
}
async function sendInput(ev) {
  if (!control) return;
  if (ev.Kind === 'move' && inputQueue.at(-1)?.Kind === 'move') inputQueue.pop();
  if (inputQueue.length > 120 && ev.Kind !== 'release' && ev.Kind !== 'up') return;
  inputQueue.push({ url: inputURL, Kind: ev.Kind, ev });
  if (sending) return;
  sending = true;
  try {
    while (inputQueue.length) {
      const item = inputQueue.shift();
      await post(item.url, item.ev);
    }
  } catch (e) {
    inputQueue = [];
    toast(e.message);
  } finally {
    sending = false;
  }
}
function watch() {
  $('#show').hidden = true;
  const { here, mode } = desktopSession();
  if (here || !mode || $('#viewer')) return;
  const key = mac ? encodeURIComponent(state.reverseID) : '';
  inputURL = mac ? '/reverse/input?id=' + key : '/api/input';
  $('.directions').hidden = true;
  $('.remote-panel').hidden = true;

  control = mode === 'control';
  $('#display').innerHTML =
    '<div id="viewer"><div class="bar"><span class="grow" id="fps">正在连接…</span><select id="quality" aria-label="画质">' +
    (mac
      ? options(windowsQualities, windowsQualities[prefs.Quality] ? prefs.Quality : 'smooth')
      : options(qualities, prefs.Quality)) +
    '</select><button id="zoom">1:1</button><button id="freeze">原画定格</button>' +
    (control ? button('type', '输入文字') : '') +
    tool('shotLive', 'camera', '框选截图') +
    button('expand', '全屏', 'expand') +
    button('leave', '退出') +
    '</div><div class="stage"><canvas id="screen" tabindex="0" aria-label="远程桌面"></canvas></div></div>';
  const img = $('#screen');
  disposeDesktop = desktopPlayer(
    img,
    $('#quality'),
    $('#fps'),
    $('#freeze'),
    $('#zoom'),
    () => {
      if (control) {
        inputQueue = [];
        sendInput({ Kind: 'release' });
      }
    },
    key,
  );
  const flags = (e) => (e.ctrlKey || e.metaKey ? 1 : 0) + (e.shiftKey ? 2 : 0) + (e.altKey ? 4 : 0);
  if (control) {
    function pointer(e, kind) {
      e.preventDefault();
      if (!img.dataset.live) return;
      let r = img.getBoundingClientRect(),
        clamp = (n) => Math.max(0, Math.min(1, n));
      sendInput({
        Kind: kind,
        X: clamp((e.clientX - r.x) / r.width),
        Y: clamp((e.clientY - r.y) / r.height),
        Button: e.button === 2 ? 2 : 0,
        Flags: flags(e),
        Clicks: Math.min(e.detail || 1, 3),
      });
    }
    img.oncontextmenu = (e) => e.preventDefault();
    img.onmousedown = (e) => {
      img.focus();
      pointer(e, 'down');
    };
    img.onmouseup = (e) => pointer(e, 'up');
    img.onmousemove = (e) => pointer(e, 'move');
    img.onmouseleave = img.onblur = () => sendInput({ Kind: 'release' });
    img.onwheel = (e) => {
      if (!img.dataset.live || e.shiftKey) return;
      e.preventDefault();
      sendInput({ Kind: 'scroll', Delta: Math.round(Math.max(-1000, Math.min(1000, e.deltaY))) });
    };
    img.onkeydown = (e) => {
      if (
        !img.dataset.live ||
        ['Shift', 'Control', 'Meta', 'Alt', 'F11'].includes(e.key) ||
        e.isComposing
      )
        return;
      e.preventDefault();
      sendInput({ Kind: 'key', Code: e.code, Flags: flags(e) });
    };
  }
}
function needConnection() {
  if (connected) return true;
  pairBox();
  return false;
}
async function sendText(text) {
  if (!needConnection()) return;
  await post('/api/text', { Text: text });
  closeBox();
  await sync();
  toast(mac && !online ? '已保存，Windows 连接后可查看' : '已发送');
}
async function copyItem(it) {
  if (it.Text) await navigator.clipboard.writeText(it.Text);
  else {
    const img = await createImageBitmap(await (await fetch(urlOf(it) + '&preview=1')).blob());
    let canvas = document.createElement('canvas');
    canvas.width = img.width;
    canvas.height = img.height;
    canvas.getContext('2d').drawImage(img, 0, 0);
    img.close();
    const blob = await new Promise((r) => canvas.toBlob(r));
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
  }
  toast('已复制到本机剪贴板');
}
let takingShot = false,
  lastShotID = '',
  currentShot;
window.qingduRefresh = async () => {
  if (!takingShot) presentShot((await api('/local')).shot);
};
function captureBox() {
  const keys = mac ? 'Control + Option + A' : 'Ctrl + Alt + A';
  openBox(
    'capture',
    '截取本机屏幕',
    '<p class="desc">拖动框选任意应用，按 Esc 取消。' +
      (mac ? '按空格可切换到窗口截图。' : '可跨显示器框选。') +
      '</p><div class="shot-modes">' +
      button('takeShot', '框选截图', 'region', 'primary', 'region') +
      button('takeShot', '全屏截图<small>主显示器</small>', 'pc', '', 'full') +
      '</div><div class="shot-options"><label><input id="hideShot" type="checkbox" checked>截图时隐藏轻渡</label>' +
      '<label><input id="delayShot" type="checkbox">延迟 3 秒</label></div><small>' +
      (local.hotkey
        ? '在其他应用中按 <kbd>' + keys + '</kbd> 快速框选'
        : '快捷键 ' + keys + ' 不可用，可直接点击上方按钮') +
      '</small>',
  );
}
async function takeShot(mode, live = false) {
  if (takingShot) return;
  const options = {
    Mode: mode,
    Hide: !live && $('#hideShot').checked,
    Delay: !live && $('#delayShot').checked,
  };
  takingShot = true;
  if (!live) closeBox();
  try {
    // Allow the modal to disappear before taking a shot that includes this window.
    if (!options.Hide) await new Promise((resolve) => setTimeout(resolve, 180));
    const result = await post('/shot/take', options);
    if (result) presentShot(result);
  } finally {
    takingShot = false;
  }
}
function discardShot() {
  if (!currentShot) return;
  post('/shot/discard?id=' + encodeURIComponent(currentShot.ID)).catch(() => {});
  currentShot = undefined;
}
function presentShot(shot) {
  if (!shot || shot.ID === lastShotID) return;
  if (modal.open && !['capture', 'shot'].includes(dialog)) return;
  lastShotID = shot.ID;
  currentShot = shot;
  if (shot.Error) {
    if (dialog === 'shot') closeBox();
    discardShot();
    return toast(shot.Error);
  }
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  const url = '/shot/image?id=' + encodeURIComponent(shot.ID);
  openBox(
    'shot',
    shot.Name,
    '<div class="preview"><img id="shotImage" src="' +
      url +
      '" alt="本机截图"></div>' +
      '<div class="actions"><small class="grow">仅本机预览 · 10 分钟后清除</small>' +
      button('capture', '重新截图', 'refresh', 'plain') +
      button('copyShot', '复制', 'copy') +
      '<a class="btn" download="' +
      esc(shot.Name) +
      '" href="' +
      url +
      '&amp;save=1">' +
      icon('download') +
      '保存 PNG</a>' +
      button('sendShot', '发送到传输台', 'send', 'primary') +
      '</div>',
    true,
  );
  clearTimeout(shotExpiry);
  shotExpiry = setTimeout(() => {
    if (dialog === 'shot' && currentShot === shot) {
      closeBox();
      toast('截图已清除');
    }
  }, 600000);
}
let shotExpiry;
async function shotBlob(shot) {
  const res = await fetch('/shot/image?id=' + encodeURIComponent(shot.ID));
  if (!res.ok) throw Error('截图已过期，请重新截取');
  return res.blob();
}
async function act(name, key, btn) {
  switch (name) {
    case 'capture':
      if (dialog === 'shot') closeBox();
      return captureBox();
    case 'takeShot':
      return takeShot(key);
    case 'shotLive':
      return takeShot('region', true);
    case 'copyShot':
      try {
        await navigator.clipboard.write([
          new ClipboardItem({ 'image/png': shotBlob(currentShot) }),
        ]);
        toast('截图已复制到本机剪贴板');
      } catch {
        toast('无法复制，请检查剪贴板权限或保存 PNG');
      }
      return;
    case 'sendShot': {
      if (!mac && !connected) return toast('请先连接 Mac，或保存 PNG 到本机');
      const shot = currentShot;
      const res = await fetch('/api/file?name=' + encodeURIComponent(shot.Name), {
        method: 'POST',
        body: await shotBlob(shot),
      });
      if (!res.ok) throw Error((await res.json().catch(() => ({}))).error || '截图发送失败');
      if (currentShot === shot) closeBox();
      toast('截图已发送到传输台');
      return sync();
    }
    case 'show':
      return startShow();
    case 'fullPreview':
      return document.fullscreenElement
        ? document.exitFullscreen()
        : modal.querySelector('.preview').requestFullscreen();
    case 'project':
      if (!state.presenting) await sync();
      if (!state.presenting) return toast('请先在 Windows 端点击右上角「大屏模式」');
      await post('/api/show', { ID: key });
      toast('已推送到 Windows 大屏');
      return;
    case 'close':
      return closeBox();
    case 'viewRemote':
      return navigate('remote');
    case 'nav':
      return navigate(key);
    case 'settings':
      return navigate('settings');
    case 'tab':
      tab = key;
      return updateFilters();
    case 'pair':
      if (mac && !local.paired && !local.pairing) {
        await post('/pair');
        await sync();
      }
      return pairBox();
    case 'recoverClient':
      pairBox();
      if ($('#box details')) $('#box details').open = true;
      return;
    case 'sendClient':
      await post('/send-client');
      toast('已发送到传输台，请在 Windows 下载并运行 Qingdu-1.6.0.exe');
      break;
    case 'installer':
      await post('/installer', { Address: $('#ip').value });
      await sync();
      return pairBox();
    case 'cancel':
      await post('/cancel');
      closeBox();
      break;
    case 'approve':
      await post('/approve', { Code: key });
      closeBox();
      toast('配对成功');
      break;
    case 'connect':
      await post('/connect', { Address: $('#address').value });
      closeBox();
      await sync();
      if (local.pending) pairBox();
      return;
    case 'forget':
      return openBox(
        'forget',
        '解除配对？',
        '<p class="desc">' +
          (mac
            ? 'Windows 将失去访问权限，屏幕授权和目录共享会一并关闭。已传输的记录仍保留。'
            : connected
              ? '将同时撤销 Mac 上的授权，保留传输历史。'
              : '当前离线，此操作只能清除本机连接。请在 Mac 的设置中一并解除配对，以撤销访问权限。') +
          '</p><div class="actions">' +
          button('close', '取消') +
          button('confirmForget', '解除配对', '', 'danger') +
          '</div>',
      );
    case 'confirmForget':
      if (!mac && connected) await post('/api/unpair');
      await post('/forget');
      closeBox();
      break;
    case 'files':
      if (needConnection()) $('#files').click();
      return;
    case 'jobs':
    case 'retryAll':
    case 'retryJob':
    case 'pauseJobs':
    case 'cancelJob':
    case 'clearJobs':
      return jobAction(name, key);
    case 'shortcuts':
      return showShortcuts();
    case 'selectMode':
      selecting = !selecting;
      selected.clear();
      return renderList();
    case 'toggleItem':
      return toggleSelection(key);
    case 'selectAll':
      return selectAll();
    case 'more':
      limit += 60;
      return renderList();
    case 'clearFilters':
      resetList();
      query = '';
      tab = '全部';
      return render();
    case 'batchStar':
      return submitBatch(key, [...selected]);
    case 'batchRemove':
      return confirmRemoval([...selected], true);
    case 'hideRecords':
      return changeHistory('remove', key);
    case 'restoreRecords':
      return changeHistory('restore', key);
    case 'skipStars':
      for (const item of shown) if (item.Star) selected.delete(item.ID);
      return renderList();
    case 'showLocation':
      navigate('settings');
      $('.download-panel')?.scrollIntoView({ block: 'center' });
      return;
    case 'location': {
      const next = await post('/downloads/location', { Action: key });
      if (!next) return;
      local.options = next;
      if (view === 'settings') settingsPage();
      toast(key === 'default' ? '已恢复默认下载方式' : '下载位置已更新');
      return;
    }
    case 'openDownloads':
      return post('/downloads/open', { Key: key });
    case 'batchDelete':
      return submitBatch('delete', key.split(','));
    case 'compose':
      if (!needConnection()) return;
      openBox(
        'compose',
        '发送文本',
        '<textarea id="message" placeholder="输入文字或粘贴链接…"></textarea><div class="actions">' +
          button('send', '发送', 'send', 'primary') +
          '</div>',
      );
      $('#message').focus();
      return;
    case 'send':
      return sendText($('#message').value);
    case 'paste': {
      if (!needConnection()) return;
      const clips = await navigator.clipboard.read();
      for (let item of clips) {
        if (item.types.includes('image/png'))
          return upload([
            new File([await item.getType('image/png')], '截图-' + Date.now() + '.png', {
              type: 'image/png',
            }),
          ]);
      }
      const t = await navigator.clipboard.readText();
      if (t) return sendText(t);
      return toast('剪贴板中没有文字或图片');
    }
    case 'copystr':
      await navigator.clipboard.writeText(key);
      return toast('已复制');
    case 'copy':
      return copyItem(itemFor(key));
    case 'preview':
      return preview(itemFor(key));
    case 'remove':
      return confirmRemoval([key]);
    case 'delete':
      const deletion = await post('/api/delete', { ID: key });
      closeBox();
      toast(deletion.cleanupFailed ? '记录已删除，但磁盘副本清理失败' : '已从两端删除记录');
      break;
    case 'star':
      await post('/api/star', { ID: key });
      break;
    case 'folder':
      await post('/folder');
      folder = '';
      await sync();
      return folderPage();
    case 'unshare':
      await post('/unshare');
      folder = '';
      break;
    case 'refresh':
      return folderPage();
    case 'crumb':
      folder = key;
      return folderPage();
    case 'direction':
      if (!desktopSession().mode) {
        selectedHost = key;
        remotePage();
      }
      return;
    case 'grant':
      if (!local.paired) return act('pair');
      if (!mac && !connected) return toast('请先连接 Mac');
      const note = $('#grantNote');
      note.hidden = false;
      note.textContent = mac ? '请在系统窗口确认，并选择要共享的屏幕…' : '请在 Windows 确认共享…';
      try {
        await post('/screen', { Mode: $('#mode').value, Hours: +$('#hours').value });
      } catch (err) {
        note.textContent = err.message;
        return;
      }
      note.hidden = true;
      break;
    case 'stop':
      await post('/screen');
      break;
    case 'watch':
      return watch();
    case 'expand':
      return document.fullscreenElement
        ? document.exitFullscreen()
        : $('#viewer').requestFullscreen();
    case 'leave':
      if (document.fullscreenElement) await document.exitFullscreen();
      return remotePage();
    case 'type': {
      if (!$('#screen')?.dataset.live) return toast('请先恢复直播');
      openBox(
        'remoteText',
        '输入到 ' + (mac ? 'Windows' : 'Mac') + ' 当前光标位置',
        '<textarea id="remoteText" maxlength="500" placeholder="最多 500 字"></textarea><div class="actions">' +
          button('close', '取消') +
          button('typeSend', '发送文字', 'send', 'primary') +
          '</div>',
      );
      $('#remoteText').focus();
      return;
    }
    case 'typeSend': {
      const t = $('#remoteText').value;
      closeBox();
      if (t && $('#screen')?.dataset.live) {
        sendInput({ Kind: 'text', Text: t });
        $('#screen').focus();
      }
      return;
    }
  }
  await sync();
}
document.addEventListener('click', async (e) => {
  const link = e.target.closest('a');
  if (link) {
    if (link.hasAttribute('download') && queueDownload(link)) e.preventDefault();
    return;
  }
  let btn = e.target.closest('[data-act]');
  if (!btn || btn.disabled) return;
  try {
    if (btn.tagName === 'BUTTON') btn.disabled = true;
    await act(btn.dataset.act, btn.dataset.key, btn);
  } catch (e) {
    toast(e.message || '操作失败');
  } finally {
    btn.disabled = false;
  }
});
document.addEventListener('keydown', (e) => {
  if (['Enter', ' '].includes(e.key) && e.target.classList.contains('entry')) {
    e.preventDefault();
    e.target.click();
  }
  if (e.key === 'Enter' && e.target.id === 'address') $('[data-act=connect]').click();
  if (e.key === 'Enter' && e.target.id === 'message' && (e.metaKey || e.ctrlKey))
    $('[data-act=send]').click();
});
$('#files').onchange = (e) => {
  upload([...e.target.files]);
  e.target.value = '';
};
document.addEventListener('paste', (e) => {
  if (modal.open || e.target.closest('input,textarea') || !['transfer', 'clip'].includes(view))
    return;
  let d = e.clipboardData;
  if (d.files.length) {
    e.preventDefault();
    upload([...d.files]);
  } else if (d.getData('text/plain')) {
    e.preventDefault();
    sendText(d.getData('text/plain')).catch((err) => toast(err.message));
  }
});
document.addEventListener('dragover', (e) => {
  e.preventDefault();
  if (!modal.open && e.dataTransfer.types.includes('Files')) $('#drop').hidden = false;
});
document.addEventListener('dragleave', (e) => {
  if (!e.relatedTarget) $('#drop').hidden = true;
});
document.addEventListener('drop', (e) => {
  e.preventDefault();
  $('#drop').hidden = true;
  if (modal.open) return;
  if ([...e.dataTransfer.items].some((i) => i.webkitGetAsEntry?.()?.isDirectory))
    return toast('请使用「共享文件夹」或先压缩文件夹');
  upload([...e.dataTransfer.files]);
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) sync();
});
async function init() {
  const key = location.hash.slice(1);
  if (key) {
    history.replaceState(null, '', '/');
    await api('/start', {}, { 'X-Qingdu': key });
  }
  await poll();
}
init().catch((e) => notice(e.message));
