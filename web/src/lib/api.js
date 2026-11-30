// A thin wrapper around shikii serve's HTTP entry points (v1/...). Paths are relative (so it works under a reverse proxy's prefix, the same convention as index.html's base './'). Errors are thrown as an Error built from the body's error (or the status code if there is none)
async function j(url, opts) {
	const signal = opts?.signal;
	signal?.throwIfAborted();
  const r = await fetch(url, opts);
  let b;
  try { b = await r.json(); } catch (e) { signal?.throwIfAborted(); throw new Error(r.ok ? e.message : String(r.status)); } // a non-JSON response such as a reverse proxy's HTML is reported by its status code
	signal?.throwIfAborted();
  if (!r.ok) throw Object.assign(new Error(b.error || r.status), { status: r.status });
  return b;
}

// 409: the cursor was made before what it splits changed (an agent saved a page while the list was read on). Read again from the start, a few times
const fromTheStart = async read => {
  for (let tries = 1; ; tries++) {
    try { return await read(); } catch (e) { if (e.status !== 409 || tries >= 3) throw e; }
  }
};

// Read each bounded decision page under one snapshot. A changed list restarts
// the whole read; failed or cancelled reads never publish a partial list.
const decisions = (endpoint, id, signal) => fromTheStart(async () => {
  const url = endpoint + '?spec=' + encodeURIComponent(id) + '&limit=200';
  const result = await j(url, { signal });
  let cursor = result.next_cursor;
  const seen = new Set();
  while (cursor) {
    signal?.throwIfAborted();
    if (seen.has(cursor)) throw new Error('the next decision page does not move forward');
    seen.add(cursor);
    const page = await j(url + '&cursor=' + encodeURIComponent(cursor), { signal });
    (result.items ??= []).push(...(page.items || []));
    cursor = page.next_cursor;
  }
  delete result.next_cursor;
  return result;
}).catch(error => { if (error && typeof error === 'object') error.decisionList = true; throw error; });

const post = (url, body) => j(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });

export const api = {
  status: signal => j('v1/status', { signal }),
  queue: (id, signal) => decisions('v1/queue', id, signal),
  answered: (id, signal) => decisions('v1/answered', id, signal),
  tune: (id, signal) => j('v1/tune?spec=' + encodeURIComponent(id), { signal }),
  wiki: signal => fromTheStart(async () => {
    const result = await j('v1/wiki', { signal });
    let cursor = result.next_cursor;
    const seen = new Set();
    while (cursor) {
      signal?.throwIfAborted();
      if (seen.has(cursor)) throw new Error('the next page of knowledge does not move forward');
      seen.add(cursor);
      const page = await j('v1/wiki?cursor=' + encodeURIComponent(cursor), { signal });
      result.lessons = [...(result.lessons || []), ...(page.lessons || [])];
      result.notebook_issues = [...(result.notebook_issues || []), ...(page.notebook_issues || [])];
      cursor = page.next_cursor;
    }
    delete result.next_cursor;
    return result;
  }),
  // Sources (0.9.2): a long captured source comes in parts (observation_part) with next_cursor; join the parts by id so a part is never shown as the whole source
  sources: ids => fromTheStart(async () => {
    const result = await post('v1/wiki/notebook', { operation: 'query', sources: ids });
    const observations = new Map((result.observations || []).map(o => [o.id, { ...o }]));
    // A long conversation's originals (0.9.3) come as pieces of their JSON (original_part); join them in order and parse once the last piece is in
    const pieces = new Map();
    const joinOriginal = page => {
      const part = page.original_part;
      if (!part) return;
      const text = (pieces.get(part.id) || '') + part.json;
      if (part.to < part.bytes) { pieces.set(part.id, text); return; }
      pieces.delete(part.id);
      result.originals = { ...(result.originals || {}), [part.id]: JSON.parse(text) };
    };
    joinOriginal(result);
    let cursor = result.next_cursor;
    const seen = new Set();
    while (cursor) {
      if (seen.has(cursor)) throw new Error('the next part of the source does not move forward');
      seen.add(cursor);
      const page = await post('v1/wiki/notebook', { operation: 'query', sources: ids, cursor });
      for (const o of page.observations || []) {
        const had = observations.get(o.id);
        if (had) had.content += o.content;
        else observations.set(o.id, { ...o });
      }
      result.source_material = [...(result.source_material || []), ...(page.source_material || [])];
      result.originals = { ...(result.originals || {}), ...(page.originals || {}) };
      joinOriginal(page);
      cursor = page.next_cursor;
    }
    result.observations = [...observations.values()];
    delete result.next_cursor;
    delete result.observation_part;
    delete result.original_part;
    if (pieces.size) throw new Error('the long original of a conversation ended before its last part');
    return result;
  }),
  label: body => post('v1/label', body),
  setModel: model => post('v1/model', { model }),
  redo: body => post('v1/redo', body),
  // The person undoes the AI's rejection of one past answer ({ trace_id }) or its stop of showing past answers ({ stop: true })
  restoreAnswers: body => post('v1/answers/restore', body),
  tuneRun: body => post('v1/tune/run', body),
  tuneAdopt: body => post('v1/tune/adopt', body),
  tuneReview: body => post('v1/tune/review', body),
  tuneVariant: body => post('v1/tune/variant', body),
  wikiClaim: body => post('v1/wiki/claim', body),
  notebook: body => post('v1/wiki/notebook', body),
  article: body => post('v1/wiki/article', body),
  // Work records (0.8.1): the entry point for one item. Images are read directly by <img>, and text is fetched as text
  handoffFile: p => 'v1/handoff/file?path=' + encodeURIComponent(p),
  // what one folder of the work records holds, asked for when the person opens it: { entries, more }
  handoffList: dir => j('v1/handoff/list?dir=' + encodeURIComponent(dir)),
  handoffText: async p => {
    const r = await fetch('v1/handoff/file?path=' + encodeURIComponent(p));
    if (!r.ok) { let m = String(r.status); try { m = (await r.json()).error || m; } catch (e) {} throw new Error(m); }
    return r.text();
  },
};
