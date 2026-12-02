import { createVisualizer } from './visualizer.js';
import { createEqualizer } from './equalizer.js';
import { createProgressBar } from './progress.js';
import { createHistoryList } from './history.js';
import { copyTrackLabel } from './clipboard.js';
import { createReactionsController } from './reactions.js';
import { createStreamController, CLIENT_ID } from './stream.js';

const audio = document.getElementById('audio');
const btnPlay = document.getElementById('play');
const trackInfoEl = document.querySelector('.track-info');
const titleEl = document.getElementById('title');
const artistEl = document.getElementById('artist');
const statusEl = document.getElementById('status');
const volumeEl = document.getElementById('volume');
const volumeIconEl = document.getElementById('volume-icon');
const thumbnailEl = document.getElementById('thumb');
const bgBlurEl = document.getElementById('bg-blur');
const listenersBadgeEl = document.getElementById('listeners-badge');
const listenersCountEl = document.getElementById('listeners-count');

const VOLUME_KEY = 'radio.volume';
const MUTED_KEY = 'radio.muted';

let currentTrackLabel = '';
let currentTrackMeta = null;

function readStore(key) {
  try {
    return localStorage.getItem(key);
  } catch (_) {
    return null;
  }
}

function writeStore(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch (_) {}
}

function setStatus(text) {
  if (statusEl) statusEl.textContent = text;
}

function updatePageTitle(playing) {
  if (!currentTrackLabel) {
    document.title = '📻 Random Radio';
    return;
  }
  document.title = playing
    ? `▶️ ${currentTrackLabel} | Random Radio`
    : `${currentTrackLabel} | Random Radio`;
}

function setPlayState(playing) {
  btnPlay.textContent = playing ? '⏸️' : '▶️';
  btnPlay.setAttribute('aria-pressed', String(playing));
  btnPlay.setAttribute('aria-label', playing ? 'Pause' : 'Play');
  updatePageTitle(playing);
}

function iconForVolume(v, muted) {
  if (muted || v === 0) return '🔇';
  if (v < 0.33) return '🔈';
  if (v < 0.66) return '🔉';
  return '🔊';
}

function setMuteState(muted) {
  volumeIconEl.textContent = iconForVolume(audio.volume, muted);
  volumeIconEl.setAttribute('aria-label', muted ? 'Unmute' : 'Mute');
  volumeIconEl.setAttribute('aria-pressed', String(muted));
}

function applyVolume(value, muted) {
  const v = Math.min(1, Math.max(0, Number.isFinite(value) ? value : 1));
  audio.volume = v;
  audio.muted = muted;
  volumeEl.value = String(Math.round(v * 100));
  setMuteState(muted);
}

function toggleMute(e) {
  if (e) e.preventDefault();
  const muted = !audio.muted;
  audio.muted = muted;
  setMuteState(muted);
  writeStore(MUTED_KEY, muted ? '1' : '0');
}

function stepVolume(delta) {
  const next = Math.min(1, Math.max(0, Math.round((audio.volume + delta) * 10) / 10));
  applyVolume(next, false);
  writeStore(VOLUME_KEY, String(next));
  writeStore(MUTED_KEY, '0');
}

function getCoverUrl(uri, size = '400x400') {
  if (typeof uri !== 'string' || uri === '') return null;
  const base = uri.startsWith('//') ? 'https:' + uri
             : uri.startsWith('http') ? uri
             : 'https://' + uri;
  return base.replace('%%', size);
}

const visualizer = createVisualizer({
  audio,
  bgBlurEl,
  thumbnailEl,
});

const eqToggleBtn = document.getElementById('eq-toggle');
if (eqToggleBtn) {
  createEqualizer({
    toggleBtn: eqToggleBtn,
    popoverEl: document.getElementById('eq-popover'),
    resetBtn: document.getElementById('eq-reset'),
    presetsEl: document.getElementById('eq-presets'),
    lowInput: document.getElementById('eq-low'),
    midInput: document.getElementById('eq-mid'),
    highInput: document.getElementById('eq-high'),
    lowValEl: document.getElementById('eq-low-val'),
    midValEl: document.getElementById('eq-mid-val'),
    highValEl: document.getElementById('eq-high-val'),
    onChange: (gains) => visualizer.setEq(gains),
  });
}

const progressWrapEl = document.getElementById('progress-wrap');
const progressBar = progressWrapEl
  ? createProgressBar({
      wrapEl: progressWrapEl,
      fillEl: document.getElementById('progress-fill'),
      elapsedEl: document.getElementById('time-elapsed'),
      durationEl: document.getElementById('time-duration'),
    })
  : null;

