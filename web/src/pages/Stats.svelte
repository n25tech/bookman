<script lang="ts">
  import { api } from '../lib/api';
  import { ago, daysSpan, monthLabel, percent, readingTime, shortDate } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { BookStat, ReadingStats, StatsRange } from '../lib/types';
  import Cover from '../components/Cover.svelte';

  const RANGES: { key: StatsRange; label: string; title: string }[] = [
    { key: '30d', label: '30 days', title: 'Last 30 days' },
    { key: '3m', label: '3 months', title: 'Last 3 months' },
    { key: '6m', label: '6 months', title: 'Last 6 months' },
    { key: '1y', label: '1 year', title: 'Last year' },
    { key: 'all', label: 'All time', title: 'All time' },
  ];

  function parseRange(raw: string | null): StatsRange {
    return raw === '30d' || raw === '3m' || raw === '6m' || raw === '1y' || raw === 'all' ? raw : '3m';
  }

  const range = $derived(parseRange(router.query().get('range')));
  const rangeMeta = $derived(RANGES.find((r) => r.key === range) ?? RANGES[1]);

  let stats = $state<ReadingStats | null>(null);
  let loading = $state(true);
  let error = $state('');
  let chartMetric = $state<'completed' | 'time'>('completed');
  let busyId = $state<number | null>(null);

  let seq = 0;
  async function load(r: StatsRange = range) {
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const res = await api.stats(r);
      if (mine === seq) stats = res;
    } catch (e: any) {
      if (mine === seq) error = e.message;
    }
    if (mine === seq) loading = false;
  }

  $effect(() => { load(range); });

  async function markFinished(b: BookStat) {
    busyId = b.book_id;
    try {
      await api.setFinished(b.book_id, true);
      await load(range);
    } catch (e: any) { alert(e.message); }
    busyId = null;
  }

  const maxChart = $derived.by(() => {
    if (!stats?.monthly.length) return 1;
    const vals = stats.monthly.map((m) => (chartMetric === 'completed' ? m.completed_count : m.reading_ms));
    return Math.max(1, ...vals);
  });

  const showYears = $derived.by(() => {
    if (!stats?.monthly.length) return false;
    const years = new Set(stats.monthly.map((m) => m.month.slice(0, 4)));
    return years.size > 1;
  });

  function formatHoursShort(ms: number): string {
    if (ms <= 0) return '';
    const m = Math.round(ms / 60000);
    if (m < 60) return `${m}m`;
    const h = ms / 3_600_000;
    return h >= 10 ? `${Math.round(h)}h` : `${h.toFixed(1)}h`;
  }
</script>

