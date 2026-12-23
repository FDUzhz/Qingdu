'use strict';

// A fetch chunk can contain part of an access unit, or several access units.
// Copy each byte once and never re-concatenate the growing response.
async function readDesktopPackets(response, onPacket, onBeat) {
  const reader = response.body.getReader();
  const header = new Uint8Array(16);
  const fields = new DataView(header.buffer);
  let target = header,
    filled = 0;
  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) throw Error('视频连接结束');
      let pos = 0;
      while (pos < value.length) {
        const n = Math.min(target.length - filled, value.length - pos);
        target.set(value.subarray(pos, pos + n), filled);
        pos += n;
        filled += n;
        if (filled !== target.length) continue;
        filled = 0;
        if (target === header) {
          const bytes = fields.getUint32(0),
            config = fields.getUint32(4);
          if (!bytes && !config) {
            onBeat();
            continue;
          }
          if (
            bytes > 17 * 1024 * 1024 ||
            config >= bytes ||
            config > 65535 ||
            (config && config < 7)
          )
            throw Error('视频包无效');
          target = new Uint8Array(bytes);
        } else {
          const config = fields.getUint32(4);
          onPacket(
            target.subarray(0, config),
            target.subarray(config),
            Number(fields.getBigUint64(8)),
          );
          target = header;
        }
      }
    }
  } finally {
    reader.cancel().catch(() => {});
  }
}