const historyList = createHistoryList({
  sectionEl: document.getElementById('history-section'),
  listEl: document.getElementById('history-list'),
  getCoverUrl,
});

const reactions = createReactionsController({
  stageEl: document.getElementById('reactions-stage'),
  barEl: document.getElementById('reactions-bar'),
  clientId: CLIENT_ID,
});

function updateThumbnail(uri) {
  const url = getCoverUrl(uri);
  if (url) {
    thumbnailEl.src = url;
    thumbnailEl.style.display = 'block';
    if (bgBlurEl) bgBlurEl.style.backgroundImage = `url("${url}")`;
    visualizer.setAccentFromCover(url);
  } else {
    thumbnailEl.style.display = 'none';
    thumbnailEl.removeAttribute('src');
    if (bgBlurEl) bgBlurEl.style.backgroundImage = 'none';
    visualizer.setAccentFromCover(null);
  }
}

function updateListeners(count) {
  if (!listenersBadgeEl || !listenersCountEl || typeof count !== 'number') return;
  listenersCountEl.textContent = String(count);
  listenersBadgeEl.hidden = false;
}

function renderMetadata(info, isSameTrack) {
  updateListeners(info.listeners);
  if (Array.isArray(info.history)) {
    historyList.render(info.history);
  }

  if (!isSameTrack) {
    const title = info.title || '';
    const artists = (info.artists || []).join(', ');
    titleEl.textContent = title;
    artistEl.textContent = artists;
    currentTrackMeta = { artists: info.artists, title: info.title };
    currentTrackLabel = artists && title ? `${artists} — ${title}` : (title || artists);
    updatePageTitle(stream.isPlaying());
    updateThumbnail(info.cover_uri);

    if ('mediaSession' in navigator) {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: info.title,
        artist: (info.artists || []).join(', '),
        artwork: [{ src: getCoverUrl(info.cover_uri, '400x400'), sizes: '400x400', type: 'image/jpeg' }],
      });
      navigator.mediaSession.setActionHandler('play', () => stream.play());
      navigator.mediaSession.setActionHandler('pause', () => stream.stop());
    }

    if (progressBar && typeof info.duration_seconds === 'number') {
      progressBar.start(info.duration_seconds, info.elapsed_seconds ?? 0);
    }
  } else if (
    progressBar &&
    typeof info.elapsed_seconds === 'number' &&
    typeof info.duration_seconds === 'number'
  ) {
    progressBar.start(info.duration_seconds, info.elapsed_seconds);
  }
}

const stream = createStreamController({
  audio,
  onMetadata: renderMetadata,
  onReaction: (emoji) => reactions.spawn(emoji),
  onStatus: setStatus,
  onPlaying: (playing) => {
    setPlayState(playing);
    if (playing) visualizer.start();
  },
  onBlocked: () => {
    visualizer.stop();
    setPlayState(false);
    setStatus('Tap play to continue');
  },
});

if (trackInfoEl) {
  trackInfoEl.title = 'Click to copy';
  trackInfoEl.addEventListener('click', () => {
    if (currentTrackMeta) {
      copyTrackLabel(currentTrackMeta.artists, currentTrackMeta.title);
    }
  });
}

btnPlay.addEventListener('click', () => {
  if (stream.isPlaying()) {
    visualizer.stop();
    stream.stop();
    setPlayState(false);
    return;
  }

  visualizer.init();
  setPlayState(true);
  stream.play();
});

volumeEl.addEventListener('input', () => {
  const v = Number(volumeEl.value) / 100;
  audio.volume = v;
  audio.muted = false;
  setMuteState(false);
  writeStore(VOLUME_KEY, String(v));
  writeStore(MUTED_KEY, '0');
});

volumeIconEl.setAttribute('role', 'button');
volumeIconEl.tabIndex = 0;
volumeIconEl.style.cursor = 'pointer';
volumeIconEl.addEventListener('click', toggleMute);
volumeIconEl.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' || e.key === ' ') toggleMute(e);
});

document.addEventListener('keydown', (e) => {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  const tag = e.target && e.target.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;

  if (e.code === 'Space') {
    if (document.activeElement === btnPlay) return;
    e.preventDefault();
    btnPlay.click();
  } else if (e.code === 'KeyM') {
    e.preventDefault();
    toggleMute();
  } else if (e.code === 'ArrowUp') {
    e.preventDefault();
    stepVolume(0.1);
  } else if (e.code === 'ArrowDown') {
    e.preventDefault();
    stepVolume(-0.1);
  }
});

applyVolume(parseFloat(readStore(VOLUME_KEY) ?? '1'), readStore(MUTED_KEY) === '1');
setPlayState(false);

stream.refreshMetadata().catch(() => {
  titleEl.textContent = 'Radio (waiting for data)…';
});
