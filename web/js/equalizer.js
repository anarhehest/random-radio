const EQ_STORAGE_KEY = 'radio.eq';

const PRESETS = {
  flat: { low: 0, mid: 0, high: 0 },
  bass: { low: 7, mid: -1, high: 2 },
  vocal: { low: -2, mid: 5, high: 2 },
  bright: { low: 1, mid: 0, high: 6 },
};

function readEq() {
  try {
    const raw = localStorage.getItem(EQ_STORAGE_KEY);
    if (!raw) return { ...PRESETS.flat };
    const parsed = JSON.parse(raw);
    return {
      low: Math.min(12, Math.max(-12, Number(parsed.low) || 0)),
      mid: Math.min(12, Math.max(-12, Number(parsed.mid) || 0)),
      high: Math.min(12, Math.max(-12, Number(parsed.high) || 0)),
    };
  } catch (_) {
    return { ...PRESETS.flat };
  }
}

function saveEq(gains) {
  try {
    localStorage.setItem(EQ_STORAGE_KEY, JSON.stringify(gains));
  } catch (_) {}
}

function formatDb(val) {
  return val > 0 ? `+${val} dB` : `${val} dB`;
}

export function createEqualizer({
  toggleBtn,
  popoverEl,
  resetBtn,
  presetsEl,
  lowInput,
  midInput,
  highInput,
  lowValEl,
  midValEl,
  highValEl,
  onChange,
}) {
  let state = readEq();

  function syncUi() {
    lowInput.value = String(state.low);
    midInput.value = String(state.mid);
    highInput.value = String(state.high);

    lowValEl.textContent = formatDb(state.low);
    midValEl.textContent = formatDb(state.mid);
    highValEl.textContent = formatDb(state.high);

    const isModified = state.low !== 0 || state.mid !== 0 || state.high !== 0;
    toggleBtn.classList.toggle('eq-toggle--active', isModified);

    if (presetsEl) {
      for (const btn of presetsEl.querySelectorAll('button[data-preset]')) {
        const p = PRESETS[btn.dataset.preset];
        const match = p && p.low === state.low && p.mid === state.mid && p.high === state.high;
        btn.classList.toggle('is-selected', Boolean(match));
      }
    }
  }

  function apply(next, persist = true) {
    state = { ...next };
    syncUi();
    onChange(state);
    if (persist) saveEq(state);
  }

  function setOpen(open) {
    popoverEl.hidden = !open;
    toggleBtn.setAttribute('aria-expanded', String(open));
  }

  toggleBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    setOpen(popoverEl.hidden);
  });

  popoverEl.addEventListener('click', (e) => e.stopPropagation());

  document.addEventListener('click', () => {
    if (!popoverEl.hidden) setOpen(false);
  });

  document.addEventListener('keydown', (e) => {
    if (e.code === 'Escape' && !popoverEl.hidden) {
      setOpen(false);
    }
  });

  for (const [key, input] of [
    ['low', lowInput],
    ['mid', midInput],
    ['high', highInput],
  ]) {
    input.addEventListener('input', () => {
      apply({ ...state, [key]: Number(input.value) });
    });
  }

  if (presetsEl) {
    presetsEl.addEventListener('click', (e) => {
      const btn = e.target.closest('button[data-preset]');
      if (!btn) return;
      const preset = PRESETS[btn.dataset.preset];
      if (preset) apply(preset);
    });
  }

  resetBtn.addEventListener('click', () => apply(PRESETS.flat));

  apply(state, false);

  return {
    isOpen: () => !popoverEl.hidden,
    close: () => setOpen(false),
  };
}
