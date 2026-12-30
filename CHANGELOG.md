# Changelog

**English** · [日本語](CHANGELOG_ja.md)

## 0.48.3 — Fixes for JSON text and hook settings

### Fixes

- Fixed a problem that could change text or drop a duplicate entry when shikii rewrote a settings file.
- The CLI and API now reject incomplete Unicode escapes such as a lone surrogate instead of saving a replacement character.
- Fixed an issue that stopped `shikii update` when a hook settings file was empty.
- `shikii doctor` now warns about `null` or extra data after a settings object and recommends a manual edit when duplicate keys prevent automatic repair.
- Fixed a problem where a large number in a settings file could stop an update or hide hooks left in a file with comments during uninstall.

## 0.48.2 — Fixes for lost text, stuck work and checks that let changes through

This version fixes mistakes across the commands, the hooks and the pages. In a few cases, text you or your agent wrote could be lost, so updating is recommended.

### Fixes

**Your files and records**

- `shikii tune` no longer replaces a draft in `wiki/patterns/drafts` that you are editing. When it cannot read the draft, it leaves the file as it is and names it.
- In a folder where shikii is not initialized, such as a separate Git worktree, `shikii handoff`, `wiki`, `work`, `reflect`, `review` and `nap` no longer create a new `.shikii/`. They stop and say where to run the command. Before, a report saved there disappeared when the worktree was removed.
- `shikii forget` now keeps the copy of a conversation that another session still refers to.
- `shikii import` now refuses a CSV file that is not UTF-8 and says how to save it again. Before, it imported Japanese text from a Shift_JIS file as unreadable characters.
- `shikii tune` now adds the line of a new run to the "Runs" section of a decision's page, even when you added a section after it.

**The agent's work**

- When the agent settles an article that waits for a place, the work now closes. Before, shikii could keep asking the agent to continue, in later requests of the same session too. Work that is already stuck this way closes the next time the agent records its result, or shikii names the article that is left.
- The next step shikii gives the agent is now one that shikii accepts.
- When three or more conversations wait for a review, `shikii reflect` now shows what to score in all of them.
- `shikii handoff read` now opens every text file that `shikii handoff write` saved, and accepts the full path that shikii shows. The list no longer fails when a file is deleted while it is read.

**Checks and decisions**

- The checks that stop a change, such as the one for forbidden words, now work when the project has a file or folder that Git cannot add. Before, they let the change through.
- `shikii check` and `shikii drift` now use the same answers as `shikii calibrate`. Before, `shikii check` could fail a threshold that `shikii calibrate` had just written.
- `shikii tune` can now adopt a better wording when the decision's file of labeled examples is missing, adopts without the file when you ran it with `--labeled none` (use no file of examples), and no longer counts one example twice because of an unused column.
- `shikii calibrate` keeps the threshold it found when the following step, which adds context, fails.
- "Ask the AI again" on an old answer no longer brings the old answer back over a newer one.
- The model that proposes wordings for `shikii tune` now receives the newest lessons of a long page, and its proposals are read when it adds a remark after them. Pages saved with Windows line endings are read too.

**Setup and pages**

- `shikii up` now stops when `llama-server` or `shikii-readout` ends, and leaves neither of them running. The same holds when you stop it while the model is still downloading.
- shikii does not rewrite a Claude Code `settings.json` that has comments. `shikii uninstall` and `shikii hook install` now read the hooks in it, and ask you to act only when something is left to add or remove.
- `shikii doctor` and `shikii update` now read a `settings.json` that has comments, too.
- `shikii doctor` now says when the program that Antigravity's settings point to is gone.
- The GitHub Action's `version` now accepts a full commit hash.
- On the page, an answer such as "not B" now shows the name of the choice, and the card that compares two wordings now shows the descriptions of the choices when only they differ.

## 0.48.1 — `shikii up`, `shikii doctor` and `shikii hook install` follow the project's choice of model

Some commands looked at the wrong project, or gave advice that did not work, when they spoke about the local model. Apart from updating, there is nothing for you to do.

### Fixes

- `shikii up`, run without `--store` in a project that chose the local model, no longer says that the hooks do not ask the model once it is ready. It now follows the project of the current folder, as its decision to start the model already did.
- With a TypeSafe API key and the local model not chosen, `shikii doctor` no longer reports `llama-server` and `shikii-readout` as missing. `shikii up` does not start the local model then, so neither is needed.
- `shikii up --store .shikii`, typed in a folder below a project, now reads the project of the current folder, as the other commands do.
- `shikii hook install` now decides whether to start the local model for the project of the current folder, which is the project the `shikii up` it starts follows. Before, in a project that chose Jev, it could start a `shikii up` that stopped at once.
- While Jev is used, `shikii doctor`, `shikii up` and `shikii hook install` now name the key that is set (`TYPESAFE_API_KEY` or `DECISIONS_API_KEY`).
- In a project that chose Jev, `shikii doctor`, `shikii up` and `shikii hook install` now tell you to run `shikii init --model local` to use the local model, because `SHIKII_MODEL=local` does not change that project's choice.

## 0.48.0 — shikii works without a decision model

Until now shikii asked a decision model about the agent's work on every request, and without an API key it started a local model of about 7.6 GB. A decision model is now optional. There is something to do only if you used the local model without an API key (see "Before you update").

### Changes

- Without a TypeSafe API key and without choosing the local model, shikii asks no decision model and downloads nothing. The wiki, the lessons handed to the agent, the work records and the guards work as before.
- With a TypeSafe API key, nothing changes: the built-in questions go to Jev.
- The local model (Ternary-Bonsai-27B) stays available. shikii asks it where you chose it: set `SHIKII_MODEL=local`, or choose the local model for a project on its page (Settings) or with `shikii init --model local`.
- `shikii reflect place`, which finds the page a new lesson belongs to, returns the pages closest by search when no decision model is set. These pages are not judged, and the reply says so.
- A decision asked through the MCP tool `shikii_decide` or the project's page answers that no decision model is set. It no longer asks a local model that happens to be running.
- `shikii hook install`, `shikii doctor`, `shikii status` and the page say when no decision model is set. A local model that is not running, or is not installed, is no longer reported as missing in that case.

### Before you update

- If you used the local model without an API key, set `SHIKII_MODEL=local` in the environment of your shell and your agent, or choose the local model for the project. Without this, shikii stops asking the local model after the update, even when it is running.

### Limits

- Without a decision model, shikii records no answers to the built-in questions, so no new truths are collected for them.
- The commands you run yourself (`shikii decide`, `shikii calibrate`, `shikii tune`) work as before, with `--local` or an API key. So does a `shikii serve` you start yourself with `--local`, as the Docker setup does: it asks that model as before.

## 0.47.3 — A question whose answer is always the same is asked less often

After each request that changed files, shikii asks the decision model whether the changes were within what was asked. When the answer to this question is always the same, shikii now asks it less often. Apart from updating, there is nothing for you to do.

### Changes

- The question "were the changes within what was asked" is now asked on 1 request in 20 once it has 300 truths that all have the same answer. With one answer only, shikii cannot find the point from which the AI may decide alone, so asking every time only added a call to the decision model.
- As soon as one truth with the other answer arrives, the question is asked on every request again, from the end of the next request. It is also asked every time again when the decision model is replaced by another one. If the same condition is met later, shikii asks less often again.
- When shikii starts asking less often, it tells you once at the end of the work. `shikii status` and the page show the reason too.

### Limits

- On a request where the question is not asked, the agent does not score it, and no truth is recorded for it.
- 1 request in 20 was chosen so that a change of decision model is noticed within a few days while 95% of the questions are saved. The details are in the 0.47.3 section of `docs/memory-and-learning.md`.
- Only this question is asked less often. The other questions are asked as before.

## 0.47.2 — The check before a command is faster

The check that shikii runs right before a command is faster. Which lessons the agent is handed, and what they say, does not change. Apart from updating, there is nothing for you to do.

### Fixes

- To choose which lesson to hand over, shikii counts how often each lesson helped or went unused. It used to read every saved assessment for this count each time; it now reads only the assessments that are new or changed. In the project where shikii is developed, with 4,927 assessments, the count became about seven times faster (from 125–160 ms to about 20 ms), with the same result.
- For this, shikii keeps an index file named `.pair-index` beside the assessments, under `.shikii/records/memory-reviews/`. You can delete the file at any time: shikii writes it again.
- If you build shikii from source: `scripts/go-test.sh` no longer fails when the shell still has the `GOROOT` of a Go toolchain that was removed.

## 0.47.1 — Lessons that subagents ignore stop coming back, and a shorter task preparation

A lesson shown right before a command no longer keeps coming back to subagents that never use it, and the task preparation is shorter when no conversation is waiting. Apart from starting a new session after the update, there is nothing for you to do.

### Fixes

- The agent in your conversation and the subagents are now counted separately: a lesson shown right before a command is no longer shown to either of them once they have received it for the same command 20 times without ever using it. Before, they were counted together, so a few uses in your conversation kept a lesson that subagents ignored coming back at every command.
- When no conversation is waiting to be reviewed, a task preparation (`work prepare`) now leaves out the examples of your corrections to the AI's scoring and the delivery statistics, and says that it left them out. `shikii reflect query` still returns them.

## 0.47.0 — shikii now works with Antigravity (agy)

shikii now works with agy, the command line of Antigravity, as it does with Claude Code, Codex and OpenCode. To start, run `shikii update` (or `shikii hook install --yes` after installing this version) and start a new agy session.

### Changes

- When `~/.gemini/config/` exists, `shikii hook install --yes` adds shikii's hooks under the key `"shikii"` of `~/.gemini/config/hooks.json` and registers shikii's MCP server in `~/.gemini/config/mcp_config.json`. Your other keys and servers stay, and so does `"enabled": false` on the key `"shikii"`. A registration that runs shikii by name or a removed shikii binary is pointed at the current one.
- In agy, lessons reach the model before each request, the guards stop commands that break a rule, the end of each request is recorded, and subagents get the rules, as in the other agents.
- `shikii update` rewrites the agy hooks too, and `shikii uninstall` removes only shikii's key and MCP entry from agy's settings.

### Fixes

- Built with Go 1.27.5, which includes the fixes for vulnerabilities in the standard library (GO-2026-7038, GO-2026-7049, GO-2026-7051 and GO-2026-7052).
- When an agent's settings file is JSON but not an object (for example `[1,2]`), `shikii uninstall` no longer reports that it could not remove shikii from it: such a file holds no shikii hooks.

### Limits

- agy's command line has no place for a message that only you see, so shikii's short notices to you do not appear there. What shikii tells the model still arrives.
- agy cannot add text to the model before a tool runs, so a lesson about a command or a file reaches the model with that tool's result, at the next model call.

## 0.46.9 — The refusal of a too small `max_bytes` now says which size fits

When the task and the articles to read do not fit in the `max_bytes` of a task preparation, the refusal now names the size that fits, and through MCP a preparation that is only a little short now goes through. Apart from starting a new session after the update, there is nothing for you to do.

### Fixes

- When an agent prepares a task (`work prepare`) with a `max_bytes` too small for the task and the articles to read, the refusal now ends with the smallest size that fits, for example `so max_bytes 17333 or more fits`. Before, it only said to ask again with a larger value, so the agent had to guess the size.
- Through MCP, a task preparation whose `max_bytes` was a little short could be refused even though leaving out the last fields of the reply would have made it fit. It now goes through, and the reply names the fields it left out, as before.

## 0.46.8 — Japanese rewritten in natural sentences, and clearer numbers on whether your corrections were followed

The Japanese on the answer page, in the notices and in the documents was rewritten, and the numbers on whether the work followed your corrections now show what they count. Apart from starting a new session after the update, there is nothing for you to do.

### Changes

- The Japanese on the answer page, in the notices shikii prints and in the Japanese documents (the README, the guide, the comparison with a memory and the others) was rewritten in short, natural sentences. A half-width space is no longer put between Japanese and letters or digits. The English is unchanged apart from the fixes below.
- The Japanese notes of the earlier versions (`CHANGELOG_ja.md`) were rewritten the same way. One sentence of 0.30.2 that the English notes did not support was removed.
- The corrections line of `shikii status` now says which deliveries it counted and splits `unknown` by what the agent reported, for example `unknown 99 (agent reports: helpful 99, unused 0)`. `/v1/status` shows the same split in `summary.memory.corrections` and the number of deliveries counted in `summary.memory.window`. `unknown` counts the lessons for which the agent did not say whether the work went the way your correction says. Before, it looked like "could not tell".
- A subagent can now say, in the last line of its report, whether its work went the way a correction says: `shikii: <key> helpful followed - what it did`, where the second word is `followed`, `repeated` or `not_applicable`. Before, the line had no place for it, so a correction delivered to a subagent always stayed `unknown`.
- The agent you talk to is now also asked to say whether the work followed a lesson that quotes your correction. A lesson without a correction is handed over with the same words as before.
- For the checks of paired files, forbidden words and the commit message, `shikii guard list` now shows in how many requests the check had something to look at: `[turns: checked N, nothing to check N, not known N; stopped N]`. With it, "stopped 0 times" can be told apart as "the work was right" or "there was nothing to check". `/v1/status` has the same counts in `summary.guards.items[].turns` and the day the check was enabled in `since`. The check for forbidden words reads only the lines added to changed files, not the agent's reply. Records written before this version count as "not known".

### Fixes

- Saving a spec (the file that describes a question) that takes its calibration in through a YAML merge key (`<<: *b`) kept only the model just calibrated; the calibration of the other models stopped taking effect. It is now kept.
- A spec whose `required` input has no place in `state.template`, for example a misspelled `{{ mesage }}`, is now refused with `state.template: does not mention required input "message"`. Before, the model was sent the text `{{ mesage }}` as it stood, without the input. A spec with this mistake that was accepted before is refused from this version on.
- For a question decided by levels, an answer whose probabilities add up to a little over 1 (up to 1.02) no longer gives a recorded probability above 1, and the expected level shown as the score no longer passes the highest level. The values are divided by their sum.
- `shikii hook install` no longer stops when `~/.claude/settings.json` has comments, has a key given twice, or cannot be written. It leaves the file as written, prints the hooks to add by hand, and goes on to Codex and OpenCode. Before, it stopped with a failure and set up neither. A file that is not valid JSON still stops it.
- `shikii doctor` now warns when `~/.codex/hooks.json` has an entry in a shape it cannot read. Before, it showed only "ok" and left out the warning that Codex has no trust record for shikii's hooks.
- When you edit, delete or restore an article on the knowledge page, or run `shikii wiki withdraw`, and the article is saved but its index or log cannot be written, you now get a warning to run `shikii wiki lint`; the reply of `/v1/wiki/article` carries it in `warnings`. Before, they said nothing.
- Pressing "different" again for a new wording of a question that you had already judged different no longer adds the same refusal to the record a second time.
- The line on the answer page that says past answers are no longer shown in a project now gives the two counts that shikii keeps, the "unused" and the "helpful" ratings, as separate numbers. The Japanese said "N of M".
- Three places in the documents were corrected: the Japanese guide named 0.23.0 where the English says 0.24.0 or later, the Japanese comparison with a memory (`docs/memory-and-learning.ja.md`) lacked the explanation of `blocked` in its 0.35.0 section, and a speed comparison now says which side is which (fork 66 tok/s, upstream about 130 tok/s).

## 0.46.7 — A clearer refusal for a key given twice in an MCP call

This makes one refusal clearer, and writes down what 0.46.6 changed without saying so in its notes. Apart from starting a new session after the update, there is nothing for you to do.

### Your files and records

- The refusal of an MCP tool call that gave `name` or `arguments` twice in `params` (also when the two differ only in case, such as `name` and `NAME`) is now worded the same way whichever check finds it: `twice in params`. Before, it came in two wordings, and one of them called `params` "the top level".
- 0.46.6 also refused these MCP tool calls, which its notes did not list: `jsonrpc` or any other key given twice, two outer keys that differ only in case (`Params` and `params`), and `name` next to `NAME` inside `params`. Before, only the later value ran and the earlier one was dropped without a word.
- 0.46.6 also stopped `shikii check` from using a whole CPU and never answering on a file of correct answers that is not valid JSON. Its notes named only `shikii calibrate`.

## 0.46.6 — Fixes to the check for a key given twice and to `--help`

These fix mistakes in the changes 0.46.5 made, and a few bugs that older versions already had, found by an audit after 0.46.5 came out. Apart from starting a new session after the update, there is nothing for you to do. A few inputs are now refused where they used to be accepted; the items below say which.

### Your files and records

- The check for a key given twice, added in 0.46.5, used memory in proportion to the square of the nesting depth. One MCP call under 1 MiB that nested objects about ten thousand levels deep could make `shikii mcp` use several gigabytes (5.8 GB in a test; 0.46.4 used 32 MB). It now uses memory in proportion to the size of the input.
- The same check let the empty key `""` given twice through. It now refuses it like any other key.
- The file of correct answers that `shikii tune`, `shikii bias` and `shikii wiki verify` read is now refused when it has the same key twice, as 0.46.5 already did for `shikii calibrate` and `shikii check`. Before, the later value was used and the earlier one was dropped without a word.
- A file of correct answers that is not valid JSON (a comma missing, say) made `shikii calibrate` use a whole CPU and never answer. It now names the syntax error and stops, as `tune` and `bias` do.
- An MCP tool call that gave a key twice (`params`, `name`, `arguments`, `id` or `method`) ran only the later one, and the earlier one was dropped without a word. It is now refused with a tool error.

### Commands

- 0.46.5 also made `shikii hash` and `shikii hook variants` print their usage on `--help` and finish with success, but its notes did not list them.
- `--help` and `-h` now work wherever they stand among the arguments of `hash`, `guard`, `hook variants`, `hook install`, `hook uninstall`, `init`, `page` and `update`. Before, `shikii hash intent.yaml --help` printed the usage as an error and finished with a failure code.
- `shikii review query --help`, `shikii review submit --help` and `shikii review help` print the usage and finish with success. Before, they failed.
- `shikii hook stop --help` and the other event hooks (`user-prompt-submit`, `subagent-start`, `subagent-stop`, `agent-task`, `tool-lesson` and `session-start`) print the usage, also for the word `help`. Before, they ignored `--help` and waited for the hook's JSON on standard input, which looked like a hang when typed by hand. The hooks the agent runs are unchanged.
- The usage of the commands that read flags, such as `decide`, `calibrate` and `tune`, is still printed on standard error, and the command finishes with success.

## 0.46.5 — Bug fixes for the wiki, the hooks, the answer page and the guard

These fixes include bugs that older versions already had. Apart from starting a new session after the update, there is nothing for you to do. A few inputs are now refused where they used to be accepted or ignored; the items below say which.

### Your files and records

- `shikii forget` could stop half-way and leave behind labels that shikii had added by itself, and running it again did not remove them. It now removes them when you run it again.
- `shikii forget` deleted source records that an adopted procedure still points to. It now keeps them.
- A record file that ended in a half-written line could swallow the next record added after it. This affected the log of the guards, the backup `forget` keeps, the list of conversations that the memory nap (`shikii nap`) counts as read, and the log of saved wiki articles. The next record is now written on a line of its own.
- Reading a record file stopped at a line longer than 8 MiB and ignored everything after it. Such a line is now skipped like any other broken line. As before, `shikii gc` deletes nothing from a question whose records or labels hold such a line, because the line may hold a decision or a label.
- When shikii read only the end of a large record file, the one record that began exactly at that point was skipped. It is now read.
- `shikii hook install`, `hook uninstall` and `update` read your `settings.json` or `hooks.json` too loosely and could silently drop what you had written. They now stop, say how to fix the file, and leave it unchanged.
- `shikii update` could stop at its last step on a settings file that `hook install` reads without trouble. It now reads it the same way.

### Saving and searching the wiki

- An article that had been saved was reported as failed when updating the table of contents or a log afterwards failed. It now reports success; a save by the agent also carries a warning to run `shikii wiki lint`.
- A new `related` link to an article that was deleted or withdrawn is now refused, unless the article already had that link.
- A patch that only changed spaces at the start or end of a field was reported as saved, although nothing changed. It is now refused with the reason.
- Search treated full-width letters and digits and half-width katakana as different words from their usual forms. It now treats them as the same word.
- Searching for a single kanji or katakana found nothing, even when an article had that character as its title. It now finds it.
- "The same lesson is not handed over again within an hour" stopped working after many deliveries in one hour. It now keeps working.
- A claim page of the wiki whose header writes a key such as `status` through a YAML alias or tag could not be read after its state changed. It is now read correctly.
- Saving a spec could break a spec file that uses YAML aliases, for example when an alias pointed into the part being replaced. It now writes the value the alias points to. A spec whose aliases expand too far is refused before anything is written.
- When shikii hands wiki pages to the AI that proposes wordings, it now includes only pages whose state is confirmed. Before, it looked for the word `confirmed` in the file.

### Questions and decisions

- `shikii bias` sent sentences recorded as tainted (not to be sent out) to the host's model. `shikii tune --tainted` sent example sentences to a remote proposer. Both now send such sentences only to a model on this computer.
- The proposer URL given with `--proposer` could show its user name or token in an error message. It is now hidden.
- A `score` question that uses `thresholds.level`, whose reply gives probabilities that add up to clearly more than 1 is now refused as an unusable reply.
- A name in `{{name}}` that is not made of ASCII letters, digits and `_`, a Japanese name for example, was not counted as an input of the question. It now is. A question with such an input gets a different hash of its inputs, so earlier records for it are treated as records of another input.
- A candidate wording whose question or explanation is only spaces was accepted. shikii now refuses it.
- Redoing the same decision twice left two identical entries in the queue. It now leaves one.

### The agent's hooks and records

- Saving the agent's record of its work or its plan failed at once, asking to retry, while a hook was writing the session. They now wait for a short time, as the hooks do.
- The `record` step of `shikii work` accepted `max_bytes`, which only applies to `prepare`, and ignored it. It now refuses it and says so.
- The check before publishing did not notice a `git push` wrapped in another program, such as `timeout`, `nice` or `sudo -E`. It now checks it. A `git push` inside `bash -c '...'` is still not read.
- JSON that has the same key twice, or the same key written with different capital letters where the field ignores them, was accepted and one value was silently dropped. It is now refused, and the message names the key. This applies to the JSON a command reads on standard input, to the inputs from MCP and HTTP, and to the file of correct answers that `shikii calibrate` and `shikii check` read.
- An HTTP request whose JSON object is followed by extra data is now refused.

### Commands and the answer page

- `shikii --help`, `-h` and `help`, and `--help` of `guard`, `page`, `init`, `update`, `review`, `hook install`, `hook uninstall` and the commands that take options, such as `gc`, `status` and `tune`, now print the usage and finish with success. Before, they finished with a failure code.
- `shikii page` finished with success when it could not start the page. It now reports the error and finishes with a failure code.
- Another site could embed the local page and its API in a frame and make you click in it. They are no longer shown inside a frame.
- On the answer page, an answer you had just sent could come back as unanswered when the automatic refresh, which runs every 15 seconds, finished while you were sending it. It now stays answered.
- Where you check whether a new wording of a question means the same, pressing a button twice sent the same decision twice. It now sends it once.

## 0.46.4 — A round of bug fixes in the commands, the agent's records and the answer page

These fixes come from reading the whole project for bugs. Apart from starting a new session after the update, there is nothing for you to do. A few commands and files are now refused where they used to be accepted or ignored; the items below say which.

### Commands

