// Checks the pure language functions (npm run check; CI runs it too). Behavior the Go tests that look for text on the page do not catch:
// how the language is chosen (saved value → browser → en), the fallback for missing keys, and the fallback of the spec's display translations (lang → en → raw).
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolveLang, translate, localized, locales, fallback, personQuestion, personTitle } from '../src/lib/i18n.js';

test('resolveLang: saved → navigator → fallback, unknown languages fall to en', () => {
  assert.equal(resolveLang('ja', 'en-US'), 'ja');
  assert.equal(resolveLang(null, 'ja-JP'), 'ja');
  assert.equal(resolveLang(null, 'fr-FR'), fallback);
  assert.equal(resolveLang('xx', 'ja'), fallback);
  assert.equal(resolveLang(null, undefined), fallback);
});

test('resolveLang and translate: a name from Object.prototype is not a language', () => {
  // a saved value left over in localStorage ("constructor") was taken for a language, and new Date().toLocaleString('constructor') throws
  for (const name of ['constructor', '__proto__', 'toString', 'hasOwnProperty', 'valueOf']) {
    assert.equal(resolveLang(name, ''), fallback, name);
    assert.equal(resolveLang(name, 'ja-JP'), fallback, name);
    assert.equal(translate(name, 'gotIt'), locales.en.gotIt, name);
  }
});

test('translate: a key missing in one language comes from en, a key missing everywhere is returned as is', () => {
  assert.equal(translate('ja', 'gotIt'), locales.ja.gotIt);
  const probe = { ...locales.en, onlyEn: 'only in en' };
  const saved = locales.en; locales.en = probe;
  try { assert.equal(translate('ja', 'onlyEn'), 'only in en'); } finally { locales.en = saved; }
  assert.equal(translate('ja', 'nope'), 'nope');
  assert.equal(translate('xx', 'gotIt'), locales.en.gotIt);
});

test('localized: spec display text falls lang → en → raw', () => {
  assert.equal(localized('ja', { ja: 'はい', en: 'yes' }, 'raw'), 'はい');
  assert.equal(localized('ja', { en: 'yes' }, 'raw'), 'yes');
  assert.equal(localized('ja', {}, 'raw'), 'raw');
  assert.equal(localized('ja', undefined, 'raw'), 'raw');
});

test('every language formats dates with its own locale', () => {
  const d = new Date(Date.UTC(2026, 9, 18, 0, 0, 0));
  assert.notEqual(d.toLocaleString('ja'), d.toLocaleString('en'));
});

// 0.9.2 redesign (E1): what the page asks a person. The display question in the language, then the display title; the model's prompt (question:) only when the spec has no display at all
test('personQuestion: never the model prompt when the spec has a display', () => {
  const sp = { id: 'needs-plan', question: 'Does the AI agent need the user to resolve an outstanding choice?', titles: { ja: 'ja-title' }, questions: { ja: 'ja-question' } };
  assert.equal(personQuestion('ja', sp), 'ja-question');
  assert.equal(personQuestion('en', sp), 'ja-title');
  assert.equal(personQuestion('en', { ...sp, titles: { ...sp.titles, en: 'Should it have asked first?' } }), 'Should it have asked first?');
  assert.equal(personQuestion('en', { ...sp, questions: { ...sp.questions, en: 'Should the AI have asked you first?' } }), 'Should the AI have asked you first?');
  assert.equal(personQuestion('en', { id: 'custom', question: 'Is this spam?', titles: {}, questions: {} }), 'Is this spam?');
  assert.equal(personTitle('en', sp), 'ja-title');
  assert.equal(personTitle('ja', { id: 'x', titles: {} }), '');
});

// 0.9.2: the counts behind these texts take in truths an agent sent through MCP (source mcp) as well, so they must not call them the person's answers
test('counted truths are not called the person\'s answers', () => {
  for (const [code, words] of [['ja', /あなた/], ['en', /\byou(r)?\b/i]]) {
    const d = locales[code];
    for (const text of [d.plainLearning(3, 10), d.calibrationInsufficient(3, 10), d.plainAuto]) assert.doesNotMatch(text, words, code + ': ' + text);
  }
});

