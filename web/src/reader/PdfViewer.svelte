<script lang="ts">
  import { onMount } from 'svelte';
  import 'pdfjs-dist/web/pdf_viewer.css';
  import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url';
  import type { Book, Note } from '../lib/types';
  import { theme } from '../lib/theme.svelte';
  import type { NewAnchor, Position } from './types';
  import { offsetsToRange, rangeRects, rangeToOffsets } from './anchors';

  let {
    book, start, notes, focus = false, onposition, onaddnote, onready, onerror,
  }: {
    book: Book;
    start: Position;
    notes: Note[];
    focus?: boolean;
    onposition: (p: Position) => void;
    onaddnote: (a: NewAnchor) => void;
    onready?: () => void;
    onerror?: (msg: string) => void;
  } = $props();

  const ZOOM_KEY = 'bookman:pdf-zoom';
  const SPREAD_KEY = 'bookman:pdf-spread';
  const ZOOM_STEPS = [0.25, 0.33, 0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3, 4];
  const ZOOM_PRESETS = [50, 75, 100, 125, 150, 175, 200, 250, 300, 400];
  type FitMode = 'page-fit' | 'page-width' | 'auto' | 'page-actual';
  type SpreadModeVal = 0 | 1 | 2;

  function loadZoom(): { mode: FitMode | 'custom'; scale: number } {
    try {
      const v = localStorage.getItem(ZOOM_KEY);
      if (v === 'page-fit' || v === 'page-width' || v === 'auto' || v === 'page-actual') return { mode: v, scale: 1 };
      const n = v ? Number(v) : NaN;
      if (Number.isFinite(n) && n >= 0.25 && n <= 5) return { mode: 'custom', scale: n };
    } catch {}
    return { mode: 'page-fit', scale: 1 };
  }
  function loadSpread(): SpreadModeVal {
    try {
      const n = Number(localStorage.getItem(SPREAD_KEY));
      if (n === 0 || n === 1 || n === 2) return n;
    } catch {}
    return 0;
  }
  const initialZoom = loadZoom();

  let container: HTMLDivElement;
  let viewerEl: HTMLDivElement;
  let viewer: any = null;
  let eventBus: any = null;
  let alive = true;

  let zoomMode = $state<FitMode | 'custom'>(initialZoom.mode);
  let customScale = initialZoom.scale;
  let spreadMode = $state<SpreadModeVal>(loadSpread());
  let scalePct = $state(Math.round(initialZoom.scale * 100));
  let pageInput = $state(String(start.page));
  let searchOpen = $state(false);
  let query = $state('');
  let matches = $state<{ current: number; total: number } | null>(null);
  let selBtn = $state<{ x: number; y: number; anchor: NewAnchor } | null>(null);

  const isResponsiveFit = (m: FitMode | 'custom') => m === 'page-fit' || m === 'page-width' || m === 'auto';
  const zoomSelectValue = $derived(
    zoomMode !== 'custom' ? zoomMode : (ZOOM_PRESETS.includes(scalePct) ? String(scalePct) : 'custom')
  );

  // Darken PDF pages automatically whenever the app is in dark mode, with a
  // toolbar toggle for books where original colors look better. Changing the
  // app theme resets any per-session override so pages stay in sync.
  let darkOverride = $state<boolean | null>(null);
  const darkPages = $derived(darkOverride ?? theme.isDark);
  let lastThemeDark = theme.isDark;
  $effect(() => {
    if (theme.isDark !== lastThemeDark) {
      lastThemeDark = theme.isDark;
      darkOverride = null;
    }
  });
  function toggleDarkPages() { darkOverride = !darkPages; }

  // The logical reading position. Layout changes (resize, zoom, pages loading)
  // re-apply it, so the reader stays on the same spot.
  let anchor: Position = { ...start };
  let restoring = true;
  let userScrolled = false;

  function pageDiv(i: number): HTMLElement | null {
    return viewer?.getPageView(i)?.div ?? null;
  }

  // Page top in scroll-container coordinates (works in both single-page and two-page spread modes).
  function pageTop(div: HTMLElement): number {
    return div.getBoundingClientRect().top - container.getBoundingClientRect().top + container.scrollTop;
  }

  function computePosition(): Position {
    if (!viewer?.pagesCount || !container) return anchor;
    const n = viewer.pagesCount;
    const top = container.scrollTop;
    if (top + container.clientHeight >= container.scrollHeight - 2 && top > 0) return { page: n, offset: 1 };
    let lo = 0, hi = n - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      const d = pageDiv(mid);
      if (d && pageTop(d) <= top + 1) lo = mid; else hi = mid - 1;
    }
    const div = pageDiv(lo);
    if (!div) return anchor;
    // In two-page spread mode, report the leftmost page of the visible spread row.
    const rowTop = pageTop(div);
    while (lo > 0) {
      const p = pageDiv(lo - 1);
      if (p && Math.abs(pageTop(p) - rowTop) < 2) lo--;
      else break;
    }
    const rowDiv = pageDiv(lo) ?? div;
    const offset = (top - pageTop(rowDiv)) / Math.max(1, rowDiv.offsetHeight);
    return { page: lo + 1, offset: Math.min(1, Math.max(0, offset)) };
  }

  function applyAnchor() {
    if (!alive || !container) return;
    const div = pageDiv(anchor.page - 1);
    if (!div) return;
    container.scrollTop = pageTop(div) + anchor.offset * div.offsetHeight;
  }

  function waitRendered(page: number, timeout = 8000): Promise<void> {
    return new Promise((resolve) => {
      if (!alive || !viewer || !eventBus) return resolve();
      const pv = viewer.getPageView(page - 1);
      if (pv?.renderingState === 3 /* FINISHED */) return resolve();
      const done = () => { eventBus?.off('pagerendered', on); clearTimeout(t); resolve(); };
      const on = (e: any) => { if (e.pageNumber === page) done(); };
      const t = setTimeout(done, timeout);
      eventBus.on('pagerendered', on);
    });
  }

  export async function goTo(page: number, offset = 0) {
    if (!alive || !viewer?.pagesCount) return;
    page = Math.min(Math.max(1, page), viewer.pagesCount);
    restoring = true;
    userScrolled = false;
    anchor = { page, offset };
    applyAnchor();
    await waitRendered(page);
    if (!alive || !viewer?.pagesCount) return;
    applyAnchor();
    requestAnimationFrame(() => {
      if (!alive) return;
      restoring = false;
      pageInput = String(page);
      onposition(anchor);
    });
  }

  export function next() {
    if (!viewer?.pagesCount) return;
    const cur = computePosition().page;
    let target = cur + 1;
    // In two-page spread mode, advance to the next spread row rather than the right half of the current row.
    if (spreadMode !== 0 && target < viewer.pagesCount) {
      const a = pageDiv(cur - 1), b = pageDiv(target - 1);
      if (a && b && Math.abs(pageTop(a) - pageTop(b)) < 2) target++;
    }
    goTo(Math.min(viewer.pagesCount, target));
  }
  export function prev() {
    if (!viewer?.pagesCount) return;
    const p = computePosition();
    if (p.offset > 0.05) { goTo(p.page); return; }
    let target = Math.max(1, p.page - 1);
    if (spreadMode !== 0 && target > 1) {
      const a = pageDiv(target - 1), b = pageDiv(target - 2);
      if (a && b && Math.abs(pageTop(a) - pageTop(b)) < 2) target--;
    }
    goTo(target);
  }
  export function pageDown() { container?.scrollBy({ top: container.clientHeight * 0.9 }); }
  export function pageUp() { container?.scrollBy({ top: -container.clientHeight * 0.9 }); }

  export function flashNote(note: Note) {
    goTo(note.page, 0).then(() => {
      setTimeout(() => {
        const els = container.querySelectorAll<HTMLElement>(`[data-note="${note.id}"]`);
        if (els.length) {
          els[0].scrollIntoView({ block: 'center' });
          els.forEach((el) => { el.classList.remove('flash'); void el.offsetWidth; el.classList.add('flash'); });
        }
      }, 150);
    });
  }

  // Highlights for saved anchors, drawn over the text layer as page-relative boxes.
  function drawHighlights(pageNumber: number) {
    const pv = viewer?.getPageView(pageNumber - 1);
    if (!pv?.div) return;
    pv.div.querySelector('.bm-highlights')?.remove();
    const layer: HTMLElement | null = pv.div.querySelector('.textLayer');
    const pageNotes = notes.filter((n) => n.page === pageNumber && n.anchor_start != null && n.anchor_end != null);
    if (!layer || !pageNotes.length) return;
    const box = document.createElement('div');
    box.className = 'bm-highlights';
    for (const n of pageNotes) {
      const r = offsetsToRange(layer, n.anchor_start!, n.anchor_end!);
      if (!r) continue;
      for (const rect of rangeRects(r, pv.div)) {
        const d = document.createElement('div');
        d.className = `bm-hl bm-hl-${n.color || 'yellow'}`;
        d.dataset.note = String(n.id);
        Object.assign(d.style, { left: `${rect.x * 100}%`, top: `${rect.y * 100}%`, width: `${rect.w * 100}%`, height: `${rect.h * 100}%` });
        box.appendChild(d);
      }
    }
    pv.div.appendChild(box);
  }

  function redrawAll() {
    if (!viewer) return;
    for (let i = 1; i <= viewer.pagesCount; i++) {
      if (viewer.getPageView(i - 1)?.div?.querySelector('.textLayer')) drawHighlights(i);
    }
  }

  $effect(() => { notes; redrawAll(); });

  function onSelection() {
    const sel = document.getSelection();
    if (!sel || sel.isCollapsed || !sel.rangeCount) { selBtn = null; return; }
    const range = sel.getRangeAt(0);
    const startEl = range.startContainer.parentElement;
    const layer = startEl?.closest<HTMLElement>('.textLayer');
    const page = layer?.closest<HTMLElement>('.page');
    if (!layer || !page || !container.contains(layer)) { selBtn = null; return; }
    const offs = rangeToOffsets(layer, range);
    const quote = sel.toString().trim();
    if (!offs || !quote) { selBtn = null; return; }
    const r = range.getBoundingClientRect();
    const host = container.getBoundingClientRect();
    selBtn = {
      x: Math.min(host.width - 110, Math.max(4, r.left - host.left + r.width / 2 - 50)),
      y: Math.max(4, r.top - host.top - 40),
      anchor: { page: Number(page.dataset.pageNumber), quote, anchor_start: offs.start, anchor_end: offs.end },
    };
  }

  function addNoteFromSelection() {
    if (!selBtn) return;
    onaddnote(selBtn.anchor);
    document.getSelection()?.removeAllRanges();
    selBtn = null;
  }

  function applyCurrentZoom() {
    if (!viewer) return;
    if (zoomMode === 'custom') viewer.currentScale = customScale;
    else viewer.currentScaleValue = zoomMode;
  }

  function persistZoom() {
    try { localStorage.setItem(ZOOM_KEY, zoomMode === 'custom' ? String(customScale) : zoomMode); } catch {}
  }

  export function setFit(mode: FitMode) {
    zoomMode = mode;
    persistZoom();
    if (!viewer) return;
    anchor = viewer.pagesCount ? computePosition() : anchor;
    restoring = true;
    viewer.currentScaleValue = mode;
  }

  function setCustomScale(scale: number) {
    const clamped = Math.min(5, Math.max(0.25, Math.round(scale * 1000) / 1000));
    zoomMode = 'custom';
    customScale = clamped;
    persistZoom();
    if (!viewer) return;
    anchor = viewer.pagesCount ? computePosition() : anchor;
    restoring = true;
    viewer.currentScale = clamped;
  }

  export function zoomIn() {
    if (!viewer) return;
    const cur = viewer.currentScale || 1;
    const next = ZOOM_STEPS.find((s) => s > cur + 0.01) ?? Math.min(5, cur * 1.15);
    setCustomScale(next);
  }

  export function zoomOut() {
    if (!viewer) return;
    const cur = viewer.currentScale || 1;
    let prev: number | undefined;
    for (let i = ZOOM_STEPS.length - 1; i >= 0; i--) {
      if (ZOOM_STEPS[i] < cur - 0.01) { prev = ZOOM_STEPS[i]; break; }
    }
    setCustomScale(prev ?? Math.max(0.25, cur / 1.15));
  }

  function onZoomSelect(e: Event) {
    const v = (e.currentTarget as HTMLSelectElement).value;
    if (v === 'page-fit' || v === 'page-width' || v === 'auto' || v === 'page-actual') setFit(v);
    else if (v !== 'custom') {
      const pct = Number(v);
      if (pct > 0) setCustomScale(pct / 100);
    }
  }

  function setSpread(mode: SpreadModeVal) {
    spreadMode = mode;
    try { localStorage.setItem(SPREAD_KEY, String(mode)); } catch {}
    if (!viewer?.pagesCount) return;
    anchor = computePosition();
    restoring = true;
    viewer.spreadMode = mode;
    if (isResponsiveFit(zoomMode)) viewer.currentScaleValue = zoomMode;
    requestAnimationFrame(() => {
      if (!alive) return;
      applyAnchor();
      requestAnimationFrame(() => { if (alive) restoring = false; });
    });
  }

  function find(again = false, previous = false) {
    eventBus?.dispatch('find', {
      source: null, type: again ? 'again' : '', query, caseSensitive: false, entireWord: false,
      highlightAll: true, findPrevious: previous, matchDiacritics: false,
    });
  }
  export function openSearch() { searchOpen = true; setTimeout(() => document.getElementById('pdf-search')?.focus(), 0); }

  function jumpToInput(e: SubmitEvent) {
    e.preventDefault();
    const n = parseInt(pageInput, 10);
    if (n) goTo(n);
  }

  onMount(() => {
    alive = true;
    let loadingTask: any = null;
    let linkService: any = null;
    let ro: ResizeObserver | null = null;
    let raf = 0;
    let lastW = 0, lastH = 0;

    const onScroll = () => {
      if (!alive || restoring || raf) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        if (!alive || !viewer?.pagesCount || restoring) return;
        anchor = computePosition();
        pageInput = String(anchor.page);
        onposition(anchor);
      });
    };
    const markUser = () => { userScrolled = true; };

    (async () => {
      try {
        const pdfjsLib: any = await import('pdfjs-dist');
        (globalThis as any).pdfjsLib = pdfjsLib;
        pdfjsLib.GlobalWorkerOptions.workerSrc = workerUrl;
        const { EventBus, PDFLinkService, PDFFindController, PDFViewer } = await import('pdfjs-dist/web/pdf_viewer.mjs' as any);
        if (!alive) return;

        eventBus = new EventBus();
        linkService = new PDFLinkService({ eventBus });
        const findController = new PDFFindController({ eventBus, linkService });
        viewer = new PDFViewer({ container, viewer: viewerEl, eventBus, linkService, findController, textLayerMode: 1, removePageBorders: false });
        linkService.setViewer(viewer);

        eventBus.on('pagesinit', () => {
          if (!alive) return;
          if (spreadMode !== 0) viewer.spreadMode = spreadMode;
          applyCurrentZoom();
          goTo(start.page, start.offset).then(() => { if (alive) onready?.(); });
        });
        eventBus.on('scalechanging', (e: any) => {
          if (!alive) return;
          scalePct = Math.round(e.scale * 100);
          requestAnimationFrame(() => {
            if (!alive) return;
            applyAnchor();
            requestAnimationFrame(() => { if (alive) restoring = false; });
          });
        });
        // Pages above the anchor get their real size as they load; keep the
        // anchor in place until the reader scrolls by themselves.
        eventBus.on('pagerendered', (e: any) => {
          if (!alive) return;
          if (!userScrolled && !restoring && e.pageNumber <= anchor.page + 1) applyAnchor();
          // A re-render (zoom, resize) resets the page box and drops our overlay,
          // while the text layer is kept; redraw from it.
          drawHighlights(e.pageNumber);
        });
        eventBus.on('textlayerrendered', (e: any) => { if (alive) drawHighlights(e.pageNumber); });
        eventBus.on('updatefindmatchescount', (e: any) => { if (alive) matches = e.matchesCount; });
        eventBus.on('updatefindcontrolstate', (e: any) => { if (alive && e.matchesCount) matches = e.matchesCount; });

        const assetBase = new URL(__PDFJS_ASSET_BASE__, window.location.origin).href;
        loadingTask = pdfjsLib.getDocument({
          url: `/api/books/${book.id}/file`,
          withCredentials: true,
          rangeChunkSize: 256 * 1024,
          disableAutoFetch: true,
          disableStream: true,
          wasmUrl: `${assetBase}wasm/`,
          cMapUrl: `${assetBase}cmaps/`,
          cMapPacked: true,
          standardFontDataUrl: `${assetBase}standard_fonts/`,
          iccUrl: `${assetBase}iccs/`,
        });
        const pdfDoc = await loadingTask.promise;
        if (!alive) { loadingTask.destroy().catch(() => {}); return; }
        viewer.setDocument(pdfDoc);
        linkService.setDocument(pdfDoc, null);
      } catch (e: any) {
        if (!alive) return;
        console.error(e);
        onerror?.(e?.message ?? String(e));
      }
    })();

    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      if (!viewer?.pagesCount) return;
      const factor = Math.exp(-e.deltaY * 0.0025);
      setCustomScale((viewer.currentScale || 1) * factor);
    };

    container.addEventListener('scroll', onScroll, { passive: true });
    container.addEventListener('wheel', onWheel, { passive: false });
    for (const ev of ['wheel', 'touchstart', 'keydown', 'mousedown']) container.addEventListener(ev, markUser, { passive: true });
    document.addEventListener('selectionchange', onSelection);

    // Re-fit on any size change of the viewer (notes panel drag, window resize,
    // focus mode toggle, phone rotation) and put the reader back on the same spot.
    ro = new ResizeObserver((entries) => {
      const r = entries[0].contentRect;
      if (!alive || !viewer?.pagesCount || (Math.abs(r.width - lastW) < 1 && Math.abs(r.height - lastH) < 1)) return;
      lastW = r.width; lastH = r.height;
      restoring = true;
      if (isResponsiveFit(zoomMode)) viewer.currentScaleValue = zoomMode;
      requestAnimationFrame(() => {
        if (!alive) return;
        applyAnchor();
        requestAnimationFrame(() => { if (alive) restoring = false; });
      });
    });
    ro.observe(container);

    return () => {
      alive = false;
      if (raf) cancelAnimationFrame(raf);
      ro?.disconnect();
      container?.removeEventListener('scroll', onScroll);
      container?.removeEventListener('wheel', onWheel);
      for (const ev of ['wheel', 'touchstart', 'keydown', 'mousedown']) container?.removeEventListener(ev, markUser);
      document.removeEventListener('selectionchange', onSelection);
      try { viewer?.setDocument(null); } catch {}
      try { linkService?.setDocument(null, null); } catch {}
      viewer = null;
      eventBus = null;
      // In pdfjs-dist v6, destruction lives on PDFDocumentLoadingTask (not PDFDocumentProxy).
      loadingTask?.destroy?.()?.catch?.(() => {});
      loadingTask = null;
    };
  });
