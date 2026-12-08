// The page's state, and loading from the server.
// ui.page: the open screen (0.9.1). answer = Answer (the questions waiting for a person, in one list), wiki = Knowledge, ai = AI status (learning progress per question, what was answered, ways of asking)
// ui.tab: the question open in AI status. ui.done / ui.results: that question's list (answered / settled by the outcome). What is saved goes to localStorage (shikii.*)
// data: /v1/status, the ways of asking of the questions a person answers, and what the current screen needs (Answer: the waiting questions' lists; Knowledge: wiki; AI status: the open question's list). null means not loaded yet
import { SvelteSet } from 'svelte/reactivity';
import { api } from './api.js';
import { t } from './i18n.svelte.js';
import { toast } from './toast.svelte.js';
import { read, write } from './prefs.js';

// With ?spec=<id>&trace=<trace_id> in the URL, start with that decision first on the Answer screen (comes from the hook's "answer later → URL")
const params = new URLSearchParams(typeof location !== 'undefined' ? location.search : '');
const pages = ['answer', 'wiki', 'ai', 'settings'];
const savedPage = read('shikii.page');
export const ui = $state({
  showHelp: read('shikii.help') !== 'hidden',
  page: params.get('trace') ? 'answer' : pages.includes(savedPage) ? savedPage : '',
  tab: params.get('spec') || read('shikii.tab'),
  pinned: params.get('trace') || '',
  listSize: 30,
  done: false,
  results: false, // looking at the "settled by the next request or reflection" list (records a person does not answer; 0.8.0)
});
export const skipped = new SvelteSet();
export const data = $state({ state: null, loadError: '' });

export function setShowHelp(v) { ui.showHelp = v; write('shikii.help', v ? 'shown' : 'hidden'); }
export function setTab(v) { ui.tab = v; write('shikii.tab', v); }
export function setPage(v) { ui.page = v; write('shikii.page', v); }

// Questions a person answers (excluding the wiki questions only the AI answers)
export const personSpecs = st => (st?.specs || []).filter(s => s.person_answers !== false);

// The questions whose new way of asking waits for the person's one answer on the Answer screen (wordingNeedsPerson; the box is shown even when no card waits. Audit 0.9.2 middle-1)
export const wordingSpecs = st => personSpecs(st).filter(s => wordingNeedsPerson(s.tune?.latest));
// What waits for the person on the Answer screen: the cards, and one per wording box (the marker on "Answer" and "remaining" count both)
export const answerWaits = st => personSpecs(st).reduce((n, s) => n + (s.waiting_for_person || 0), 0) + wordingSpecs(st).length;

// The screen to open: the chosen one; otherwise Answer if something is waiting (a card or a wording box); otherwise Knowledge (AI status on a page without a wiki)
export function selectedPage(st, selection = ui) {
  if (!st?.specs?.length) return null;
  if (pages.includes(selection.page)) return selection.page === 'wiki' && st.projects ? 'ai' : selection.page;
  return answerWaits(st) > 0 ? 'answer' : 'wiki';
}

// The question to open in AI status. The chosen one; otherwise one with something waiting; otherwise the first
export function selectedTab(st, selection = ui) {
  if (!st?.specs?.length) return null;
  return st.specs.find(s => s.id === selection.tab)?.id
    || st.specs.find(s => s.waiting_for_person > 0)?.id || st.specs[0].id;
}

// The questions to load on the Answer screen: questions a person answers that have something waiting, and the one named in the URL
export function answerSpecs(st, selection = ui) {
  return personSpecs(st).filter(s => s.waiting_for_person > 0 || s.id === params.get('spec') && selection.pinned);
}

