package main

// Line state (0.8.3): once truths reach eval.min_n, do not claim "a line can be drawn" from the count alone.
// Split it into: only one answer so far (no line possible), tried and could not separate, being drawn automatically, and drawn; show it in status
// and tell the person once at the end of a turn (once more when the state changes). No new options are added.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

const (
	lineCollecting   = "collecting"
	lineOneAnswer    = "one-answer"
	lineNotSeparable = "not-separable"
	lineStopped      = "stopped" // not separable, and the stop rule asks it on 1 request in 20 only (line_stop.go, 0.10)
	lineReady        = "ready"
	lineCalibrated   = "calibrated"
)

// lineState is the line state for the pair of the spec's current wording (hash) and model, with that pair's number of truths and the count per answer.
type lineState struct {
	Kind   string
	N      int
	Truths map[string]int
	Stop   stoppedLine // the kept stop when Kind is lineStopped
}

// lineStateOf decides the line state from the truths for (hash, model). It counts the same way as automatic calibration (hookMaybeCalibrate): the latest one per input,
// truths from people and results only (audit 0.8.3 M3). tried is whether automatic calibration was tried with that model and drew no line (triedWithoutLine).
// Only noul cannot draw a line with a single answer (choice can draw a line from the raw-probability check even with one kind of truth; audit 0.8.3 L2).
func lineStateOf(rs *spec.Spec, minN int, model, hash string, labs []store.Label, tried bool) lineState {
	s := lineState{Truths: map[string]int{}}
	var mine []store.Label
	labs = store.WithoutUntrustedOutcome(labs, store.OutcomeAgreement(labs), rs.Thresholds.Act) // counted like calibrate (0.11)
	for _, l := range labs {
		if l.Model == model && l.SpecHash == hash {
			mine = append(mine, l)
		}
	}
	for _, l := range store.LatestPerInput(mine) {
		if store.HumanSource(l.Source) {
			s.N++
			s.Truths[l.Truth]++
		}
	}
	return lineStateWithCounts(rs, minN, model, tried, s)
}

func lineStateWithCounts(rs *spec.Spec, minN int, model string, tried bool, s lineState) lineState {
	switch {
	case rs.CalibrationFor(model) != nil:
		s.Kind = lineCalibrated
	case s.N < minN:
		s.Kind = lineCollecting
	case rs.Type == spec.Noul && len(s.Truths) < 2:
		s.Kind = lineOneAnswer
	case tried:
		s.Kind = lineNotSeparable
	default:
		s.Kind = lineReady
	}
	return s
}

// triedWithoutLine reports whether automatic calibration was tried with this wording and model and drew no line (checked by the time, model and wording in the marker calibrating-<id>).
// A marker from a try with another model does not make it true (audit 0.8.3 L1). The context stages are tried at the same time, so the wording of the minimal question is used.
func triedWithoutLine(storeDir string, sp *spec.Spec, model string) bool {
	guard := filepath.Join(storeDir, "calibrating-"+sp.ID)
	info, err := os.Stat(guard)
	if err != nil || time.Since(info.ModTime()) < hookCalibrateGap {
		return false // not tried, or it may still be running
	}
	_, ok := lastCalibrateAttempt(guard, sp.Hash(), model)
	return ok
}

// statusNote is the note added to the status line (in English, like the other status lines).
func (s lineState) statusNote(rs *spec.Spec, minN int) string {
	switch s.Kind {
	case lineCalibrated:
		return "  calibrated"
	case lineCollecting:
		return fmt.Sprintf("  collecting (min_n %d)", minN) // the count itself is in the column before the note (one number per line)
	case lineOneAnswer:
		return fmt.Sprintf("  only one answer so far (%s): a line needs both answers", fmtCounts(s.Truths))
	case lineNotSeparable:
		return "  tried: the answers could not be separated with this wording and model (no line yet; tried again as truths grow)"
	case lineStopped:
		return s.Stop.stopNote()
	default:
		return fmt.Sprintf("  enough truths: the line is drawn automatically (>= min_n %d)", minN)
	}
}

