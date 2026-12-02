const MAX_ACTIVE_PARTICLES = 35;

export function createReactionsController({ stageEl, barEl, clientId }) {
  let lastClickAt = 0;

  function spawn(emoji) {
    if (!stageEl || !emoji) return;

    while (stageEl.childElementCount >= MAX_ACTIVE_PARTICLES) {
      stageEl.firstElementChild?.remove();
    }

    const el = document.createElement('span');
    el.className = 'floating-reaction';
    el.textContent = emoji;

    // Случайная позиция старта (от 25% до 75% ширины карточки) и легкий дрейф
    const startX = 25 + Math.random() * 50;
    const driftEnd = (Math.random() - 0.5) * 70;
    const driftMid = driftEnd * 0.45;
    const rotMid = (Math.random() - 0.5) * 24;
    const rotEnd = (Math.random() - 0.5) * 36;

    el.style.left = `${startX.toFixed(1)}%`;
    el.style.setProperty('--drift-mid', `${driftMid.toFixed(1)}px`);
    el.style.setProperty('--drift-end', `${driftEnd.toFixed(1)}px`);
    el.style.setProperty('--rot-mid', `${rotMid.toFixed(1)}deg`);
    el.style.setProperty('--rot-end', `${rotEnd.toFixed(1)}deg`);

    el.addEventListener('animationend', () => el.remove(), { once: true });
    stageEl.appendChild(el);
  }

  async function send(emoji) {
    const now = Date.now();
    if (now - lastClickAt < 400) return;
    lastClickAt = now;

    try {
      await fetch('/api/react', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ emoji, cid: clientId }),
      });
    } catch (_) {}
  }

  if (barEl) {
    barEl.addEventListener('click', (e) => {
      const btn = e.target.closest('button[data-emoji]');
      if (!btn) return;
      send(btn.dataset.emoji);
    });
  }

  return { spawn, send };
}