// 0.9.3: the same holds for every other text that counts or keeps all truths (the learning count, the wording match, the held/failed setting, redo's comparison).
// Audit 0.9.3 (test hole): an allowlist, not a list of texts to look at, so a new key cannot slip through. Every text of every dictionary is rendered
// (functions called with stand-in values) and only the keys below may speak of "your answer(s)" (in Japanese too): they are about the person's own answer
// (the answer queue, "Your answer:" on a card the person answered, changing that answer). "You need not answer" is not an answer and is not matched.
export const yourAnswerKeys = { ja: ['yourAnswer', 'answerHow'], en: ['yourAnswer', 'answerHow', 'changeAnswer'] };
const yourAnswerWords = { ja: /あなた(の答え|が答えた)/, en: /\byour answers?\b|\byou answered\b/i };

// a stand-in for any argument: a number, a string, or an object whose every field is again a stand-in (summaryRituals reads r.plan.done)
const standIn = new Proxy({}, { get: (_, k) => (k === Symbol.toPrimitive ? () => 1 : standIn) });
export function rendered(v) {
  if (typeof v === 'function') {
    for (const arg of [1, standIn]) {
      try { return String(v(...Array.from({ length: Math.max(v.length, 3) }, () => arg))); } catch { /* try the next stand-in */ }
    }
    throw new Error('a dictionary function could not be rendered with stand-in values: ' + v);
  }
  if (Array.isArray(v)) return v.map(rendered).join(' | ');
  if (v && typeof v === 'object') return Object.values(v).map(rendered).join(' | ');
  return String(v);
}

export function unlistedYourAnswers(code, dict) {
  return Object.entries(dict).filter(([k, v]) => !yourAnswerKeys[code].includes(k) && yourAnswerWords[code].test(rendered(v))).map(([k]) => k);
}

test('only the allowlisted texts say "your answers"', () => {
  for (const code of ['ja', 'en']) assert.deepEqual(unlistedYourAnswers(code, locales[code]), [], code);
  // a new key that calls the counted truths the person's answers fails (the allowlist's negative example)
  assert.deepEqual(unlistedYourAnswers('ja', { ...locales.ja, newCount: n => 'あなたの答え ' + n + ' 件' }), ['newCount']);
  assert.deepEqual(unlistedYourAnswers('en', { ...locales.en, newCount: n => n + ' of your answers' }), ['newCount']);
  // "you need not answer" is not an answer
  assert.deepEqual(unlistedYourAnswers('ja', { ...locales.ja, x: 'あなたが答える必要はありません' }), []);
  // the person's own answer keeps its name, and every allowlisted key exists and really says so
  assert.match(locales.ja.yourAnswer('はい', 'x'), /あなたの答え/);
  assert.match(locales.en.yourAnswer('yes', 'x'), /Your answer/);
  for (const code of ['ja', 'en']) for (const k of yourAnswerKeys[code]) assert.match(rendered(locales[code][k]), yourAnswerWords[code], code + '.' + k + ' is on the allowlist');
});

// 0.9.3+: when the answers cannot be told apart, the AI tries other ways of asking by itself. The page says so and that the person has nothing to do,
// instead of "could not set the point … Review the question or model" (which read as a failure the person must fix)
test('a quality refusal says the AI tries other wordings and the person has nothing to do', () => {
  const ja = locales.ja.calibrationQuality(64), en = locales.en.calibrationQuality(64);
  assert.match(ja, /64/); assert.match(en, /64/);
  assert.match(ja, /\u898b\u5206\u3051\u3089\u308c\u307e\u305b\u3093/); assert.match(ja, /\u3042\u306a\u305f\u304c\u3059\u308b\u3053\u3068\u306f\u3042\u308a\u307e\u305b\u3093/); assert.match(ja, /\u5225\u306e\u805e\u304d\u65b9/);
  assert.doesNotMatch(ja, /\u898b\u76f4\u3057\u304c\u8981\u308a\u307e\u3059|\u7f6e\u3051\u307e\u305b\u3093\u3067\u3057\u305f/);
  assert.match(en, /cannot tell the answers apart/); assert.match(en, /nothing for you to do/); assert.match(en, /other wordings/);
  assert.doesNotMatch(en, /Review the question/);
});

