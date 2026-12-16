<script lang="ts">
  import { createNote, sortNotes, updateNote } from '../lib/notes.svelte';
  import type { Book, Note } from '../lib/types';
  import NoteCard from './NoteCard.svelte';

  let { book, notes = $bindable(), currentPage, focusId = $bindable(), onpage, onclose }: {
    book: Book; notes: Note[]; currentPage: number; focusId: number | null;
    onpage: (page: number) => void; onclose: () => void;
  } = $props();

  let undo = $state<{ note: Note; timer: number } | null>(null);
  let error = $state('');

  async function addBookNote() {
    error = '';
    try {
      const n = await createNote(book.id, { body_md: '' });
      notes = sortNotes([...notes, n]);
      focusId = n.id;
    } catch (e: any) { error = e.message; }
  }

  async function remove(n: Note) {
    try {
      await updateNote(n, { deleted: true });
      notes = notes.filter((x) => x.id !== n.id);
      if (undo) clearTimeout(undo.timer);
      undo = { note: n, timer: window.setTimeout(() => (undo = null), 6000) };
    } catch (e: any) { error = e.message; }
  }

  async function restore() {
    if (!undo) return;
    const n = undo.note;
    clearTimeout(undo.timer);
    undo = null;
    try {
      // The note may have reached the server since it was deleted: use its current id.
      const cur = { ...n, id: n.id < 0 ? notes.find((x) => x.client_id === n.client_id)?.id ?? n.id : n.id };
      const r = await updateNote(cur, { deleted: false });
      notes = sortNotes([...notes.filter((x) => !(r.note.client_id && x.client_id === r.note.client_id)), r.note]);
    } catch (e: any) { error = e.message; }
  }

  function changed(n: Note) { notes = notes.map((x) => (x.id === n.id ? n : x)); }
</script>

<div class="panel">
  <div class="head">
    <h3>Book notes{#if notes.length} <span class="faint">({notes.length})</span>{/if}</h3>
    <span class="spacer"></span>
    <a class="btn ghost small" href="/api/books/{book.id}/notes/export.md" download title="Export all notes as Markdown">Export</a>
    <button class="ghost icon" onclick={onclose} title="Hide notes (n)" aria-label="Hide notes">✕</button>
  </div>
  <div class="list">
    <button class="add" onclick={addBookNote} title="A note about the whole book, shown on every page">+ Book note</button>
    {#if error}<p class="error">{error}</p>{/if}
    {#each notes as n (n.client_id || n.id)}
      <NoteCard note={n} autofocus={focusId === n.id} {currentPage} {onpage} ondelete={remove} onchange={changed} />
    {:else}
      <p class="faint hint">Thoughts on the whole book, kept on every page. Link to pages with [[p. 12]] or the 🔗 button.</p>
    {/each}
  </div>
  {#if undo}
    <div class="toast">Note deleted <button onclick={restore}>Undo</button></div>
  {/if}
</div>

<style>
  .panel { height: 100%; display: flex; flex-direction: column; background: var(--bg); min-width: 0; }
  .head { display: flex; align-items: center; gap: 4px; padding: 4px 8px; border-bottom: 1px solid var(--border); background: var(--bg-elev); }
  .head h3 { margin: 0; padding-left: 4px; font-size: 0.9rem; font-weight: 600; }
  .spacer { flex: 1; }
  .small { font-size: 0.85rem; padding: 4px 8px; }
  .list { flex: 1; overflow: auto; padding: 10px; display: flex; flex-direction: column; gap: 10px; }
  .add { justify-content: center; border-style: dashed; color: var(--fg-muted); }
  .hint { font-size: 0.88rem; text-align: center; margin: 8px 0; }
  .toast { position: absolute; bottom: 60px; }
</style>
