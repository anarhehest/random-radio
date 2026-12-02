export const CLIENT_ID = (window.crypto && crypto.randomUUID)
  ? crypto.randomUUID()
  : String(Math.random()).slice(2);
const STREAM_URL = `/api/stream?cid=${encodeURIComponent(CLIENT_ID)}`;
const RECONNECT_BASE_MS = 500;
const RECONNECT_MAX_MS = 8000;

export function createStreamController({
  audio,
  onMetadata,
  onReaction,
  onStatus,
  onPlaying,
  onBlocked,
}) {
  let wantPlay = false;
  let reconnectTimer = null;
  let reconnectAttempt = 0;
  let currentSessionId = null;

  async function fetchNowPlaying() {
    const r = await fetch('/api/now-playing', { cache: 'no-store' });
    if (!r.ok) throw new Error('HTTP ' + r.status);
    return r.json();
  }

  function handleInfo(info) {
    if (!info) return;
    const isSameTrack =
      currentSessionId !== null &&
      info.session_id &&
      info.session_id === currentSessionId;

    if (info.session_id) {
      currentSessionId = info.session_id;
    }

    onMetadata(info, isSameTrack);

    if (!isSameTrack && wantPlay && (audio.paused || audio.ended || audio.readyState < 2)) {
      reconnectAttempt = 0;
      startStream();
    }
  }

  function refreshMetadata() {
    return fetchNowPlaying().then(handleInfo);
  }

  function startStream() {
    audio.src = STREAM_URL;
    audio.load();
    const started = audio.play();
    if (started && typeof started.catch === 'function') {
      started.catch((err) => {
        if (err && err.name === 'NotAllowedError') {
          wantPlay = false;
          clearTimeout(reconnectTimer);
          onBlocked();
        }
      });
    }
  }

  function scheduleReconnect() {
    clearTimeout(reconnectTimer);
    if (!wantPlay) return;
    const delay = Math.min(RECONNECT_MAX_MS, RECONNECT_BASE_MS * 2 ** reconnectAttempt);
    reconnectAttempt += 1;
    onStatus('Reconnecting…');
    reconnectTimer = setTimeout(() => {
      if (!wantPlay) return;
      startStream();
      refreshMetadata().catch(() => {});
    }, delay);
  }

  function play() {
    clearTimeout(reconnectTimer);
    wantPlay = true;
    reconnectAttempt = 0;
    onStatus('');
    startStream();
    refreshMetadata().catch(() => {});
  }

  function stop() {
    clearTimeout(reconnectTimer);
    wantPlay = false;
    reconnectAttempt = 0;
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
    onStatus('');
  }

  audio.addEventListener('playing', () => {
    reconnectAttempt = 0;
    clearTimeout(reconnectTimer);
    onStatus('');
    onPlaying(wantPlay);
  });

  audio.addEventListener('waiting', () => {
    if (wantPlay) onStatus('Buffering…');
  });

  audio.addEventListener('ended', () => {
    if (wantPlay) scheduleReconnect();
  });

  audio.addEventListener('error', () => {
    if (wantPlay) scheduleReconnect();
  });

  const events = new EventSource('/api/events');
  events.onmessage = (e) => {
    try {
      handleInfo(JSON.parse(e.data));
    } catch (_) {}
  };

  events.addEventListener('reaction', (e) => {
    try {
      const data = JSON.parse(e.data);
      if (data && data.emoji && onReaction) {
        onReaction(data.emoji);
      }
    } catch (_) {}
  });

  return {
    play,
    stop,
    refreshMetadata,
    isPlaying: () => wantPlay,
  };
}