- `shikii tune` could pick a new wording without any evidence when more than about a thousand examples gave different results with the current and the new wording. It now compares them correctly.
- `shikii tune` no longer throws away every saved answer of a `score` question as "not among the options". Before, it stopped with "0 truths".
- The table of `shikii tune` now says "(as is)" for the current wording. Before, that cell was empty.
- `shikii calibrate` shows the ranges and counts of its reliability table correctly when `--bins` is not 10. Before, it printed ranges such as `[0.1,0.1)` and showed a weighted count such as 0.25 as 0. A value exactly on the edge of a range is now counted in the right range.
- `shikii calibrate` says "not measured" when it has too few answers to run its cross-validation. Before, it printed stand-in numbers as if they had been measured.
- `shikii calibrate` and `shikii check` now refuse a value in the file of correct answers that is not one of the question's options (a misspelling, for example), and name the row. Before, `calibrate` counted it as a wrong answer and `check` used it as a label that matches nothing.
- A value with spaces around it in the file of correct answers, such as ` question `, is now read as that option by `shikii calibrate`, `shikii check` and `shikii tune`. Before, `calibrate` counted it as a wrong answer.
- `shikii bias` no longer ends with "ok" when it could not ask a single row.
- `shikii drift` now refuses a window below 1 and a tolerance that is negative or not a number, and `shikii bias` a number of rows or of permutations below 1, before they start. Before, they crashed, or reported success or a false warning.
- The table of wrong answers that `shikii tune` hands to the AI that proposes wordings now shows weighted counts such as 0.5. Before, it showed them as 0.
- `shikii status` without a spec path now reads the newest adopted version of a question. Before, it read the original file.
- `shikii status`, `shikii check` and the answer page no longer stop on a calibration or a label that has no hash of its question, for example one written by hand. `shikii check` no longer prints "ok" for a question it has just reported as failing.
- A calibration with a temperature or a bias that is not a number or is infinite (`.nan`, `.inf`) was accepted by `shikii check`, and a decision then returned, as "calibrated", an answer that is not a number or the same probability for every input (0.5, or 0 or 1 with an infinite bias). `shikii check` and `shikii drift` now refuse it, and a decision does not use it.
- `shikii doctor` now says "calibrated" for a question that has a calibration for its current wording.
- `shikii import` now reads a CSV whose header has a byte order mark and quotes, as Excel writes it; before, it refused it. A weight that is not a number is still refused, now naming the row and the rule instead of "json: unsupported value: NaN".
- `shikii new` crashed on an empty input name. It now refuses it with "--input needs a name". It also no longer breaks the template when a name starts with a character that takes several bytes, such as a Japanese letter.
- `doctor`, `up`, `serve` and `mcp` now refuse extra words instead of ignoring them. Before, `shikii up ./model.gguf` (a forgotten `--gguf`) downloaded the default 7.6 GB model.
- After `--`, every remaining word is now a plain argument, even one that starts with `--`, so `shikii gc -- spec.yaml --apply` no longer applies `--apply`. `shikii up --port` now accepts only ports from 1 to 65529, because the model server runs on the port 6 higher.
- `--store ""`, for example from an empty variable, was read as the current folder, and `shikii gc --apply` then deleted the old records there. It is now refused.
- A project in a folder whose name contains `[`, `]`, `*`, `?` or `\` is now listed correctly. Before, `shikii status` said "no records" and `shikii gc --apply` did nothing for it.
- `shikii wiki verify` now finds the specs when you run it from a subfolder, and checks the remaining pages even when one of them fails.
- Changing the state of a claim page now keeps the other values in its header as written, such as `1.10`, `007`, dates and quoted text. Before, they were rewritten (`1.1`, `7`, a date with a time).
- A time such as `1970-01-01T05:00:00+09:00`, which is before 1970 once converted to UTC, was accepted by `shikii wiki capture`; `shikii reflect query` and `shikii wiki query` without a word then stopped for the whole project. The year is now checked after the conversion to UTC, and such a time is refused.
- A spec file with a second YAML document after a `---` line is now refused. Before, shikii read only the first document and deleted the rest when it saved the file.
- The check of a spec now accepts placeholders with extra spaces, such as `{{  name }}`. It now refuses a `choice` option id that starts with `!`: `!x` is how the answer "not x" is written, so such an option could never be recorded as an answer. If a spec has one, rename the option.
- `shikii hook install` and `shikii update` crashed when `settings.json` contains only `null`. They now refuse it as "not an object" and leave the file as it is.

### The agent's hooks and records

- The hooks no longer wait for the agent's whole time limit when a program that git started keeps running. Before, the context the hook hands over and shikii's record of that request could be lost.
- The guard no longer reads a changed file through a symbolic link to a file outside the repository, and a link to a named pipe no longer keeps the check that runs when the agent finishes an answer from ending.
- Reading the earlier ratings of lessons no longer hangs on a named pipe, and ratings made at the same time for the same input are now counted the same way on every run. Before, the totals could change from run to run.
- What the agent sends is now refused if it is not valid UTF-8, naming the position of the first bad byte. This also applies to what goes to `shikii_decide`, `shikii_label`, `shikii_tune` and the answer page. Before, the bytes were silently replaced by `�` and saved as an observation.
- A result that is inside its length limit is no longer refused for being too large when it contains many `<`, `>` or `&`.
- A note's reason of 972 to 1000 bytes (or a shorter reason followed by spaces) was refused with a length the agent had not sent, and the refused note left the agent with a note it still owed. A work record adds 29 bytes of its own to the reason, so it now takes at most 971 bytes, says so before it saves anything, and no longer leaves a note owed.
- Sending the report that an assignment is finished again with the same content now returns the saved reply. Before, it was refused after the first reply had said it was complete.
- The reply to a record now cuts a very long reference instead of repeating it twice.
- When a wiki page was edited outside shikii, a record that cites evidence now says so and points to `shikii wiki lint`. Before, it only said that the evidence was unavailable.
- `forget` through MCP sometimes refused with "changed", although nothing had changed, when it was given the ids of two or more subagents. It no longer does.

### The answer page

- Keys no longer record answers by mistake. Before, a shortcut with Ctrl, Cmd or Alt (such as Cmd+2 to switch tabs), Shift+Enter, a key held down, and a number beyond the last answer were taken as answers or as "skip". They are now ignored.
- The notice after an answer shows the name on the button instead of an internal id.
- The knowledge list is no longer empty when the scene chosen last time no longer exists.
- In the form for writing a new wording, an answer's description written with the full-width colon (U+FF1A) is now kept.
- Notices are now read aloud by screen readers.
- A language setting left in the browser that is not a language, such as `constructor`, no longer breaks the pages that show a date.

## 0.46.3 — Filing one article no longer makes the review of its neighbours be sent twice

These changes come from an agent's run of the memory nap (`shikii nap`) on 0.46.2. They concern the review of the wiki's articles, which the agent does without you. Apart from the usual restart after an update, there is nothing for you to do.

### Fixes

- When the agent changes only the scene, kind or links of an article during a review, the reviews of the articles linked with it are no longer refused in most cases. Before, the agent had to read each of those articles again and send its review a second time. One case is still refused once: the agent adds a link to an article and then changes the article it linked. A change to what an article says (its title, lesson, conditions or text) still asks for the linked articles to be read again.
- The agent's instructions now say that changing the text of an article sends the articles linked with it back to review, how to look for an article to link when the review asks for one, how many reviews one record takes, and how to tell that no article is left.
- The agent's instructions now explain every reason a review can carry. Four of them were not described.

## 0.46.2 — The memory nap finishes the whole review, and refusals say what is missing

These changes come from an agent's run of the memory nap (`shikii nap`) on 0.46.1. They concern two things the agent does without you: reviewing the wiki's articles, and, at the end of each request, sending shikii a record of what it did, with its own score of whether the request was done and whether the lessons it was given helped. Apart from the usual restart after an update, there is nothing for you to do.

### Changes

- The memory nap now also covers the ordinary review of the wiki's articles: an article that was never reviewed, that changed or received new evidence since its review, or whose review is 30 days old or more. `shikii nap` shows how many of them wait, and the agent works through them ten at a time until none is left. Before, the nap reported nothing left while these articles still waited.
- The review of two articles at a time between requests continues as before.
- When the agent edits an article it is reviewing, the reply to the edit now carries what the agent needs to record the review. Before, the first record of every edited article was refused, and the agent had to send it a second time.
- Once every article of the wiki has been reviewed once, each group of articles shikii hands the agent now comes with the number still waiting and the next step, or says that none is waiting.

### Fixes

- When the record at the end of a request is incomplete, the error now names what is still missing: which conversation needs a score, and which delivered lessons still need an assessment. It used to say only that items remained.
- A refused score now says why: the conversation's id is missing, the conversation is not one that waits for a score, or the target does not belong to that conversation. It names up to two ids that would be accepted. All three used to get the same message.
- Each item the agent is asked to score now carries the id of its conversation, so the agent can copy the two ids a score needs from the item.
- When `shikii wiki patch` is refused because of its sources, the refusal now says what to write there, including for a change to an article's links only.
- When a review is refused because its reason is too long, the refusal now gives the length of the reason sent and the limit. It used to read as if a field were missing.
- When the agent tries to read two or more articles in one `shikii wiki query` and is refused, the refusal now shows the form that works: one article for each query.
- `shikii nap` now shows how many articles the agent has declared it could not check against their original material. The agent declares this only when none of that material can be read; when part of it can be read, it finishes the review and notes what it could not check.

### Before you update

- Once you have updated, close the agent sessions that are open and start them again. Until you do, they keep running the earlier version of shikii.
- After the update, `shikii nap` may show articles waiting for review that it did not count before. They are the ordinary review that now belongs to the nap.

## 0.46.1 — Reviewing the wiki's articles takes fewer steps

These changes come from an agent's first full run of the memory nap (`shikii nap`) on 0.46.0. They concern the reviews the agent does of the wiki's articles. Apart from the usual restart after an update, there is nothing for you to do.

Three words used below: an article's "scene" is the short line saying which situation it is about, its "kind" is what sort of article it is (a rule, a how-to, a fact and so on), and a "topic" is a scene that two or more articles share.

### Changes

- Changing only the scene, the kind or the links of an article no longer sends the reviewed articles that link to it back to review. In 0.46.0 every such change did, so aligning scenes and adding links made the list of articles to review grow. A change to what the article says still sends them back.
- The review now points out two more kinds of article, once each: an article whose text names another article (`lesson:<id>`) without linking to it, and an article whose kind makes up no more than half of its own topic, while another topic with a similar name holds most of the wiki's articles of that kind.
- When shikii asks the agent to move an article to an existing topic, it lists the topics whose names share words with the article's scene first.
- For a link to an article that is gone, shikii now says what became of that article (withdrawn, deleted or replaced), its title, and the article that replaced it.
- `shikii nap` now shows how many articles wait for review because of their scene, kind or links, and tells the agent to continue until that number is zero. Before, the agent could not tell how many were left once the first full review of the wiki was finished.
- When `shikii wiki classify` changes an article's scene or kind, it now records the value before and after in the article's history. Filling in a scene or kind that was empty records nothing new.
- A search by words (`shikii wiki query <words>`) returns the first 20 matching articles, the total, and how to get the rest. It used to list far more in one reply.

### Fixes

- Fixed a review being reported as finished while articles still had to be read again. When several reviewed articles changed during a review, shikii returned only two of them; it now lists them (up to 10 in one reply, with the number left) and keeps the review open until they are recorded.
- Two refusals now show the next call to send: the one shown when a single piece of work has read too many articles, and the one for a call that carries only one of the request's two ids.
- The help of `shikii wiki patch` now says that it can replace an article's links.

### Before you update

- Once you have updated, close the agent sessions that are open and start them again. Until you do, they keep running the earlier version of shikii.

## 0.46.0 — The wiki gets an index by topic, articles that define a word, and links the agent can follow

### Changes

- The wiki now has an index by topic. Every article has a "scene", a short line saying which situation it is about, and a scene that two or more articles share is a topic. `index.md` in the wiki's folder lists the articles under their topics. At the start of a session, shikii tells the agent the topics, how many articles each has, and where that file is, so the agent can see what the project already knows before it searches.
- The start of a session now carries a shorter excerpt of the newest work record, because the topics come before it. The rules shikii always delivers are not shortened.
- An article can now define one word of the project. Give the article the kind `fact` (the kind for a premise or a current fact), make its title that word alone, and write the definition in the article's lesson (its one- or two-sentence summary). The word must be written in kanji or katakana, or in letters and digits; a title containing hiragana or a space is not treated as a word. When the word appears in a request, the article becomes a candidate to give the agent, however long the request is. Until now, an article that matched a request by one word was a candidate only when the request was short.
- When shikii prepares a request, each article it gives the agent now names the articles that article links to, by title and id (up to 4). Links between articles were already saved, but the agent was rarely shown them.
- Existing wikis are brought into this shape a few articles at a time. When the agent reviews articles, in its usual review and in the memory nap (`shikii nap`), shikii now points out three kinds of article, with what is needed to fix each: an article whose scene no other article has, an article with no kind or no scene, and an article that links to an article that was withdrawn.
- An article that was already reviewed comes back once for this review. There is nothing for you to do.

### Before you update

- Once you have updated, close the agent sessions that are open and start them again. Until you do, they keep running the earlier version of shikii.
- The index is rewritten in the new form the first time an article is saved after the update, when `shikii wiki lint` runs, or at shikii's own daily check of the wiki. Until then, the start of a session does not mention the topics.

## 0.45.1 — The page opens quickly in projects with many work records, and `shikii wiki lint` reports garbled text

### Changes

- `shikii wiki lint` now reports garbled text in wiki articles. Text gets garbled when, for example, the output of a command that printed a binary file is saved as it is, or text is read in the wrong character encoding. The output lists each place under `garbled`: the article's id, which field of the article it is in (the title, the body and so on), the kind, and the text around it. It reports two kinds of character that ordinary text never holds: the replacement character (U+FFFD, left where an encoding could not hold a character) and control characters (found in binary output, and in Japanese text read as Latin-1). Garbled text with neither of them (most text read as Shift_JIS, for example) is not reported. It only reports; it does not refuse a save or change an article, because an article may quote garbled text on purpose.

### Fixes

- Fixed the page taking a long time to open in a project with many work records (the files under `.shikii/handoff/`). The page used to load the list of every file each time it opened; in a project with about 920,000 files, opening the Knowledge view took about 45 seconds. The page now loads only the top level when it opens, and loads what a folder holds when you open that folder. In the same project, loading that list now takes under a second.
- In the Work records tab, a folder inside a folder is now shown as a folder you can open, instead of every file below being listed at once. Each folder shows the newest 500 entries inside it and says how many older ones are not shown. The count next to a folder appears after you open it. An open folder shows what it held when you opened it; close it and open it again to read it again.

### Before you update

- Once you have updated, close the agent sessions that are open and start them again. Until you do, they keep running the earlier version of shikii.
- A page that is already running also keeps the earlier version until it is restarted. Run `shikii page` in the project's folder: it prints the URL of the running page and its process id (pid). Stop that process with `kill <pid>`, then run `shikii page` again to start the page with the new version, and open the URL it prints in your browser.

## 0.45.0 — shikii sends the agent less text, and its notices reach Codex whole

### Changes

- Replies and notices from shikii no longer repeat themselves. Search candidates share one example of how to read an article instead of carrying one each, searches and lists name each source by its id, and the reply to a saved work result no longer repeats the fixed sentences shikii itself put in. Nothing is lost: the omitted text is still elsewhere in the reply or one call away.
- At the end of a conversation, the agent saves what it learned from it to the wiki (the review). The instructions for sending that are shorter: the reply keeps the shape of what to send and the conditions that matter most, and the details are in the skill's `references/review.md`. That file comes with the update, so there is nothing for you to do.
- An agent recording the result of its work has to rewrite and resend less often. The notice shikii gives before a request now shows how to assess the lessons (the points of wiki articles) it delivered. And a quality grade sent without evidence no longer makes shikii refuse the whole record: it leaves that grade out, saves the rest, and returns a warning.
- `shikii doctor` now says whether Codex trusts shikii's hooks (what runs shikii as the agent works). Codex does not run a hook it does not trust, and does not say so.

### Fixes

- In a project with a very large number of work records (the files under `.shikii/handoff/`), the notice at the start of a session never arrived, and so the memory nap (`shikii nap`: at most once a day, the agent reviews its memory) never started. Looking through those files took longer than the 15 seconds shikii's hooks are given (this was seen in Codex, in a project with about a million files). shikii now looks at far fewer of them and stops looking after a few seconds.
- In Codex, when the notice given before a request held a lot of Japanese, it was cut off in the middle and the agent received incomplete data. Codex measures a notice in bytes, and Japanese takes three bytes a character. shikii now keeps what it gives Codex within that limit.
- Codex did not run the memory nap when told it was due. The notice asked for another agent working in the background, and Codex does not start another agent unless you ask. shikii now asks Codex to run `shikii nap` itself at the end of the request.
- In every agent, when the notice before a request did not fit its limit, for example with a long request, nothing prepared reached the agent. shikii now leaves out the last, least needed parts, says how to read them, and the rest arrives.

### Before you update

- Once you have updated, close the agent sessions that are open and start them again. Until you do, they keep running the earlier version of shikii.
- If you use Codex, run `shikii doctor` once you have updated. If it warns that Codex does not trust shikii's hooks, open `/hooks` in Codex and trust them.

## 0.44.2 — When an agent's addition to a wiki article is refused, it can tell right away what to send instead

### Fixes

- The refusal for a save that would wipe out an article's text is shorter, and it shows an example `shikii wiki patch` for that article, with the article's id and current revision filled in. When a save that names an existing article by its id is missing the lesson or the sources, the refusal now also tells the agent to add with `shikii wiki patch` first.
- When a `shikii wiki patch` is written wrongly, the refusal now says what is wrong. If the field to change is missing or wrong, it lists the valid field names; if the text to replace is not found, or is found more than once, it says how many times it appears. The refusals of `shikii wiki reconcile`, which fits a change written for an earlier revision of an article to the current one, do the same. The `shikii wiki` help now includes an example patch.

## 0.44.1 — Saves that each drop a little no longer wear a wiki article away

### Fixes

- An agent could shorten an article step by step: each save kept more than half of the text before it, so none was refused, and the article shrank. A save is now also compared with the text from before the agent started dropping lines, and is refused when half or more of that would be gone.
- shikii now tells the agent to use `shikii wiki patch` first when adding to an article. It adds the new sentences at the end and leaves the rest alone; sending the whole text again could silently drop a part the agent failed to copy.
- shikii suggests which article a new lesson should be added to, and learns from where the agent actually added it. Additions made with `shikii wiki patch` were left out of that learning; they are now included.

### Before you update

- An article an agent has cut lines from now carries a record of the earlier version it is compared with. shikii 0.44.0 or older cannot read such an article and refuses every save to the wiki until that shikii is updated, so update every machine that uses the same wiki to 0.44.1. The article itself is not damaged.

## 0.44.0 — An agent can no longer wipe out a wiki article by sending only its new sentences

### Changes

- When an agent added sentences to an existing wiki article by sending only those sentences, they replaced the article's whole text and the original text disappeared. A save that would drop half or more of an article's text is now refused; the agent is told to use `shikii wiki patch` to change part of the article, or to send the whole text again with its additions.
- Edits you make yourself on the Knowledge page are not refused.

## 0.43.2 — Requests in a project used for a while wait less for shikii

### Changes

- Before and after each request you send, the agent runs shikii (its hook) and waits for it. In a project with many past requests, that wait had grown with every request; it now grows about half as fast.

### Fixes

- Fixed `shikii init` and `shikii hook install` deleting the shikii skill for a moment and writing it again when nothing in it had changed, so an agent starting at that moment could find no skill. An unchanged skill is now left as it is whatever file permission mask (umask) your machine uses, and `shikii init` prints `skill: up to date` for it instead of `skill: updated`.

## 0.43.1 — When you carry on a conversation in OpenCode, the memory nap request reaches your current request

### Fixes

- When you reopened an earlier conversation in OpenCode and carried on, the agent could pass over the request for a memory nap (`shikii nap`, where the agent reads the work results that have piled up and reviews what it remembers). The request was on the first request of the conversation, so the agent took it as old text. It now comes with the request you send after reopening, and the agent starts the review right away.
- When you moved a conversation to another folder in OpenCode, the text shikii gives at the start of a session (the project's rules, and the memory nap request) could stay on the first request of the conversation, where the agent passed over it as old text. It now comes with the first request you send in the new folder.

## 0.43.0 — The memory nap counts the missed corrections it caught

### Changes

- The memory nap (`shikii nap`) now counts how many of your corrections that the wiki had missed a review caught. Of what you said that was not yet in any wiki article at the time of the review, it counts what later became an article, and shows the number in the output of `shikii nap` and in `shikii status`. It gives a sense of how much the reviews help.
- When the agent is told it is time for a memory nap and does not run `shikii nap`, it is told again at the start of the next session. The notice now asks plainly for the nap to start in the background right away.

### Fixes

- Fixed conversations shown by `shikii nap` dropping out of the next review when the agent finished without reading them. The next review starts after the conversations the agent says it has read, and the ones it did not read come again.
- Fixed a review skipping conversations, or showing the same ones again and again, when the record of conversations that shikii keeps held two identical lines (after restoring it from a backup, for example).

## 0.42.0 — At most once a day, the agent goes through its memory

### Changes

- Added the memory nap, `shikii nap`: a way for the agent to go through its memory (the wiki's articles). When 24 hours have passed since shikii last asked for a review and at least 5 requests have ended, shikii asks the agent at the start of a session to review its memory. When the agent can use a helper agent that runs in the background (a subagent), it reviews at the same time as your current request. Otherwise it reviews after your request is done.
- In a review, the agent does three things. When a file an article is based on has changed, it rereads the article and checks that it is still correct. It checks that new and rewritten articles agree with the conversations and documents they came from. It finds the corrections and rules in what you recently told the agent that the wiki does not hold yet, and adds them.
- In the list of what you said that the agent is given, anything that already became an article carries that article's id, so the same correction is not written twice.
- The agent edits the articles; shikii itself never does. If the review of the articles stops partway, the next nap starts from the articles not checked yet.

## 0.41.0 — Remove what finished agent sessions left in a project

### Changes

- Added `shikii forget <session id>`, which removes the records (the lessons it was given and how they were assessed, its work records and so on) that a finished agent session, such as a trial run or a session started by mistake, left in a project's `.shikii/`.
  - Without `--apply` it only lists what would be removed, what stays and why.
  - With `--apply` it removes them and keeps what it removed under `.shikii/records/forgotten/`, in the same layout as before. There is no command to put them back. Files it moved whole can be moved back. For files it removed only some lines or elements from (the `.jsonl` files, and the JSON files `told.json`, `.captured.json`, `.searches.json` and `.deliveries.json`), the copy holds only those lines or elements, so add them back to the end of the current file, or into the current JSON file; replacing the current file with the copy would lose other sessions' lines and elements. What sits under `home/` in the copy goes back to `~/.shikii/` in the same way, not to the project.
  - Records that a wiki article cites as a source, and decisions that a person answered, are never removed.
  - A session is refused while it is at work, however long it has been quiet (a long test, a long think, you being away). The hook now notes the agent's process in the session's record. Once that process has ended, the session can be removed. While the agent is still open, shikii refuses the session in four cases and says which: the agent has not finished answering the last message you sent it (a request, or a slash command, which is not a request but which the agent works on; a message you stopped partway counts as unanswered until you close the agent); the agent went on working after it had answered, for example because another check asked it to continue, which shikii notices when the session next edits a file, runs a command or starts or ends a subagent, or when a notice that background work finished arrives; a subagent the session started is still open (a subagent in the background thinks inside the agent, so there is no program to name; the refusal names the subagent); or something the session started is still running, such as a test running in the background (the refusal names the program). A session whose agent has finished answering and has no subagent open and nothing running can be removed even while its agent stays open. If the end of a subagent never reached shikii, its session stays refused until the agent is closed. A subagent the agent continued after it ended (Claude Code's `SendMessage`) may reach shikii with no start, so a subagent is also counted as open from its first event that shikii sees (a tool call of that subagent, say) until its end; while it only thinks before that event it is not seen, and a late event of a subagent that already ended opens it again, which keeps the session refused until the agent is closed. A session you left with `/clear` may still count as unanswered, because `/clear` also reaches the hook and no answer follows it; it can be removed once its agent is closed. The current session is always refused.
  - "Something the session started" is a program the agent started after the session began. A program the agent had already started when the session began (such as the tool servers it starts together with itself) and the shikii command that does the removal are not counted; a tool server the agent starts later, while the session runs (a language server, or `caffeinate`, which keeps the machine awake), is counted until it ends. A program that was detached from the agent is no longer seen as the agent's. When shikii cannot read the state of the last message or the list of running programs, or the state was written by an earlier version and does not say whether the agent is answering, or shikii removed the state 7 days after the session's last event, it cannot tell, so it refuses and says why.
  - The hook notes the first program above it that is named `claude`, `codex` or `opencode`, whatever stands between them (a shell, a wrapper script, python3). When there is none it notes nothing, because a short-lived go-between noted in its place would end with the hook and make a running session look finished. Claude Code started by the path of one of its version files (`.../claude/versions/<version number>`, a process that is named by the version instead of `claude`) is recognized by that path; a program at any other path with such a name is not.
  - When no process is noted (records from before this version, or from another machine, or no known agent above the hook), or when this machine's process table cannot be read or does not show the program that asks (as in a `/proc` that is empty or of another pid namespace), shikii cannot tell whether the session is running, so it refuses until the newest record is 24 hours old and says why. A subagent's id is judged by the session it ran under.
  - The session id is the one in the agent's own records (Claude Code's conversation file name, Codex's thread id, OpenCode's id starting with `ses_`).
  - In OpenCode, the plugin now tells shikii when a subagent ends, also one that failed or had nothing to report, and when a subagent's report wakes the session for a new turn. It also names the message each request began with, so that the end of an earlier request that arrives late is not taken for the end of the next one, also when the hook of the next request was stopped for its time. For a subagent it tells the start and the end of every turn of a subagent's session, not only the first, so a subagent the parent continues counts as open during its new turn.
- An agent can now ask shikii to remove a session's records over MCP. shikii then asks you directly whether to remove them, and removes them only when you agree. The agent cannot answer for you through the request it sends. When the agent's app does not say that it can show you such a question, the agent is told to have you run `shikii forget` instead. If the removal stops part-way after you agreed, the reply says that some records are already removed, and sending the same request again (shikii asks you again) removes the rest; a session judged idle is judged the same way on that second request. shikii also looks at the session again before each step of the removal, and stops there if the session began something meanwhile (you sent it a request, say); what was already removed is kept, and the rest is removed when the session is idle again. If it stops before anything was removed, the reply says that nothing was changed.
- Added `shikii wiki withdraw`, for a tool that saved articles from its own work, such as chiten. When the person removes that work, the tool can withdraw the articles it made, so they are no longer given to later requests. A withdrawn article is not deleted: it stays with its text, history and sources, and the Knowledge page lists it under "Withdrawn articles", where the person chooses to restore it (it is given to requests again) or to delete it (after a check that shows its title, why it was withdrawn, the work that withdrew it and how many sources it has, and says that a deleted article cannot be restored). The person restores or deletes on the page; the command line and MCP have no operation for either. The tool withdraws an article only when every source the article cites is among the sources the tool names and the article holds no person's correction. `shikii status` and the page's status say how many withdrawn articles are waiting. It runs from the command line only. A shikii older than 0.41.0 cannot save any article into a wiki that holds a withdrawn article, and its lint rewrites index.md without that article. After you update, reopen the running page (`shikii serve`), the running MCP server and your agent sessions too: they keep running the old shikii until you do, and an old page does not list the withdrawn articles.

## 0.40.2 — In OpenCode too, a search that finds nothing is remembered with the session that ran it

### Fixes

- When an agent in OpenCode runs `shikii wiki query` and the wiki has nothing for it, shikii now remembers which OpenCode session searched. At the end of a task, shikii shows the agent the words it searched for in that task that found nothing, so the agent can add what the wiki lacks. Until now such a search from OpenCode belonged to no session, so its words could be shown at the end of a task in another session. Claude Code and Codex have worked this way since 0.40.1. A search run inside an OpenCode subagent still belongs to no session.

## 0.40.1 — Faster wiki searches, and old memory moves into the wiki up to 10 articles at a time

### Changes

- When shikii asks an agent to move its own memory files into the wiki, the agent now checks up to 10 articles in one request instead of up to 2, so the move takes fewer requests.

### Fixes

- Wiki searches are faster, most of all when a search finds nothing and when you list the wiki without a search term.
- When `shikii wiki query` finds nothing, shikii now records which session searched, in Claude Code and Codex. Until now the search was linked to no session, so its words could be shown to another session's work as words that found nothing. Searches through MCP and the HTTP API are still not linked to a session.

## 0.40.0 — Each project chooses whether Jev or the local model answers, and tools can ask whether a passage supports a claim

### Changes

- Each project can now choose which AI answers its decisions: TypeSafe's Jev, the local model, or the setting given in environment variables (the default). Choose it on the new Settings page in the page's menu, or with `shikii init --model hosted` or `--model local`. The choice is kept in the project's `.shikii/project.json` and comes before `SHIKII_MODEL` and `TYPESAFE_API_KEY`: a project that chose the local model does not send its decisions to Jev even when the key is set. The hooks, `shikii decide`, the page and `shikii up` follow the choice of the project they work for.
- Added the ready-made question quote-supports ("does this passage support this claim?"), which a tool such as chiten asks with `shikii decide quote-supports` to learn whether the lines around a quote support the claim a report makes. `shikii init` and the hooks put its spec in the project. Which model answers follows the project's choice. Until people's answers draw a line, a passage that supports its claim is answered as unsure, not as "no".
- When `shikii decide` is run without `--local` and the spec has no other place to send the question, it uses the local model that the hooks start.

### Fixes

- Fixed `shikii up` failing to start llama-server 1.0, which no longer accepts `--hff`. shikii now passes the model file with `--hf-file`.
- When git does not answer, a hook now waits at most 3 seconds in all for git. Until now, each place in a hook waited up to its own limit in turn, so the hook before a request could take 9 seconds. The questions a hook asks git now share one limit of 3 seconds.

## 0.39.0 — When a wiki search finds nothing, shikii now shows which word to try next

### Changes

- When several words are searched together and nothing is found, the search result now shows any of the words that would find an article if it were searched alone. Until now the search could end with nothing even when one of the words was in an article.
- When the same words are searched again and still find nothing, shikii points to an earlier work record. It now points only to a record that says something about the words that were searched. Until now it could point to an unrelated record.
- When a search that an agent makes as part of preparing a task finds nothing, the words are now reported only to the session that searched. Until now they could also be reported to another session running at the same time. For a search made directly with the command or MCP, the reporting is unchanged.
- When there is too much to give an agent that is starting a task, shikii now shortens the list of areas not yet examined (what earlier tasks left unexamined) before it cuts the text of wiki articles. An area left off the list is kept and is given to a later task.

### Fixes

- Fixed the wiki search missing an article when a word was written with a different form of a character that looks the same, for example "é" as one character or as "e" followed by a separate accent mark. The same applies to Japanese kana with a voicing mark.
- Fixed words that found nothing being saved as different words when they differed only in upper and lower case, or only in the form of a character.
- Fixed older areas no longer being given to later tasks once many areas not yet examined had piled up.
- Fixed the same area not yet examined being registered twice when a work record was sent again.

## 0.38.0 — What a task left undone, and topics the wiki search could not find, are handed on to the next task

### Changes

- What an agent writes in its work record as left undone is now given to the agent that starts the next task. Until now it was only written in the record and never reached the agent of the next session.
- An agent can now write in its work record which areas it examined and which it has not yet examined. An area not yet examined is given to the agent that starts a later task, and leaves the list once a later task examines it or decides not to.
- When a wiki search finds nothing, shikii now saves the words that were searched. Until an article is added and the words find it, the agent is told the saved words when it records its work and when it tidies the wiki.
- When the same words are searched again and still find nothing, shikii now points to the work record of the earlier task in which the same words found nothing, if there is one. If the earlier task found the answer somewhere other than the wiki, the agent can follow the record to the answer.

### Fixes

- Fixed the MCP search returning no result when it was given only the id of a saved record. It now returns the record, as the command `shikii wiki query <id>` does. When it is given the id of an article, it says to pass it as `lesson:<id>`.

## 0.37.4 — The hooks start git less often in a worktree or a submodule too

### Changes

- In a git worktree, a submodule, or a repository whose git folder was placed elsewhere with `--separate-git-dir`, the hooks now remember git's answers and reuse them, as they already did in an ordinary repository. In 0.37.3 they still asked git every time there.
- In these places, a request now runs git 3 times instead of 4, each tool call 0 times instead of once, and finishing a reply 3 times instead of 4. These are the same numbers as in an ordinary repository.

### Fixes

- Fixed a case where the hooks kept using an old folder as the repository's folder for a while. It happened when a repository's working folder was set through a symbolic link and the link was later pointed at another folder. The hooks now notice the change and use the new folder.

## 0.37.3 — The hooks start git much less often

### Changes

- The hooks now run git far less often in the background. They used to ask git the same questions again every time the agent did something; now they remember the answers and reuse them.
- This saves the most time on macOS, where starting git is slow. In a typical project that uses git, a request now runs git 3 times instead of 11, each tool call 0 times instead of 2, and the agent finishing its reply 3 times instead of 9.
- In a folder that is not a git repository, the hooks no longer run git at all.
- Inside a git worktree, a submodule or a repository whose git folder was placed elsewhere with `--separate-git-dir`, the remembered answers are not used, so the drop is smaller: a request runs git 4 times, each tool call once, and finishing a reply 4 times.
- A request that is still open when you update to this version gets no record of whether it changed files.

## 0.37.2 — A subagent gets the rules for every request when it starts

### Changes

- When a subagent starts, shikii gives it only the rules that apply to every request and how to report what it did. It no longer picks lessons from the text of the subagent's task. In this project's records, the lessons picked that way were rarely useful to the subagent, while the rules for every request often were. A subagent can still look up what its task needs in the wiki. This is the same in Claude Code, Codex and OpenCode 2.x.
- Claude Code now has 6 shikii hooks. The hook that kept the task given to a subagent is removed, and `shikii hook install` and `shikii update` take it out of the settings, also when it points to an older path.

### Fixes

- A lesson naming a command or a file now reaches a subagent of Claude Code right before the subagent runs that command or changes that file, also when the parent already got the same lesson during the request. Before, it did not reach the subagent, which does not see what the parent was given. A subagent of Codex, which starts from a copy of the parent's conversation, may now get such a lesson again at that call, and assesses it itself. A lesson a subagent got no longer keeps the parent's next request from getting it.

## 0.37.1 — Libraries and the GitHub Action are updated

### Changes

- The web screen is rebuilt with newer versions of Svelte (5.57.3), Vite (8.3.8) and Tailwind CSS (4.3.5). It is not meant to look or work differently.
- The Go library `golang.org/x/text` is updated to v0.44.0.
- The GitHub Action (`action.yml`) now sets up Go with `actions/setup-go` v7. It was v5.
- The audit guide in the shikii skill now also asks the auditor to look for duplicated code, tests, rules and documents, and to go through the classes of problem behind a change, not only its diff.
- The Dockerfile now builds with Node.js 26 and its final image is built on distroless Debian 13. It was Node.js 24 and Debian 12. The Docker page now says Node.js 26.

### Fixes

- A known issue in a library used only to build the screen (picomatch, advisory GHSA-fc5q-39xc-vjpf) is fixed in the build tools, and `npm audit` now reports nothing. The released program does not contain that library.

## 0.37.0 — A worktree kept under a project uses that project's wiki, guards and records

### Highlights

- shikii now takes the nearest folder at or above the current folder that was initialized on this machine as the project. An agent working in a worktree kept under the project (Claude Code's `.claude/worktrees/`, chiten's `.chiten/wt/` and the like) gets the project's lessons, is stopped by the project's guards, and its records go to the project's `.shikii/`. Before, shikii looked only at the top of the git working tree, so it was not running in such a worktree. git is not needed to find the project: a subfolder of a project that does not use git is found the same way.
- `shikii guard try` checks the working tree it runs in. In a worktree kept apart from the project's own tree, it checks what the worktree changed since it left the project's branch, with its commits and the files not tracked yet, and its first line says so. In the project's own tree it compares with HEAD as before.

### Fixes

- An assessment whose decision or evidence is too long is refused with the name of the field, its length and the limit, and the refusal asks for the same assessment again, shortened. Before, the refusal did not say that the length was the reason.
- A decision and an evidence can each be 1500 characters long. Before, the limit was 1500 bytes, so Japanese text could be about a third as long as English text.
- `shikii handoff write` and `shikii handoff append` name the written file by its whole path when they run outside the project's folder, such as in a worktree under it. Before, they showed a path that is not there from that folder.
- A `.shikii/project.json` that names its folder by a relative path no longer counts as an initialization. `shikii --init` writes the absolute path.
- The MCP server finds the project of the folder a tool call names as the CLI and the hooks do. For a folder below, it no longer uses a `.shikii/` above that was not initialized on this machine, nor the `.shikii/` in your home folder. Before, such a tool call wrote into that `.shikii/`.
- After you move a project's folder and leave a link at the old path, a folder below the project is found again after one request, as without the link. Before, the project kept the old path and was not found.
- A store placed later at a project's path is not used for a folder below it when this machine's record of that project has no store folder (an older form). Before, anyone who knew the store's id could place a store there.
- shikii reads a store's id (`.shikii/records/store-id`) only from a regular file. Before, on Linux, a named pipe placed there made shikii wait without end.

### Limits

- A folder under a project now belongs to that project. This includes another repository you keep under the project; before, shikii was not running in such a repository. To make such a repository a project of its own, run `shikii --init` in it: init prepares the top of the git working tree it runs in (outside git, the folder itself), and from then on that nearer folder is the project.
- Walking up finds only a project initialized on this machine. A `.shikii/` in a folder above that was copied in, or that someone else placed there, is passed over. The `.shikii/` at the top of the git working tree you are in (outside git, in the current folder) is used as before. After you move a project's folder, send an agent one request in that folder (or run `shikii --init` there); until then a worktree under it is not reached.
- A worktree created outside the project folder is not reached. Name the original project there, as before.
- A worktree under the project gets no `.shikii/` of its own. If you commit `.shikii/project.json` to git, each worktree gets a copy of it; shikii treats that copy as a store brought in from elsewhere and does not run in that worktree, as before. Keep `project.json` out of git.
- In a project that does not use git, the guards that look at changed files or commits stop nothing, in a subfolder as in the project's folder. This is unchanged.
- After updating, reopen agent sessions and restart the page and MCP. A process still running 0.36.1 or earlier cannot read an assessment longer than 1500 bytes, and replaces it when it assesses the same lesson again.

## 0.36.1 — Lessons are assessed in the request they were delivered in

### Fixes

- An agent can now assess a delivered lesson in the same request it received it, when it records its work. Before, shikii asked only at the session's next request, so a lesson delivered in the last request of a session was never assessed. This works in Claude Code, Codex and OpenCode 2.x.
- When the agent records its work without assessing a lesson delivered in that request, the reply names the lesson and asks for the assessment before the agent answers you.
- An assessment that says the work followed a lesson, without knowing whether the lesson was the reason, is saved without separate evidence. Before, it was refused unless evidence was added.
- An assessment that is refused now says what is missing and what to keep, so the agent sends the same assessment again instead of a shorter one.
- In Codex, a lesson is delivered before a file change when the file header of the patch is indented, which Codex accepts.
- The README and "how shikii relates to memory" now say that the agent reads a lesson delivered right before a command or a file change together with the result of that call.

### Limits

- An assessment made in the same request is made before you have reacted to the work. shikii marks these assessments so that they can be counted apart.
- A lesson the agent does not assess in its request is asked about at the session's next request, as before. If that session never sends another request, the lesson stays unassessed.

## 0.36.0 — Lessons right before a command or a file edit in Codex; subagents assess the lessons they received

### Highlights

- In Codex, a lesson that names a command or a file is now delivered when the command is about to run or the file is about to be changed, as in Claude Code. The agent reads it together with the result of that call. A guard you enabled that forbids a command now refuses it in Codex before it runs, and your guards on files and commit messages are also checked in Codex before a `git push` or a `gh release` that changes something.
- A lesson delivered to a subagent is now assessed by that subagent. It ends its final report with one line for each lesson, and shikii saves those lines. Before, the parent was asked, and it could not see how the subagent had used the lesson. This works in Claude Code, Codex and OpenCode 2.x.
- In OpenCode 2.x, a subagent now gets lessons chosen by its task and is told where to write its report.

### Fixes

- The assessment of a delivered lesson is asked only of the session that received it. Before, a session that had not seen the work was also asked, and could only answer "unknown".
- When the work followed a lesson but it is not clear that the lesson was the reason, the assessment can say so. shikii then counts that delivery as one where the lesson applied, and `shikii status` shows how many there are.
- Lessons that go unused in the same situation are counted across the revisions of an article, so an article that is edited often still comes back for review. An assessment a review has already covered is not asked about again after the article is edited.
- `shikii status` shows how many lessons delivered to subagents were not assessed by them, apart from the other unassessed lessons.

### Limits

- Codex users: `~/.codex/hooks.json` changes with this version. Open `/hooks` in Codex once and trust the hooks again. shikii's hook now runs before every shell command and file change in Codex.
- A Codex subagent gets the rules for every request, how to report, and lessons right before its commands and file changes. It gets no lesson chosen by its task, because Codex does not let a hook read the task.
- A lesson delivered to a session that never sends another request stays unassessed, and `shikii status` keeps counting it. Before, the next session was asked about it and could only answer "unknown".

## 0.35.0 — Memory review sets pages aside and optimizes them again; the question before starting has three answers

### Fixes

- The memory upgrade can set aside a page whose original evidence cannot be read or does not support it. Its review record declares it `blocked` with the reason; the batch skips that page, and it comes back for review when its text changes.
- Asking for a memory optimization reviews every page again, including pages that were declared blocked. A normal memory upgrade still skips them.
- When an upgrade has stopped with only blocked pages, a topic summary no longer tells the agent to review them again.
- When the person asks for a memory upgrade, the skill runs it to the end in the same turn, without scheduled wake-ups or splitting it across turns.
- A go-ahead message, such as a request to start, counts as a reply to the previous request when the organizing marks it as continuing that request (`continues_previous`); then the question about a decision is not asked, whatever its wording. Until the organizing comes, the fixed list of replies (ackReplies) joins a short go-ahead to the previous request provisionally; the organizing then decides.
- The question before starting now asks whether the person wanted to be asked before the work began, with three answers: it should have asked, it was fine to go ahead, and the question does not apply. A new project gets the new wording. A project whose copy in `.shikii/decisions/` still has the built-in wording of 0.9.2 through 0.34.0 (or the 0.34.1 development build), with no edit and no comment of the person's, gets the new wording on the next update. An edited copy or one with a comment keeps its old wording; a copy that cannot be read or written is kept and tried again at the next seeding. Stored answers are not converted, and the calibration starts again.
- A choice answer is compared with the organizing answer by its top option, so a "not applicable" top never counts as agreeing with "no". The review advice is given only for a yes answer. A choice in which no option reaches the threshold (unsure) is not sent to the person for a grade: only a concrete open decision is asked.
- A copy of the question that cannot be read or written no longer stops shikii's hooks. The copy is kept as it is and rewritten at a later start, when it can be.
- Asking for a memory optimization starts with `memory-optimize` in the skill, and a prepare with its receipt reopens the review in the same way. A blocked upgrade gives the reason for each blocked page in its reply, and the notice the person sees is in Japanese and names no field of the reply.
- A memory maintenance entry in a work record names its `ref` and `reason`; the reason was already required when a review is saved.

## 0.34.0 — shikii's hooks for OpenCode 2.x

### Highlights

- OpenCode 2.x gets shikii's hooks, as Claude Code and Codex do. `shikii hook install --yes` (and the first `shikii --init` on a machine) installs a small plugin in `~/.config/opencode/plugins/shikii/`; reopen OpenCode after installing it.
- Before a request, shikii's lessons reach the model, and when a required record is missing at the end of the work, OpenCode is asked to continue. With several projects open in OpenCode, each conversation's hooks run in its own project.
- `shikii doctor` checks the shikii binary the plugin runs, and `shikii uninstall` removes only shikii's plugin. A folder, file or link of your own with the same name is never overwritten.

### Fixes

- The prepared work the request hook delivers now fits within what Claude Code shows whole of a hook's context, with the receipt first. Before, a longer context was often cut, or saved to a file with only its start shown, and the receipt and the later lessons did not reach the agent.
- A very long request comes with only its start in the prepared work, while shikii keeps the request as before. Codex and OpenCode receive the same bounded context as Claude Code.
- When a time field holds a date alone, or a maintenance review in a record names a page instead of the ref from the prepare reply, the refusal now says what to send.
- A review item with a missed delivery now names `shikii wiki diagnose` as the command to run. It said "diagnose", which MCP does not run.
- When a hook `turn_id` with a few characters changed names a request that is already closed or past the session limit, the refusal says so at once. Before, it first asked for the ids exactly as given, and only the next call said the request was closed.
- When a record quotes the person's words from past what shikii keeps of a message (its first 4,000 bytes), the refusal names the quote, says how much of the message can be quoted, and asks to copy the words from `conversation` in the prepare reply. It used to point to `query`, which is not part of recording.
- When a record quotes words of a wiki article that the prepare reply did not include, the refusal names the article's query and says to prepare again with the receipt and that query to get the text. Before, it said to copy the words from a query reply, and the copied quote was refused again.

### Limits

- shikii's plugin does not show text to you, so guard explanations and the other notes shikii shows in Claude Code and Codex do not appear in OpenCode. shikii's plugin adds no hook before a command either, so guards that refuse a command do not run there.
- An OpenCode started with `OPENCODE_CONFIG_DIR` reads plugins only from that folder, so it does not read shikii's plugin. `shikii doctor` says so.
- OpenCode 1.x still uses only the MCP settings and the skill.
- shikii's plugin runs the end-of-turn check inside the turn, through an experimental OpenCode hook (OpenCode 2.3.0), so `opencode run` waits for it. An OpenCode that does not run that hook checks only after the turn ends, and `opencode run` with a private server (`--standalone`, or when no background service is running) has exited by then, so the check does not run there.

## 0.33.0 — Agents read less and get a smaller MCP tool

### Highlights

- The skill and the preparation reply point agents to the one section of a long reference they need, and the skill explains how to read only that section. Agents no longer read the whole recording guide at the start of a task.
- The `shikii_wiki` MCP tool definition is smaller. `organize`, `reconcile`, `diagnose`, `consult` and `reuse` are no longer offered over MCP; run them with the CLI. Over MCP, check an approach or reuse a procedure by adding `proposal` or `conditions` to the receipt of a prepared task. MCP runs only the operations its tool lists: calling a removed one returns the way to do it, and any other name returns the operations it takes.

### Fixes

- When a record exceeds a per-call limit, the refusal names the field and its limit, says that nothing of that record was saved, and asks to send it again within the limits and the rest in a later record with the same receipt.
- When an MCP client drops fields sent beside `work`, the refusal says, with an example, that every field except `operation` and `project` goes inside `work`.
- When evidence names a source captured outside the task, the refusal now says which sources it accepts. It used to suggest the same kind of source it had just refused.
- A receipt changed by one character while being copied is no longer reported as belonging to an earlier request. The refusal asks for the receipt exactly as it was returned. The same holds for a hook `turn_id` with a few characters changed: the refusal asks for `session_id` and `turn_id` exactly as the hook notice gave them.

## 0.32.0 — Review wiki wording and reduce recording work

### Highlights

- Ask the agent to "tidy shikii" to check wiki wording against its sources and correct overstatement and repeated explanations. The skill keeps meaning, conditions, exceptions and history; shortening text is not its goal.
- Before saving new or revised claims, the skill guides the agent through checking them against the original request and sources. It distinguishes an unreported result from work that was not performed, including in the final reply.
- Request hooks now deliver the prepared context directly. The agent can read it and save an ordinary result without making a separate preparation call.

### Fixes

- Saved articles and their sources are returned for review, with saving and review completion shown separately. Reviews of multiple edited articles continue in batches without unrelated articles taking their place.
- Large saved article text that does not fit a review response comes with a link to retrieve the exact version. The article itself and the pending review are preserved.
- A short follow-up still requires the agent to decide whether it continues the previous request. Saving a result alone no longer bypasses that check.
- An edit rejected because its article revision is ambiguous remains pending. Resending the report cannot mark that unfinished edit complete.
- Preparation that overlaps another preparation keeps the existing references instead of overwriting them. Evidence for a report saved with an article edit follows the revision written by that same operation.

## 0.31.0 — Easier for an agent to call: fewer failed calls, replies that fit, and no approval prompt in Codex

### Highlights

- **An agent's calls to shikii fail less often**

  `shikii work --help` (and `reflect`, `hook plan`, `wiki`, `handoff`) now prints forms that run as written, and a call shikii cannot accept is answered with the cause and what to send instead. In our measurements with the same small request, Claude Code went from 7–8 calls with 4–5 failures to 2 calls with none, and Codex from 5 calls with 3 failures to 2 with none.

- **Codex runs shikii's tools without asking before each call**

  Codex asks you before every call of an MCP tool, and `codex exec` refuses the call. `shikii hook install --yes` (or `shikii --init`) now adds one line to the Codex registration shikii wrote, so its tools run like its commands. To be asked again, write `"prompt"` in place of `"approve"` on that line, or delete the line: shikii does not add it a second time. A registration you edited yourself is left as it is.

- **`shikii --init` installs the hooks for your first project**

  On a machine with no shikii hooks, initializing the first project also installs them. On a machine that already has projects and no hooks, init leaves them off and shows the command that installs them.

- **Replies fit what the agent's tool can show**

  On the command line the reply of `work prepare` is kept within 28 KiB, and the reply of `reflect query` is bounded too. When a reply does not fit, what matters for the next step stays (the top candidates of a search, the titles of the lessons, the pages waiting for review), with the way to read the rest. A request longer than that bound is not cut: the reply grows to hold it (the hook keeps 64 KiB of a request).

- **A message you send mid-work no longer costs the agent what it had read**

  When you send another message while the agent is still working, the next preparation takes over the pages the agent had read and the sources it had saved, so it does not read them again.

### Other fixes

- A result with nothing checked could cite itself, or another report the work wrote about itself, as its evidence and be recorded as complete. Such evidence, and a wiki page written only from such reports, is now refused.
- An observation the agent sends could take a title shikii gives its own records and be taken for one of them. It is now refused.
- `shikii --init` said "Ready" on a machine with no hooks. It now says the hooks are not installed.
- Within one piece of work, the agent can cite a source it saved earlier and a page it edited.
- The notice before each request and the one at the end of a turn asked for two different procedures. They now ask for one, and also name the MCP tool.
- A work record (`shikii handoff`) could be replaced by an empty text, for example when the text was left out through the MCP tool. An empty text is now refused, and nothing is written.
- Malformed JSON was answered differently by each command. Every command now says where the JSON is malformed, and a request over the size limit is answered as too large, with the limit.
- When the agent used a subagent, the end of the subagent's work was taken as the end of your request, and your request was judged on the subagent's last reply. A subagent's end no longer counts as the end of your request.

## 0.30.8 — Your unfinished lines no longer stop the agent; undo the AI's decisions from the page

### Highlights

- **Uncommitted work you wrote before a request is no longer treated as the agent's change**

  Content you wrote before asking and had not committed yet (a draft, or a file you have not added to Git) is no longer counted as written by the agent, even when the agent edits the same file. Until now, a forbidden word in such a draft could keep the agent from finishing its work.

  A line the agent wrote and was stopped for keeps being stopped in later work until it is deleted or committed. If you delete a stopped line and then write the same text again, shikii cannot tell who wrote it, so it is stopped.

- **You can undo the AI's decisions from the page**

  shikii shows the agent your answers to similar earlier requests for reference. Since 0.30.7, answers judged not useful are no longer shown. You can now undo that decision with "Undo" in the knowledge section of the page. Your answer itself is not changed.

- **`shikii gc` also deletes request texts no longer used**

  It deletes the original texts that no decision uses any more, when they are older than the period you give. If some record cannot be matched to a decision, nothing is deleted, to be safe.

### Other fixes

- When a file inside `.shikii/` is a symbolic link, shikii no longer opens what it points to.
- A failed write of a record no longer leaves a temporary file behind.
- Built with Go 1.27.4, which includes the fix for a vulnerability in the standard library (GO-2026-6859).

## 0.30.7 — Fixes for checks that missed changes and for wiki saves; past answers that did not help are no longer shown

### Highlights

- **Past answers that did not help are no longer shown to the agent**

  An answer that the agent's review marked "not used" two or more times, and that never helped, is no longer shown for reference in later requests. It also leaves the "Answered" list on the page and appears under "Past answers the AI judged not useful" in the knowledge section. The answer itself stays as a correct answer.

  If, across the project, past answers go unused ten times and never help, shikii stops showing past answers altogether (from 0.30.8 you can undo this on the page).

### Fixes

- **Checks that stop the agent**
  - Fixed: once one check stopped the agent, the remaining checks could fail to run.
  - Work started by a slash command such as `/commit` is now checked too.
  - Fixed: the forbidden-word check missed lines committed during the work and files whose names contain Japanese or spaces.
  - Patterns that reach any depth, such as `docs/**/*.md`, now work.
  - Other checks keep working when one check file cannot be read.
- **Receiving requests**: Fixed: a request starting with a file path, such as `/Users/me/notes.md please look`, was mistaken for a slash command and ignored.
- **Wiki**: Fixed: a save could leave an article that could not be read back, after which every save failed.
- **Deciding whether to proceed automatically**: Fixed: an option that had never been a correct answer could be rated too high. `shikii check` finds such a saved setting, and `calibrate --write` rebuilds it.
- **Model responses**: A response without a probability, or with a value out of range, is no longer recorded as a decision. A password in the model's URL is no longer shown in errors or logs.
- **Deletion**: `gc --apply` now deletes a decision's original text together with the decision.
- **Work records**: Fixed: recording two notes with the same content stopped the MCP server.
- **Speed**: Hook processing and `shikii status` are faster.

## 0.30.6 — Validate cleanup ages and continue decision lists

- Reject negative fractional ages, including floating-point underflow, non-finite values and out-of-range day/week durations before `gc --apply` can remove history.
- Continue unanswered and answered decision lists beyond 200 records. Each HTTP page stays bounded; cursors bind the ordered snapshot, project, spec and endpoint. A changed list restarts the read instead of mixing pages.
- Preserve list priority, original text, cancellation and failure handling. Add regression coverage for 201 and 1001 records and align the Go test count at 1380.

## 0.30.5 — Preserve concurrent saves during history cleanup

- Hold the record and answer append locks from the cleanup snapshot through the final file replacement. Concurrent saves can no longer disappear behind `gc --apply`.
- Preserve dry-run counts, missing-history behavior, labeled records, recent records and unparsed lines.
- Add a deterministic regression check at the label snapshot and file replacement boundaries; align the Go test count at 1378.

## 0.30.4 — Reduce repeated status, source-page and history work

- Share label counts within each status request while preserving human-label precedence, latest-input selection, thresholds and rejected outcome provenance.
- Measure encoded response size without retaining a second encoded buffer and start source-page fitting near its budget. Preserve exact UTF-8 source recovery, continuation validation and final host response limits.
- Retain only the requested newest records for limited history reads, preserving equal-time row order and invalid-row handling. Use a direct sort when all records fit; continue scanning and decoding the complete history.
- Add eight regression checks and align the Go test count at 1377. Expand both memory comparison documents with omitted delivery, recovery and interrupted-write explanations as well as this release's processing changes.
- Preserve existing APIs, storage formats and learning evidence requirements. These changes reduce local repeated work; they do not change model weights or demonstrate a general improvement in answer quality.

## 0.30.3 — Consolidate shared behavior and keep worktree records together

- Share JSONL append locks, bounded history positioning and decision counts while preserving deduplication, partial-line handling, byte hashes and record selection.
- Consolidate background command startup, immutable source publication, tune-run locking and decision-list reads. Keep operation-specific arguments, errors and lock lifetimes.
- Share wording adoption actions across both page screens, strict JSON decoding, schema construction, label precedence, YAML candidate reads and deterministic probability calculations. Preserve existing API and storage formats.
- Keep the original project's wiki and shared work records when working in a dedicated worktree. Do not initialize a separate wiki there; report the worktree, branch, checked commit and evidence location.
- Add boundary regression checks, verify both wording screens through successful and rejected writes, rebuild the embedded page and align the Go test count at 1369.

## 0.30.2 — Recover interrupted appends and complete answer cards

- Share record and label append handling under the same lock, retaining the lock across deduplication for outcome labels.
- Separate an unfinished old tail from the next complete line, roll back failed batches when possible, and return both write and rollback errors. Keep the first successful retry readable, including after a rollback is refused.
- Keep the original question and card through asynchronous answering so counts never update the next question and the final card completes without a missing-prop error.
- Keep the Answer screen selected when answering an automatically opened card, including after the final answer.
- Split CLI, hook, work recording, knowledge, calibration, storage and page checks by responsibility while retaining existing interfaces and recovery order.
- Add interrupted-write, shared-lock and final-card regression checks; rebuild the embedded page and update the test count.

## 0.30.1 — Share complete guidance without shortening evidence

- Supply the complete common MCP workflow once in the `shikii_wiki` description; retain its entry point, trust boundary, labeling safeguard and project-path requirement in initialization instructions.
- Reference an unchanged `collective.notice` from an earlier successful delivery only when every selected article is reusable under the same receipt and the complete transport shrinks. Preserve updates, contrasts, investigations, omissions and recovery; explicit reading depths, pinned recovery, changed notices and new receipts retain full guidance.
- Document reading one complete MCP result view while preserving error state, additional content, exact conditions and source/revision references. Both structured and text server responses remain available.
- Align the MCP connection examples with preparation, recording and complete recovery. Resolve links in every bundled Markdown document to a bundled file or a version-pinned online target, including both changelogs.
- Update all writers sharing an active session to 0.30.1, refresh skills with `shikii --init` when hooks are disabled, and restart agent sessions, the page and MCP. Existing project data is retained.

## 0.30.0 — Reduce repeated work while preserving intent and recovery

- Include continuation metadata when fitting multiple source records into the final response budget; preserve every source byte across pages.
- Revalidate recovered conversation sources and unarchived long text before saving a delivery; refuse changed inputs without advancing the receipt.
- Keep manual updates without hooks available in bundled instructions, and make bundled README links work for local files and version-pinned online references. Complete the four-kind guard table in both READMEs.
- Share decoded source records, reflection history and exact response measurements within one operation; avoid copying discarded brief bodies and skip excerpt parsing when its budget is zero. Preserve source recovery, final transport budgets and ordinary search rankings while retaining only query terms for ordinary ranking.
- Accumulate search scores in a fixed term order so rounding alone cannot reverse tied articles; preserve term weights, recall gates and complete candidate delivery.
- Stream commit-time validation through bounded shared scratch space, and retain complete-byte checks, reader limits and errors. Avoid rewriting identical session checkpoints within the same recording while retaining current-state checks, liveness timestamps and synchronization.
- Keep assignment preparation outside the shared registry lock, with per-assignment serialization and final capacity and identity checks.
- Use a lightweight, identity-checked page probe, read decision logs once per status request, and resolve a named MCP project without scanning unrelated registrations. Preserve ownership checks, legacy recovery, malformed-line counts and label precedence; avoid replacing unchanged regular registration files.
- Coalesce periodic page refreshes before starting another fetch, cancel obsolete source pagination and keep explicit updates fresh. Share only an in-flight warm-up for the same model prefix; keep each request's completion and cancellation separate.
- Use descriptor size only to reserve article read buffers; preserve complete reads, fixed limits and reader errors when the file size changes.
- Tokenize retrieval text without allocating a rune buffer for each word; preserve token sets, ranking rules and delivery conditions.
- Reuse byte-validated article parsing in a bounded process cache, copy mutable metadata without duplicating article text, and share file reads within one preparation. Recheck complete file bytes, source hashes, article inventories and watched premises at the context commit boundary; reject changes without advancing the receipt.
- Fit long source parts in their actual host envelope, including the initial preparation response; retain exact UTF-8 text, offsets, continuation checks and request context.
- Refresh an existing maintenance reference only after a full, explicit read of the current article survives the response budget. Keep historical, omitted and unassigned articles outside this recovery.
- Speed up AUC ranking for bounded integer weights on larger inputs while preserving pairwise results bit for bit; retain the original accumulation for other inputs.

## 0.29.3 — Preserve the request and reuse unchanged article descriptions

- Keep the current task and its provenance in budgeted preparation; fail explicitly before saving when they cannot fit.
- Reference unchanged article metadata from an earlier delivery under the same receipt while retaining unresolved material, counterexamples, changed conditions and exact recovery. Apply only when the complete transport shrinks, and retain only final delivered state.

## 0.29.2 — Share reading notices and reuse unchanged related reviews

- Share repeated host reading notices verbatim within each prepare response when the complete transport becomes smaller; preserve article text, quotations, incomplete status and recovery queries.
- Check final reading metadata within the response budget before retaining delivered quotations or excerpt-reuse state.
- Reuse actual related-page reviews when all stored content and evidence are identical and only version lineage differs. Keep edited-page, new-evidence, premise and periodic checks, strict submission keys, and conservative behavior for older checkpoints.

## 0.29.1 — Reduce repeated reading and routine maintenance

- Reuse identical same-receipt excerpts without treating omitted text as a full read; preserve changed conditions, explicit depth and pinned recovery.
- Limit routine memory upgrades to one two-article batch per task and resume saved progress on the next task. Keep the full upgrade available on explicit request and share its policy once per response.

## 0.29.0 — Improve procedures with less recording

- Generate bounded investigation-procedure candidates from measured stalls; validate on other checked tasks, adopt cheaper guidance and restore the exact parent on regressions or unavailable support. Failed recipes require a different candidate and more validation.
- Reuse one ending result and its evidence for optional quality feedback. Resume interrupted indexing and ordinary completion during prepare, retain immutable evidence bindings, and avoid repeating recording instructions and consumed execution checks.

- Register the task start in prepare and save one ending result with shared evidence refs; retain originals before organization and recover failed refs without restating saved reports.
- Bound prepare responses, return meaningful exact excerpts, reuse same-receipt bodies, and accept concise unknown/unused memory assessments.
- Keep internal agent grades off the human answer queue. Preserve rejected outcome provenance through replay and defer one-sided automatic tuning.
- Review existing knowledge after a memory-policy upgrade with English progress and durable, source-preserving maintenance checkpoints.
- Preserve result bindings, feedback and pending wiki work across partial failures, new requests and receipt expiry. Repair evidence by source ref without repeating a saved report. Keep unknown-quality origin evidence out of held-out validation, and exclude executions that move to another search scope.
- Apply response limits after recovery and HTTP encoding; make source cursors advance by complete UTF-8 characters. Concrete correction outcomes still require actual evidence.
- Update every writer sharing project records, reopen agent sessions and restart the page and MCP. Without hooks, run `shikii --init` in the existing project to refresh skills. Earlier writers do not preserve the new recording and procedure progress; existing originals are retained.

## 0.28.1 — Compact MCP knowledge delivery

- Present repeated long strings in successful wiki and reflection MCP results as shared, verbatim Markdown text sections with JSON Pointer locations. Retain the complete JSON result in `structuredContent`, including exact numeric values.
- Use compact JSON when the Markdown view does not save enough space; preserve errors, other tools' JSON text, HTTP/CLI output and stored records. See [MCP knowledge delivery](docs/mcp-knowledge.md) for the display contract and validation limits.

## 0.28.0 — Learn reading depth from checked tasks

- Measure actual knowledge delivery and pinned recovery cost; compare source-backed quality reports against focused on matched tasks.
- Adopt a depth only after two distinct checked tasks; retain counterexamples, suspend omissions, and select a verified alternative. Preserve explicit depth, mandatory review and source recovery.
- Return the candidate, evidence and next check through the shared work API. Matching chiten adapters can return optional reading-quality feedback.
- Keep quality results separate from structured provenance and compare JSON numbers exactly; align host-stage limits and the consultation output schema. Recover bounded source pages on the host in one delivery.

## 0.27.0 — Expectations and execution during work

- Shorten the skill entrypoint and use concise bullets for judgments, notes and failure explanations while preserving conditions, evidence and exact source quotations.
- Record a bounded trial plan and its actual reported observation with immutable evidence; return challenged expectations to the next judgment and retain original captures through preparation and retries.
- Suggest a small unresolved check with current evidence and allow an explicit `reasoning.next_trial` selection. Compare two recorded executions of the same fixed case using paired measurements, without generating success or human labels.
- Adjust exact-excerpt budgets with `reasoning.depth`; preserve mandatory reviews and full pinned-source recovery, and deepen unresolved or changed-premise checks.
- Apply enabled file/body guards before supported publication calls observed by Claude Code's Bash hook as well as at Stop. Require publication in a separate tool call, exclude dry-run/help, and retain the bounded parser with no new option or model.

- Update all writers of the same project records to 0.27.0, reopen agent sessions and restart the page and MCP. Updates from 0.26.0 preserve project data; earlier writers do not preserve the new trial, comparison and reading progress. Without hooks, refresh installed skills with `shikii --init` in the existing project.

## 0.26.0 — Required evidence-linked work reviews

- Keep a required review for each request before preparation. Use `work record` with reasoning `start`, `update` when a premise or next action changes, and `finish` with the checked result. Retained approaches and unresolved conditions are valid; no discovery or new article is required every time.
- Bind review evidence to the current request, supplied article revisions and captured sources. Retain starting judgments, the latest judgment and the ending result as agent evidence, separate from human intent, success labels and permission.
- Keep failed and pending wiki changes through renewed preparation, including archived drafts and source bindings at capacity. Resolve the required changes before finishing; unrelated saves do not replace them.
- Reopen ending review when new evidence is saved. Verify current evidence before completion and reject a stale ending record or a late completion result after the work changes. Recovery follows saved progress and ends explicitly incomplete when it cannot proceed.
- Show review state through CLI, MCP and HTTP and review counts in the English and Japanese status page. The hooks check saved records, not private deliberation, the quality of thought or reconsideration before every tool call. No additional model or configuration is required.
- Update every writer sharing project records to 0.26.0, reopen agent sessions and restart the page and MCP before new work. Without hooks, refresh skills with `shikii --init` in an existing initialized project. Updates from 0.25.1 keep existing data and article/outcome formats; older writers do not preserve the new review progress.

## 0.25.1 — Clearer collective knowledge and execution guidance

- Describe wiki knowledge as source-backed human requests and decisions alongside agents' observations, checks and procedure reports. Keep human intent separate from agent interpretations and reported results.
- Align skill guidance with condition-based outcome selection: at most two candidates per howto, relevant earlier failures, original sources and revision warnings. Retrieval rank and source kinds alone do not prove applicability or success.
- Clarify that outcome recording uses the conditions and observations of a procedure actually executed in this work. Reading or planning alone does not create an execution result.
- Specify one search, consult or reuse mode per MCP preparation call. Explain `agreed` and `open` as hook planning facts, the standalone `unknown` form and omission without hook context.
- Update with `shikii update`. If you use MCP or skills without hooks, rerun `shikii --init` in an existing initialized project to refresh the installed skills without enabling hooks. Then reopen agent sessions and restart the page and MCP. Existing storage formats, runtime operations and optional chiten integration remain unchanged.

## 0.25.0 — chiten integration and experience for current conditions

- Connect optional chiten assignment reports to the existing `work record` operations for knowledge that informed a decision and procedure execution results. Use a separately installed feedback-capable chiten build. Distinguish inspected articles, actual use and execution; validate supplied refs and require a howto for outcomes.
- Capture actual use and each outcome as separate agent evidence. Note corrections, report reordering and identical retries do not duplicate an execution. Retain conditions, action, failure, correction and result with article revisions and sources.
- Select at most two procedure outcomes by current condition terms and task or action terms instead of taking only the latest two. Retain an earlier relevant failure, use recency to break ties and keep the usual recency order without relevant context. Candidates require agent interpretation and never create success, human truth or permission.
- Projects without chiten also benefit from improved outcome selection. Keep the existing optional integration and storage formats, with no new setting, service or model.
- Updates from 0.24.0 preserve data. Update the binary to 0.25.0 for the new selection, then reopen agent sessions and restart the page and MCP. Upgrades from 0.23.0 or earlier also follow the shared-writer requirements listed under 0.24.0 below.

## 0.24.0 — Shared assignment API and reliable recording

This release adds the shared API for external hosts. The chiten reporting workflow for actual knowledge use and procedure results, and condition-based outcome selection, are described under 0.25.0. The 0.24.0 release distributes shikii only; it does not include chiten.

- Add optional host assignments to `work prepare` and `work record`. Connect immutable executions, shared groups, roles, stages, conditions and implementation revisions; supply peer changes, investigation coverage and unresolved questions with their sources.
- Return checked procedure corrections and probe observations through ordinary revision-checked notes. Bound the added context, retain exact read paths, and keep evidence scopes as automatic context selection within a shared project, never access control or permission.
- Bind each assignment event to its original receipt from reservation through completion. Reject another receipt while preserving same-receipt corrections and identical retries. For an unfinished event written by an earlier binary, resend its unchanged original recording once before correcting it.
- Check the encoded event observation size and available capture slot before reserving an event. Track its exact captured source through interruptions, and use bounded teamwork reports for scoped preparation, with explicit reads for raw originals instead of automatic reflection observations.
- Use English for embedded AI instructions while preserving original requests and evidence, localized human-facing messages, existing decision questions and calibration.
- Existing callers without an assignment keep their ordinary workflows. No chiten dependency, new service, model or configuration option is required.
- Update every writer sharing a wiki, active session or assignment records to 0.24.0, reopen agent sessions and restart the page and MCP. Updates from 0.23.0 preserve project data; older writers do not preserve this version's context or receipt binding.

## 0.23.0 — Build collective knowledge across agents

- Deliver changes to articles actually supplied to the work, retaining before/after revisions, changed premises and sources. Confirm inspection separately from usefulness, and carry confirmed baselines into relevant later requests in the same session.
- Contrast explicit supporting and counterexample evidence or differing practice reports with their conditions and sources. Show shared sources without treating different source IDs as independent corroboration or majority agreement as truth.
- Offer a saved probe during relevant work and return observations to the same question without losing earlier results. A question never authorizes commands or expands the task.
- Add `wiki reconcile` across CLI, MCP and HTTP: compare base/current/proposed without saving, combine nonoverlapping edits and return a revision-guarded patch only when ready. The Knowledge editor preserves unsent input and offers comparison after a stale save.
- Bound the added collective context to 4 KiB, with exact read paths for omissions. Preserve unseen premise warnings on confirmation, reuse learning without duplication, and reject nonregular article history files before reading.
- Update with `shikii update`. Updates from 0.22.0 preserve project data and refresh installed hooks and skills. Before using the new work context, update every writer sharing the wiki or active session to 0.23.0, reopen agent sessions, and restart the page and MCP. Older writers do not preserve the new context.

## 0.22.0 — Connect experience and grow checks and project practices

- Connect experiences from distinct articles with pinned revisions, exact quotes, conditions, reasons and support or counterexample roles. Inherit their sources and recheck changed citations or premises.
- Keep a question, a small checking method, reconsideration conditions and source-backed observations in the wiki. Reuse howto practices with conditions, actions, things to avoid and checks. Observations never become human truths or success labels.
- Deliver learning and rechecks through preparation, mid-work search, consultation and reuse. Omitted content has an exact-revision read path; explicit revision reads can supply the complete learning context. Read connections, probes and practices on the Knowledge page.
- Preview source-preserving splits and merges with `wiki organize` without saving. Create destinations first, then check source and destination revisions before editing sources. Preserve history and links to destinations. These are ordered individual saves, not one transaction.
- Align CLI, MCP, HTTP and the skill; CLI ingest, patch and organize accept 1 MiB of JSON. Update with `shikii update`. Before saving learning, update every shared wiki writer and restart sessions, the page and MCP. Older binaries cannot read articles carrying learning, but do not remove their saved sources or history.
- Retain live premise warnings when explicitly reading the current revision through a work receipt, without applying them to historical revisions. Name the supported release and restart requirement in the update output.

## 0.21.0 — Use current knowledge and counterexamples to improve procedures

- Keep host-interpreted current, historical, recheck and counterexample passages tied to exact unique body quotes, conditions, reasons and article revisions. Preparation and consultation expose unclassified text and changed premises.
- Search interpreted counterexamples and evidenced failures independently of ordinary topic candidates, ranking individual failures so newer unrelated executions do not hide older relevant evidence.
- Return corrected failures immediately as procedure reviews and ordinary maintenance, retaining current text candidates, suggested corrections and sources. Reviewed evidence is deduplicated and new results reopen review without creating success or human truth labels.
- Support source-backed passage changes through CLI, MCP, HTTP and the Knowledge editor. Update all shared wiki writers before using this metadata; older binaries refuse the new articles without removing their history.

## 0.20.0 — Connect knowledge and results throughout the work

- Reject named pipes and other nonregular source files at the shared descriptor boundary before reading or hashing.
- Register initial excerpts and added knowledge through the same quotation path; replacing the planning context invalidates its receipt, including in-flight decisions.
- Check internal snapshot capacity before reserving an outcome and release reservations on definite publication refusal.
- Replace the development-only deepmerge implementation with a local, prototype-safe compatibility package. Verify the actual plugin import and fail CI on npm advisories at low severity or above.
- Recover published discoveries after article changes without retaining capacity for definite refusals. Allow mid-work article quotations while preserving exact supplied text, earlier quotes and human-agreement checks.
- Supply focused, exact passages with revisions and byte offsets during preparation; read full bodies only for unresolved conditions or exceptions.
- Add mid-work search, consult and reuse with the same receipt, retaining earlier saves and retry state. Record evidenced discoveries by local article reference.
- Link procedure conditions, failures, corrections and reported results to cited evidence, and return them during reuse for comparison with current conditions. Outcomes never create success labels or human truths.
- Update all writers sharing the records before use; older versions do not preserve the new context and outcome index.

## 0.19.0 — Keep recording behind the work

- Add `work prepare` and `work record`: gather the current request, project knowledge and pending evidence, then save judgments, observations and notes with one project/turn-bound receipt.
- Keep human and AI statements, recorded history order, stored request text and quotation excerpts distinct. Preserve human scoring corrections and conversation originals even after scoring has finished.
- Retain search candidates, classification work and exact-revision article queries. Incomplete sources have explicit status and usable read paths, including separate continuation instructions for conversation originals and observations; they receive no recording reference.
- Keep source identifiers, capture metadata and read article revisions internally. Resolve new-note placement during recording, return ambiguous candidates for the agent to read, and reject stale edits or fields that cannot be applied without discarding information.
- Preserve successful writes and input-specific results across partial retries. Reserve recovery capacity before publication, publish the validated watched-file snapshot and article revision, and keep identical retries available at the saved-item limit.
- Stop remaining writes when the receipt loses its current turn. Share the session lock and encoded size limit across recording, planning and hooks; a rejected oversized save preserves the previous readable record.
- Share the flow through CLI, MCP and HTTP while keeping individual operations and existing completion checks. Reading and saving never become usefulness, authorization or human truth.
- Restart agent sessions, the page and MCP after updating; older processes writing the same active session cannot preserve prepared recording context.

## 0.18.0 — Use project experience while working

- Add `wiki consult` for checking approaches against project conditions, rationale and linked guidance, and `wiki reuse` for assembling procedures with cited evidence and current conditions. The host agent interprets the evidence; historical choices never imply permission or success.
- Link evidenced manual discoveries to recorded non-delivery and reopen ordinary maintenance for missed knowledge. Validate the same live revision and complete diagnostics; reviewed evidence does not recur.
- Expose the operations through CLI, MCP and HTTP with skill guidance, keeping current work records separate from historical validation.

## 0.17.0 — Correct knowledge and inspect its delivery

- Add source-backed, revision-checked partial article edits through `wiki patch`, preserving untouched knowledge and rejecting ambiguous or stale changes.
- Record why knowledge was delivered or excluded at requests and before tools, and expose those historical reasons through `wiki diagnose`.
- Preview edits against recorded contexts with `wiki compare`, freezing article revisions and search evidence without saving articles, assessments or truths. Missing history remains unavailable.

## 0.16.0 — Carry useful knowledge into the next decision

- Learn retrieval contexts from evidenced manual discoveries, scoped to the returned article revision.
- Keep and deliver source-backed choice rationale, including rejected alternatives; edit it from the Knowledge page.
- Recheck knowledge when its explicitly linked project files change, disappear or become unreadable.
- Combine pending reflection with planning, preserving save checks and retrying failed items without judging planning twice.

- Preserve changed-premise warnings after article edits and explicit planning reads, keep combined-save retries valid after wiki edits, and bound search records by their encoded size.
- Update every machine sharing a wiki to 0.16.0 and restart agent sessions, the page and MCP before using rationale or watched files; older processes exclude these articles and refuse wiki saves.

## 0.15.0 — Edit knowledge from the page

- Edit an article's title, summary, conditions, background, kind and scene on the Knowledge page. Saving keeps its sources and earlier revisions and records the submitted change as a source snapshot, separate from calibration truths.
- Delete an article after confirmation. It leaves normal lists, searches, automatic delivery and maintenance; sources and historical revisions remain readable by explicit reference. Previously replaced articles do not return, and ordinary ingestion cannot revive a deleted article. Keep running agents on 0.15.0 or later after deletion.
- Require the version opened by the editor for edits and deletions. A concurrent change returns 409 and leaves the input in the editor. The new project-scoped HTTP endpoint is `POST /v1/wiki/article`.
- Add an English/Japanese explanation of shikii and memory, including the knowledge and decision feedback loops developed before 0.14.1, with links to OpenAI's published memory documentation.

## 0.14.1 — Verify saved work before completion

- Check required planning, reflection, page classification and reply language before judging completion. Stop asks the agent to run concrete recovery commands and checks saved progress. Partial progress can continue; no progress or a verification/save error ends explicitly incomplete instead of silently passing a second Stop. Missing work is not judged complete at the next request either. User-defined guards keep their existing behavior.
- Preserve unreadable session records, stop when a pending recovery loses its change baseline, and save the verification checkpoint before creating a completion judgment. Repeated successful Stop events no longer double-count routine checks.

## 0.14.0 — Bring purpose and reasoning into planning

- Planning's `hook plan query` also returns up to two live `criteria` pages directly linked through `related` from the search matches (0.14). Summaries and applicability conditions are kept whole, with kind and scene. Without `pages`, up to two complete bodies are included as `article:<id>:<revision>`, criteria first, within 8000 body bytes in total. Bodies that do not fit can still be read through explicit `pages` (up to two) or `wiki query`. The reply's `wiki_context` returns `available_count` instead of the full inventory; the decision record still preserves every revision in `knowledge_context.available`. Linked candidates, body reads and actual citations stay distinct. Links and past judgments never grant current permission.
- The skill now asks the agent to reason from purpose, rationale and applicability, compare them with the current request, and reuse supplied bodies. It must not invent reasons or exceptions and returns to original sources when needed.
- Keep the query's supplied material and revisions for a matching submit in the same turn; later edits are not counted as body reads. Reject a decision if a quoted related criterion was superseded while it was being judged.

## 0.13.0 — lessons improve through everyday work

- Connect lesson maintenance to saved delivery feedback. At least two unused deliveries and no helpful ones for the same revision and entry point, or any harmful delivery, bring the lesson back into normal reflection with the recorded decisions and evidence. The agent checks sources before editing applicability or content; a no-change review also settles the evidence. Unknown, pending and older-revision assessments do not count, and no extra human writing or scoring is needed.

## 0.12.0 — the delivery learns from the agent's own assessments, lessons reach the agent through the words of their bodies, and a reflection is one round trip

- The delivery learns from the reflection's assessments, with a fixed rule and no model: each delivery records the door it came through (the command phrase or file name right before a tool call, or the request), and a lesson revision found unused twice and never helpful through one door is not delivered through that door again (another door, or a new revision of the page, is tried again). Before a tool call, among pages naming the target equally, one found helpful before comes first. The effects are counted from the assessments themselves (each keeps its door), not from the window of recent deliveries; a delivery of the person's answers alone has no door; a subagent's task is a door of its own; a lesson silent at one door still comes through another door the same command line runs. Before, 335 assessments were counted and never used.
- A seventh ready-made question, `lesson-applies`: right before this command or file in this request, does this lesson apply? The hooks ask it once for each candidate about to go out, until one is delivered (at the request and before a tool call; not for a subagent). Until a line is drawn the answer is only recorded; once drawn, a trusted no skips that lesson for the next candidate, and a model that fails or is down changes nothing. One tool call or request asks for at most 3 candidates, and a question whose answers cannot be told apart is stopped like the hook's questions (and resumes when another model answers). The reflection's assessment is its outcome truth (helpful is yes, unused is no), so the person never answers it, as with the wiki's same-topic question. An existing project gets the question at its next hook (any event), with nothing to run, and its line is drawn on the same cycle as the hook's and the wiki's questions.
- A lesson that names the file or command only inside a code span of its body (`` `make test` ``, a fenced block, spans read as CommonMark does) is delivered right before that file or command too, ranked after pages naming it in their title, applies_to or lesson. Plain body text does not count. In one real project 104 of 152 pages named their command or file only there.
- Command words are read more exactly: `shikii` and `npm` take their third word (`shikii hook plan` is not `shikii hook install`), a comment line is not a command, and a command line is read up to its first `<<`: the lines of a here-document are text handed to the command, and what follows the document is not read either (three audits in a row found a form of the terminator misread, so the rule was cut down to this one).
- A reflection is one round trip: `reflect query` lists every pending conversation (the oldest two with their raw text, up to 40 more as `head: true` with the text cut, the rest counted in `more_pending`), `how_to_submit` says where the deliveries to assess are, a review of a page the same submit updates is recorded, and what is left comes back as items (`left_memory`).
- `SessionStart` delivers the rules for every request whole (up to 8 of them): no rule is cut (0.11 cut each at 300 bytes, and a rule listing the words never to use lost its last words). What gives way to keep the block near 4,000 bytes is the work record's section (a markdown or text file; a data file is not a record). With more rules than fit, the brief names the rest by id, each read with `shikii wiki query lesson:<id>`.
- A test fails when a character the person forbade in this project is written anywhere in the repository, in a file's content, its name or a link's target, as the character itself or as the Go escapes this project writes Japanese with (`\u` with 4 hex digits, `\U` with 8); other encodings are out of its scope (three audits in a row found one more, so they are not listed); the Japanese documents and changelog were reworded accordingly.

## 0.11.0 — what the project knows reaches the agent when it acts, guards refuse a change or a command right before it, and the person is asked only when the two AIs disagree

- A `SessionStart` hook (Claude Code and Codex; it also runs right after a summary of a long conversation) gives the agent what the project itself says: the rules that apply to every request (scene `always`) and the last section of the newest work record under `.shikii/handoff/`, so the agent does not continue from the summary alone. Nothing to tell means no output, and it never stops the session. `~/.codex/hooks.json` changes, so Codex users trust the hooks again with `/hooks` after `shikii hook install --yes`. (Going back to 0.10.x: its `shikii hook uninstall` does not know `session-start` and `tool-lesson`, so remove those two handlers by hand.)
- A fourth kind of guard, `forbidden-commands`: regular expressions no command about to run may match. It is checked right before the command runs (Claude Code's `PreToolUse` for Bash) and refuses it with the reason (`permissionDecision: deny`), so the agent runs a corrected command at once instead of hearing about it at the end of the turn; commands are not observed at `Stop`. The stop is recorded for the turn (`tool: true`) and the `Stop` that finds the guard passing records the fix. The other three kinds still run at `Stop` only (a check of the lines an edit adds, right before the edit, was built and removed in this version after three audits found ways to miss a line or refuse an excepted file). A guard carries an `example` command the check must stop, which `enable` shows stopping (RED) before the harmless command `true` passes (GREEN). The skill asks the agent to draft such a guard for its own repeated mechanical mistake too (a check piped into `tail` before `git commit`), telling the person, who enables it.
- The agent can consult the decision model in the middle of the work: `shikii_decide` (and `POST /v1/decide`) with the request as an input (`needs-plan`: should I ask first; `changes-in-scope` with `files`; `done-as-asked` with `summary`) now also returns `similar_decisions`, the person's answers on similar requests with the agent's and the model's answers, and `lessons`, the closest wiki lessons, so the agent reasons with this project's judgment and not only a probability. The skill says when to consult it.
- The text every request puts in front of the agent is short and leaves the room to knowledge: the organizing notice names only `hook plan query` and the turn's ids (one form every time; it was 855 bytes, 1,900 in a full form every 8th request), and the exact shape of submit comes back in the reply of `hook plan query` as `how_to_submit`; the reflection notice names only `reflect query` and the conversations, and its shape comes back in the reply of `reflect query` (CLI and `shikii_reflect`) as `how_to_submit`. The memory prefix and the MCP guidance are shorter, and the MCP guidance puts the project's wiki first. A test holds every one of these texts under its size.
- The person is asked only when the two AIs disagree. For whether to ask before starting, the agent's own organizing (something still open, or not) is compared with the decision model's answer; the planning guidance now leaves `open` unknown when nothing blocks the task. For scope and done, the decision model's answer and confidence are shown before the agent's provisional score is compared with it. When they agree, nobody is asked, even in the unsure band. The agreement is kept as a machine truth (source `agreed`) that never counts as the person's, so a line still needs people's truths. A disagreement, or an undecided score, waits for the person: the card shows the decision model's answer with its confidence and the agent's answer with its reason, and the person picks one. The random sampling of provisional scores is removed, and there is no cap. The 1-in-20 check of automatic decisions and the checks of outcome truths stay. Decisions organized or scored before this comparison are not compared and are not put in front of the person: only the agent's organizing under the new rule, and scores given after seeing the decision model's answer, are paired.
- The request hook now quotes your own past answers to the built-in questions ("Should it have asked you first?", "Were the changed files all needed?", "Did it finish what was asked?") when a new request is similar to one you answered, in the page's words and without waiting for a line. Only answers you gave yourself are quoted, never truths from results or the agent. One fitting answer keeps one of the 2 quote seats, and the quotes are assessed in reflection and counted by `shikii status`. With each answer come the two the person judged between: the agent's own answer with its reason (its organizing before starting, or its provisional score; only for decisions compared under this version's rule) and the decision model's answer, so the agent learns how its own reasoning is judged in this project.
- The skill asks the agent to search the wiki again by the new topic when the work moves to another area mid-task, not only before work (the lessons delivered before work were chosen by the first request's words).
- Stop now checks that the final reply is in your language (built-in check `reply-language`). When Claude Code's `language` is one written in its own script (Japanese, Chinese, Korean, Russian, Ukrainian) and the final reply is written mostly in Latin letters, the turn is stopped once and the agent is asked to write the reply again in that language. Code blocks, inline code, URLs and words that look like paths or identifiers are left out. Replies with fewer than 60 remaining letters are not checked. A reply passes when at least 20% of the remaining letters are in your script. The same turn is never stopped twice. Languages written in Latin letters, and no `language`, are never checked. It is counted on the `rituals:` line of `shikii status` and on The AI page.
- Truths from outcomes are checked by the person: a truth set from what happened afterwards (a file reverted, the request restated) stood in for a person's answer and was never compared with one. Now decisions of changes-in-scope and done-as-asked are shown on the page to check (marked as such; not prompt-kind, which the request alone cannot answer and which stays stopped), measured by the outcome's answer on its own: an answer with 50 truths or fewer (the rare one, such as "no") is shown whole, a more common one 1 in 10, while that answer's agreement is unsettled. When the person's answers show the outcome's truths with an answer are clearly less right than the act threshold asks (the upper end of the 95% Wilson interval below it), those are not used to draw lines (calibrate, the hook's automatic calibration and the line state count the same way); when they are clearly at or above it, no more checks are asked for that answer. `shikii status` and `calibrate` say, by answer, how many were checked and how many agreed.

## 0.10.1 — install and uninstall leave a command that chains shikii's hook alone, and the knowledge page loads in one reply

- Hooks: `shikii hook install` and `uninstall` change only hooks in exactly the form shikii writes and that runs (a path in single quotes, or one bare path without spaces, then ` hook <event>`, a binary named `shikii`). In 0.10.0, a command that chained or wrapped shikii's hook (`/usr/local/bin/notify-done hook stop; …/shikii hook stop`, `/usr/bin/env X=1 …/shikii hook stop`, `/usr/bin/nice -n 10 …/shikii hook stop`, `… && …/shikii hook stop`) was removed whole, with the other command in it. A bare path with spaces that 0.9.3 and earlier wrote never ran (the shell split it); it is now left and named. A bare path 0.9.2 and earlier wrote with `~`, `=` or `#` inside (such as iCloud's `com~apple`) still runs and is still replaced. Such a command, and one written with `~`, `$HOME` or quotes, is now left as it is; `shikii doctor` and `uninstall` name it as written by hand (doctor called a chained one a binary that does not exist). A tool that only mentions a folder named shikii is not called a shikii hook, and an event of another shape in the settings no longer hides the hand-written ones from `uninstall`.
- Installer: it checks before downloading that nothing where `shikii`, `shikii-readout` and the license files go is a folder or anything but a file, and that `shikii-licenses` is a folder of its own (not a link), so a stop there changes nothing (it placed the licenses first, moved them into a folder named like a license file, and through a link wrote over a person's own LICENSE).
- Page, knowledge: the list is read in one reply. It was split into parts of about 60KB the way MCP replies are, and each part read the whole wiki again: 477 long pages took 55 calls and about 30 seconds, with nothing shown until the end, and an agent saving a page in between started it over.

## 0.10.0 — lines can be drawn for real questions, questions that cannot be answered are stopped, and the one-line installer needs no Go

- Lines: whether a line may be drawn is now decided by how well the probabilities rank the truths (AUC, with its 95% interval; for a yes/no question p(yes) against the truth, for the other types the probability the line acts on against whether it was right: the top answer's, or for a score with a level threshold the probability of reaching that level), not by whether any "yes" sits below any "no". Before, a single overlapping pair refused the line, and a real model's answers always overlap somewhere, so only a question whose answers separated perfectly could ever get one (a question a person answered, ranked well at AUC 0.84, could not). A line is now refused when the interval reaches 0.5 (no clear signal), which also refuses a question answered "yes" nine times in ten whose probabilities say almost nothing, though the share of "yes" alone passed the precision at act. The precision at act still guards the line. `calibrate` reports the AUC, and `shikii check` fails a line with no clear signal instead of one with an overlap.
- The confident "no": the "this looks outside what you asked for" and "this looks unfinished" notices are given only when, at the time the line was drawn, the decisions below the ask threshold were really "no" at least as often as the act threshold asks of the confident "yes" (`calibrate` reports and keeps this share; before, the "no" side was never measured, and on a question answered "yes" nine times in ten many of those notices would be wrong). A line drawn before 0.10 has no share and gives no such notice until it is drawn again.
- Questions that cannot be answered are stopped: when calibration of one of the hook's questions with enough truths draws no line, the question has no line at all (for any model, on either rung), and the upper end of the AUC's interval is below 0.7 (the lower end of acceptable discrimination), that wording is stopped. The hook then asks it on 1 request in 20 only (so truths still come in, and another model is noticed when it answers one of those requests), `shikii status` and the page say it is stopped and why, and the person is told once at the end of a turn. A new wording, another model answering, or a line drawn later starts it again; trying another wording leaves the current wording's stop as it is.
- Install: `curl -fsSL https://raw.githubusercontent.com/hayaenfj/shikii/main/install.sh | sh` now downloads the latest release for your machine (macOS or Linux, amd64 or arm64) from GitHub Releases, checks it against the release's `SHA256SUMS`, and puts `shikii` and `shikii-readout` in `~/.local/bin` (the license files in `~/.local/bin/shikii-licenses`), then runs `shikii hook install --yes`. Go is no longer needed. It asks GitHub's `/releases/latest` which release is the newest, so a release installs as soon as it is published (the Go module proxy that `go install …@latest` used gave the previous version for about 30 minutes after a release). An archive whose hash does not match is not installed, and nothing is left behind. When `~/.local/bin` is not on PATH, the installer says so.
- Install location: the binary stays in `~/.local/bin` when Go or a Go version manager is upgraded. Before, `go install` put it in Go's own folder, which a version manager such as mise keeps per Go version, so upgrading Go removed the binary the hooks and the Codex registration ran, and the hooks stopped without saying so.
- `shikii doctor`: says which shikii binary the hooks (`~/.claude/settings.json`, `~/.codex/hooks.json`) and Codex's MCP registration (`~/.codex/config.toml`) run, and when that binary no longer exists, says so with the fix (`shikii hook install --yes` from a shikii that exists, or the one-line installer again).
- From source: in a clone of the repository, `sh install.sh` still builds the current source with Go 1.27 or newer, now into the same `~/.local/bin`.
- install.sh no longer leaves its working folder in `~/.local/bin` when stopped with Ctrl-C under dash or zsh, runs nothing when `curl | sh` receives only part of the script, and refuses a release archive that holds a link instead of a file.
- `shikii doctor` checks only hooks in the form shikii writes (a path in single quotes or a bare path, then ` hook <event>`, a binary named `shikii`): a folder or a file that cannot run is not reported as ok, and hook or Codex settings it cannot read are named. A shikii hook by a relative path (`~/…`, `$HOME/…`) is shown with a note that it was not checked, and `hook install --yes` rewrites it to the absolute path; one written another way (double quotes, a backslash, more words after the event) is shown with a note that it was not checked and that you may now have two. For a Codex registration that `hook install --yes` does not rewrite (edited by hand, in an older form, or naming a path that exists but cannot run), it says what to write by hand instead.
- `shikii hook install` and `uninstall` treat a hook as shikii's only when it is in the form shikii writes, its binary is named `shikii`, and it runs one of shikii's own hook events: another tool's hook (such as `shikii-notify hook stop`) and a shikii hook written another way are left as they are, and `uninstall` names the ones it leaves.
- The installer stops without touching anything when `shikii` or `shikii-readout` in `~/.local/bin` is a folder or anything but a file, and when `shikii` cannot be moved into place after `shikii-readout` was, it says that only `shikii-readout` was updated.
- README: if the hooks stop working because the binary is gone, run the one-line installer again; people who installed with `go install` are told how to move to `~/.local/bin`; the installer's requirements now list tar, awk, and shasum or sha256sum.

## 0.9.10 — init stopped on a disk without hard links no longer leaves a part of a built-in file

- Disks without hard links (exFAT, FAT): a stop in the middle of init no longer leaves a part of a built-in file (a decision or wiki page) or of the store's id and name; the whole file is written first, then put in place. A part of a built-in file left by an earlier version stays (the store's id and name are made again as before): remove it and run `shikii --init`. On Linux, init, adopting a wording and `shikii tune` no longer stop when these disks refuse to change a file's mode. A network disk without hard links that does not support locks (some SMB mounts) gets the files without the lock instead of stopping init.

## 0.9.9 — commented settings files stay as written, and init works on disks without hard links

- Your settings files: a JSON settings file with a key written twice in one object, or with comments (`opencode.json` read as JSONC by OpenCode), is left as written, because a rewrite would drop the person's text; init says to add the shikii entry by hand and goes on (it stopped on comments), or that it kept shikii once the person added it there; uninstall finds nothing to remove in such a file without shikii. It is read as JSONC the way OpenCode reads it (comments and trailing commas, with github.com/tailscale/hujson); a file that is broken anyway is refused as broken, and uninstall leaves it and says why. An empty settings file is still refused, now with "the file is empty; write {} in it, or remove it" instead of "EOF". A settings file on a disk mounted read-only (EROFS) is treated like a read-only file: init says what to change and goes on instead of stopping.
- Store files: the store's name (`records/store-name`), its id (`records/store-id`) and the built-in files are placed only once they are written in full. On a disk without hard links (exFAT, FAT) they are made in place, so init works there and the name is kept after a move (before, init stopped with "operation not supported" and the name was never written). An empty id or name left by a stop in an earlier version is made again. The name is read without following a link or waiting on a FIFO, so a `.shikii` brought in from elsewhere cannot keep `shikii wiki query` waiting.
- Uninstall: it also removes the records of the pages it stops (in `~/.shikii/agent/pages/`); the record of a page it did not stop stays. Lock files stay: removing one raced with a page or init opening it, and an empty lock file is harmless.
- Moving the project folder: when another project has been moved to the old path, reconnecting the moved project no longer stops the page of the project now there.
- Notices for the agent: the short organizing notice says what `continues_previous: false` means and to write a rule, test or procedure it made or changed to the wiki; the short reflection request says when to add a disabled check with `shikii guard add`, what `complete:true` means and what observations are. Both reflection requests say memory's `source_id` is the one query gives in `memories[]` (a lesson delivered to a subagent has its own).
- Wordings: a wording variant the agent checked as meaning the same is adopted with the endpoints the hook decides with (TypeSafe Jev when the API key is set, then the local model). It used the local model's URL only, so with a key and no local model the adoption failed ("connection refused") and a wording measured on Jev was never adopted.

## 0.9.8 — init says when Codex already has shikii

- `shikii init`, Codex: when `~/.codex/config.toml` already registers shikii with the same command and args init writes, and nothing else (after init in another project; the way it is written does not matter), init now says "shikii is already registered" instead of "kept the existing MCP settings; if they do not register shikii, add" with the block.

## 0.9.7 — moving the project folder needs no fixing, and your settings files stay as you wrote them

- Moving or renaming the project folder: nothing to fix by hand any more. The next request's hook (and `shikii --init`) reconnects the project at its new path by itself and says so once. The records inside `.shikii/` keep the name the store got when it was first opened (the name 0.9.6 used), and shikii never moves or renames them. Each store has a random id (`records/store-id`); shikii reconnects a store only when this machine's index names it by that id and by the same folder (device and inode), so a move on the same disk is followed. A copy is not taken over (its records keep going to the original), and the hook asks once per session whether to make it a project of its own with `shikii --init`. A move to another disk, or a `.shikii` brought from an archive or another machine, cannot be told from a copy: the hook says shikii is not running there, and `shikii --init` makes it a project of its own with its wiki and records. A `.shikii` at the very path it was initialized at is that project.
- Update from 0.9.6: the update (`hook install --yes`, which `shikii update` runs last) gives every project registered on this machine its store id, folder and store name once, so a move after the update is reconnected by itself. A store moved before the update is not (the index 0.9.6 wrote cannot tell the move from a copy); the hook says so, and `shikii --init` there keeps its wiki and records.
- An older shikii on the same machine: when an older shikii registers a project again, its entry is left alone, and the hook tells the agent once per session to update every shikii on the machine and reopen the sessions that use it. The update's output says so too.
- Wiki sources: a new source's id is the hash of its content alone, so the same evidence has the same id wherever the folder is. Ids captured before 0.9.7 still check against the current path or a path the store had before.
- Scoring: scores given before a move still reach the next scorer as examples of the person's corrections.
- Page: one page per project, decided by a lock the page holds while it runs (`~/.shikii/agent/pages/<id>.lock`) instead of by how fast it answers. A slow page no longer makes the hook start a second one, and a second `serve` of the same project (also under another case spelling on a case-insensitive disk) stops without opening a port. A page the hook started checks every minute that its store is still there and that the page record still names it, and stops when not.
- HTTP limits: while a calibration holds or waits for its lock, replies that have not started writing are not cut by the 2-minute write limit (the server extends it every 20 seconds). A reply that started writing, and every reply while no calibration runs, keep the limit. `shikii-readout` bounds the time to read a request to 1 minute.
- Your settings files (`.mcp.json`, `opencode.json`, `~/.claude/settings.json`, `~/.codex/hooks.json`, `~/.codex/config.toml`): shikii writes into the file itself instead of replacing it, so symbolic and hard links, permissions, owner, ACLs and extended attributes stay. A file it cannot write (read-only, an ACL, an immutable flag) is refused by name, and init shows what to add by hand and goes on. A failed write puts the earlier content back.
- Codex `config.toml`: read with a TOML parser (TOML 1.1, with a leading BOM). Every change is read back and kept only when Codex can read the result, shikii's server is there exactly once (or not at all after removing it) and every other setting is unchanged; comments and order stay. A file that cannot be read is left alone, and init gives the reason and the block to add.
- Broken JSON settings are not rewritten: something after the object, a top level that is not an object (`null`), a shikii entry that is not an object, bytes that are not UTF-8, or an unpaired `\u` surrogate (Go's reader turns these into U+FFFD, which changed values or merged two keys into one) stop init, and uninstall leaves the file as it is. A file that writes U+FFFD itself is read as before.
- Older forms are told, not rewritten: Codex's shikii server in the form 0.9.1, 0.9.2 or a 0.9.3 build wrote is left as it is, and init and the update show the block to write instead (reopen Codex afterwards). Only the current form whose binary is gone is pointed at this binary. A section an older version added to `AGENTS.md` is left too, and init and the update say which lines to remove by hand; shikii never reads or changes `AGENTS.md`.
- Notices for the agent: the organizing before work and the reflection request come in full on the session's first request and every 8th time, and in between as a short form with the same commands, fields and conditions, which is enough to submit. When a step is skipped, the end-of-turn check repeats the exact steps; a turn that only read or answered is not stopped. The organizing notice says to read the query result before submitting. The moved and copy notices ask the agent to tell the person in its final reply, and the copy notice comes once per session.

## 0.9.6 — lessons from long-lived pages arrive again, and shorter notices

- Security, the page's HTTP server: it had no time limits, so where the page can be reached a client sending headers or a body very slowly could hold connections and resources. Every serve path now bounds the request headers (5 s), reading (30 s), writing (2 min), idle connections (60 s) and header size (64 KiB). Answering on the page and the wording routes (which wait for or run the calibration, and a background tune can hold it up to 30 minutes) extend their own write limit, so a long calibration does not cut their reply. `shikii-readout`, which ships with shikii, now bounds its request headers too.
- Hook and MCP, shorter texts for the agent: the notices added to every request (organizing before work, wrapping up the reflection) are about a fifth shorter, and the MCP instructions and tool descriptions lost their repetitions (the `project` field's description was repeated in all 8 tools), with the same instructions. The reflection notice no longer asks to resend with `complete:false`, a field submit refuses.
- Hook, lessons: a page that kept its earlier sources over many updates passes 16 sources, and a delivery record allows at most 16 per quote, so saving it failed and that request got no lesson at all (hook.log: "a memory delivery needs a request, quotes, sources and a version"). A quote now carries at most 16 source ids (a correction's source first), and the lesson arrives.
- After moving the project folder, the lessons delivered before the move were dropped when read (each line still names the old path), so the reflection asked to assess none of them and the effect counts went to zero. The file already belongs to one project by its name; lines are no longer compared by path.
- Status: truths that `shikii calibrate` saves after asking the model again with an earlier truth's text (source `replay`) were counted as answers by the person; one run turned 2 into 13. They are no longer counted as the person's work.
- MCP: a decision made through MCP started from inside a project (`--store .shikii`, Claude Code and OpenCode) looked up the page under "." and could start a second page for the same project. It now uses the project's absolute path, like the hook.
- `shikii init`, Codex: when `~/.codex/config.toml` mentioned `mcp_servers` anywhere (a server of your own, or only a comment), init did not add shikii's server and said it "kept the existing MCP settings", so Codex had no shikii tools. It now adds `[mcp_servers.shikii]` next to your own servers, and leaves the file alone when shikii may already be defined (in any quoting or escaping, with comments or CRLF lines) or `mcp_servers` is an inline table; then it shows the block to add by hand.
- MCP and the page: decisions they make for the wiki (where a new lesson goes) used the hook's fixed model URL (`http://127.0.0.1:8080`) instead of the `--local` / `--hosted` they were started with. They now use the given URLs.
- Wiki: a page over a text limit was refused with "wiki lesson exceeds the text limits". The refusal now names the field, its size and the limit, and says to shorten it or move older parts to a new page linked with `related` (long-lived pages grow by a section per update; a real one reached 15,838 of 16,384 bytes of body).
- Wiki: updating a page by id without its lesson now says to send the lesson, title and applies_to again, instead of "reviewing a source without a lesson accepts only source ids".

## 0.9.5 — the wiki after moving the folder, and the knowledge page while an agent works

- Wiki, after moving or renaming the folder: a source record's id holds the path it was captured under, so every source captured before the move could no longer be read (`wiki query`) or cited when revising its page ("the hash of the saved source record does not match"), and each revision needed the same evidence captured again. The recaptured copy then sat beside the old id on the page, because a revision keeps every earlier source. A source a page already cites is now checked by the hash in that citation, so it stays readable and citable; a source no page cites is still refused. When the same evidence was captured again under the new path, the new copy takes the old id's place. `shikii wiki lint` reports `source-from-other-path` only for a source captured under the old path that no page cites yet (it cannot be checked, so it is left out of the sources waiting to be sorted instead of making every wiki query fail; capture the same evidence again to use it).
- Page, knowledge: opening the knowledge page while an agent was working could fail with "the wiki cursor does not match the search terms, project or revision". A long list is read in parts, and the cursor for the next part held a hash of the whole reply, including the conversations waiting for reflection, which grow by one with every agent turn. The hash now covers only what is split into parts (the pages, or the search candidates). When a page does change while the list is read, serve answers 409 and the page reads the list (and a source) again from the start, up to 3 times, then says in plain words that the knowledge kept changing.

## 0.9.4 — plain words when the answers cannot be told apart yet

- Page: after an answer, when the answers cannot be told apart yet (a higher probability goes with "no", or every truth is on one side), the page now says so in plain words instead of "the line could not be drawn" with the English fitting message (`fitted slope is not positive`, `need both positive and negative samples`). The answer was always saved. For the questions shikii asks in the agent's turns, the note now says the AI will try other wordings and that there is nothing for you to do, instead of asking you to review the question or model; for your own questions, where nothing tries other wordings, it says that rewording the question is what lets the AI decide alone. When every truth is on one side, the note says there is only one kind of answer so far and that it tries again once the other answer appears.
- `shikii calibrate --write --force`: when no line fits at all (every truth on one side, or a higher probability goes with "no"), it is refused like any other refusal instead of writing an empty calibration block over the model's line.
- `shikii calibrate --labeled`: a yes/no question's truth in the file must be `"yes"` or `"no"` (or JSON `true` / `false`). Any other string (`"Yes"`, `"true"`) used to count as "no"; it is now an error that names the row.

## 0.9.3 — Codex across projects, one conversation per request, and plain-word notices

- Codex MCP, one shared server: Codex reads shikii's MCP server only from the shared `~/.codex/config.toml` and starts it in the folder its background service started in. The form init wrote (`args = ["mcp", "--store", ".shikii", ...]`) stopped before the handshake when that folder had no shikii project ("no spec (*.yaml) in .shikii/decisions"), and an absolute store made every session use one project. Now `shikii mcp` always answers the handshake and the tool list, even without a project, store or specs; every tool takes `project`, the absolute path of the agent's working folder, and uses that project's `.shikii/` for the call (only projects initialized on this machine whose store passes the usual checks; others are refused with a tool error). Without `project` it uses the store it was started with (Claude Code and OpenCode, unchanged), and without one the tool error says to pass `project`. init writes Codex's registration as `command = <this binary>`, `args = ["mcp", "--local", "http://127.0.0.1:8080"]`, and init and the update rewrite the blocks 0.9.1 and 0.9.2 wrote to it. A block a person edited is left alone; when it names one project's store by an absolute path, the update says so and suggests `args = ["mcp", "--local", "http://127.0.0.1:8080"]`. The MCP instructions and the skill tell agents to pass `project`.

- Codex MCP server: the update and init point `[mcp_servers.shikii]` at the running binary's path (as the hooks do) when the block is still exactly what shikii wrote and its command is the bare name `shikii` (0.9.1 and earlier) or a path that no longer exists. Codex started from a desktop app may not have `shikii` on its PATH. A block a person edited, another existing binary, or two shikii blocks are left alone. The PATH lookup is only a fallback when the binary's own path cannot be read.
- Page and hook, words: texts that count or keep every truth (the learning count, the wording match, "on hold" and "failed" when setting the point, "ask the AI again", the how-to guides, the wording notices of the hook) no longer call them "your answers", since truths sent by the agent and from results are counted too. "Your answer" stays only on a card the person answered and on Answer. The Japanese wording notices name the question by its title on the page instead of its id and the candidate's name, and no longer use the inner word for a decision.
- Page, learning count: the number of truths shown for each question (`keys[].n` in `/v1/status`) is now the number the AI's point is set from: the newest truth per conversation, from people and results only. Before, it counted every label, including the machine's own (context, judge) and each re-answer of the same conversation, so it could read "enough" while no point could be set.
- Hook, notices about the AI deciding alone: the end-of-turn notices (enough truths with one answer only, the point was set, the answers could not be told apart) name the question by its title on the page in English and Japanese, not by its id. The Japanese text uses the page's plain words instead of the inner words for decisions, lines and spot checks, and gives the counts per answer by the page's answer names.
- Hook, wording notices (English): the question is named by its English title, and the new wording is shown by its question text instead of the candidate's internal name.
- Skill: the examples in `references/guards.md` (forbidden words and the words a commit body must contain) are in English, so an English setup reads no Japanese there.
- Reflection, `left`: a submit that only assesses a lesson delivered to a subagent now says what is left for the parent conversation (the delivery has its own id). When shikii cannot work out what is left, the reply says so in `left_error` instead of dropping `left` as if nothing were left.
- Wiki, corrections: a refused `correction` now says why. A correction must quote the person's reply in a conversation the hook recorded; a captured source (even `kind: "human"`) is refused with a line saying to save the lesson without `correction` and cite the source, which is what an agent without hooks can do. The check itself is unchanged.
- Tune, claim drafts: a run for a project named through the MCP server (Codex: the server runs in another folder) now finds the drafts in `wiki/patterns/` by paths relative to the project folder, as a run from the project folder writes them, and adds its evidence. Before, it did not find them and wrote the draft again over the earlier evidence and the person's notes.
- Tune: a run tuned with a relative spec path (for example `shikii tune .shikii/decisions/x.yaml` from the project folder) saves `spec_path` as an absolute path, so the page and the hook can adopt it when they run from another folder. A moved project folder is still followed as before.
- Wiki sources: the long text of a conversation (`originals`, up to 2 MB) that does not fit in one reply now comes in parts with `original_part` (`id`, `from`, `to`, `bytes`, `json`) and `next_cursor`, like a long captured source. Before, it came whole in one reply, far over the reply size. The `json` pieces joined in order are the JSON of that conversation's originals.
- Hook, the other lines for the person: the unsure line and the end-of-turn lines for "changes outside what you asked" and "not finished" now name the question by its title on the page (as the other notices do since 0.9.3) and give the AI's confidence as a percent instead of the spec id and `p(yes)=0.10`; the Japanese lines and the waiting-answers line use the page's plain words. The context for the agent keeps the id and p.
- `shikii status`: the count on each (model, wording) line is now the page's learning count, the truths calibration uses (the latest per input, from people and results only), instead of every label; machine truths and a re-label no longer raise it. The line shows one number: `3  collecting (min_n 50)` instead of `6  collecting (3/50)`.
- Page tests: the check that counted truths are not called "your answers" is now an allowlist over every dictionary text (only the texts about the person's own answer may say so), so a new text cannot slip past it.
- Requests: only a bare acknowledgement (a fixed list such as "ok", "yes", "go ahead" and their Japanese equivalents) is attached to the previous request. Before, anything under 40 characters was, and Japanese requests are short: a Codex session's 19 requests over two days became one conversation, so reflection almost never ran. A short request with content ("merge main", "fix it") now starts its own conversation; the previous request is still passed as context. The previous request's done-as-asked outcome is still settled only from the person's message by fixed rules: a restatement means not done; a different message of 40 characters or more means done (partial weight); an acknowledgement, a short message ("no", "2", a correction) and the in-between settle nothing.
- MCP without --store (0.9.3 audit 2): a server started without `--store` or `--specs` (Codex's shared registration) has no start project, so a tool call that forgets `project` is refused instead of landing in whatever project the daemon's folder is. Registrations that name the store (Claude Code's `.mcp.json`, OpenCode) keep using it. The English line notices name answers by their names on the page and no longer say "act".
- Request grouping: whether a message continues the previous request is decided by the agent, which knows the conversation and its language, in its pre-start organizing: `continues_previous` in `shikii hook plan submit` is `true` when the message only continues or answers the previous request (an acknowledgement, a go-ahead, a short follow-up on the same work), `false` when it is a new request, and left out when unsure. The hook still decides first with the acknowledgement list, and the organizing corrects that in either direction, for the same session and turn only. A continuation is attached to the previous request and a new request stands alone; either way the previous outcome is settled by the fixed rules on the person's message, so `continues_previous` can neither erase a restatement nor make a "done" truth. Settling the previous outcome waits for the organizing, this turn's Stop or the next request, whichever comes first; an organizing that arrives after the Stop judged the turn does not regroup it. The organizing is the agent's hypothesis and only decides the grouping, never a truth. Without an organizing (agents without hooks, or no submit), the acknowledgement list decides as before.
- Request grouping, a session closed mid-turn: the previous request's outcome that waits for the organizing, the Stop or the next request is no longer left unsettled when none of them comes (the session was closed or killed mid-turn). Once it has waited 30 minutes, or its session record shows the turn moved on, the next hook in the same project (any session's request or Stop) or a reflect query (`shikii reflect query`, MCP `shikii_reflect`, `/v1/reflect`) settles it with the hook's provisional grouping and the same fixed rules, once. Each waiting outcome keeps a small marker next to its session record, so only those records are read; the sweep takes one session's lock at a time without waiting, reads the record again inside it, and a session that comes back later finds the outcome settled and adds nothing.
- Outcome truths once: an outcome truth (source `outcome`) is written under a lock on the spec's labels and only when the same truth for the same trace is not there yet, so a hook that proceeds without the session lock after waiting 2 seconds, or one that retries after a failed save, cannot add it twice. A different truth for the same trace (a kept change later reverted) is still written.
- Real-agent check fixes: a restatement is compared with the previous request as the person wrote it, not with the text grouped from several messages, so grouping can no longer erase its "not done" truth. The organizing notice and the skill say that a message asking for any work, even a short addition, is a new request (`continues_previous` is only for an acknowledgement or a go-ahead). `wiki ingest` errors say what is wrong (the JSON error on the CLI, the missing field on MCP).
- Request grouping, turns without an organizing: Claude Code does not organize turns that change no files, so a short acknowledgement outside the fixed list (a polite "OK" or "let's go with that" in Japanese) stayed a conversation of its own. When the person's message is short (under 40 characters), not a bare acknowledgement, and nothing was submitted for the turn, the Stop now stops once and asks only for `continues_previous`, with the minimal `shikii hook plan submit` JSON to pass (agreed and open as `unknown:true`). The turn is judged at the Stop after that block, with the grouping the agent gave (or the list's, when none came). Other turns are not stopped, and a second Stop is not stopped.
- Restatements of older requests: the organizing can name the earlier request a message restates, with `restates` (a turn id from the recent turns `hook plan query` returns, `history:<id>:user`). shikii compares the message with that request's own text by the same fixed rule (similarity 0.6 or more: that request was not done, weight 1; otherwise nothing), and the previous request is then not counted as done. A turn of another session, an unknown turn or a request that already has a truth is ignored and the usual comparison with the previous request applies, so the agent can neither make nor erase a truth. Before, a restatement of a request older than the previous one gave it nothing and gave the previous one "done".
- Re-check fixes: messages attached to the previous request no longer take their own place among the recent turns that `hook plan query` returns, so `restates` can still name a request asked several acknowledgements ago. The plan submit receipt says how the message was grouped (`grouping`), since `recorded` is about the decision only and a minimal organizing answered `recorded: false`.
- `restates` reaches any earlier request: there is no limit on how far back. The agent names the turn id of any earlier request of this session (from `history:<id>:user`, or one it saw earlier in the session), and shikii looks that request's own text and done-as-asked decision up in what it recorded for this session and project (requests that left the recent turns are kept in the session record, never shown to the agent, for the session record's 7 days). `hook plan query` still returns only the recent turns. Before, a request more than 4 requests back was out of reach and the restatement gave the previous request "done".
- Turns that were blocked are judged (0.9.3 audit 5): a turn whose Stop asked for `continues_previous`, or that the person's check stopped, is judged by the Stop after the block, or at the next request if that Stop never comes (the person pressed Esc, the session was closed). Before 0.9.3, a turn stopped by the person's check was never judged. `restates` is not used for a message under 40 characters (repeating "commit" no longer marks an earlier finished request as not done), and the minimal JSON in the block now says `continues_previous: false` and "on standard input", so copying it does not attach a real short request.
- `shikii uninstall`: removes what shikii put into the agents and keeps the data. Without `--yes` it lists what it would remove and changes nothing; with `--yes` it removes shikii's hooks from `~/.claude/settings.json` and `~/.codex/hooks.json`, the `[mcp_servers.shikii]` table from `~/.codex/config.toml` (in any form, with its sub-tables and multi-line values; every other line, the file, a link to it and its permissions stay; a read-only file is left), the shikii entry from each registered project's `.mcp.json` and `opencode.json` (also in a registered project whose `.shikii/` was removed), and the skill folders `~/.claude/skills/shikii` and `~/.agents/skills/shikii` (a link or a folder that is not shikii's skill is left alone), and stops the pages the hooks started (only a pid that still runs `shikii serve` for that project). Each project's `.shikii/`, `~/.shikii/agent`, `AGENTS.md`, `CLAUDE.md` and the binaries are not touched; the last lines list the kept data and print the `rm` command with the running binary's and `shikii-readout`'s paths. A settings file kept elsewhere through a link (`~/.claude/settings.json`, `~/.codex/hooks.json`, also for `hook install`) is written where it points and keeps its mode. When a part of shikii's cannot be removed (a read-only `config.toml`, broken JSON), the run fails and says to remove it by hand before the binaries. A hook whose binary path has a space is written in quotes (before, the shell ran only the part before the space, so the hook never worked), and uninstall removes that hook in both forms. Run through a link, the `rm` command also names the binary it points at and the `shikii-readout` next to it. Running it again changes nothing.
- Late judgments (0.9.3 audit 6): a judgment made at the next request uses the reply the turn's first Stop kept (never the previous turn's), and it does not recheck the person's checks or the rituals, so a tree that passes at the next request is not counted as fixed before the turn ended. A long message that the person's check stopped is not recorded as a short message whose grouping was asked for. Once the Stop after the block has judged a turn, a completion notice whose Stop never comes does not get it judged again. Requests that leave the recent turns no longer keep the agent's reply.
- Skill: SKILL.md says how to uninstall: run `shikii uninstall` to list what would be removed, run it with `--yes` only after the person agrees, keep the data, and pass on the printed `rm` command instead of deleting files by hand.

## 0.9.2 — Nothing written into your AGENTS.md, wordings adopted by the agent, and a lighter page

- Page, lighter to read: the Answer card has a short title, what to read, the question once above two answer buttons that look the same until you answer, and the AI's guess, "same as the AI" and "ask the AI again" folded under "See the AI's guess" (keys 1-9, Enter and → still work). The preface "from your answer the AI learns ..." is gone from the shipped questions (existing projects keep their copy in `.shikii/decisions/`), and the shipped questions now have English text, so the English page no longer shows the prompt for the model. On Answer, a new wording asks only "does it mean the same?" (or keep / undo); the numbers, candidates and the form stay on The AI. With nothing waiting, Answer says only "Nothing for you to do right now".
- Page, Knowledge: one screen for looking things up, with a search box, only the "always" rules (plus "See all rules"), each rule listed once, scenes with one page grouped under "Other", the text beside the list, and Markdown marks shown as plain text. The delivery counts moved off this page.
- Page, words and sizes: internal words (decision, calibration, line, band, audit sample, cannot separate, spec ids, commands) are replaced with plain words in both languages, following a glossary checked by `web/scripts/test-glossary.mjs`. No text on the page is smaller than 12px (checked on the shipped CSS). The AI page opens on what the AI did when nothing waits for you, says when there is nothing for you to do, and folds the review numbers behind one sentence. Each page says in one line what it is for, and the how-to guide talks about the open page.
- Knowledge: an article's last update (the order on the Knowledge page and the "new" mark in the rules panel) now comes from the save time in the wiki's record (`log.md`), not from the article file's time. Before, copying the wiki to another machine set every file's time to the moment of the copy, and every rule got the "new" mark. The file's time is used only for articles missing from the record. Article reviews (`maintain`) do not change the article and are not counted.
- Moving or renaming the folder: store names and the `.shikii/project.json` marker come from the project's path, so a move alone silently stopped the hook, and fixing only the marker silently left the wiki empty. Before a request, the hook now tells the agent "shikii is not running" with the old path when the marker still names a path that no longer exists, and names any wiki store left under the old path's name (once per session). When the old path still exists (a copy), it stays silent as before. `shikii wiki lint` reports a leftover store as `other-path-store` and a source captured under the old path (its id contains the path, so it can no longer be cited) as `source-from-other-path`. The fix is in the habit guide's references/wiki.md and in the guide.
- Answer (Japanese): the "should the AI have asked before starting" card now asks whether you wanted the AI to check with you first, with the buttons "I wanted it to check" and "Going ahead without checking was fine" (the old wording asked people to judge the AI and was hard to answer). Only the displayed text changed, so earlier answers and lines still apply. Built-in questions are copied only into projects that lack them, so in an initialized project edit `display` in `.shikii/decisions/needs-plan.yaml` by hand.
- Answer (Japanese): the "were the changes within scope" card now names what it asks about (the files the AI changed), says what the AI learns from the answer, and its buttons read "all were asked for or needed" / "it also changed files I did not ask for". Displayed text only.
- Wording: when a candidate wording matches people's answers better than the current question, the agent, not a person, checks whether it asks the same thing and, when the person's language is not English, translates both into it. Before the next request the hook asks once; the agent passes `same / unsure / different`, any translations and its reading of the difference to `shikii hook variants check`. With same, shikii adopts and calibrates it at once, tells the person (with the translations) at the end of the turn, and the page offers "keep it / undo" (`POST /v1/tune/review`; undoing renames the adopted file to `.reverted`). With unsure, the person is asked with the translations and the difference; with different, nothing is adopted. Answer shows a wording only when there is something for a person to do. Before, a person had to read two English texts and choose.
- English: everything shipped is now in English, comments included (Go strings and comments, tests, scripts, the skill and its references, text sent to agents, CLI and MCP text, comments in the page's components, the repo's wiki and samples). Documents that were only in Japanese (architecture, bench, model-comparison, decision-ops-framework, why-shikii, audits, examples, integrations) now have the English version under the original name and the Japanese one as `.ja.md`. Japanese stays only in the Japanese side of person-facing text (display.ja, the page's ja.js, the Japanese part of terminal notices), the Japanese README, guide and CHANGELOG_ja, words matched against Japanese input, test inputs that exercise Japanese handling, and the text that builds an article's body. Nothing is written to AGENTS.md any more (see AGENTS.md below); init and the update remove the marker-delimited section an earlier version wrote.
- Fixes from the English-setting audit: the fixed words in a wiki page's file ("Applies when", "Sources" and so on) are English; pages written with the earlier Japanese words are still read and can be updated (they do not become changed pages). The scene limit is 48 characters instead of 24 (natural English scenes were refused), and a too-long scene says its length and the limit. The preface of the pre-start organizing is English (the page also removes the earlier Japanese one). The Stop block also carries "write rules, tests and procedures you made to the wiki". The meaning check is asked again on a later day if no check arrived, and when the agent said "same" but adoption failed, the person is told why. The English "could not decide" notice carries the agent's view of the difference. The notice and the Stop block show by example that agreed and open are objects, not arrays. `shikii --init` run at the same time no longer breaks the skill copy (it takes a lock).
- Moving memory: when an agent's memory is moved into the wiki, the original memory files keep their bodies; only one line pointing at the article (`canonical: .shikii/wiki <page_id>`) is added right after the frontmatter (before, a project-only file's body was replaced with that line). `MEMORY.md` keeps its lines and gets the article ids. The skill, the hook's notice and the guide say so.
- Codex (0.9.2 audit): the end-of-turn block and the text before a request were confirmed to work in Codex 0.164. The Codex note at install now says to trust the hooks again with /hooks whenever hooks.json changes, because Codex skips untrusted hooks without a word (before: "once"). The planning notice says the JSON goes on standard input. Codex's MCP server is written with the binary's absolute path, like the hooks. The docs' timeouts (15 seconds, Stop 20) and the Codex contract line were corrected.
- Update note: 0.9.1 and earlier read wiki articles written by 0.9.2 (English fixed words in the article file) as changed and refuse every save to the wiki. Update every machine that uses the same wiki to 0.9.2 or later (the note at the end of the update, the README and the guide say so).
- AGENTS.md: shikii no longer writes into a person's AGENTS.md. init and the update remove only the marker-delimited shikii section an earlier version wrote and keep the rest and the file. Instead, the skill is also put in `~/.agents/skills/shikii` (read by Codex), and the MCP instructions now start with "truths come only from the person or a checked result; never call shikii_label with your own judgment" and "write rules, tests and procedures you made to the wiki". In checks with real Codex and OpenCode 2.1.4, Codex with hooks and OpenCode kept the habits without the section, and Codex without hooks wrote to the wiki without it once the skill was in `~/.agents/skills`.
- Cursor: no longer supported. init does not write `.cursor/mcp.json` (a file written by an earlier version is the person's file and is left as it is). The docs no longer mention it.
- Checks: `scripts/check-english.py` (`make check-english`, also run in CI) fails when Japanese appears outside the Japanese versions, ja.js, testdata and `scripts/japanese-allowlist.txt` (a line limit per file).
- Habits: the habits no longer depend on a section in each project's AGENTS.md. The hook's request says everything the agent needs at the moment it is needed (the wording check included), and the skill and the MCP instructions carry the rest; updating removes the section an earlier version wrote (see AGENTS.md above).
- Wording: the hook reads the highest version of a question (`<id>-v<N>.yaml`). Before, it read `<id>.yaml` directly, so adopting a wording did not change the hook's four questions.
- Docs: the guide's update heading now reads "Updating from 0.8 to 0.9 (0.9.0 or later)", matching the note that 0.9.1 changed to "0.9.0 or later".
- Tests: pressing a rule in the rules panel scrolls to the article even on a wide screen, and pressing from other panels such as the inbox does not. The test that the reflection request carries no original text now also checks that the request and the ids of the conversations to review appear (before, it passed when the text was empty).
- Fixes from the translation audit, guards: `shikii guard enable` no longer refuses a forbidden-words check whose word is part of the English positive example (such as `his`, `is` or `line`); the words are taken out of the example first. When a check stops a turn, the terminal line and the reason (also shown as the last stop on the page) carry the Japanese again when the person's language is Japanese, as in 0.9.1.
- Fixes from the translation audit, checks: `scripts/check-english.py` also catches Japanese punctuation and brackets, full-width symbols, half-width katakana and rarer kanji, looks at new files Git does not ignore yet (so a local run sees what CI will), and makes each limit in `scripts/japanese-allowlist.txt` exact: a file with fewer Japanese lines than its limit, or a listed file that no longer exists, fails until the list is corrected. `scripts/test-check-english.py` tests the check and runs first in `make check-english` and CI.
- Fixes from the translation audit, release and docs: the release archive bundles README.md as well as README_ja.md, and its install text points at "Requirements" in README.md. The Japanese integration docs link the Japanese versions of mcp and readout, and the guide no longer calls the English references/review.md Japanese.
- Tests from the translation audit: a wiki store written by the real v0.9.1 (`internal/notebook/testdata/v091`) is read as unchanged and can be updated; the preface Go writes before the pre-start organizing is the one the page removes; the texts keep `shikii wiki classify`, `handoff_write`, `lesson:<id>` and the guard id; Claude Code's language setting written in Japanese maps to ja; documents in Japanese link the Japanese version of a document when there is one.
- Wording after moving or copying a project (0.9.2 audit): a measured result (`wiki/runs/<run>.json`) keeps absolute paths. When it is read, its run page and the paths of the question and the adopted version are now rebuilt from the wiki it was read from (only paths that were inside the store the run was written in; a question kept elsewhere with `serve --specs` keeps its path). Before, after a folder was moved the agent's adoption was used but not saved, so the person was not told and could not undo it (undo on the page returned 500); in a copied project the adoption wrote a new version into the original project's `decisions/` and wiki.
- Wording: the agent's adoption (`shikii hook variants check`) and the page's adopt and undo (`/v1/tune/adopt`, `/v1/tune/review`) take a lock on the run (a `.lock` file next to its json). While one adopts a run, the other is refused (409 on the page) instead of adopting it a second time.
- Wording: with the English setting, the notice that a wording was changed shows the current and the new question (shortened to 120 characters), not only the candidate's name.
- Wiki: saving a page written by 0.9.1 again with the same content, or classifying it again with the same kind and scene, is no longer refused with "an immutable wiki source or revision has changed" (the revision file holds the same page with the earlier fixed words and is kept as it is).
- AGENTS.md: removing the section from a person's CRLF file that an earlier version had added with LF no longer leaves one stray blank line.
- Page (0.9.2 audit): a new wording the AI could not decide on, or switched to on its own, now shows on Answer even when no card waits for that question. The page reads the wording state of every question you answer (one request per question), counts each box in the marker on "Answer" and in "remaining", opens on Answer when one waits, and the AI page's list says the question waits for your check instead of "nothing for you to do".
- Page, phones (0.9.2 audit): the answer bar sticks to the bottom again on phones. It now holds only the answers (two to a row), skip and the folded guess; the question is shown at the top of the card instead, so the stuck bar takes about a sixth of the screen.
- Page, text size (0.9.2 audit): `code` inside smaller text is at least 12px (it was 11.7px inside 13px text). The size check accepts em only at 1 or more, and max(...) only with a px or rem part that holds 12px by itself.
- Page, words (0.9.2 audit): the Answer explanation also covers the cards shown now and then to check; the fold of the wording box uses the same names as the box ("wording until now / from now on" after the AI switched); the fields for writing a rewording have visible labels; rewording names (such as unasked-first) are only small secondary text after a plain label.
- Checks (0.9.2 audit): the page checks now catch the answer keys (number keys, → for skip, Enter sending the AI's guess even when it is not the first button) and what the wording box sends (keep, the run, meaning_same, the note). The glossary check also reads the shipped questions' display texts and knows band, line, threshold and turn, and components may not show words of their own (an allowlist: every word a person reads comes from a dictionary). The shipped "did it finish" question now says "you" and "this time" in both languages.
- Wiki sources: a source (`wiki capture`, MCP `shikii_wiki` capture) has no size limit of its own any more (it was 32 KiB of content and 64 KiB of JSON). A long memory file is captured whole instead of being split by its sections; only the store's line limit (4 MiB) still applies.
- Reflection and the wiki listing: a pending source is shown by its head (title, reference, version, `content_bytes` and the first 1500 bytes of the body, with `content_cut: true` when cut) instead of its whole body, so a long source does not fill the agent's context every turn until it is sorted. `wiki query <source id>` still returns the whole body.
- Long sources (0.9.2 re-audit): `wiki query <source id>` returns a source longer than one reply (60 KiB) in parts, with `observation_part` (`id`, `from`, `to`, `bytes`) and a `next_cursor` that continues inside it; the parts join back into the body. The Knowledge page reads every part and shows the whole body. The hook before each request checks the hash of cited sources while streaming them instead of holding them in memory (the hash values are unchanged). 0.9.1 and earlier cannot read a source over 64 KiB, which is one more reason to update every machine that uses the same wiki. `scripts/check-english.py` also reads files that contain a byte that is not UTF-8.
- Truths through MCP (0.9.2 behaviour check): a truth sent with `shikii_label` is always recorded with `source: mcp`, whatever `source` it names (any spelling the JSON decoder reads as `source`). Before, only an empty source was marked, and OpenCode passed `source: "ask"`, so its own judgment was recorded as a person's answer on the page. A truth with `source: mcp` still counts as a truth: it takes the decision off the Answer page and counts for calibration, so the agent must send only what the person said or a checked result. The page shows it as the answer the agent sent, not as yours, and does not count it among the truths you decided. Arguments that are not a JSON object are refused instead of passed on unchanged.
- Reflection (0.9.2 behaviour check): the receipt of a submit lists in `left` what is still to do for the conversations it named (provisional scores, wiki sorting, delivered lessons to assess). `complete` still only says every item was saved. Before, a wiki-only submit came back with nothing more, and Claude Code stopped while the Stop hook asked again every turn.
- Wiki capture errors (0.9.2 behaviour check): `shikii wiki capture` errors speak of capture (not ingest) and name the field that is wrong (missing `version`, an unknown `kind`, an unknown field). The skill shows how to capture a long file whole with a script.
- Reflection texts (0.9.2 re-check with real agents): a `left` line for provisional scores says to send reviews with the agent's own truth (yes, no, or unknown when it cannot tell; a provisional score, not the person's answer). Claude Code had read them as the person's answers and never sent them. `correction_result` on a lesson that is not a delivered correction is refused with the field named, and an unknown wiki source id is named in the error.
- Provisional scores: a score sent for a decision that already has a truth is refused with where the truth came from (for example `source outcome`) instead of "a person answered".
- Skill: the skill (SKILL.md, wiki.md, review.md) says not to add duplicate wiki pages: one page per topic, update the page that already covers it with `id` (even under other words or another scene), and merge two pages on one topic into one with `replaces`.

## 0.9.1 — Three pages: Answer, Knowledge and The AI

- Page: the per-question menu on the left and the summary bar at the top are gone. The switch at the top has only "Answer" (with a count of the decisions waiting for you), "Knowledge" and "The AI". On first open it starts on Answer when something waits for you, otherwise on Knowledge, and the page you picked opens next time.
- Answer: what waits for a person across the four questions you answer is merged into one queue and shown one card at a time. The question appears at the top of the card and above the buttons, and the button bar sticks to the bottom of the screen (long conversations no longer push the buttons out of view). Bands, model marks, number cards and filters are not shown. Questions only the AI answers, and records whose truth comes from results, are not shown. Only when a new wording waits for adoption does this page ask whether it means the same. The keys (1-9, Enter, →) work only on this page.
- The AI: one line per question with how far it has learned; pressing it opens that question (progress, the last calibration, the lane switch, reviewing and changing past answers, wording candidates). The lessons delivered and the routine, the guards, the decision model and how often it waits for a person are here too. The cluster of model and count pills beside the question title, the three number cards, the project and kind filters and the one-by-one / list switch were removed.
- Section headings sit in a light grey band with dark bold text and a green bar, so they no longer blend into the items below.
- Lesson delivery: a subagent (Claude Code's Agent tool) now gets lessons chosen by the task its parent handed it. A hook just before the Agent / Task tool (`PreToolUse`, `shikii hook agent-task`) keeps the task text and the subagent type, and when the subagent starts (`SubagentStart`) the oldest kept task of the same type is used. When a task is kept, earlier tasks of the same type older than 30 seconds are dropped (subagents that were refused and never started; a task without a type counts as general-purpose). The subagent side carries no call id, so re-launching the same type within 30 seconds of refusing the Agent tool can still pick the refused task's text. Without a kept task it does not choose by the parent's request; it delivers only rules whose scene is "いつも" (or "always"). Before, lessons were chosen by the parent's request and unrelated ones reached the subagent (in this project's records, 4 of 37 deliveries to subagents helped). The update adds a fourth hook to Claude Code (not to Codex; other people's PreToolUse groups are left alone).
- Lesson delivery: history (`history`) articles are no longer delivered automatically, before requests or to subagents (in this project's records they were delivered 7 times and never used). They can still be read by searching (`wiki query`). Articles without a kind (from before the update) are delivered as before.
- Habits: when the agent itself creates or changes a rule, test or procedure (a command, a script), it writes it to the wiki in the same turn even if nobody asked, as a howto or rule page (adding to or editing the closest page). Before, the habits only asked it to save what the person corrected or decided, so procedures it made lived only in the repository and its reply. To reach agents that do not read the skill, the rule is in the skill, the once-per-session habit notice, the planning notice sent with every request, the reflection request, the shikii section of AGENTS.md and the MCP instructions (the AGENTS.md section is replaced on update).
- Reflection: `reflect submit` (MCP `shikii_reflect`, `/v1/reflect`) no longer limits how many conversations (2), items (4 provisional assessments, 2 wiki drafts, 4 memory assessments) or article reviews (2) it takes at once. The only limit left is the input size, raised from 64 KB to 1 MiB (the same as a work-record write; 64 KB filled up with one to three large drafts). When it is exceeded, the reply says to split the drafts and send the rest in the next submit. Before, the existing sources of a page being extended were counted as conversations, so a page with three or more sources could not be updated through reflection. Saving keeps the existing sources. `reflect query` still shows the oldest two conversations at a time.
- Knowledge: the `rule` kind is renamed from "Rules to keep" to "Rules decided in this project", and a panel with that name sits at the top of the Lessons tab. It lists every rule set by people or by the AI, whatever scene is picked, so rules the AI made are visible to people and none gets buried. "Always" rules come first, then the newest; rules added or changed in the last 7 days are marked "new". The hook and MCP texts and refusal messages use the new name.
- Answer: answering lowers "N left" and the count beside "Answer" at once (before, they changed only at the next 15-second reload). Answering while a reload is in flight no longer brings the answered card back from the old response. The folded section inside Knowledge is renamed "Detailed records of the articles" so it is not confused with the new "The AI" page.
- Cards: Markdown bold and heading marks in the agent's reply are removed for display (no HTML is rendered; also inside the folded previous reply). "Spot-check an AI assessment" now reads "A spot check of a decision the AI made alone", and "The AI could not assess this" reads "The AI could not decide this one".

## 0.9.0 — Look up knowledge by scene and kind

- **Update note:** articles given a kind and scene by 0.9.0 look "changed" to a 0.8 binary, and 0.8 refuses every save to the wiki (the articles are not damaged). After updating, reopen the open agent sessions (and their MCP), and update every machine that uses the same wiki to 0.9.0. The update prints this note at the end.
- Kinds and scenes of articles: an article with a lesson needs a `kind` (`rule` a rule to keep, `howto` a how-to, `criteria` criteria for a choice, `fact` a fact or assumption, `history` history) and a `scene` ("when …" in the words of the work, up to 24 characters). `wiki ingest` and `reflect submit` (CLI, MCP, HTTP) all refuse a save without them, and the refusal lists the values to use. When an update leaves them out, the previous revision's values are kept. The input shapes of MCP's `shikii_reflect` and `shikii_wiki` show both fields and their values.
- Reflection's `place` returns the scenes in use with their article counts (`scenes`, up to 30, most first), and each candidate carries its kind and scene. The agent reuses a close scene's wording.
- Earlier articles: articles made before 0.9.0 have no kind or scene. The request hook lists five at a time (id, title, lesson, when it applies, and the scenes in use) and has the agent set them with `shikii wiki classify <page ID> <kind> <scene>` (`operation: "classify"` on MCP's `shikii_wiki`). The lesson text is not changed, and the result is kept as a new revision. If the article is edited meanwhile, classify refuses (an edit is never undone by the old lesson), and the previous change reason is kept. While the wiki has an unreadable or hand-edited article, no articles are asked for; one line suggests `shikii wiki lint` instead (no block). If the agent tries to end with listed articles still unset, Stop blocks once (the built-in routine check `wiki-kinds`, shown under `rituals:` in `shikii status` and as `kinds` in `/v1/status`). The `wiki query` listing also returns how many remain and the next five.
- Reaching agents without hooks: the reply of `wiki query` starts with the unclassified notice (`unclassified_how`, `unclassified_count`, the next five), and the replies of `wiki ingest`, `wiki classify` and `reflect submit` carry what remains (left out once none remain). The MCP server instructions and the `shikii_wiki` description also describe kind, scene and `classify`.
- The shikii section of AGENTS.md (read by Codex and OpenCode) now describes the kind and scene of lessons, and says to set them within the turn when a reply lists unclassified articles. At the end of an update (`hook install`), each registered project's AGENTS.md that has a shikii section gets the new content (only when exactly one section is enclosed by marker-only lines. Markers inside a person's text are not counted, the text a person wrote around it is left alone, and no section is created in a file without one. A link to CLAUDE.md or similar is written through only when it points inside the repo; a link pointing outside, or one marker or three or more, is left alone and the reason is printed. CRLF files stay CRLF).
- Skill: the wiki guide describes how to choose and set kind and scene. The steps for moving a memory ("move the memory into shikii's wiki") give each lesson a kind and scene, preferring the scenes `place` returns. The hook text that asks for reflection adds `kind` and `scene` to its wiki fields.
- Page: the Knowledge section has "Lessons" and "Work records" tabs. On the Lessons tab, pick a scene on the left (articles without a kind and scene are under "Unclassified"); the middle lists titles by kind, and pressing a title shows on the right the lesson, when it applies, the background, related articles, the number of sources and the last update. With no scene picked, each kind shows its four most helpful lessons, and "show N more" opens the rest. A narrow screen uses one column and scrolls to the lesson when a title is pressed. The recent list of delivered lessons shows only the start of each text; press it for the whole.
- Page: "For you to look at" at the top shows only the exceptions a machine cannot decide (a lesson that did harm, a repeated correction, a guard not yet enabled). It is not built for a person to check articles one by one. The counts of searches, reviews and reflections, the tree of earlier articles, and earlier claims with their check buttons moved into the folded "The AI in detail". The inbox groups items into one per live article, with a count. `/v1/wiki` returns `lesson_meta` (each article's last update and its helpful and harmful counts), `inbox` and `unclassified_count`.
- Wiki placement truths: a draft that only restated a page's current lesson could score above a draft that really added content and was merged, and take the truth. A draft with word pairs not in the merged page's current lesson (it added content) is now compared on those pairs only, and a restating draft is compared on the whole and ranked lower (a merge that only placed a restating draft is still labeled).

## 0.8.3 — Tell the person when a line is drawn, or why it cannot be

- Wiki placement truths: a draft merged into an existing page usually has its lesson rewritten (and is often saved with `wiki ingest`), so the placement judgment got no truth; only "made a new page" outcomes were labeled, every truth was "no", and no line could ever be drawn. Now `reflect submit` and `wiki ingest` (CLI, MCP, HTTP) both record the outcome. A saved draft matches a placed one when its lesson is the same; otherwise only a merge or replacement matches, and only a draft placed within 24 hours that had that page among its candidates and whose placed lesson mostly (60% of its word pairs; space-separated scripts such as English are compared by words, Japanese by characters) appears in the saved title, lesson and body. The best-covered draft wins (the newer one on a tie), so when two drafts are placed at once, the merged one is usually labeled. When a merge keeps the page's lesson and only adds to the body, the page's own old placement record is not taken as an exact match. Placed records whose candidate pages are gone are ignored. A new page never matches loosely, so unrelated saves do not label abandoned drafts.
- Line states: once the truths reach `eval.min_n`, `shikii status` and the page no longer just say "ready to calibrate". They count truths the way automatic calibration does (the latest per input, from people and results only) and tell apart "only one answer so far" (yes/no questions only), "tried: the answers could not be separated (tried again as truths grow)" (only for the model that was tried) and "enough truths: the line is drawn automatically". `/v1/status` returns `one_answer` and `not_separable` as key states.
- The Stop hook tells the person once (a line in the terminal in Claude Code) when a line is newly drawn and when there are enough truths but no line can be drawn, with the reason. The wording depends on the question: for the question a person answers (needs-plan), the rest still asks; for the hook questions settled by results, the rest waits for results; for the wiki questions nothing is asked and lessons are never replaced silently. When answers cannot be separated, the hook questions ask the agent for other wordings; the others are tried again as truths grow. Once per question; again only when the state, the wording or the model changes.

## 0.8.2 — A README about what grows, and secret and vulnerability checks in CI

- README: the headline is now “grow your agent to fit your project”. The README is organized around what grows (it remembers what you said, never needs telling twice, follows the routine, leaves a trail, earns room to act alone), with new hero and “what grows” images generated by `scripts/gen-hero-svg.py`, and the diagrams redrawn for the routine, guards and work records. Numbers measured in this repository's own use (lesson counts, the routine, experiment tables, speeds) were removed from the README and the guides; `docs/bench.md` and `docs/model-comparison.md` keep the measurements.
- README languages: English and Japanese only. The 14 other translations still described 0.6 and are removed.
- Guides (`docs/guide.md`, `docs/guide.ja.md`) reorganized in the order a user reads it, with sections for the routine before and after work, work records, the page and every command; English and Japanese now match section by section.
- `make server` starts the local standard through `shikii up` (no more Kev-4B), and `make drift` defaults to the model name calibration is keyed by, the one the endpoint answers with (`jev-1.14.0`). `make server` builds only the Go binary (no page rebuild, so no Node).
- CI runs with read-only permissions, cancels older runs on the same branch, and caches npm downloads. A new `security` job scans the whole history for committed secrets with gitleaks (a pinned release, checked against its SHA-256; false positives go in `.gitleaksignore` by fingerprint) and runs govulncheck for known vulnerabilities in the code paths actually called.
- The security job also runs weekly (Monday) on its own, so a vulnerability found after a release shows up without waiting for the next push. `scripts/build-release.py` stops when the binaries were not built with the toolchain in `go.mod` (for example under `GOTOOLCHAIN=local`), and the Docker image builds with `golang:1.27.3`.
- Go toolchain 1.27.3 (`toolchain go1.27.3` in `go.mod`): govulncheck found GO-2026-6809 (crypto/x509 trusted compromised intermediate certificates) in the standard library of 1.27.2, which built 0.8.1.
- Work records: temporary files left by a crash during a replace are removed the next time that folder is written (only those older than a day).
- The update preview of the one-time wipe says how many work records it will remove.

## 0.8.1 — Work records, one view, and Tailwind CSS

- Work records: `shikii --init` now makes `.shikii/handoff/`, the place for files the agent keeps editing (audit reports, release steps and logs, diffs, screenshots). Read and write them with `shikii handoff list | read | write | append` or `shikii_wiki` with `handoff_list`, `handoff_read`, `handoff_write`, `handoff_append`; the person reads them on the page under Knowledge → Work records (text stays text, images are shown, HTML is never rendered). Writes are UTF-8 text up to 1 MiB per call (MCP checks the decoded size); reads return text up to 4 MiB. Paths stay inside the folder: `..`, absolute paths, hidden names, control characters, links to files or folders and hard links are refused, and a replace goes through a fresh temporary file. The page reads one file at `GET /v1/handoff/file`. `shikii gc` never touches the folder; only the one-time wipe when updating from 0.6.0 or earlier removes it with the rest of `.shikii/`. The skill explains which place holds what: lessons in the wiki, evidence as checked in sources, files that change in work records.
- Hooks: projects without `CLAUDE.md` or `AGENTS.md` now learn the habits too. Once per session, on a turn where the hook already says something, it adds one line: keep reports and working files in `.shikii/handoff/<task>/`, not in the repository, and save a rule or correction the person states as a wiki lesson right away. Subagents are told where to write their reports even when no lesson is delivered. When a ritual stops the turn, the agent is told to end with the result of the person's task, not with a report about the ritual.
- Planning: the "knowledge used in decisions" counts on the page stayed at 0 because agents did not pass topic words to `hook plan query`. The hook now asks for that search as a step (topic words chosen by the agent, not a copy of the request), and a query without topic words answers that the wiki has not been searched yet. If the decision model is busy or down, `hook plan submit` still saves the planning context (the judgment is skipped), so the ritual check does not stop the turn for it.
- Server: requests whose Host is not `127.0.0.1`, `localhost` or `::1` are refused (403), so a page on another site cannot read records or work records through DNS rebinding. Open the page as `http://127.0.0.1:<port>/` or `http://localhost:<port>/`.
- Release: `scripts/build-release.py` builds the four archives and `SHA256SUMS` from a clean HEAD, reading the version from `version.go`.
- Page: the "simple / detailed" toggle is gone; the page always shows everything (knowledge tab, model pills, wording candidates, calibration details, the grading evidence, the "ask the AI again" button). The stored preference is ignored.
- Page: styles moved to Tailwind CSS v4 (`@tailwindcss/vite`). Colors, shadows and breakpoints are tokens in `web/src/app.css`; each component carries its own utility classes. Same look in light and dark, same layout at every width; class names that the tests and keyboard shortcuts rely on (`.item`, `.btns`, `.top`, `.skip`, `data-lane`, …) are unchanged. Fixes a class-name clash where the project filter row (`.chips.projects`) picked up the project list's margins. Hover effects on tabs and project cards now apply only on devices that can hover. The build reads only `web/src` and `index.html`, so a stale `web/dist` no longer leaks classes into the CSS.

## 0.8.0 — Rituals that must be done, one page per project, and a page that says what is for you

- Conflict judgments (`wiki-conflict`) whose draft was saved but did not touch that page get no truth; they are now counted as "settled without a truth" (`undecided` in `/v1/status`) and leave the "Settled by reflection" lane instead of waiting forever (61 of them did).
- Knowledge tab: "What the AI has accumulated" groups the pages by their links into topics (the group is named after its most-linked page; pages without links are "stand-alone"), with counts of lessons, sources and links; open a topic and press a title to read the page and its sources.

- Rituals are checked (built in, always on): when the request hook asked for planning and the turn changed files without `hook plan submit`, or when it listed conversations to reflect on and their reviews, wiki entries and lesson assessments were not submitted, the Stop hook stops the turn once with the exact command to run. The second Stop passes (also after a background-task notification), but the miss is recorded as `plan-before-work` / `reflect-before-end` in `records/guards.jsonl` (once per turn, also when a person's guard stopped the turn first); `shikii status` prints `rituals: … done N of M asked (after a stop K)`, `/v1/status` carries `summary.guards.rituals`, and the page shows it under the AI's state. `shikii guard list` shows them as "built in (always on)"; they cannot be disabled, and `guard add` refuses their ids. The reflect endpoint now says which field of a rejected JSON it could not read.
- Page: the top now says first what is for you ("For you: N to answer" or "nothing right now", with a link to each question that waits) and then the AI's state (which decision model, how many questions it decides alone, learning progress per question, lessons delivered, guards). "Awaiting a check" counts only what a person must answer (the AI's doubts on questions without result truths, and the 1-in-20 spot check); records that wait for a result are shown read-only as "awaiting results"; on questions a person answers, the AI's confident decisions outside the spot check are counted as `settled_by_ai` and listed under "Decided by the AI (nothing to answer)", where a person can still correct one. The wiki questions sit under "AI-only questions". `/v1/status` carries `waiting_for_person` and `model`; queue items carry `waits_for_person`.
- Page: the wiki questions (`wiki-conflict`, `wiki-place`) are answered by the AI and their truths come from what reflection did, so the page no longer counts them as awaiting a check (60 conflict judgments looked like work for a person): no badge, no answer buttons, a one-line note and an "awaiting results" count instead. `/v1/status` carries `truth_source`, `person_answers` and `awaiting_results` per question.
- The answer page is one per project and starts when the agent starts: the first request's hook (Claude Code and Codex) checks that this project's page is up, starts `shikii serve --store <project>/.shikii --port 0` if not, and opens it in the browser. The port is no longer fixed: serve takes a free one and records port and pid in `~/.shikii/agent/pages/<project id>.json`; the hook reads that record, so several agents in the same project share one page (the start is locked, and serve itself refuses to start a second page). `shikii page` (and `page` in `/v1/status`, so the MCP `shikii_status` too) tells the URL, port and pid at any time; `shikii status` prints the URL as well. The shared hub on :8096 is no longer started by the hooks (`shikii serve --store ~/.shikii/agent --port 8096` still runs it by hand). The hook does not wait for the page and says nothing when it starts one (the hook stays silent while no line is drawn): serve writes the record and opens the browser itself right after it listens, before waiting for a local model; a serve started by hand on a fixed port writes no record.
- Delivery gate: a rare identifier alone (`hook`, `README`) delivers only when the request has at most three content words or the request-side match is at least 0.35, so a long request no longer receives an unrelated lesson through one word in it. A word without hiragana (監査, 配送, サーバー) that matches a page's title delivers on a request of one or two words ("監査して"); a match in the conditions of applicability alone does not. Katakana words with a long vowel mark (サーバー) are no longer split. The request-side counts are computed once per request instead of once per page.
- The request hook notices, once per session, when this project's agent memory (Claude Code's `~/.claude/projects/<slug>/memory`, possibly a link to a shared folder) still has files that were not moved into the wiki (files whose body has no `.shikii/wiki <page id>` pointer), and tells the agent to follow the skill's `import-memory.md`. It counts only the remaining files, so a half-moved folder is reported too, including projects whose wiki predates 0.8.0. Codex's shared memory (`~/.codex/memories`) is checked as well, for the files that name this project (its path, its folder name as a whole word of four or more characters, or the name of its git `origin` repository). Only the first 64 KiB of each file is read and at most five names are listed.

## 0.7.5 — Fixes from the second and third audit

- Wipe: each project's `project.json` is now version 2 (written by `--init` since 0.7.5), so the one-time wipe is judged per project. When one project is refused and the shared marker cannot be written, projects already re-initialized are not wiped again next time. A broken or empty shared marker is no longer read as 0.0.0; the wipe stops instead. `--init` writes the shared marker when it is the first project on the machine (so a `go install` user who runs `--init` before `hook install` is not wiped). The home check compares inodes (SameFile), so a differently spelled path is still refused. The `hook install` preview and the run use the same plan (wipe / done / refused with the reason; the preview also lists the projects already done, and says when nothing is to be wiped). The output of the update's final `hook install --yes` is shown. Re-running `--init` with a new binary on a store that still carries the old marker and its records keeps the old marker, so the wipe is not skipped forever. `.DS_Store` and a leftover `.project-init-*` file no longer make a store refuse the wipe. A broken marker's preview says that `--yes` stops as well.
- Deliveries to subagents can be assessed and saved in reflection (the conversation is checked through the parent; they used to be listed but refused on save and stayed pending).
- Delivery gate: content terms (identifiers, or bigrams that are neither kana-only nor contain a particle) are counted among rare terms (present in at most half the pages) on every path, so short requests no longer deliver unrelated lessons through ubiquitous words and grammatical pairs, and in a wiki with two or more pages a project name alone does not deliver. When almost all (0.8) of a request's content terms match, ubiquitous terms still deliver (a wiki about one topic). Digit-only identifiers are ignored. Overlapping bigrams of one word (表示 + 示す in 表示する) count as one word, so a single-word request no longer delivers; a run of three or more kanji or katakana (テスト, データ) still counts as a full content word.
- Guards: `commit-body` ignores merge commits and stops on commits with no subject and no body. `forbidden-words` gains `allow` (ordinary words that contain a forbidden word, such as 特色 for the forbidden 色; removed before checking). An allowed word may not be a forbidden word itself, nor a forbidden word with only kana, spaces or punctuation added (色を, 「色」): the rest must contain kanji, katakana or letters.
- `shikii-readout` passes through only upstreams that reject the probe with 400/422; 401/403/405/429 fail startup with the reason.
- `shikii status` prints the delivered-lessons and guards lines even without records, no longer counts the guard records (`records/guards.jsonl`) as a decision, and reads the store's `decisions/*.yaml` when no spec path is given, so its numbers match the page.
- Page: keyboard shortcuts (1–9 / Enter / →) act only on the unanswered decisions; the Japanese learning line reads "n / m"; non-JSON responses (a reverse proxy's HTML) are reported by status code; summary times use the chosen language.
- Skill: `import-memory.md` — one instruction ("move the memory into shikii's wiki") makes the agent keep each memory file as a captured source, draft one lesson per rule, merge through `place`, and turn the memory folder into a thin index pointing at the wiki pages. Installed with the skill by `--init`.
- Documentation: `shikii new same-issue --from` before the README loop, Go is required by the installer, the page starts at the first pending answer, the files `--init` adds, `--specs examples` in the guide's quick start, hook counts, the number of built-in questions, the silent wipe output when updating from 0.6.0, and the skill's place step, CLI JSON shapes and the variants JSON.

## 0.7.4 — Fix the wipe and delivery bugs found by the audit

- **Stores created by 0.6.0–0.7.2 had dropped out of the registry (a 0.7.3 bug).** 0.7.3 required `guards/` in the store check, so older stores without it were no longer registered: the wipe on updating from 0.6.0 did nothing while the marker advanced, and projects vanished from the page's list. Missing folders are now allowed (created when used); only links and non-folders are rejected. Environments where the 0.7.3 wipe did not run become eligible at this version's first `hook install --yes` (called automatically at the end of the update).
- **With `shikii --init` run in HOME, the wipe removed `~/.shikii/agent` (the shared place).** HOME is now refused for both init and wipe. Only the entries shikii creates (decisions wiki records labels sessions guards) are removed; a project with unknown entries is left alone, `project.json` is kept, and one failure no longer stops the others; all failures are reported. The `hook install` preview (without --yes) lists the projects it would wipe.
- Guards: `commit-body` ignores commits that came in through a branch switch or a pull (only commits made after the request). A stopped turn is not judged for scope and completion with its unfixed changes. `enable` works with broad `except` globs.
- Delivery gate: identifiers present in most pages (such as the project name) and kana-only bigrams no longer deliver unrelated lessons; a rare identifier (such as Makefile) delivers on its own. Up to 6 candidates (`RecallCandidates`) are considered and already-delivered revisions are removed before cutting to 2 (previously a delivered revision could crowd out the third lesson). Long requests now reach lessons whose conditions match (until 0.7.3 the gate used the request-side match ratio).
- Deliveries to subagents carry the parent turn and the agent id, so reflection lists them with the parent's conversation (they used to stay "awaiting assessment" forever), and a restarted subagent still receives lessons after a revision.
- `shikii-readout` passes through decision models that reject the probe with 400/422 (startup used to fail).
- Page: the decisions view opens with the same summary as `shikii status` (delivered lessons and their effect, guards, decisions waiting for a person) in one line; click to open the details.
- Documentation brought in line with the implementation (the README loop with an API key, the built-in questions' destination, the update wipe caveat, hook counts, fixed limits, the experiment numbers).

## 0.7.3 — Corrections become guards, lessons reach subagents

- **Turn a person's corrections into guards that stop the turn.** They live in each project's `.shikii/guards/<id>.yaml` (created by `--init`). Three kinds and no other options: `paired-files` (when one file changed, its partner must have changed too, e.g. CHANGELOG.md and CHANGELOG_ja.md), `forbidden-words` (added lines must not contain the listed words; excepted paths are not checked), `commit-body` (every commit made in the turn must contain the required words in its body). At the end of the turn (Stop) the enabled guards are applied to the changed files, the added lines and the commits since the HEAD recorded at the request; a failing guard returns Claude Code's `decision: block` with the reason so the agent fixes the work. The continuation after a stop is never blocked again; whether it was fixed is recorded in `records/guards.jsonl`. When the listing or the HEAD is unavailable the guard passes (stop only when certain). `shikii guard list | add | enable | disable | try`: `add` writes a disabled draft from JSON, `enable` first shows the kind's negative example stopping (RED) and the positive example passing (GREEN) and refuses otherwise. The reflection notice and the skill tell the agent to draft a guard from a mechanically checkable correction and to ask the person before enabling. In the 2026-10-23 experiments, lessons the agent could already read in the repository changed nothing (4 of 5 tasks tied), delivered lessons it could not know otherwise were followed 6 of 6 times, and guards fixed 6 of 6 turns (details in the guide).
- **Deliver lessons to subagents.** `hook install` registers Claude Code's `SubagentStart` hook (not for Codex, which has no such event); when a subagent starts, lessons close to the parent's request are delivered in the same form. The parent's session state is untouched and the delivery is recorded under its own ID so reflection can mark it helpful or unused. Until 0.7.2 subagents received nothing.
- **Count in production whether delivered lessons changed anything.** `shikii status` now prints the delivered quotes, the helpful / unused / harmful / unknown assessments and the ones still awaiting assessment, the last 7 days, and correction deliveries (followed / repeated). A guards line shows how many are enabled, how many turns were stopped and how many were fixed.
- The English and Japanese READMEs are rewritten for what 0.7 does.

## 0.7.2 — Open the page while Jev is used

- While an API key is set and Jev is used, `shikii serve` (including the answer page the hooks start in the background) kept waiting for the local model at `--local` and never opened its port. With an API key it now opens without waiting (`SHIKII_MODEL=local` still waits).

## 0.7.1 — No local model while Jev is used

- While an API key is set and Jev is used (`SHIKII_MODEL` is not `local`), `shikii up` no longer starts the local model (llama-server on :8086); it explains why and points to `SHIKII_MODEL=local`. `shikii doctor` no longer reports a missing local model in that state. The hooks and `hook install` have not started one since 0.7.0.

## 0.7.0 — Back to the line and the bands

- **Updating to 0.7.0 erases the contents of `.shikii/` in every initialized project and initializes them again** (a project decision). Conversations, lessons, provisional assessments, truths and calibration recorded by earlier versions are removed; the built-in questions, the wiki templates and the project link are recreated. Back up anything you want to keep before running `shikii update`. The shared `~/.shikii/agent` is kept. The wipe runs in the new binary's first `hook install --yes` (called automatically at the end of the update) when the shared marker `~/.shikii/agent/version` is older than 0.7.0 (0.6.0 and earlier wrote none); installations without hooks are wiped the next time `shikii hook install --yes` runs.
- Place a new wiki lesson before saving it. `shikii_reflect` / `shikii reflect` gain a `place` operation: the draft is compared with every live page by the decision model (Jev when an API key is set, otherwise the local model; `wiki-place`, same topic?) and the top three also get a conflict judgement (`wiki-conflict`). Candidates come back ordered by probability with page ids and revisions; the agent reads them and chooses `id`, `replaces` or a new page. What it saves becomes the outcome truth for those judgements, so nobody labels them, and lines are drawn automatically once enough truths exist.
- The before-work question is shown in plain words on the answer page: what it asks, what each answer means, and the AI's reading of what was already decided, without the prompt prefix.
- Fix a lost record when two first-time writes to a new store file ran at the same time (parallel hook decisions on a fresh project).
- Make TypeSafe Jev the recommended model: when `TYPESAFE_API_KEY` (or `DECISIONS_API_KEY`) is in the environment, the hooks and the built-in questions send to Jev and no local model is started (nothing to download, about 0.2 s a question). On this repository's wiki and human answers, Jev separated lesson placement, contradictions and relevant lessons more clearly than the local standard (numbers in the guide). `SHIKII_MODEL=local` keeps the local model even with a key; `SHIKII_MODEL=hosted` forces Jev. The same setting applies to the CLI, MCP and `serve`. The built-in questions' policy is now `send_to: [hosted, local]`, `pii: false`; the request text, the agent's reply and wiki lessons may leave the machine for that (a project decision of 2026-10-23). They still stay in the local records.
- Make Ternary-Bonsai-27B Q2_g64 (`prism-ml/Ternary-Bonsai-27B-gguf`, an ordinary chat GGUF on stock llama.cpp, about 10 GB of memory while running) the local standard without an API key, instead of Kev-4B. It measured top-1 0.968 on request-type decisions and 1.000 in Japanese in the 0.2 comparisons. Kev-4B is no longer supported: `shikii up` refuses it and the documentation no longer recommends it. `shikii up` now always starts llama-server on `--port` + 6 (8086) and `shikii-readout` on `--port` (8080), so hooks, MCP and `serve` keep talking to :8080 whatever the model. `--readout-port` is gone. A `<repo>:<file>.gguf` value for `--hf` names the file explicitly (Q2_g64 is not a Hugging Face quant tag).
- `shikii-readout` passes requests through unchanged when the upstream is a trained decision model (its `/v1/systemone` answers instead of returning 501), keeping that model's own name as the calibration key. Docker Compose now runs llama, readout and shikii.

## 0.6.0 — Less for people to check

- Learn scope and completion from observable results. A change undone during the next request counts as out of scope; a change kept through the following request counts as in scope with reduced weight. Repeating the same request counts as unfinished; a clearly different request counts as finished with reduced weight. Short replies and unclear cases are left unlabeled. AI assessments still stay out of truths and calibration.
- Stop waiting for a person on decisions that results answer (`prompt-kind`, `changes-in-scope`, `done-as-asked`). People still answer planning decisions without a line, audits of calibrated automatic decisions, and sampled or uncertain AI assessments.
- Retry automatic calibration that could not draw a line only after 20 more truths for the same wording and model, instead of after every turn.
- When a built-in question has enough truths but still no line, ask the agent once for up to three meaning-preserving candidate wordings through `shikii hook variants submit`. Shikii validates them, adds them to `variants:` and scores them in the background. A winning candidate is reported to the person once; adoption still requires a person to confirm that the meaning is unchanged.
- Skip before-work context preparation when a calibrated `prompt-kind` is confident that the request only explains, investigates or runs something. Replies to proposals and edits keep it.
- Report malformed planning and candidate JSON by field and expected shape, and name the evidence item, source and available sources when a quotation does not match.
- Add a "person's work" line to `shikii status`: decisions that wait for a person under the current rules, per 1000 overall and for the last 7 days, and whether truths came from a person or from results.

## 0.5.0 — Evidence that reaches decisions

- Search all stored articles and expose every matching candidate through data-sized continuations. Remove fixed article, citation, related-page and source-lookup counts. Continue with the same query or source IDs through CLI, MCP and HTTP; the knowledge view follows article-list continuations automatically. Reject continuations after the project, request or results change. Teach the agent to reformulate keyword searches and reuse already-read evidence at the same project and revision.
- Generalize new projects' four built-in questions for writing, research, business support and software. Keep local-file observations distinct from external actions, preserve existing project questions and calibration, and give changed prompts separate calibration hashes.
- Preserve command names and identifiers in wiki search, prioritize titles and applicability, and explain matching fields and terms. Keep automatic recall concise.
- Capture inspected human or agent text, code, test results and release observations with their type, version, time and reference. Preserve available long conversation originals and their citation hashes independently of decision-record retention.
- Bring up to two article reviews into normal reflection. Track connected revisions, reject stale reviews, retain editorial reasons, and revisit unchanged neighborhoods after 30 days.
- Let planning select article bodies and cite their exact revisions. Retain ranked candidates, read articles, quotations, available revisions and retrieval costs. Reject cited sources that change during a decision and make historical revisions available for comparisons without future knowledge.
- Show retrieval, quotation and existing memory assessments separately, together with source evidence and upcoming article reviews. Refresh the English skill, English/Japanese documentation and architecture diagrams.

## 0.4.4 — Connected knowledge and agent guidance

- Include full knowledge bodies, related pages, and English agent skills for context preparation and wiki editing, alongside clearer review and calibration displays.
- Verify that updating from 0.4.3 installs the embedded skills and refreshes existing hooks while preserving project questions, calibration and answers. New projects receive current built-in prompts. Start a new agent session and restart running UI or MCP processes after updating.
- Align CLI, MCP and plugin versions at 0.4.4 so installations already reporting 0.4.3 can receive these changes through `shikii update`.

## 0.4.3 — Clearer reviews and less repeated loading

- Separate concise retrieval summaries from knowledge bodies and related pages. Search full articles, follow exact page references, and keep earlier sources, revisions and legacy pages readable. Update the agent workflow to reconcile evidence into existing topics and show article details and related navigation in the UI.

- Move task-context interpretation into the English agent skill; make recent conversation and explicitly searched wiki evidence available to planning with scoped, revision-checked citations.

- Prepare approach decisions from the current request, agreement evidence, and open questions; reject unsupported quotes and stale submissions without treating AI interpretations as human truths.

- Distinguish insufficient truths from prediction quality when calibration is refused; show a concise calibration summary and keep diagnostic logs collapsed.

- Clarifies the target of before-work and after-work cards. Shows the current request first and folds the AI reply from before that request into conversation context. For yes/no decisions, the displayed prediction, its probability and the matching answer button now use the more likely answer, including after a retry.
- Redesigns the UI with navigation grouped by before-work and after-work decisions, counts, a prominent question, distinct conversation blocks and larger answer buttons. Adds responsive layouts, light and dark colors, and clearer project cards. Opens a pending decision on first use while preserving an existing selection, and prevents navigation keystrokes from submitting an answer.
- Fixes evidence details in the knowledge view by using consistent JSON field names. Missing evidence fields no longer appear as `undefined`.
- Limits original-text loading to the records returned by the queue API, preserving priority order and excluding superseded decisions.
- Refreshes only the visible queue or answered records. Loads wording details and knowledge when opened, keeps counts and project filters available, and ignores late responses after navigation. Removes unused UI styles.
- Removes unused declarations and moves test-only helpers into test files while preserving hook behavior and test coverage.

## 0.4.2 — Update to the latest release with one command

- `shikii update` checks GitHub Releases for the latest stable version and downloads the package for macOS or Linux on arm64 or amd64. Go, curl and the GitHub CLI are not required.
- Verifies SHA256SUMS and the asset hashes, then updates shikii and readout beside the running executable. Leaves the installation unchanged if the current version is the same or newer.
- Checks the package contents and executable version before replacing files, and restores the existing executables if replacement fails. Preserves conversations, memories, human answers and calibration, and refreshes existing hooks and agent instructions. Restart a running UI or MCP server to use the new version.
- Makes `CHANGELOG.md` the English changelog and keeps the Japanese history in `CHANGELOG_ja.md`, with links between them.

## 0.4.1 — Connect corrections to the next action

- Changes the license for shikii itself to `Apache-2.0 OR MIT`, letting users choose either license. Terms for third-party code, dependencies, models and services remain unchanged.
- Lets lessons retain the exact wording of an explicit correction and the action to change next, with a source reference. Delivers them within the existing short quotation for a similar request.
- Records whether an agent followed a correction, repeated the issue, found it inapplicable or could not determine the result, together with the decision and supporting evidence. Keeps this separate from memory usefulness, human answers and calibration.
- Shows delivered corrections, their outcomes, pending assessments and examples in the knowledge view. Preserves existing memories and assessments without adding settings, models or human input.
- Updates the English and Japanese READMEs and architecture diagrams to match current use. Documents required tools, Homebrew installation and the default Kev-4B Q4_K_M model. Preserves the original hero image and places the conversation diagram in the body.
- Aligns the CLI, MCP server and plugin versions at 0.4.1.

## 0.4.0 — Deliver concise memories and batch reflection

- Quotes up to two lessons whose titles and applicability match the request, within 1,800 bytes after JSON escaping. Suppresses the same revision for one hour in a session while delivering updated revisions immediately.
- Falls back to at most one similar, unprocessed conversation when no lesson matches. Does not repeat source material already processed. Manual wiki search can still search lesson bodies.
- Sends a short reflection reminder when two conversations are pending, or on a request after one conversation has waited a day. Avoids repeating source material and assessment targets in separate contexts.
- Adds `shikii reflect query / submit`, MCP `shikii_reflect` and HTTP `POST /v1/reflect` to inspect and save assessments and wiki entries together, starting with the oldest pending conversations.
- Returns errors per item when part of a submission fails, retaining successful items for safe retries. Existing individual operations remain available. Keeps human answers and calibration separate.
- Aligns the CLI, MCP server and plugin versions at 0.4.0. Keeps existing data usable without deleting it.

### Track how memories contribute to decisions

- Saves the quotation and revision actually delivered for each request, so later reflection uses the content seen at the time.
- Uses the normal `reflect query / submit` flow to assess each memory as helpful, unused, harmful or unknown, tied to a decision and supporting evidence.
- Shows deliveries, the four outcomes, pending assessments and recent decisions with evidence in the knowledge view. Does not count task success alone as a memory effect or infer effects for past deliveries.
- Keeps these as provisional AI assessments. Does not automatically change search ranking, human answers or calibration, or add settings, models or human input.

### Initialize only the projects you choose

- `shikii --init` (also `shikii init`) enables automatic recording for that project. Prepares the four built-in questions, wiki, MCP integration, agent instructions and UI entry in one step.
- Writes the completion marker last. Hooks create nothing in uninitialized or failed projects, and reject markers or links belonging elsewhere.
- Resolves initialization from subdirectories to the same project root and preserves settings and conversations on repeated initialization. Keeps initialization messages concise and in Japanese.

### Let AI assess routine work and humans spot-check

The regular agent provisionally assesses whether work stayed within the requested scope and whether it completed the request, using conversation and execution evidence. Humans review random samples and cases the agent cannot assess.

- After the next human reply, hooks combine assessment and wiki preparation and send a short reminder when needed. `shikii review query / submit` and MCP `shikii_review` support inspection and submission.
- Uses `unknown` when evidence is insufficient and leaves the case for human review. Additional requests, greetings and silence alone do not establish success or failure.
- Samples one in five assessments. After 20 consecutive agreements in random checks for the same assessment type, reduces sampling to one in twenty; a disagreement restores the previous rate. Tracks uncertain cases separately from random samples.
- Shows humans the original conversation without highlighting the AI's answer. Returns human corrections as examples for subsequent assessors.
- Stores provisional assessments, evidence and source material under `records/reviews/`. Does not rewrite the original AI assessment after seeing a human answer or count it as a truth label or calibration sample.

### Read long replies through to the end

Separates bounded decision inputs from the original text shown in the UI. Stores long replies separately so pending and completed views, and assessment `query` results, can show the full ending. Adding original text does not change the original decision, hash, human answer or calibration. The UI identifies records affected by earlier storage limits or the original-text storage limit.

### Separate conversations and trust history by project

Stores conversations, lessons, provisional assessments, human answers and calibration in each project's `.shikii/`, with hook preparation. The shared UI lists projects and reads or updates only the selected project's records. CLI and MCP use the same location. Does not import old shared conversations or calibration.

### Fix project-isolation audit findings

- Keeps reports separate when calibration, tuning or adoption run concurrently in different projects, without changing process-wide output streams.
- Uses the same project root for init, new and tune from subdirectories. Stops processing when the storage location is rejected.
- Rejects symlinks in intermediate directories and files for records, human answers, conversations, provisional assessments and original text.
- Preserves decision and record selections when redirecting a UI URL to add a trailing slash.
- Does not leave an empty spec at its final filename when initialization fails to write it.

## 0.3.0 — Grow a wiki from everyday conversations

The regular agent turns requests, AI replies and subsequent human messages into lessons with applicability conditions. shikii manages sources, the index, earlier revisions and history, then quotes lessons for similar requests. No wiki-specific UI work or additional resident model is required.

- **Ingest:** hooks provide up to two unprocessed conversations for the agent to organize through MCP `shikii_wiki` or `shikii wiki ingest`. Conversations without a reusable lesson, such as an additional request, can be archived as processed while retaining their source text.
- **Search:** `query` returns lessons, unprocessed conversations and original sources from the same project. Short search terms can find long lessons. The knowledge view also shows lessons and sources.
- **Update:** updating a lesson preserves its sources and previous revisions. Replacing an old lesson makes references use the new one. Replacement can be undone, and reverting content still leaves a history entry.
- **Check:** `lint` verifies source hashes, generated pages, revisions and links, and repairs the generated index. Runs once a day at the end of a turn as well.
- **Distinguish certainty:** all lessons are hypotheses with sources. Excludes lessons whose sources are missing or changed, and does not count AI interpretations as human answers or calibration samples.
- **Check versions:** aligns `shikii version`, MCP and the plugin at `0.3.0`.

The workflow of retaining sources, having AI edit a wiki, and running ingestion, search and periodic checks draws on [Andrej Karpathy's LLM Wiki idea](https://gist.github.com/karpathy/442a6bf555914893e9891c11519de94f). Combined with shikii's claims, evidence and retesting, it distinguishes conversational interpretation from verified results.

Existing users can update the executables and agent instructions to use this through the existing two hooks. New MCP tools appear when the server next starts. Until then, agents can use the CLI commands supplied by the hooks.
