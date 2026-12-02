let toastEl = null;
let hideTimer = null;

function ensureToast() {
  if (toastEl) return toastEl;
  toastEl = document.createElement('div');
  toastEl.className = 'copy-toast';
  toastEl.setAttribute('role', 'status');
  toastEl.setAttribute('aria-live', 'polite');
  document.body.appendChild(toastEl);
  return toastEl;
}

function showToast(text) {
  const el = ensureToast();
  el.textContent = text;
  el.classList.add('copy-toast--visible');

  clearTimeout(hideTimer);
  hideTimer = setTimeout(() => {
    el.classList.remove('copy-toast--visible');
  }, 1800);
}

function fallbackCopy(text) {
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.style.position = 'fixed';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);
  textarea.select();
  const ok = document.execCommand('copy');
  document.body.removeChild(textarea);
  return ok;
}

export async function copyTrackLabel(artists, title) {
  const artistStr = Array.isArray(artists) ? artists.join(', ') : (artists || '');
  const titleStr = title || '';
  const text = artistStr && titleStr ? `${artistStr} — ${titleStr}` : (titleStr || artistStr);
  if (!text) return;

  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else if (!fallbackCopy(text)) {
      return;
    }
    showToast(`Copied: ${text}`);
  } catch (_) {
    if (fallbackCopy(text)) {
      showToast(`Copied: ${text}`);
    }
  }
}