function desktopPlayer(canvas, quality, stats, freeze, scale, release, reverseID = '', grant) {
  const session = grant ? 'until=' + encodeURIComponent(grant) + '&' : '';
  const frameURL = reverseID
    ? '/reverse/frame?id=' + reverseID + '&quality='
    : '/api/frame?' + session + 'quality=';
  const ctx = canvas.getContext('2d', { alpha: false, desynchronized: true });
  const stage = canvas.parentElement;
  const levels = ['sharp', 'smooth', 'wan', 'lite'];
  let stopped = false,
    frozen = false,
    active = null,
    reconnect,
    errors = 0,
    level = 0,
    zoom = false;
  let drawn = 0,
    bytes = 0,
    clock = performance.now(),
    codec = '',
    ready = false;

  function size() {
    if (!ready) return;
    const ratio = zoom
      ? 1 / devicePixelRatio
      : Math.min(stage.clientWidth / canvas.width, stage.clientHeight / canvas.height);
    canvas.style.width = canvas.width * ratio + 'px';
    canvas.style.height = canvas.height * ratio + 'px';
    stage.classList.toggle('actual', zoom);
    scale.textContent = zoom ? '适应窗口' : '1:1';
  }
  const observer = new ResizeObserver(size);
  observer.observe(stage);
  scale.onclick = () => {
    zoom = !zoom;
    size();
  };
  function clear() {
    const wasLive = canvas.dataset.live;
    ready = false;
    canvas.dataset.live = '';
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    if (wasLive) release();
  }
  function draw(frame) {
    const width = frame.displayWidth || frame.width,
      height = frame.displayHeight || frame.height;
    if (!ready || canvas.width !== width || canvas.height !== height) {
      canvas.width = width;
      canvas.height = height;
      ready = true;
      size();
    }
    ctx.drawImage(frame, 0, 0, width, height);
    canvas.dataset.live = frozen ? '' : '1';
    drawn++;
  }
  function update() {
    if (stopped || !ready || document.hidden) return;
    const now = performance.now(),
      dt = now - clock;
    const fps = Math.round((drawn * 1000) / dt);
    const rate = ((bytes * 8) / (dt * 1000)).toFixed(1);
    stats.textContent =
      canvas.width +
      ' × ' +
      canvas.height +
      ' · ' +
      codec +
      (frozen ? ' · 已定格' : drawn ? ' · ' + fps + ' fps · ' + rate + ' Mbps' : ' · 静止');
    drawn = 0;
    bytes = 0;
    clock = now;
  }
  const timer = setInterval(update, 1200);
  function halt() {
    clearTimeout(reconnect);
    active?.abort();
    active = null;
    clear();
  }
  async function still(signal) {
    const res = await fetch(frameURL + 'still', { signal });
    if (!res.ok) throw Error('原画获取失败');
    const image = await createImageBitmap(await res.blob());
    try {
      if (!signal.aborted) {
        codec = '无损 PNG';
        draw(image);
        update();
      }
    } finally {
      image.close();
    }
  }
  async function legacy(signal, received) {
    codec = reverseID ? 'JPEG' : '兼容 JPEG';
    while (!signal.aborted) {
      const res = await fetch(frameURL + (reverseID ? quality.value : 'high'), { signal });
      if (!res.ok) throw Error('兼容画面不可用');
      const blob = await res.blob();
      const image = await createImageBitmap(blob);
      try {
        if (!signal.aborted) {
          bytes += blob.size;
          draw(image);
          received();
        }
      } finally {
        image.close();
      }
    }
  }
  async function stream(controller, profile, received) {
    const { signal } = controller;
    let newest,
      raf,
      decoder,
      decodeTimeout,
      first = true,
      base = Infinity,
      lagCount = 0;
    const dispose = () => {
      clearTimeout(decodeTimeout);
      cancelAnimationFrame(raf);
      newest?.close();
      newest = null;
      if (decoder && decoder.state !== 'closed') decoder.close();
    };
    signal.addEventListener('abort', dispose, { once: true });
    try {
      const res = await fetch('/api/video?' + session + 'profile=' + profile, { signal });
      if (!res.ok) throw Error('视频启动失败');
      codec = 'H.264';
      decoder = new VideoDecoder({
        output(frame) {
          if (signal.aborted) {
            frame.close();
            return;
          }
          clearTimeout(decodeTimeout);
          decodeTimeout = null;
          // Decode reference frames in order, present only the latest on each refresh.
          newest?.close();
          newest = frame;
          if (!raf)
            raf = requestAnimationFrame(() => {
              raf = 0;
              if (!newest) return;
              try {
                draw(newest);
                if (drawn > 3) errors = 0;
              } finally {
                newest.close();
                newest = null;
              }
            });
        },
        error(err) {
          controller.abort(err);
        },
      });
      await readDesktopPackets(
        res,
        (config, data, timestamp) => {
          if (signal.aborted) throw signal.reason;
          received();
          if (first) {
            if (!config.length) throw Error('缺少关键帧');
            const avc =
              'avc1.' +
              Array.from(config.slice(1, 4), (x) => x.toString(16).padStart(2, '0')).join('');
            decoder.configure({
              codec: avc,
              description: config,
              optimizeForLatency: true,
              hardwareAcceleration: 'no-preference',
            });
            first = false;
          }
          // Offset cancels the two computers' different clocks. Measure growth
          // above the fastest arrival, not absolute one-way network latency.
          const delta = performance.now() - timestamp / 1000;
          base = Math.min(base, delta);
          lagCount = delta - base > 230 ? lagCount + 1 : 0;
          if (decoder.decodeQueueSize > 14 || lagCount > 10) throw Error('画面积压');
          bytes += data.length + config.length;
          // A connected stream can still stall in the decoder. An idle
          // desktop sends only heartbeats and needs no new decoded frame.
          decodeTimeout ??= setTimeout(() => controller.abort(Error('等待解码超时')), 3500);
          decoder.decode(
            new EncodedVideoChunk({ type: config.length ? 'key' : 'delta', timestamp, data }),
          );
        },
        () => {
          if (!first) received();
        },
      );
    } finally {
      signal.removeEventListener('abort', dispose);
      dispose();
    }
  }
  async function start() {
    halt();
    if (stopped || document.hidden) return;
    const controller = (active = new AbortController());
    const auto = quality.value === 'auto';
    const fallback =
      reverseID || !window.VideoDecoder || quality.value === 'jpeg' || errors >= (auto ? 4 : 2);
    stats.textContent = frozen
      ? '正在获取无损原画…'
      : fallback
        ? reverseID
          ? '正在连接 Windows…'
          : '正在启动兼容模式…'
        : '正在连接视频…';
    drawn = bytes = 0;
    clock = performance.now();
    let watchdog;
    const retry = () => {
      if (stopped || active !== controller) return;
      halt();
      if (frozen) {
        stats.textContent = '定格失败，请点击恢复直播';
        return;
      }
      if (auto && level < levels.length - 1) level++;
      errors++;
      stats.textContent = fallback
        ? reverseID
          ? '未收到 Windows 画面，正在重连…'
          : '等待重新连接…'
        : '正在调整视频连接…';
      reconnect = setTimeout(start, fallback ? 1500 : 260);
    };
    // Cover the entire frame request, including the response body and image
    // decode. A pending createImageBitmap cannot itself be aborted.
    const received = () => {
      if (controller.signal.aborted) return;
      clearTimeout(watchdog);
      watchdog = setTimeout(retry, frozen ? 15000 : ready ? 5000 : 8000);
    };
    controller.signal.addEventListener('abort', () => clearTimeout(watchdog), { once: true });
    received();
    try {
      if (frozen) await still(controller.signal);
      else if (fallback) await legacy(controller.signal, received);
      else await stream(controller, auto ? levels[level] : quality.value, received);
    } catch {
      retry();
    } finally {
      clearTimeout(watchdog);
    }
  }
  function reset() {
    level = 0;
    errors = 0;
    frozen = false;
    freeze.textContent = '原画定格';
    quality.disabled = false;
    start();
  }
  quality.onchange = () => {
    if (typeof changePreference === 'function') changePreference('Quality', quality.value);
    reset();
  };
  freeze.onclick = () => {
    frozen = !frozen;
    quality.disabled = frozen;
    freeze.textContent = frozen ? '恢复直播' : '原画定格';
    start();
  };
  const change = () => {
    if (document.hidden) halt();
    else reset();
  };
  document.addEventListener('visibilitychange', change);
  start();
  return () => {
    stopped = true;
    halt();
    observer.disconnect();
    clearInterval(timer);
    document.removeEventListener('visibilitychange', change);
  };
}
