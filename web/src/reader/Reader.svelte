<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { deviceId, deviceLabel } from '../lib/device';
  import { percent } from '../lib/format';
  import { saveBook } from '../lib/offline.svelte';
  import { onNoteSynced, retryable, withPending } from '../lib/notes.svelte';
  import { ProgressSync, localPosition, pendingFor, type Position } from '../lib/progress';
  import type { Book, Note, Progress } from '../lib/types';
  import ThemeToggle from '../components/ThemeToggle.svelte';
  import PdfViewer from './PdfViewer.svelte';
  import ComicViewer from './ComicViewer.svelte';
  import NotesPanel from './NotesPanel.svelte';
  import type { ViewerApi } from './types';

  let { id }: { id: number } = $props();

  const PANEL_KEY = 'bookman:notes-width';
  const OPEN_KEY = 'bookman:notes-open';
  function stored(k: string, def: string) { try { return localStorage.getItem(k) ?? def; } catch { return def; } }

  let book = $state<Book | null>(null);
  let notes = $state<Note[]>([]);
  let start = $state<Position | null>(null);
  let pos = $state<Position>({ page: 1, offset: 0 });
  let error = $state('');
  let resume = $state<Progress | null>(null);
  let panelOpen = $state(stored(OPEN_KEY, matchMedia('(min-width: 900px)').matches ? '1' : '0') === '1');
  let panelWidth = $state(Number(stored(PANEL_KEY, '360')) || 360);
  let focus = $state(false);
  let focusNote = $state<number | null>(null);
  let finished = $state(false);
  let finishingBusy = $state(false);
  let viewer = $state<ViewerApi>();
  let sync: ProgressSync | null = null;
  let saveTimer: number | undefined;

  // With the server down and no cached copy, open the book without its notes
  // rather than not at all (notes written now are queued as usual).
  const notesOrNone = (bookId: number) => api.notes(bookId).catch((e) => { if (retryable(e)) return [] as Note[]; throw e; });

  const ahead = (a: Position, b: Position) => a.page - 1 + a.offset > b.page - 1 + b.offset + 0.001;

  onMount(() => {
    let destroyed = false;
    (async () => {
      try {
        const [r, n, pending] = await Promise.all([api.book(id), notesOrNone(id), pendingFor(id)]);
        if (destroyed) return;
        if (r.book.status !== 'ok') { error = r.book.status === 'missing' ? 'This file is missing from disk.' : `This file can't be read: ${r.book.error_msg}`; return; }
        const loadedNotes = await withPending(id, n);
        if (destroyed) return;
        book = r.book;
        // Notes not yet sent from this device are shown as they will be.
        notes = loadedNotes;
        // In the background, for reading with the server down; after a pause so it
        // doesn't compete with the first pages.
        const b = r.book;
        saveTimer = window.setTimeout(() => saveBook(b), 5000);
        const server = r.book.progress;
        finished = !!server?.finished;
        const local = localPosition(id);
        const me = deviceId();

        // Where to open: this device's own latest position unless the server
        // has something newer; if another device is further ahead, offer it.
        let s: Position = { page: 1, offset: 0 };
        if (server) s = { page: server.page, offset: server.offset };
        if (pending && (!server || pending.client_ts > server.client_ts)) s = { page: pending.page, offset: pending.offset };
        if (server && server.device && server.device !== me && local && ahead(server, local)) {
          s = { page: local.page, offset: local.offset };
          resume = server;
        } else if (!server && local) {
          s = { page: local.page, offset: local.offset };
        }
        s.page = Math.min(Math.max(1, s.page), r.book.page_count || 1);
        start = s;
        pos = s;

        sync = new ProgressSync(id);
        sync.prime(s);
        sync.onSaved = (p) => { finished = p.finished; };
      } catch (e: any) {
        if (!destroyed) error = e.message;
      }
    })();
    // A note written offline reached the server: take its real id.
    const off = onNoteSynced((bookId, localId, n) => {
      if (bookId !== id) return;
      notes = notes.map((x) => (x.id === localId || (n.client_id && x.client_id === n.client_id) ? { ...n, body_md: x.body_md } : x));
    });
    return () => { destroyed = true; sync?.destroy(); off(); clearTimeout(saveTimer); };
  });

  function onposition(p: Position) {
    pos = p;
    sync?.update(p);
    if (resume && !ahead(resume, p)) resume = null; // caught up by themselves
  }

  function jumpResume() {
    if (!resume) return;
    viewer?.goTo(resume.page, resume.offset);
    resume = null;
  }

  function setPanel(open: boolean) {
    panelOpen = open;
    try { localStorage.setItem(OPEN_KEY, open ? '1' : '0'); } catch {}
  }

  // Draggable divider; the width is remembered per device.
  function startDrag(e: PointerEvent) {
    e.preventDefault();
    const el = e.currentTarget as HTMLElement;
    el.setPointerCapture(e.pointerId);
    const startX = e.clientX, startW = panelWidth;
    const move = (ev: PointerEvent) => {
      panelWidth = Math.round(Math.min(Math.max(240, startW + (startX - ev.clientX)), window.innerWidth * 0.6));
    };
    const up = () => {
      el.removeEventListener('pointermove', move);
      el.removeEventListener('pointerup', up);
      try { localStorage.setItem(PANEL_KEY, String(panelWidth)); } catch {}
    };
    el.addEventListener('pointermove', move);
    el.addEventListener('pointerup', up);
  }

  function onKey(e: KeyboardEvent) {
    const t = e.target as HTMLElement;
    if (t.closest('input, textarea, select, [contenteditable]') || e.altKey) return;
    if (e.ctrlKey || e.metaKey) {
      if (book?.format === 'pdf') {
        const pdf = viewer as any;
        if (e.key === '=' || e.key === '+') { e.preventDefault(); pdf?.zoomIn?.(); }
        else if (e.key === '-') { e.preventDefault(); pdf?.zoomOut?.(); }
        else if (e.key === '0') { e.preventDefault(); pdf?.setFit?.('page-fit'); }
        else if (e.key === '1') { e.preventDefault(); pdf?.setFit?.('page-actual'); }
        else if (e.key === '2') { e.preventDefault(); pdf?.setFit?.('page-width'); }
      }
      return;
    }
    switch (e.key) {
      case 'ArrowRight': e.preventDefault(); viewer?.next(); break;
      case 'ArrowLeft': e.preventDefault(); viewer?.prev(); break;
      case 'ArrowDown':
        if (book?.format !== 'pdf') { e.preventDefault(); viewer?.pageDown(); }
        break;
      case 'ArrowUp':
        if (book?.format !== 'pdf') { e.preventDefault(); viewer?.pageUp(); }
        break;
      case 'PageDown': e.preventDefault(); viewer?.pageDown(); break;
      case 'PageUp': e.preventDefault(); viewer?.pageUp(); break;
      case ' ': e.preventDefault(); if (e.shiftKey) viewer?.pageUp(); else viewer?.pageDown(); break;
      case '+': case '=': if (book?.format === 'pdf') { e.preventDefault(); (viewer as any)?.zoomIn?.(); } break;
      case '-': if (book?.format === 'pdf') { e.preventDefault(); (viewer as any)?.zoomOut?.(); } break;
      case '/': if (book?.format === 'pdf') { e.preventDefault(); focus = false; setTimeout(() => (viewer as any)?.openSearch?.(), 0); } break;
      case 'f': case 'F': e.preventDefault(); focus = !focus; break;
      case 'n': case 'N': e.preventDefault(); if (focus) { focus = false; setPanel(true); } else setPanel(!panelOpen); break;
      case 'Escape': if (focus) focus = false; else exit(); break;
    }
  }

  function exit() {
    sync?.saveNow();
    router.go(book ? `/library/${book.library_id}` : '/');
  }

  async function toggleFinished() {
    if (!book || finishingBusy) return;
    finishingBusy = true;
    try {
      const p = await api.setFinished(book.id, !finished);
      finished = p.finished;
    } catch (e: any) { alert(e.message); }
    finishingBusy = false;
  }

  function jumpToPage(page: number) { viewer?.goTo(page, 0); }
  const shownPercent = $derived(book ? Math.min(1, (pos.page - 1 + pos.offset) / Math.max(1, book.page_count)) : 0);