// currentLineState is the line state of the model with the most truths for the spec's current wording (the model in use). ok=false when there are no truths.
func currentLineState(agent string, sp *spec.Spec) (model string, s lineState, ok bool) {
	_, labs, err := (store.Store{Dir: agent}).Counts(sp.ID)
	if err != nil || len(labs) == 0 {
		return "", lineState{}, false
	}
	byModel := map[string]int{}
	for _, l := range labs {
		if l.SpecHash == sp.Hash() {
			byModel[l.Model]++
		}
	}
	if len(byModel) == 0 {
		return "", lineState{}, false
	}
	models := make([]string, 0, len(byModel))
	for m := range byModel {
		models = append(models, m)
	}
	sort.Slice(models, func(i, j int) bool {
		if byModel[models[i]] != byModel[models[j]] {
			return byModel[models[i]] > byModel[models[j]]
		}
		return models[i] < models[j]
	})
	model = models[0]
	s = lineStateOf(sp, sp.Eval.MinN, model, sp.Hash(), labs, triedWithoutLine(agent, sp, model))
	if stop, ok := readStopped(agent, sp); ok && s.Kind != lineCalibrated { // a stop is the wording's, whichever model has the most truths (the hook skips it for all)
		s.Kind, s.Stop = lineStopped, stop
	}
	return model, s, true
}

