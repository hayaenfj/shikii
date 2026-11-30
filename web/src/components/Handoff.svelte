<script>
  // Work records (.shikii/handoff/, 0.8.1): shows, read-only, the working files that are rewritten along the way (audit reports, release steps and records, diffs, images).
  // Collapsed per folder; pressing a file shows what is in it (text as text, images as images). The agent writes them (shikii handoff / MCP's handoff_*)
  import { t, fmtDateTime } from '../lib/i18n.svelte.js';
  import { api } from '../lib/api.js';

  // files is the top of the place only: its folders (kind "folder") and its files. What a folder holds is asked for when the person
  // opens it (api.handoffList), so the page does not wait for a place of hundreds of thousands of files. more counts the entries
  // the server left out of a folder (it sends the newest ones).
  let { files = [], more = 0, error = false } = $props();
  let open = $state(new Set());
  let kids = $state(new Map()); // folder path -> { entries, more } as last read, { error } when the last reading failed, absent before the first answer
  let shown = $state(null); // { path, kind, text?, error? }
  let request = 0;

  let folders = $derived(files.filter(f => f.kind === 'folder'));
  let topFiles = $derived(files.filter(f => f.kind !== 'folder'));
  const name = p => p.slice(p.lastIndexOf('/') + 1);
  const url = p => api.handoffFile(p);
  const size = n => n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KB' : (n / 1048576).toFixed(1) + ' MB';
  const reading = new Set(); // folders asked for and not answered yet: a folder is not asked for twice at once
  async function toggle(path) {
    const next = new Set(open);
    if (next.has(path)) {
      // the folders inside it close with it: each is read again when it is opened again, so nothing read earlier stays shown as current
      next.delete(path);
      if (path !== '') for (const p of [...next]) if (p.startsWith(path + '/')) next.delete(p);
      open = next; return;
    }
    next.add(path); open = next;
    // the top is already here. A folder is read each time it is opened, so that closing and opening it shows what was written since;
    // what was read before stays shown until the answer comes
    if (path === '' || reading.has(path)) return;
    reading.add(path);
    let got;
    try { got = await api.handoffList(path); } catch (e) { got = { error: e.message }; }
    reading.delete(path);
    const m = new Map(kids); m.set(path, got); kids = m;
  }

  async function view(f) {
    const mine = ++request;
    if (f.kind !== 'text') { shown = { path: f.path, kind: f.kind }; return; }
    shown = { path: f.path, kind: 'text', text: null };
    try {
      const text = await api.handoffText(f.path);
      if (mine === request) shown = { path: f.path, kind: 'text', text };
    } catch (e) { if (mine === request) shown = { path: f.path, kind: 'text', error: e.message }; }
  }
</script>

<div class="handoff my-6 rounded-[14px] border border-line bg-surface p-5 max-sm:p-[15px]" data-handoff>
  <h3 class="mt-0 mb-2 text-[15px] font-bold">{t('handoffTitle')} <span class="pill">{t('handoffCount')(files.length + more)}</span></h3>
  <p class="k mt-0">{t('handoffHow')}</p>
  {#if error}<p class="audit">{t('handoffError')}</p>
  {:else if !files.length}<p class="k" data-handoff-empty>{t('handoffEmpty')}</p>
  {:else}
    {#snippet fileRow(f)}
      <li><button type="button" class="weak text-left {shown?.path === f.path ? 'text-accent' : ''}" data-handoff-file={f.path} aria-pressed={shown?.path === f.path} onclick={() => view(f)}>{name(f.path)}</button> <span class="k">{size(f.size)} · {fmtDateTime(f.modified)}</span></li>
    {/snippet}
    {#snippet folderRow(f)}
      {@const c = kids.get(f.path)}
      <li data-handoff-group={f.path}>
        <button type="button" class="weak handoff-toggle font-semibold" aria-expanded={open.has(f.path)} onclick={() => toggle(f.path)}><span aria-hidden="true">{open.has(f.path) ? '▾' : '▸'}</span> {name(f.path)}{#if c?.entries} <span class="badge inline-block rounded-md bg-amberbg px-[7px] py-px text-[12px] text-amber tabular-nums max-sm:px-[5px]">{c.entries.length + (c.more || 0)}</span>{/if}</button>
        {#if open.has(f.path)}
          {#if !c}<p class="k mt-[.2rem] mb-[.6rem] pl-[1.4rem]" role="status">{t('loading')}</p>
          {:else if c.error}<p class="audit mt-[.2rem] mb-[.6rem] pl-[1.4rem]">{t('error')(c.error)}</p>
          {:else}
            <ul class="mt-[.2rem] mb-[.6rem] list-none pl-[1.4rem]">
              {#each c.entries as e (e.path)}
                {#if e.kind === 'folder'}{@render folderRow(e)}{:else}{@render fileRow(e)}{/if}
              {/each}
              {#if c.more}<li class="k" data-handoff-more={f.path}>{t('handoffMore')(c.more)}</li>{/if}
            </ul>
          {/if}
        {/if}
      </li>
    {/snippet}
    <ul class="m-0 list-none p-0 [&_li]:my-[.15rem]">
      {#each folders as f (f.path)}{@render folderRow(f)}{/each}
      {#if topFiles.length}
        <li data-handoff-group="">
          <button type="button" class="weak handoff-toggle font-semibold" aria-expanded={open.has('')} onclick={() => toggle('')}><span aria-hidden="true">{open.has('') ? '▾' : '▸'}</span> {t('handoffRoot')} <span class="badge inline-block rounded-md bg-amberbg px-[7px] py-px text-[12px] text-amber tabular-nums max-sm:px-[5px]">{topFiles.length}</span></button>
          {#if open.has('')}
            <ul class="mt-[.2rem] mb-[.6rem] list-none pl-[1.4rem]">
              {#each topFiles as f (f.path)}{@render fileRow(f)}{/each}
            </ul>
          {/if}
        </li>
      {/if}
      {#if more}<li class="k" data-handoff-more="">{t('handoffMore')(more)}</li>{/if}
    </ul>
    {#if shown}
      <div class="mt-3 rounded-[11px] border border-line bg-surface2 p-[15px]" data-handoff-view={shown.path}>
        <div class="mb-2 flex flex-wrap items-center gap-2 text-[12px] text-muted"><strong class="text-fg wrap-anywhere">{shown.path}</strong><a href={url(shown.path)} target="_blank" rel="noopener">{t('handoffOpenRaw')}</a></div>
        {#if shown.kind === 'image'}<img class="max-w-full rounded-lg border border-line" src={url(shown.path)} alt={shown.path}>
        {:else if shown.kind === 'text'}
          {#if shown.error}<p class="audit">{t('error')(shown.error)}</p>
          {:else if shown.text === null}<p class="k" role="status">{t('loading')}</p>
          {:else}<pre class="m-0 max-h-[70vh] overflow-auto text-[12px] text-fg">{shown.text}</pre>{/if}
        {:else}<p class="k">{t('handoffOther')}</p>{/if}
      </div>
    {/if}
  {/if}
</div>