</script>

<svelte:window onkeydown={onKey} />

<div class="reader" class:focus style="--panel-w: {panelWidth}px">
  {#if !focus}
    <div class="top">
      <a class="btn ghost" href={book ? `/book/${book.id}` : '/'} title="Back to the book (Esc: library)">← Back</a>
      <div class="title" title={book?.title}>{book?.title ?? ''}</div>
      <span class="spacer"></span>
      <button
        class="ghost"
        class:done={finished}
        onclick={toggleFinished}
        disabled={finishingBusy || !book}
        title={finished ? 'Marked as finished (click to mark unfinished)' : 'Mark this book as finished'}
      >
        {finished ? '✓ Finished' : '✓ Finish'}
      </button>
      <button class="ghost icon" onclick={() => (focus = true)} title="Reading mode: hide toolbars (f)" aria-label="Reading mode">
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></svg>
      </button>
      <ThemeToggle />
      <button class="ghost" class:on={panelOpen} onclick={() => setPanel(!panelOpen)} title="Notes (n)">
        Notes{notes.length ? ` (${notes.length})` : ''}
      </button>
    </div>
  {/if}

  {#if error}
    <div class="empty"><h2>Can't open this book</h2><p>{error}</p><a href="/">Back to the library</a></div>
  {:else if book && start}
    <div class="body" class:with-panel={panelOpen && !focus}>
      <div class="viewer">
        {#if book.format === 'pdf'}
          <PdfViewer bind:this={viewer} {book} {start} {focus} {onposition} onerror={(m) => (error = m)} />
        {:else}
          <ComicViewer bind:this={viewer} {book} {start} {onposition} />
        {/if}
      </div>
      {#if panelOpen && !focus}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="divider" onpointerdown={startDrag} title="Drag to resize"></div>
        <aside class="notes">
          <NotesPanel {book} bind:notes currentPage={pos.page} bind:focusId={focusNote} onpage={jumpToPage} onclose={() => setPanel(false)} />
        </aside>
      {/if}
    </div>
    {#if !focus}
      <div class="bottom">
        <div class="bar" title="{percent(shownPercent)}"><div style="width: {percent(shownPercent)}"></div></div>
        <span class="small">Page {pos.page} of {book.page_count} · {percent(shownPercent)}{finished ? ' · finished' : ''}</span>
      </div>
    {:else}
      <div class="focus-pill">
        <span class="small">{pos.page} / {book.page_count}</span>
        <button class="ghost icon" onclick={() => (focus = false)} title="Exit reading mode (f or Esc)" aria-label="Exit reading mode">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 14h6v6M20 10h-6V4M14 10l7-7M10 14l-7 7"/></svg>
        </button>
      </div>
    {/if}
    {#if resume}
      <div class="toast" role="status">
        You were on page {resume.page} on {deviceLabel(resume.device)}. Jump there?
        <button onclick={jumpResume}>Jump</button>
        <button onclick={() => (resume = null)} aria-label="Dismiss">✕</button>
      </div>
    {/if}
  {:else}
    <div class="empty">Opening…</div>
  {/if}
</div>

<style>
  .reader { position: relative; height: 100vh; height: 100dvh; display: flex; flex-direction: column; background: var(--bg); }
  .top { display: flex; align-items: center; gap: 6px; padding: 3px 8px; border-bottom: 1px solid var(--border); background: var(--bg-elev); }
  .title { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .spacer { flex: 1; }
  .top button.on { background: var(--accent-soft); }
  .top button.done { color: var(--ok); background: color-mix(in srgb, var(--ok) 14%, transparent); }
  .body { flex: 1; min-height: 0; display: flex; position: relative; }
  .viewer { flex: 1; min-width: 0; position: relative; }
  .divider { width: 6px; cursor: col-resize; background: var(--border); flex: none; touch-action: none; }
  .divider:hover { background: var(--accent); }
  .notes { width: var(--panel-w); flex: none; border-left: 1px solid var(--border); min-height: 0; position: relative; }
  .bottom { display: flex; align-items: center; gap: 10px; padding: 2px 10px; border-top: 1px solid var(--border); background: var(--bg-elev); }
  .bar { flex: 1; height: 3px; background: var(--bg-sunken); border-radius: 2px; overflow: hidden; }
  .bar > div { height: 100%; background: var(--accent); transition: width 0.2s; }
  .small { font-size: 0.78rem; color: var(--fg-muted); white-space: nowrap; }
  .focus-pill {
    position: fixed; top: 10px; right: 14px; z-index: 60;
    display: flex; align-items: center; gap: 6px; padding: 3px 6px 3px 10px;
    border-radius: 999px; border: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-elev) 88%, transparent);
    backdrop-filter: blur(8px); box-shadow: var(--shadow);
    opacity: 0.35; transition: opacity 0.15s;
  }
  .focus-pill:hover, .focus-pill:focus-within { opacity: 1; }
  .focus-pill button { padding: 4px; }
  .toast { bottom: 44px; }

  /* Narrow screens: the notes panel becomes a bottom drawer over the viewer. */
  @media (max-width: 899px) {
    .divider { display: none; }
    .notes {
      position: absolute; left: 0; right: 0; bottom: 0; width: auto; height: 55%;
      border-left: 0; border-top: 1px solid var(--border); box-shadow: 0 -6px 20px rgb(0 0 0 / 0.2);
      border-radius: 12px 12px 0 0; overflow: hidden; z-index: 30;
    }
  }
</style>
