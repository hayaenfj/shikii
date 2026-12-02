<script>
  // A short notice at the bottom of the page. To show one, call toast() in lib/toast.svelte.js
  import { toastState } from '../lib/toast.svelte.js';
</script>

<!-- The box you see is display:none when no notice is shown, and a screen reader does not read a change inside a hidden box. So the words go to a live region that is
     always on the page (empty again when the notice goes; each notice is a new element in it, so the same words said twice are read twice), and the visible copy is hidden from the reader -->
<div class="sr-only" role="status" aria-live="polite" aria-atomic="true">{#if toastState.shown}{#key toastState.n}<span>{toastState.msg}</span>{/key}{/if}</div>
<div id="toast" aria-hidden="true" class="fixed bottom-6 left-1/2 z-10 max-w-[90vw] -translate-x-1/2 rounded-xl bg-fg px-5 py-3 text-[13px] whitespace-pre-wrap text-bg shadow-[0_10px_40px_#0002] {toastState.shown ? 'show block' : 'hidden'}">{toastState.msg}</div>