let loadVersion = 0;
let pendingLoad = null;
let queuedRefresh = false;
let applied = 0; // counts lists put on the page, so a list that arrived while an answer was being sent is noticed
// dropPendingLoads drops the responses of pending reloads (so that after answering, the card does not come back from the old list from before the answer)
export function loadMark() { return { version: loadVersion, applied }; }
// If another load (switching screens or the 15-second reload) started while the answer was being sent, drop that too and reload with the current state
// (the card does not come back from a list older than the answer, and the screen switched to still appears. Final audit 0.9.1 low-F1)
export function dropPendingLoads(mark = loadMark()) {
  const raced = loadVersion !== mark.version || applied !== mark.applied;
  loadVersion++;
  queuedRefresh = false;
  pendingLoad?.controller.abort();
  if (raced) load();
}
// A timer never starts a second copy of an in-flight load. At most one refresh
// follows it. Explicit loads (selection changes and completed writes) stay fresh.
export function refresh() {
  if (pendingLoad) { queuedRefresh = true; return pendingLoad.promise; }
  return load();
}
// Invalidate lists requested before the write completed, then show the saved result.
export function applyArticle(saved) {
  // The save's warnings (the article is stored, but its index or log could not be written) come beside the page: the notice shows them as written, and the list keeps the page alone
  const { warnings, ...article } = saved;
  if (warnings?.length) toast(t('articleWarning')(warnings.join(' ')), 15000);
  dropPendingLoads();
  if (data.state?.wiki) {
    const lessons = data.state.wiki.lessons || [];
    const out = article.status === 'deleted' || article.status === 'withdrawn';
    // A restored article is a live one again, and a withdrawn one leaves the list of those waiting for a person once it is restored or deleted
    data.state.wiki.lessons = lessons.flatMap(p => p.id !== article.id ? [p] : out ? [] : [article]).concat(!out && !lessons.some(p => p.id === article.id) ? [article] : []);
    data.state.wiki.withdrawn = (data.state.wiki.withdrawn || []).filter(p => p.id !== article.id);
    if (out) data.state.wiki.inbox = (data.state.wiki.inbox || []).filter(p => p.lesson_id !== article.id);
  }
  load();
}
// Loads status, the ways of asking of every question a person answers (one request per question, not per card: the wording box on the Answer screen and the marker
// on "Answer" need them on every screen, and the landing screen depends on them; audit 0.9.2 middle-1), and what the current screen needs. A slow old response is not applied to a newer selection.
export function load() {
  pendingLoad?.controller.abort();
  queuedRefresh = false;
  const version = ++loadVersion;
  const selection = { page: ui.page, tab: ui.tab, done: ui.done, pinned: ui.pinned };
  const job = { version, controller: new AbortController(), promise: null };
  pendingLoad = job;
  job.promise = loadSelection(selection, version, job.controller.signal).finally(() => {
    if (pendingLoad !== job) return;
    pendingLoad = null;
    if (queuedRefresh) {
      queuedRefresh = false;
      if (typeof document === 'undefined' || !document.hidden) load();
    }
  });
  return job.promise;
}

async function loadSelection(selection, version, signal) {
  try {
    const st = await api.status(signal);
    if (version !== loadVersion || signal.aborted) return;
    if (!Array.isArray(st.projects)) {
      const tunes = Promise.all(personSpecs(st).map(async sp => { sp.tune = await api.tune(sp.id, signal).catch(() => null); }));
      let page = selectedPage(st, selection);
      // nothing chosen and no card waiting: whether a wording box waits decides between Answer and Knowledge
      if (page === 'wiki' && !pages.includes(selection.page)) { await tunes; page = selectedPage(st, selection); }
      signal.throwIfAborted();
      if (page === 'wiki') {
        st.wiki = await api.wiki(signal);
      } else if (page === 'answer') {
        // the cards: only the questions with something waiting (and the one named in the URL)
        await Promise.all(answerSpecs(st, selection).map(async sp => { sp.queue = await api.queue(sp.id, signal); }));
      } else if (page === 'ai') {
        const tab = selectedTab(st, selection);
        const sp = st.specs.find(s => s.id === tab);
        // When looking at answered, the unanswered list is not loaded. A question only the AI answers is not in tunes, so its way of asking is loaded here
        const [rows, tune] = await Promise.all([
          selection.done ? api.answered(tab, signal) : api.queue(tab, signal),
          !selection.done && sp.person_answers === false ? api.tune(tab, signal).catch(() => null) : undefined,
        ]);
        if (selection.done) sp.answered = rows.items;
        else sp.queue = rows;
        if (tune !== undefined) sp.tune = tune;
      }
      await tunes;
    }
    if (version === loadVersion && !signal.aborted) { data.state = st; data.loadError = ''; applied++; }
  } catch (e) {
    if (version === loadVersion && !signal.aborted) data.loadError = e.status === 409 ? t(e.decisionList ? 'decisionsStale' : 'wikiStale') : e.message; // 409: still changing after reading again from the start
  }
}
// Whether there is something for a person to do about candidate ways of asking (0.9.2). Only when the agent confirmed the meaning is the same and adopted it automatically (keep it or revert),
// or when the agent could not decide. Not shown when it has not been checked yet, was said to differ, the person answered, or it was reverted
export function wordingNeedsPerson(latest) {
  if (!latest || latest.reverted) return false;
  const checks = latest.meaning_checks || [];
  if (checks.some(c => c.by !== 'agent')) return false;
  const agent = checks.filter(c => c.by === 'agent').pop();
  if (!agent) return false;
  if (latest.auto_adopted && latest.adopted) return true;
  return agent.verdict === 'unsure' && !!latest.adoptable && !latest.adopted && !!latest.winner_wording;
}