// 0.9.4 audit: only the hook's questions get other wordings tried. For other questions the note does not promise it, and every truth on one side
// is told as one kind of answer, not as "this wording cannot tell the answers apart"
test('the note promises other wordings only where they are tried, and tells one kind of answer apart', () => {
  const ja = locales.ja.calibrationQualityOwn(64), en = locales.en.calibrationQualityOwn(64);
  assert.match(ja, /64/); assert.match(en, /64/);
  assert.match(ja, /\u898b\u5206\u3051\u3089\u308c\u307e\u305b\u3093/); assert.doesNotMatch(ja, /\u8a66\u3057\u307e\u3059|\u3042\u306a\u305f\u304c\u3059\u308b\u3053\u3068\u306f\u3042\u308a\u307e\u305b\u3093/);
  assert.match(en, /cannot tell the answers apart/); assert.doesNotMatch(en, /will try|nothing for you to do/);
  const ja1 = locales.ja.calibrationOneAnswer(64), en1 = locales.en.calibrationOneAnswer(64);
  assert.match(ja1, /64/); assert.match(ja1, /\u7247\u65b9\u3060\u3051/); assert.doesNotMatch(ja1, /\u898b\u5206\u3051\u3089\u308c\u307e\u305b\u3093|\u5225\u306e\u805e\u304d\u65b9/);
  assert.match(en1, /64/); assert.match(en1, /only one kind of answer/); assert.doesNotMatch(en1, /tell the answers apart|other wordings/);
});

test('\u63a8\u8ad6\u306e\u898b\u76f4\u3057\u306e\u56de\u6570\u3092\u65e5\u82f1\u3067\u8868\u793a\u3057\u3001\u4ee5\u524d\u306e\u96c6\u8a08\u306b\u3082\u5bfe\u5fdc\u3059\u308b', () => {
  const zero = { asked: 0, done: 0, fixed: 0 };
  const previous = { plan: zero, reflect: zero, kinds: zero, language: zero };
  const reasoning = { asked: 11, done: 7, fixed: 3 };
  for (const code of ['ja', 'en']) {
    const format = locales[code].summaryRituals;
    const before = format(previous);
    const current = format({ ...previous, reasoning });
    assert.equal(format({ ...previous, reasoning: zero }), before, code);
    assert.notEqual(current, before, code);
    assert.match(current, /7 \/ 11/, code);
    for (const [key, value] of [['asked', 12], ['done', 8], ['fixed', 4]]) {
      assert.notEqual(format({ ...previous, reasoning: { ...reasoning, [key]: value } }), current, code + ':' + key);
    }
  }
});

test('\u63a8\u8ad6\u306e\u898b\u76f4\u3057\u306e\u984c\u3092\u65e5\u672c\u8a9e\u3067\u8868\u793a\u3057\u3001\u672a\u77e5\u306eguard\u306e\u984c\u306f\u4fdd\u6301\u3059\u308b', () => {
  const title = locales.ja.guardTitle('reasoning-before-end', 'English fallback title');
  assert.match(title, /\u898b\u76f4\u3057/);
  assert.doesNotMatch(title, /English fallback title/);
  assert.equal(locales.ja.guardTitle('custom-guard', '\u65e2\u5b58\u306e\u984c'), '\u65e2\u5b58\u306e\u984c');
});

test('the stop of past answers names each count by what it counts (unused and helpful are counted apart, not one inside the other)', () => {
  const ja = locales.ja.rejectedAnswersStopped(12, 3);
  assert.match(ja, /「使わなかった」が12回/);
  assert.match(ja, /「役立った」が3回/);
  assert.ok(!ja.includes('のうち'), ja);
});

test('the review details say the person checked the undecided ones, and which two AIs disagreed', () => {
  const ja = locales.ja.reviewQualityDetails({ scored: 16, uncertain: 4, uncertain_checked: 2 });
  assert.match(ja, /あなたが確かめたのは2件/);
  assert.match(ja, /答えるAIと作業したAIで答えが分かれた/);
});

test('the topic count reads for any number: the counter after it is one that fits 10 and more', () => {
  for (const g of [1, 10, 12]) {
    const ja = locales.ja.notebookTreeHow(5, 6, 7, g);
    assert.match(ja, new RegExp('\\D' + g + ' ?(個|件)の話題'), ja);
  }
});

