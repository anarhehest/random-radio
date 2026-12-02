export function createVisualizer({ audio, bgBlurEl, thumbnailEl }) {
  let audioCtx = null;
  let analyser = null;
  let lowFilter = null;
  let midFilter = null;
  let highFilter = null;
  let eqGains = { low: 0, mid: 0, high: 0 };

  let freqData = null;
  let vizRafId = null;
  let smoothBass = 0;
  let glowRgb = '255, 255, 255';
  let isPlaying = false;

  function applyEqToFilters() {
    if (!audioCtx) return;
    const now = audioCtx.currentTime;
    if (lowFilter) lowFilter.gain.setTargetAtTime(eqGains.low, now, 0.02);
    if (midFilter) midFilter.gain.setTargetAtTime(eqGains.mid, now, 0.02);
    if (highFilter) highFilter.gain.setTargetAtTime(eqGains.high, now, 0.02);
  }

  function init() {
    if (audioCtx) {
      if (audioCtx.state === 'suspended') {
        audioCtx.resume().catch(() => {});
      }
      return;
    }

    const AudioContextClass = window.AudioContext || window.webkitAudioContext;
    if (!AudioContextClass) return;

    try {
      audioCtx = new AudioContextClass();
      const source = audioCtx.createMediaElementSource(audio);

      lowFilter = audioCtx.createBiquadFilter();
      lowFilter.type = 'lowshelf';
      lowFilter.frequency.value = 120;

      midFilter = audioCtx.createBiquadFilter();
      midFilter.type = 'peaking';
      midFilter.frequency.value = 1000;
      midFilter.Q.value = 0.9;

      highFilter = audioCtx.createBiquadFilter();
      highFilter.type = 'highshelf';
      highFilter.frequency.value = 6500;

      analyser = audioCtx.createAnalyser();
      analyser.fftSize = 256;
      analyser.smoothingTimeConstant = 0.72;

      source.connect(lowFilter);
      lowFilter.connect(midFilter);
      midFilter.connect(highFilter);
      highFilter.connect(analyser);
      analyser.connect(audioCtx.destination);

      applyEqToFilters();
      freqData = new Uint8Array(analyser.frequencyBinCount);
    } catch (_) {
      audioCtx = null;
      analyser = null;
      lowFilter = null;
      midFilter = null;
      highFilter = null;
    }
  }

  function setEq(gains) {
    eqGains = {
      low: Number(gains.low) || 0,
      mid: Number(gains.mid) || 0,
      high: Number(gains.high) || 0,
    };
    applyEqToFilters();
  }

  function reset() {
    smoothBass = 0;
    if (bgBlurEl) {
      bgBlurEl.style.transform = 'scale(1.06)';
      bgBlurEl.style.filter = 'blur(30px) brightness(0.4)';
    }
    if (thumbnailEl) {
      thumbnailEl.style.transform = 'scale(1)';
      thumbnailEl.style.boxShadow = '0 8px 24px #0006';
    }
  }

  function renderFrame() {
    if (!analyser || !freqData) {
      vizRafId = null;
      reset();
      return;
    }

    if (isPlaying) {
      analyser.getByteFrequencyData(freqData);

      let sum = 0;
      const bassBins = 4;
      for (let i = 0; i < bassBins; i += 1) {
        sum += freqData[i];
      }
      const rawBass = sum / (bassBins * 255);

      const normalized = Math.max(0, (rawBass - 0.1) / 0.9);
      const punch = Math.pow(normalized, 1.15);
      smoothBass = smoothBass * 0.55 + punch * 0.45;
    } else {
      smoothBass *= 0.82;
      if (smoothBass < 0.002) {
        vizRafId = null;
        reset();
        return;
      }
    }

    if (bgBlurEl) {
      const bgScale = 1.06 + smoothBass * 0.28;
      const bgBrightness = 0.34 + smoothBass * 0.28;
      bgBlurEl.style.transform = `scale(${bgScale.toFixed(3)})`;
      bgBlurEl.style.filter = `blur(28px) brightness(${bgBrightness.toFixed(3)})`;
    }

    if (thumbnailEl && thumbnailEl.style.display !== 'none') {
      const thumbScale = 1 + smoothBass * 0.08;
      const glowSpread = Math.round(18 + smoothBass * 32);
      const glowAlpha = Math.min(0.65, 0.2 + smoothBass * 0.45).toFixed(2);
      thumbnailEl.style.transform = `scale(${thumbScale.toFixed(4)})`;
      thumbnailEl.style.boxShadow = `0 0 ${glowSpread}px rgba(${glowRgb}, ${glowAlpha}), 0 8px 24px #0008`;
    }

    vizRafId = requestAnimationFrame(renderFrame);
  }

  function start() {
    isPlaying = true;
    init();
    if (!analyser || vizRafId !== null) return;
    vizRafId = requestAnimationFrame(renderFrame);
  }

  function stop() {
    isPlaying = false;
  }

  function setAccentFromCover(url) {
    if (!url) {
      glowRgb = '255, 255, 255';
      return;
    }

    const img = new Image();
    img.crossOrigin = 'Anonymous';
    img.src = url.replace('/400x400', '/100x100');

    img.onload = () => {
      try {
        const size = 16;
        const canvas = document.createElement('canvas');
        canvas.width = size;
        canvas.height = size;
        const ctx = canvas.getContext('2d');
        if (!ctx) return;

        ctx.drawImage(img, 0, 0, size, size);
        const { data } = ctx.getImageData(0, 0, size, size);

        let rSum = 0;
        let gSum = 0;
        let bSum = 0;
        let weightSum = 0;

        for (let i = 0; i < data.length; i += 4) {
          const r = data[i];
          const g = data[i + 1];
          const b = data[i + 2];

          const max = Math.max(r, g, b);
          const min = Math.min(r, g, b);
          const sat = max === 0 ? 0 : (max - min) / max;
          const luma = (0.299 * r + 0.587 * g + 0.114 * b) / 255;

          if (luma < 0.12 || luma > 0.92) continue;
          const weight = 0.2 + sat * 2.5;

          rSum += r * weight;
          gSum += g * weight;
          bSum += b * weight;
          weightSum += weight;
        }

        if (weightSum > 0) {
          let r = Math.round(rSum / weightSum);
          let g = Math.round(gSum / weightSum);
          let b = Math.round(bSum / weightSum);

          const peak = Math.max(r, g, b, 1);
          if (peak < 180) {
            const boost = 180 / peak;
            r = Math.min(255, Math.round(r * boost));
            g = Math.min(255, Math.round(g * boost));
            b = Math.min(255, Math.round(b * boost));
          }

          glowRgb = `${r}, ${g}, ${b}`;
        } else {
          glowRgb = '255, 255, 255';
        }
      } catch (_) {
        glowRgb = '255, 255, 255';
      }
    };

    img.onerror = () => {
      glowRgb = '255, 255, 255';
    };
  }

  return { init, start, stop, setAccentFromCover, setEq };
}
