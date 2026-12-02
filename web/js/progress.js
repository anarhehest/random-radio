function formatTime(sec) {
  const s = Math.max(0, Math.floor(sec));
  const mins = Math.floor(s / 60);
  const secs = s % 60;
  return `${mins}:${secs < 10 ? '0' : ''}${secs}`;
}

export function createProgressBar({ wrapEl, fillEl, elapsedEl, durationEl }) {
  let trackDuration = 0;
  let trackStartedAt = 0;
  let timer = null;

  function update() {
    if (!trackDuration || trackDuration <= 0) return;
    const elapsed = Math.min(
      trackDuration,
      Math.max(0, (performance.now() - trackStartedAt) / 1000)
    );
    const pct = (elapsed / trackDuration) * 100;

    fillEl.style.width = `${pct.toFixed(2)}%`;
    elapsedEl.textContent = formatTime(elapsed);
  }

  function start(durationSec, elapsedSec = 0) {
    clearInterval(timer);
    if (!Number.isFinite(durationSec) || durationSec <= 0) {
      wrapEl.hidden = true;
      return;
    }

    trackDuration = durationSec;
    trackStartedAt = performance.now() - Math.max(0, elapsedSec) * 1000;
    durationEl.textContent = formatTime(durationSec);
    wrapEl.hidden = false;

    update();
    timer = setInterval(update, 250);
  }

  return { start };
}
