import { copyTrackLabel } from './clipboard.js';

export function createHistoryList({ sectionEl, listEl, getCoverUrl }) {
  let lastTopKey = null;
  let initialized = false;

  function makeKey(item) {
    return `${item.track_id ?? ''}:${item.title ?? ''}`;
  }

  function render(items) {
    if (!sectionEl || !listEl) return;

    if (!Array.isArray(items) || items.length === 0) {
      sectionEl.hidden = true;
      listEl.replaceChildren();
      lastTopKey = null;
      initialized = true;
      return;
    }

    const topKey = makeKey(items[0]);
    const hasNewTop = initialized && topKey !== lastTopKey;
    lastTopKey = topKey;
    initialized = true;

    sectionEl.hidden = false;
    listEl.replaceChildren();

    items.forEach((item, idx) => {
      const li = document.createElement('li');
      li.className = idx === 0 && hasNewTop ? 'history-item history-item--new' : 'history-item';
      li.title = 'Click to copy';
      li.addEventListener('click', () => copyTrackLabel(item.artists, item.title));

      const coverUrl = getCoverUrl(item.cover_uri, '100x100');
      if (coverUrl) {
        const img = document.createElement('img');
        img.className = 'history-cover';
        img.src = coverUrl;
        img.alt = '';
        img.loading = 'lazy';
        li.appendChild(img);
      }

      const meta = document.createElement('div');
      meta.className = 'history-meta';

      const title = document.createElement('div');
      title.className = 'history-track-title';
      title.textContent = item.title || '';

      const artist = document.createElement('div');
      artist.className = 'history-track-artist';
      artist.textContent = (item.artists || []).join(', ');

      meta.append(title, artist);
      li.appendChild(meta);
      listEl.appendChild(li);
    });
  }

  return { render };
}