</script>

<div class="pdf" class:dark-pages={darkPages} class:focus>
  {#if !focus}
    <div class="tools">
      <form class="pageform" onsubmit={jumpToInput}>
        <input aria-label="Page" inputmode="numeric" bind:value={pageInput} size="4" />
        <span class="faint">/ {book.page_count}</span>
      </form>
      <span class="sep"></span>
      <button class="ghost icon" onclick={zoomOut} title="Zoom out (Ctrl+-)" aria-label="Zoom out">−</button>
      <select class="zoomsel" aria-label="Zoom" value={zoomSelectValue} onchange={onZoomSelect}>
        <option value="page-fit">Fit page{zoomMode === 'page-fit' ? ` (${scalePct}%)` : ''}</option>
        <option value="page-width">Fit width{zoomMode === 'page-width' ? ` (${scalePct}%)` : ''}</option>
        <option value="auto">Automatic{zoomMode === 'auto' ? ` (${scalePct}%)` : ''}</option>
        <option value="page-actual">Actual size (100%)</option>
        <hr />
        {#if zoomSelectValue === 'custom'}
          <option value="custom">{scalePct}%</option>
        {/if}
        {#each ZOOM_PRESETS as pct}
          <option value={String(pct)}>{pct}%</option>
        {/each}
      </select>
      <button class="ghost icon" onclick={zoomIn} title="Zoom in (Ctrl++)" aria-label="Zoom in">+</button>
      <button
        class="ghost icon"
        class:on={zoomMode === 'page-fit'}
        onclick={() => setFit(zoomMode === 'page-fit' ? 'page-width' : 'page-fit')}
        title={zoomMode === 'page-fit' ? 'Switch to fit width (Ctrl+2)' : 'Fit one full page (Ctrl+0)'}
        aria-label={zoomMode === 'page-fit' ? 'Fit width' : 'Fit page'}
      >
        {#if zoomMode === 'page-fit'}
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 12h16M8 8l-4 4 4 4M16 8l4 4-4 4"/></svg>
        {:else}
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="5" y="3" width="14" height="18" rx="1.5"/><path d="M9 8h6M9 12h6M9 16h4"/></svg>
        {/if}
      </button>
      <span class="sep"></span>
      <div class="seg" role="group" aria-label="Page layout">
        <button class:on={spreadMode === 0} aria-pressed={spreadMode === 0} onclick={() => setSpread(0)} title="Single page" aria-label="Single page">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="6" y="3" width="12" height="18" rx="1.5"/></svg>
        </button>
        <button class:on={spreadMode === 1} aria-pressed={spreadMode === 1} onclick={() => setSpread(1)} title="Two-page spread (1–2, 3–4)" aria-label="Two-page spread">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2.5" y="4" width="8.5" height="16" rx="1"/><rect x="13" y="4" width="8.5" height="16" rx="1"/></svg>
        </button>
        <button class:on={spreadMode === 2} aria-pressed={spreadMode === 2} onclick={() => setSpread(2)} title="Book view (cover alone, then 2–3, 4–5)" aria-label="Book spread">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M2 5.5A2.5 2.5 0 0 1 4.5 3H12v18H4.5A2.5 2.5 0 0 1 2 18.5z"/><path d="M22 5.5A2.5 2.5 0 0 0 19.5 3H12v18h7.5a2.5 2.5 0 0 0 2.5-2.5z"/></svg>
        </button>
      </div>
      <span class="sep"></span>
      {#if searchOpen}
        <form class="search" onsubmit={(e) => { e.preventDefault(); find(true); }}>
          <input id="pdf-search" type="search" placeholder="Find in book" bind:value={query} oninput={() => find(false)}
            onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); searchOpen = false; query = ''; find(false); } else if (e.key === 'Enter' && e.shiftKey) { e.preventDefault(); find(true, true); } }} />
          <button type="button" class="ghost icon" onclick={() => find(true, true)} aria-label="Previous match">↑</button>
          <button type="submit" class="ghost icon" aria-label="Next match">↓</button>
          {#if query && matches}<span class="faint small">{matches.total ? `${matches.current}/${matches.total}` : 'no matches'}</span>{/if}
        </form>
      {:else}
        <button class="ghost icon" onclick={openSearch} title="Find (Ctrl+F)" aria-label="Find">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></svg>
        </button>
      {/if}
      <span class="sep"></span>
      <button
        class="ghost icon"
        class:on={darkPages}
        aria-pressed={darkPages}
        onclick={toggleDarkPages}
        title={darkPages ? 'Dark PDF pages (click for original colors)' : 'Original PDF colors (click for dark pages)'}
        aria-label={darkPages ? 'Switch to original PDF colors' : 'Switch to dark PDF pages'}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
          <path d="M14 2v6h6"/>
          <path d="M15.5 14.5a4 4 0 1 1-4.8-4.8 3.2 3.2 0 0 0 4.8 4.8z" fill={darkPages ? 'currentColor' : 'none'}/>
        </svg>
      </button>
    </div>
  {/if}
  <div class="stage">
    <div class="container" bind:this={container} tabindex="-1">
      <div class="pdfViewer" bind:this={viewerEl}></div>
    </div>
    {#if selBtn}
      <button class="primary selbtn" style="left: {selBtn.x}px; top: {selBtn.y}px" onmousedown={(e) => e.preventDefault()} onclick={addNoteFromSelection}>
        + Add note
      </button>
    {/if}
  </div>
</div>

<style>
  .pdf { position: relative; height: 100%; display: flex; flex-direction: column; background: var(--viewer-bg); }
  .tools { display: flex; align-items: center; gap: 4px; padding: 3px 8px; border-bottom: 1px solid var(--border); background: var(--bg-elev); flex-wrap: wrap; }
  .tools button.on { background: var(--accent-soft); }
  .pageform { display: flex; align-items: center; gap: 6px; }
  .pageform input { width: 4.2em; text-align: center; padding: 2px 6px; font-size: 0.9rem; }
  .sep { width: 1px; height: 18px; background: var(--border); margin: 0 3px; }
  .zoomsel { padding: 2px 6px; font-size: 0.85rem; max-width: 150px; }
  .seg { display: inline-flex; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; border-radius: 0; padding: 4px 7px; background: transparent; color: var(--fg-muted); }
  .seg button.on { background: var(--accent-soft); color: var(--fg); }
  .search { display: flex; align-items: center; gap: 4px; }
  .search input { width: 180px; padding: 2px 8px; font-size: 0.9rem; }
  .small { font-size: 0.8rem; }
  .stage { position: relative; flex: 1; min-height: 0; }
  .container { position: absolute; inset: 0; overflow: auto; outline: none; }
  .selbtn { position: absolute; z-index: 20; box-shadow: var(--shadow); }
  :global(.pdfViewer) { --page-border: 4px solid transparent; --page-margin: 2px auto 6px; }
  :global(.pdfViewer .page) { box-shadow: var(--shadow); }
  :global(.pdfViewer .spread .page) { margin-inline: 4px; }
  .pdf.dark-pages :global(.pdfViewer) { --page-bg-color: #171717; }
  .pdf.dark-pages :global(.pdfViewer .canvasWrapper) { filter: invert(0.91) hue-rotate(180deg); }
  :global(.bm-highlights) { position: absolute; inset: 0; pointer-events: none; z-index: 1; }
  :global(.bm-hl) { position: absolute; border-radius: 2px; mix-blend-mode: multiply; }
  :global(.bm-hl-yellow) { background: rgb(255 214 0 / 0.45); }
  :global(.bm-hl-green) { background: rgb(90 200 120 / 0.45); }
  :global(.bm-hl-blue) { background: rgb(80 150 255 / 0.4); }
  :global(.bm-hl-pink) { background: rgb(255 100 170 / 0.4); }
  .pdf.dark-pages :global(.bm-hl) { mix-blend-mode: screen; }
  .pdf.dark-pages :global(.bm-hl-yellow) { background: rgb(255 214 0 / 0.34); }
  .pdf.dark-pages :global(.bm-hl-green) { background: rgb(90 200 120 / 0.34); }
  .pdf.dark-pages :global(.bm-hl-blue) { background: rgb(80 150 255 / 0.36); }
  .pdf.dark-pages :global(.bm-hl-pink) { background: rgb(255 100 170 / 0.36); }
  .pdf.dark-pages :global(.textLayer .highlight) {
    --highlight-bg-color: rgb(255 214 0 / 0.35);
    --highlight-selected-bg-color: rgb(80 220 120 / 0.45);
  }
  .pdf.dark-pages :global(.textLayer:not(.selectionRendering) ::selection) { background: rgb(122 162 255 / 0.38); }
  :global(.bm-hl.flash) { animation: bm-flash 1.4s ease-out; }
  @keyframes -global-bm-flash { 0%, 40% { outline: 3px solid var(--accent); outline-offset: 2px; } 100% { outline: 3px solid transparent; } }
</style>
