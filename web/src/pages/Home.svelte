<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { humanize } from '../lib/format';
  import { refreshLibraries } from '../lib/libraries.svelte';
  import type { Book, Folder, Library } from '../lib/types';
  import BookCard from '../components/BookCard.svelte';
  import { session } from '../lib/session.svelte';

  let continueReading = $state<Book[]>([]);
  let recent = $state<Book[]>([]);
  let libraries = $state<Library[]>([]);
  let folders = $state<Record<number, Folder[]>>({});
  let loading = $state(true);
  let error = $state('');
  let undo = $state<{ book: Book; action: 'hide' | 'finish'; timer: number } | null>(null);

  onMount(() => {
    (async () => {
      try {
        [continueReading, recent, libraries] = await Promise.all([api.continueReading(), api.recentlyAdded(), refreshLibraries()]);
        // Top-level folders of each library, as shortcuts.
        for (const l of libraries) {
          api.browse(l.id, '').then((r) => { folders[l.id] = r.folders; }).catch(() => {});
        }
      } catch (e: any) {
        error = e.message;
      }
      loading = false;
    })();
    return () => { if (undo) clearTimeout(undo.timer); };
  });

  function showUndo(book: Book, action: 'hide' | 'finish') {
    if (undo) clearTimeout(undo.timer);
    undo = { book, action, timer: window.setTimeout(() => (undo = null), 6000) };
  }

  async function removeContinue(book: Book) {
    try {
      const p = await api.hideContinueReading(book.id);
      continueReading = continueReading.filter((b) => b.id !== book.id);
      recent = recent.map((b) => (b.id === book.id ? { ...b, progress: p } : b));
      showUndo(book, 'hide');
    } catch (e: any) { alert(e.message); }
  }

  async function markFinished(book: Book) {
    try {
      const p = await api.setFinished(book.id, true);
      continueReading = continueReading.filter((b) => b.id !== book.id);
      recent = recent.map((b) => (b.id === book.id ? { ...b, progress: p } : b));
      showUndo(book, 'finish');
    } catch (e: any) { alert(e.message); }
  }

  async function undoAction() {
    if (!undo) return;
    const { book, action, timer } = undo;
    clearTimeout(timer);
    undo = null;
    try {
      const p = action === 'finish' ? await api.setFinished(book.id, false) : await api.showContinueReading(book.id);
      recent = recent.map((b) => (b.id === book.id ? { ...b, progress: p } : b));
      continueReading = await api.continueReading();
    } catch (e: any) { alert(e.message); }
  }
</script>

<div class="page">
  {#if loading}
    <div class="empty">Loading…</div>
  {:else if error}
    <div class="empty"><h2>Something went wrong</h2><p>{error}</p></div>
  {:else if libraries.length === 0}
    <div class="empty">
      <h2>No libraries yet</h2>
      {#if session.user?.is_admin}
        <p>Add a folder of books to get started.</p>
        <a class="btn primary" href="/admin">Add a library</a>
      {:else}
        <p>Ask an admin to add a library.</p>
      {/if}
    </div>
  {:else}
    {#if continueReading.length}
      <section>
        <h2>Continue reading</h2>
        <div class="shelf">
          {#each continueReading as b (b.id)}
            <div class="cont-card">
              <BookCard book={b} href="/read/{b.id}" />
              <div class="cont-actions">
                <button
                  class="act ok"
                  onclick={() => markFinished(b)}
                  title="Mark as finished"
                  aria-label="Mark {b.title} as finished"
                >✓</button>
                <button
                  class="act"
                  onclick={() => removeContinue(b)}
                  title="Remove from continue reading"
                  aria-label="Remove {b.title} from continue reading"
                >✕</button>
              </div>
            </div>
          {/each}
        </div>
      </section>
    {/if}
    {#if recent.length}
      <section>
        <h2>Recently added</h2>
        <div class="shelf">
          {#each recent as b (b.id)}<BookCard book={b} />{/each}
        </div>
      </section>
    {:else}
      <section class="empty">
        <h2>Nothing here yet</h2>
        <p>The library is being scanned. Books appear as they are found.</p>
      </section>
    {/if}
    <section>
      <h2>Libraries</h2>
      <div class="libs">
        {#each libraries as l (l.id)}
          <div class="card lib">
            <a class="libname" href="/library/{l.id}">
              <strong>{l.name}</strong>
              <span class="muted">{l.book_count} {l.book_count === 1 ? 'book' : 'books'}</span>
            </a>
            {#if folders[l.id]?.length}
              <div class="chips">
                {#each folders[l.id] as f (f.path)}
                  <a class="chip" href="/library/{l.id}?path={encodeURIComponent(f.path)}">{humanize(f.name)} <span class="faint">{f.book_count}</span></a>
                {/each}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </section>
  {/if}
</div>

{#if undo}
  <div class="toast" role="status">
    {undo.action === 'finish' ? `Marked “${undo.book.title}” as finished` : `Removed “${undo.book.title}” from continue reading`}
    <button onclick={undoAction}>Undo</button>
  </div>
{/if}

<style>
  .cont-card { position: relative; min-width: 0; }
  .cont-actions {
    position: absolute; top: 6px; right: 6px; z-index: 2;
    display: flex; gap: 4px;
    opacity: 0; transition: opacity 0.12s;
  }
  .cont-card:hover .cont-actions, .cont-card:focus-within .cont-actions { opacity: 1; }
  @media (hover: none) { .cont-actions { opacity: 0.92; } }
  .cont-actions .act {
    width: 26px; height: 26px; padding: 0; justify-content: center;
    border-radius: 50%; border: 1px solid rgb(255 255 255 / 0.2);
    background: rgb(20 20 22 / 0.78); color: #fff; font-size: 0.8rem; font-weight: 700;
    backdrop-filter: blur(4px);
  }
  .cont-actions .act:hover { background: rgb(20 20 22 / 0.95); border-color: rgb(255 255 255 / 0.5); }
  .cont-actions .act.ok:hover { background: var(--ok); border-color: var(--ok); }
  .libs { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 12px; align-items: start; }
  .lib { display: flex; flex-direction: column; gap: 10px; }
  .libname { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; color: var(--fg); }
  .libname:hover { text-decoration: none; color: var(--accent); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chip { font-size: 0.82rem; padding: 3px 10px; border-radius: 999px; background: var(--bg-sunken); color: var(--fg); border: 1px solid var(--border); max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chip:hover { border-color: var(--accent); text-decoration: none; }
</style>