<div class="page stats">
  <div class="head">
    <h1>Reading stats</h1>
    <div class="seg" role="tablist" aria-label="Time range">
      {#each RANGES as r (r.key)}
        <a
          role="tab"
          href={r.key === '3m' ? '/stats' : `/stats?range=${r.key}`}
          class:on={range === r.key}
          aria-selected={range === r.key}
        >{r.label}</a>
      {/each}
    </div>
  </div>

  {#if error}
    <div class="empty"><h2>Couldn't load stats</h2><p>{error}</p><button onclick={() => load(range)}>Retry</button></div>
  {:else if loading && !stats}
    <div class="empty">Loading…</div>
  {:else if stats}
    <div class="summary">
      <div class="card kpi">
        <span class="label">Completed</span>
        <strong class="val">{stats.summary.completed_count}</strong>
        <span class="faint small">{rangeMeta.title}</span>
      </div>
      <div class="card kpi">
        <span class="label">Time reading</span>
        <strong class="val">{readingTime(stats.summary.reading_ms)}</strong>
        <span class="faint small">
          {stats.summary.session_count} {stats.summary.session_count === 1 ? 'session' : 'sessions'}
        </span>
      </div>
      <div class="card kpi">
        <span class="label">Pages completed</span>
        <strong class="val">{stats.summary.pages_completed.toLocaleString()}</strong>
        <span class="faint small">{rangeMeta.title}</span>
      </div>
      <div class="card kpi">
        <span class="label">In progress</span>
        <strong class="val">{stats.summary.reading_count}</strong>
        <span class="faint small">Currently unfinished</span>
      </div>
    </div>

    {#if stats.monthly.length > 1}
      <section class="card chart-card">
        <div class="row chart-head">
          <h2>By month</h2>
          <span class="spacer"></span>
          <div class="seg small-seg" role="tablist" aria-label="Chart metric">
            <button role="tab" class:on={chartMetric === 'completed'} aria-selected={chartMetric === 'completed'} onclick={() => (chartMetric = 'completed')}>Books</button>
            <button role="tab" class:on={chartMetric === 'time'} aria-selected={chartMetric === 'time'} onclick={() => (chartMetric = 'time')}>Time</button>
          </div>
        </div>
        <div class="chart">
          {#each stats.monthly as m (m.month)}
            {@const v = chartMetric === 'completed' ? m.completed_count : m.reading_ms}
            {@const pct = v > 0 ? Math.max(6, Math.round((v / maxChart) * 100)) : 0}
            <div class="col" title="{monthLabel(m.month, true)}: {m.completed_count} completed · {readingTime(m.reading_ms)}">
              <span class="bar-val faint">
                {#if v > 0}{chartMetric === 'completed' ? m.completed_count : formatHoursShort(m.reading_ms)}{/if}
              </span>
              <div class="track">
                {#if pct > 0}<div class="fill" style="height: {pct}%"></div>{/if}
              </div>
              <span class="bar-lbl faint">{monthLabel(m.month, showYears && m.month.endsWith('-01'))}</span>
            </div>
          {/each}
        </div>
      </section>
    {/if}

    <section>
      <h2>Completed · {rangeMeta.title} ({stats.completed.length})</h2>
      {#if stats.completed.length === 0}
        <p class="faint">No books completed in this period yet.</p>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Book</th>
                <th>Started</th>
                <th>Completed</th>
                <th>Time spent</th>
              </tr>
            </thead>
            <tbody>
              {#each stats.completed as b (b.book_id)}
                <tr>
                  <td>
                    <a class="book-cell" href="/book/{b.book_id}">
                      <div class="thumb"><Cover bookId={b.book_id} etag={b.cover_etag} title={b.title} format={b.format} /></div>
                      <div class="book-meta">
                        <span class="book-title">{b.title}</span>
                        <span class="faint small">
                          {b.author ? `${b.author} · ` : ''}{b.page_count} {b.page_count === 1 ? 'page' : 'pages'}
                        </span>
                      </div>
                    </a>
                  </td>
                  <td class="nowrap">{b.started_at ? shortDate(b.started_at) : '—'}</td>
                  <td class="nowrap">
                    <div>{b.finished_at ? shortDate(b.finished_at) : '—'}</div>
                    {#if b.started_at && b.finished_at}
                      <div class="faint small">{daysSpan(b.started_at, b.finished_at)}</div>
                    {/if}
                  </td>
                  <td class="nowrap">
                    <div>{readingTime(b.reading_ms)}</div>
                    {#if b.session_count > 0}
                      <div class="faint small">{b.session_count} {b.session_count === 1 ? 'session' : 'sessions'}</div>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>

    {#if stats.in_progress.length > 0}
      <section>
        <h2>In progress ({stats.in_progress.length})</h2>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Book</th>
                <th>Progress</th>
                <th>Started</th>
                <th>Time spent</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {#each stats.in_progress as b (b.book_id)}
                <tr>
                  <td>
                    <a class="book-cell" href="/book/{b.book_id}">
                      <div class="thumb"><Cover bookId={b.book_id} etag={b.cover_etag} title={b.title} format={b.format} /></div>
                      <div class="book-meta">
                        <span class="book-title">
                          {b.title}
                          {#if b.continue_hidden}<span class="pill">Hidden</span>{/if}
                        </span>
                        <span class="faint small">Last read {ago(b.last_read_at)}</span>
                      </div>
                    </a>
                  </td>
                  <td class="nowrap">
                    <div class="prog">
                      <div class="pbar"><div style="width: {percent(b.percent)}"></div></div>
                      <span class="small">{percent(b.percent)} <span class="faint">· p. {b.page}/{b.page_count}</span></span>
                    </div>
                  </td>
                  <td class="nowrap">{b.started_at ? shortDate(b.started_at) : '—'}</td>
                  <td class="nowrap">
                    <div>{readingTime(b.reading_ms)}</div>
                    {#if b.session_count > 0}
                      <div class="faint small">{b.session_count} {b.session_count === 1 ? 'session' : 'sessions'}</div>
                    {/if}
                  </td>
                  <td class="nowrap actions-cell">
                    <a class="btn ghost small-btn" href="/read/{b.book_id}">Read</a>
                    <button class="ghost small-btn" disabled={busyId === b.book_id} onclick={() => markFinished(b)}>✓ Finish</button>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    {/if}
  {/if}
</div>

<style>
  .stats { display: flex; flex-direction: column; gap: 24px; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .head h1 { margin: 0; }
  .seg { display: inline-flex; border: 1px solid var(--border); border-radius: 7px; overflow: hidden; flex-wrap: wrap; }
  .seg a, .seg button { padding: 6px 12px; color: var(--fg-muted); border: 0; border-radius: 0; background: transparent; font-size: 0.9rem; }
  .seg a:hover, .seg button:hover { text-decoration: none; color: var(--fg); background: var(--bg-sunken); }
  .seg a.on, .seg button.on { background: var(--accent-soft); color: var(--fg); }
  .small-seg button { padding: 3px 10px; font-size: 0.82rem; }

  .summary { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 12px; }
  .kpi { display: flex; flex-direction: column; gap: 4px; }
  .kpi .label { font-size: 0.82rem; color: var(--fg-muted); text-transform: uppercase; letter-spacing: 0.04em; }
  .kpi .val { font-size: 1.65rem; font-weight: 700; line-height: 1.2; }
  .small { font-size: 0.82rem; }

  .chart-card { display: flex; flex-direction: column; gap: 14px; }
  .chart-head h2 { margin: 0; }
  .chart { display: flex; align-items: flex-end; gap: 8px; height: 150px; padding-top: 8px; overflow-x: auto; }
  .col { flex: 1 0 36px; height: 100%; display: flex; flex-direction: column; align-items: center; gap: 4px; min-width: 0; }
  .bar-val { font-size: 0.72rem; min-height: 1.1em; white-space: nowrap; }
  .track { flex: 1; width: 100%; max-width: 44px; display: flex; align-items: flex-end; background: var(--bg-sunken); border-radius: 5px; overflow: hidden; }
  .fill { width: 100%; background: var(--accent); border-radius: 5px 5px 0 0; transition: height 0.2s; }
  .bar-lbl { font-size: 0.75rem; white-space: nowrap; }

  section + section { margin-top: 0; }
  .table-wrap { overflow-x: auto; }
  table { border-collapse: collapse; width: 100%; font-size: 0.92rem; }
  th, td { text-align: left; padding: 10px 12px 10px 0; border-bottom: 1px solid var(--border); vertical-align: middle; }
  th { color: var(--fg-faint); font-weight: 500; font-size: 0.82rem; text-transform: uppercase; letter-spacing: 0.04em; }
  .nowrap { white-space: nowrap; }

  .book-cell { display: flex; align-items: center; gap: 10px; color: inherit; min-width: 200px; }
  .book-cell:hover { text-decoration: none; }
  .book-cell:hover .book-title { color: var(--accent); }
  .thumb { width: 34px; flex: none; }
  .book-meta { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .book-title { font-weight: 550; line-height: 1.3; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .pill { font-size: 0.72rem; font-weight: 500; padding: 1px 6px; border-radius: 999px; background: var(--bg-sunken); color: var(--fg-muted); border: 1px solid var(--border); }

  .prog { display: flex; flex-direction: column; gap: 4px; min-width: 120px; }
  .pbar { height: 5px; border-radius: 3px; background: var(--bg-sunken); overflow: hidden; max-width: 140px; }
  .pbar > div { height: 100%; background: var(--accent); }

  .actions-cell { text-align: right; }
  .small-btn { font-size: 0.82rem; padding: 4px 8px; }
</style>