// The Japanese screen text and the Japanese documents follow one rule: no half-width space between Japanese and ASCII letters or digits
// (an "AI" followed by a particle, a number followed by a counter), as the style guide of the documents says. The check reads the source of the dictionary and skips whole-line comments.
// The dictionary functions are rendered below with stand-in values, so a space that a function joins at run time (a word, ' ', then a number) is covered too.
// The page code must not join Japanese and a value with a space itself either: it asks the dictionary (a label and a percentage, a source id).
test('the Japanese dictionary has no half-width space between Japanese and ASCII letters or digits', () => {
  const src = readFileSync(new URL('../src/locales/ja.js', import.meta.url), 'utf8').split('\n').filter(l => !/^\s*\/\//.test(l)).join('\n');
  const found = src.match(/[\u3040-\u30ff\u4e00-\u9fff] +[A-Za-z0-9]|[A-Za-z0-9%] +[\u3040-\u30ff\u4e00-\u9fff]/g) || [];
  assert.deepEqual(found, []);
});

// The English texts that now come from a function keep their words and their spaces (the Japanese ones took the space out)
test('the English label with a percentage and the English source button keep the space', () => {
  assert.equal(locales.en.labelPct('Proceed', 70), 'Proceed 70%');
  assert.equal(locales.en.notebookSource('a1b2c3'), 'Read source a1b2c3');
  assert.equal(locales.ja.labelPct('\u305d\u306e\u307e\u307e\u9032\u3081\u3066\u3088\u3044', 70), '\u305d\u306e\u307e\u307e\u9032\u3081\u3066\u3088\u3044' + '70%');
});

// A save that went through while its index or log could not be written comes back with a warning in the agent's English (page.revision, "do not
// resend the save"). The Japanese page says in its own words what the person does (run shikii wiki lint) and keeps the original text after it.
test('the Japanese warning of a save says to run wiki lint in Japanese and keeps the original text', () => {
  const ja = locales.ja.articleWarning('The article was saved at page.revision');
  assert.match(ja, /shikii wiki lint/);
  assert.match(ja, /\u76ee\u6b21/); // the index
  assert.match(ja, /The article was saved at page\.revision/);
  assert.ok(!ja.includes('`'), 'the toast shows the text as typed, so no Markdown backticks: ' + ja);
});

// What a dictionary function joins at run time is not in the source text the test above reads: render every text (functions called with stand-in
// values) and look for the same space. A function that puts ' ' between a Japanese word and the value it is given fails here.
const jaSpaceNextToAscii = /[\u3040-\u30ff\u4e00-\u9fff] +[A-Za-z0-9]|[A-Za-z0-9%] +[\u3040-\u30ff\u4e00-\u9fff]/g;
export function renderedWithASpace(dict) {
  return Object.entries(dict).flatMap(([k, v]) => (rendered(v).match(jaSpaceNextToAscii) || []).map(m => k + ': ' + m));
}
test('the rendered Japanese texts have no half-width space between Japanese and ASCII letters or digits', () => {
  assert.deepEqual(renderedWithASpace(locales.ja), []);
  // a function that joins a Japanese word, a space and its value fails (the negative example)
  assert.deepEqual(renderedWithASpace({ ...locales.ja, x: n => '\u63a2\u3057\u305f ' + n + '\u4ef6' }), ['x: \u305f 1']);
  // the three count texts look their word up by key, so the stand-in values do not reach the word: they are read with real keys
  const counts = { knowledgeUsageCount: ['prepared', 'with_matches', 'with_citations'], correctionCount: ['delivered', 'followed', 'repeated', 'not_applicable', 'unknown', 'pending'], memoryEffectCount: ['delivered', 'helpful', 'unused', 'harmful', 'unknown', 'pending'] };
  for (const [fn, keys] of Object.entries(counts)) for (const key of keys) {
    const text = locales.ja[fn](key, 3);
    assert.match(text, /3\u4ef6$/, fn + ' ' + key + ': ' + text);
    assert.deepEqual(text.match(jaSpaceNextToAscii), null, fn + ' ' + key + ': ' + text);
  }
});