// lineSummary is the change in line state told to the person (Stop's systemMessage). Once per spec, only when the state, wording or model changes.
func lineSummary(agent string) string         { return lineSummaryFor(agent, false) }
func internalLineSummary(agent string) string { return lineSummaryFor(agent, true) }
func lineSummaryFor(agent string, internal bool) string {
	var lines []string
	for _, id := range slices.Concat(hookSpecs, wikiSpecs, deliverySpecs, toolSpecs) { // the questions whose lines the hook draws
		if agentReviewOnly(id) != internal {
			continue
		}
		sp, err := spec.Load(hookSpecPath(agent, id))
		if err != nil {
			continue
		}
		model, s, ok := currentLineState(agent, sp)
		if !ok || s.Kind == lineCollecting || s.Kind == lineReady {
			continue
		}
		key := s.Kind + " " + sp.Hash() + " " + model
		mark := filepath.Join(agent, "line-shown-"+id)
		if b, err := os.ReadFile(mark); err == nil && strings.TrimSpace(string(b)) == key {
			continue
		}
		if err := os.WriteFile(mark, []byte(key+"\n"), 0o600); err != nil {
			continue
		}
		// the notices name the question by its title on the page, never by the spec id (0.9.3); the Japanese text uses the page's plain words (glossary)
		name, enName := questionTitle(sp, "ja"), questionTitle(sp, "en")
		loc := hookLoc{Lang: hookLang()}
		machine := machineOnlySpecs[id]            // questions never asked of people (wiki insertion point, contradiction). The AI answers; the truth comes from results
		byResults := outcomeSpecs[id] && !machine  // hook questions that, even when unsure, do not ask a person and get their truth from results (prompt-kind, changes-in-scope, done-as-asked)
		wordings := slices.Contains(hookSpecs, id) // questions for which the agent is asked for other wordings when no line can be drawn (the 4 hook questions)
		switch s.Kind {
		case lineCalibrated:
			en, ja := "From now on, when the AI is confident enough it goes ahead without asking; the rest still ask, and 1 in 20 of what it decided alone is shown to you to check.", "これからは、AIの自信が境目より高い時は、人に聞かずに進めます。それ以外は、今までどおり人に聞きます。AIが自分で決めたものは、20件に1件を確かめのため画面に出します。"
			if machine {
				en, ja = "Its answers now carry a checked confidence for the agent; nothing is asked of you, and lessons are never replaced silently.", "これからは、この問いの答えに確かめた自信を付けて、エージェントに伝えます。人に聞くことはありません。教訓を黙って置き換えることもありません。"
			}
			if byResults {
				en, ja = "From now on, when the AI is confident enough it goes ahead; the rest wait for results to supply the truth instead of asking you, and 1 in 20 of what it decided alone is shown to you to check.", "これからは、AIの自信が境目より高い時は進めます。それ以外は、迷っても人に聞かず、結果から正解が付くのを待ちます。AIが自分で決めたものは、20件に1件を確かめのため画面に出します。"
			}
			lines = append(lines, bi(
				fmt.Sprintf("shikii: a line was drawn for %q (%d truths). %s %s", enName, s.N, en, projectPageURL(agent)),
				fmt.Sprintf("shikii: 問い「%s」で、AIがひとりで決めてよい境目が決まりました(正解%d件)。%s %s", name, s.N, ja, pageRef(filepath.Dir(agent))), loc))
		case lineOneAnswer:
			en, ja := "It keeps asking until the other answer appears.", "もう片方の答えが付くまで、今までどおり人に聞きます。"
			if machine {
				en, ja = "The AI keeps answering it without a line; nothing is asked of you.", "境目が無いまま、AIが答え続けます。人に聞くことはありません。"
			}
			if byResults {
				en, ja = "It waits for results to supply the other answer; nothing is asked of you.", "結果からもう片方の答えが付くのを待ちます。人に聞くことはありません。"
			}
			lines = append(lines, bi(
				fmt.Sprintf("shikii: %q has %d truths but only one answer so far (%s), so no line can be drawn yet. %s", enName, s.N, enCounts(sp, s.Truths), en),
				fmt.Sprintf("shikii: 問い「%s」の正解が%d件たまりました。ただし、答えが片方だけ(%s)なので、AIがひとりで決めてよい境目はまだ決められません。%s", name, s.N, jaCounts(sp, s.Truths), ja), loc))
		case lineStopped:
			if s.Stop.OneAnswer {
				n := s.Stop.Pos + s.Stop.Neg
				lines = append(lines, bi(
					fmt.Sprintf("shikii: %q is stopped: all %d truths have the same answer, so no line can be drawn, and the other answer is too rare for asking every time to bring one. The AI is asked it on 1 request in %d only. Nothing for you to do; when the other answer arrives, or another model answers that one request, this stop ends and it is asked every time again, until one of the rules that stop a question applies again.", enName, n, stoppedEvery),
					fmt.Sprintf("shikii: 問い「%s」を止めました。正解%d件の答えが全部同じで、AIがひとりで決めてよい境目を決められないためです。もう片方の答えはごくまれなので、毎回聞いても境目は決まりません。これからは、依頼%d回に1回だけAIに聞きます。あなたがすることはありません。もう片方の答えが付いた時か、その1回に別のモデルが答えた時に、この止めは終わります。その後は、問いを止める決まりのどれかにまた当てはまるまで、毎回聞きます。", name, n, stoppedEvery), loc))
				break
			}
			lines = append(lines, bi(
				fmt.Sprintf("shikii: %q could not tell the answers apart well enough with this wording and model (checked on %d truths), so it is stopped: the AI is asked it on 1 request in %d only. Nothing for you to do; a new wording, or another model answering one of those requests, tries it again.", enName, s.N, stoppedEvery),
				fmt.Sprintf("shikii: 問い「%s」を止めました。今の聞き方とモデルでは、答えを十分に見分けられなかったためです(正解%d件で確かめました)。これからは、依頼%d回に1回だけAIに聞きます。あなたがすることはありません。聞き方が変わった時か、その1回に別のモデルが答えた時に、もう一度試します。", name, s.N, stoppedEvery), loc))
		case lineNotSeparable:
			en, ja := fmt.Sprintf("It is tried again when %d more truths arrive.", hookRecalibrateEvery), fmt.Sprintf("正解があと%d件増えたら、もう一度試します。", hookRecalibrateEvery)
			if wordings {
				en, ja = "The agent is asked for other wordings, which are scored on the same truths; it is also tried again as truths grow.", "エージェントに別の聞き方の候補を出してもらい、同じ正解で採点します。正解が増えた時にも、もう一度試します。"
			}
			lines = append(lines, bi(
				fmt.Sprintf("shikii: %q has %d truths, but the answers could not be separated with this wording and model, so no line was drawn. %s", enName, s.N, en),
				fmt.Sprintf("shikii: 問い「%s」の正解が%d件たまりました。ただし、今の聞き方とモデルでは答えを見分けられず、AIがひとりで決めてよい境目を決められませんでした。%s", name, s.N, ja), loc))
		}
	}
	return strings.Join(lines, "\n")
}

// jaCounts is the count per answer in the page's Japanese answer names (display.ja.options; plain Japanese yes / no for a noul without them), not raw ids like no=10.
// enCounts is jaCounts for English: answers by their names on the page (display.en options), not by their ids (0.9.3 audit 2, low 3).
func enCounts(sp *spec.Spec, truths map[string]int) string {
	keys := make([]string, 0, len(truths))
	for k := range truths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		name := sp.Display["en"].Options[k]
		if name == "" {
			name = k
		}
		parts = append(parts, fmt.Sprintf("%s: %d", name, truths[k]))
	}
	return strings.Join(parts, ", ")
}

func jaCounts(sp *spec.Spec, truths map[string]int) string {
	keys := make([]string, 0, len(truths))
	for k := range truths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		name := sp.Display["ja"].Options[k]
		if name == "" {
			name = map[string]string{"yes": "はい", "no": "いいえ"}[k]
		}
		if name == "" {
			name = k
		}
		parts = append(parts, fmt.Sprintf("%s%d件", name, truths[k]))
	}
	return strings.Join(parts, "・")
}
