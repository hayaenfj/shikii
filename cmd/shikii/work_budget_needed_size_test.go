package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// neededBytesInRefusal reads the max_bytes the refusal of a prepare names as the one that fits ("max_bytes N or more fits").
var neededBytesInRefusal = regexp.MustCompile(`so max_bytes (\d+) or more fits`)

// A refusal that only says "ask again with a larger max_bytes (up to 393216)" made agents guess: in a logged session an agent asked with
// 24000, then 40000, and was refused both times before 60000 fit. The refusal names the size that fits, and a prepare at that size delivers.
func TestPrepareRefusalNamesTheMaxBytesThatFits(t *testing.T) {
	f := newHookTailFixture(t)
	p := f.article("CSV export filters and totals")
	f.ask(hookTailRequest)
	f.addFeedback(p, 4)
	args := func(maxBytes int) map[string]any {
		return map[string]any{"request": "Check the CSV export filters and totals.", "query": "CSV export filters and totals", "max_bytes": maxBytes}
	}
	_, first := workCall(t, f.book, "prepare", args(workMinBudget))
	if first == nil {
		t.Fatal("the smallest max_bytes is refused when an article has feedback")
	}
	// The words of the refusal before this one stay at its head, for the hook's log and for agents that look for them.
	head := fmt.Sprintf("the task and reference inventory exceed max_bytes (%d); prepare again with a larger max_bytes (up to %d)", workMinBudget, workSourceBudget*3)
	if !strings.HasPrefix(first.Error(), head) {
		t.Fatalf("the refusal keeps its first words %q: %v", head, first)
	}
	found := neededBytesInRefusal.FindStringSubmatch(first.Error())
	if found == nil {
		t.Fatalf("the refusal names the max_bytes that fits: %v", first)
	}
	needed, _ := strconv.Atoi(found[1])
	if needed <= workMinBudget || needed > workSourceBudget*3 {
		t.Fatalf("the named size is a real one, more than the refused %d and within the largest %d: %d", workMinBudget, workSourceBudget*3, needed)
	}
	if _, err := workCall(t, f.book, "prepare", args(needed)); err != nil {
		t.Fatalf("a prepare at the named max_bytes %d delivers: %v", needed, err)
	}
	// The size is the least that fits, not a round guess: a prepare below it is refused again, with a size no larger.
	if _, err := workCall(t, f.book, "prepare", args(needed-1)); err == nil {
		t.Fatalf("a prepare one byte below the named size is refused, or the named size was not the least (%d)", needed)
	} else if again := neededBytesInRefusal.FindStringSubmatch(err.Error()); again == nil {
		t.Fatalf("the refusal names the size every time: %v", err)
	} else if n, _ := strconv.Atoi(again[1]); n != needed {
		t.Fatalf("the least size does not move between tries: %d then %d", needed, n)
	}
}

// The reply names its own max_bytes (output.max_bytes), so a bound with more digits is a reply one byte longer. A request that fills the
// reply makes the named size jump from four digits to five: the size named from the refused bound alone was one byte short and was refused
// again ("so max_bytes 17332 or more fits" at 17332), found by using the built binary in a sandbox.
func TestPrepareRefusalNamedSizeHoldsWhenTheNumberGainsDigits(t *testing.T) {
	f := newHookTailFixture(t)
	f.ask(hookTailRequest)
	args := func(maxBytes int) map[string]any {
		return map[string]any{"request": strings.Repeat("Check the CSV export filters. ", 500), "query": "CSV export filters", "max_bytes": maxBytes}
	}
	_, first := workCall(t, f.book, "prepare", args(workMinBudget))
	if first == nil {
		t.Fatal("a request of 15,000 bytes does not fit in 8,192")
	}
	found := neededBytesInRefusal.FindStringSubmatch(first.Error())
	if found == nil {
		t.Fatalf("the refusal names the max_bytes that fits: %v", first)
	}
	needed, _ := strconv.Atoi(found[1])
	if needed < 10000 {
		t.Fatalf("this case is about a named size with more digits than the refused 8192: %d", needed)
	}
	if _, err := workCall(t, f.book, "prepare", args(needed)); err != nil {
		t.Fatalf("a prepare at the named max_bytes %d delivers: %v", needed, err)
	}
	if _, err := workCall(t, f.book, "prepare", args(needed-1)); err == nil {
		t.Fatalf("a prepare one byte below the named size is refused, or the named size was not the least (%d)", needed)
	}
}

// An agent's MCP client counts the reply twice (the text and the structured content), so a number with one more digit makes the reply
// two bytes longer there, not one. The size named from the CLI's count was one byte short through MCP ("so max_bytes 34866 or more
// fits" at 8192 with a request of 15,000 bytes; 34867 fits), found by the independent audit before 0.46.9.
func TestPrepareRefusalNamedSizeHoldsThroughMCP(t *testing.T) {
	b, _ := loopBook(t)
	h := newServer(serveOpts{storeDir: b.Root, projectScope: b.Scope})
	ask := func(maxBytes int) (text string, refused bool) {
		t.Helper()
		args, _ := json.Marshal(map[string]any{"operation": "prepare", "work": map[string]any{
			"request": strings.Repeat("Check the CSV export filters. ", 500), "query": "CSV export filters", "max_bytes": maxBytes}})
		rpc, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "shikii_wiki", "arguments": json.RawMessage(args)}})
		var wire bytes.Buffer
		if err := runMCP(bufio.NewReader(bytes.NewReader(append(rpc, '\n'))), &wire, h); err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(wire.Bytes(), &envelope); err != nil || len(envelope.Result.Content) == 0 {
			t.Fatalf("a tool answer: %v %s", err, wire.String())
		}
		return envelope.Result.Content[0].Text, envelope.Result.IsError
	}
	refusal, refused := ask(workMinBudget)
	if !refused {
		t.Fatal("a request of 15,000 bytes does not fit in 8,192")
	}
	found := neededBytesInRefusal.FindStringSubmatch(refusal)
	if found == nil {
		t.Fatalf("the refusal names the max_bytes that fits: %s", refusal)
	}
	needed, _ := strconv.Atoi(found[1])
	if needed < 10000 {
		t.Fatalf("this case is about a named size with more digits than the refused 8192: %d", needed)
	}
	if text, again := ask(needed); again {
		t.Fatalf("through MCP, a prepare at the named max_bytes %d delivers: %.300s", needed, text)
	}
	if _, again := ask(needed - 1); !again {
		t.Fatalf("through MCP, a prepare one byte below the named size is refused, or the named size was not the least (%d)", needed)
	}
}

// The last fields of the reply (reasoning, pending, observations and the rest) went only until the reply, measured without output, was
// 1000 bytes under the bound. Through MCP output costs more than that (the reply is counted twice), so the fields stopped going while
// the reply with its output did not fit yet: a prepare at the named size was refused again, and the size it then named was a few bytes
// more ("so max_bytes 8469 or more fits", then 8481), found by the independent audit before 0.46.9. The room for output is now the
// size output really costs, 1000 bytes at the least.
func TestPrepareRefusalNamedSizeHoldsThroughMCPWithAnArticle(t *testing.T) {
	f := newMCPWikiFlow(t)
	interimAddArticle(t, f.book, "CSV export filters and totals", strings.Repeat("The export filters stay on until the totals are checked.\n\n", 60))
	ask := func(request string, maxBytes int) (string, bool) {
		t.Helper()
		answer := f.call(map[string]any{"operation": "prepare", "work": map[string]any{"query": "CSV export filters", "request": request, "max_bytes": maxBytes}})
		return answer.Text, answer.IsError
	}
	refusals := 0
	for _, first := range []int{workMinBudget, 12000} {
		for _, length := range []int{1087, 1099, 1108, 1117, 2700, 5000, 8000, 12500, 15000} {
			request := strings.Repeat("a", length)
			text, refused := ask(request, first)
			if !refused {
				continue
			}
			refusals++
			found := neededBytesInRefusal.FindStringSubmatch(text)
			if found == nil {
				t.Fatalf("the refusal names the max_bytes that fits (request %d, first %d): %.300s", length, first, text)
			}
			needed, _ := strconv.Atoi(found[1])
			if answer, again := ask(request, needed); again {
				t.Fatalf("through MCP, a prepare at the named max_bytes %d delivers (request %d bytes, first %d): %.300s", needed, length, first, answer)
			}
			if _, again := ask(request, needed-1); !again {
				t.Fatalf("through MCP, a prepare one byte below the named size is refused, or the named size was not the least (%d; request %d bytes, first %d)", needed, length, first)
			}
		}
	}
	if refusals < 8 {
		t.Fatalf("the cases must reach the refusal (they did %d times)", refusals)
	}
}

// The least bound is settled by putting a guess in the reply and measuring again. A reply that gains a digit with the guess costs more
// (once per count of the caller: the CLI counts the reply once, an MCP client twice), and at 99999 it gains two digits in a row, so a
// settling that tries too few times names a bound one or two bytes short. The settled bound is the least one that holds the reply,
// whatever is set aside beside it (the newline alone, or with the recovery metadata of 512 or 2048 bytes).
func TestSettleLeastBoundIsTheLeastBoundThatHoldsTheReply(t *testing.T) {
	for _, extra := range []int{1, 513, 2049} {
		for _, perDigit := range []int{1, 2} {
			for _, around := range []int{10000, 100000} {
				for base := around - 120; base < around+120; base++ {
					replyAt := func(bound int) int { return base + perDigit*len(strconv.Itoa(bound)) }
					least := 0
					for bound := workMinBudget; ; bound++ {
						if bound >= replyAt(bound)+extra {
							least = bound
							break
						}
					}
					start := replyAt(workMinBudget) + extra
					if got := settleLeastBound(start, extra, replyAt); got != least {
						t.Fatalf("the least bound for a reply of %d bytes (+%d per digit, %d set aside) is %d, settled as %d", base, perDigit, extra, least, got)
					}
				}
			}
		}
	}
}

// A reply that fits is delivered with the last fields it holds, whatever the client counts. The last fields (reasoning, reading,
// attention, coverage, pending, observations and the rest) go while the reply, measured without output, is within 1000 bytes of the bound,
// and then one by one until the reply with its real output fits. The room for output was once measured with every last field named in it,
// so through MCP, where output costs more than 1000 bytes, fields that fit were left out as well (found by the confirmation audits of
// 0.46.9). The fields held at a bound that v0.46.8 delivered are pinned here as v0.46.8 held them, by their distance from the named size:
// observations and pending first, then attention, then reading.
func TestMCPReplyThatFitsKeepsTheLastFieldsItHolds(t *testing.T) {
	lastFields := []string{"reasoning", "reading", "attention", "coverage", "earlier_search", "found_alone", "pending", "observations"}
	type pin struct {
		from, to int
		held     []string
	}
	for _, c := range []struct {
		name    string
		article bool
		length  int
		pins    []pin
	}{
		{"an article, a request of 1,087 bytes", true, 1087, []pin{
			// the least bounds, which v0.46.8 refused: the fields go from the first (reasoning) to the last (observations)
			{0, 5, nil},
			{6, 11, []string{"observations"}},
			{12, 247, []string{"pending", "observations"}},
			{376, 687, []string{"attention", "pending", "observations"}},
			{794, 1073, []string{"reading", "attention", "pending", "observations"}},
			{1154, 1315, []string{"reasoning", "reading", "attention", "pending", "observations"}},
		}},
		{"no article, a request of 3,000 bytes", false, 3000, []pin{
			{0, 15, nil},
			{16, 43, []string{"observations"}},
			{44, 579, []string{"pending", "observations"}},
			{580, 897, []string{"attention", "pending", "observations"}},
			{898, 1283, []string{"reading", "attention", "pending", "observations"}},
		}},
	} {
		f := newMCPWikiFlow(t)
		if c.article {
			interimAddArticle(t, f.book, "CSV export filters and totals", strings.Repeat("The export filters stay on until the totals are checked.\n\n", 60))
		}
		request := strings.Repeat("a", c.length)
		ask := func(maxBytes int) mcpAnswer {
			t.Helper()
			return f.call(map[string]any{"operation": "prepare", "work": map[string]any{"query": "CSV export filters", "request": request, "max_bytes": maxBytes}})
		}
		refusal := ask(workMinBudget)
		found := neededBytesInRefusal.FindStringSubmatch(refusal.Text)
		if !refusal.IsError || found == nil {
			t.Fatalf("%s: the request does not fit in 8,192, and the refusal names the size that fits: %.300s", c.name, refusal.Text)
		}
		needed, _ := strconv.Atoi(found[1])
		for _, pinned := range c.pins {
			for _, above := range []int{pinned.from, (pinned.from + pinned.to) / 2, pinned.to} {
				answer := ask(needed + above)
				if answer.IsError {
					t.Fatalf("%s: a prepare %d bytes above the named size delivers: %.300s", c.name, above, answer.Text)
				}
				var held []string
				for _, field := range lastFields {
					if _, ok := answer.Structured[field]; ok {
						held = append(held, field)
					}
				}
				if strings.Join(held, ",") != strings.Join(pinned.held, ",") {
					t.Errorf("%s: %d bytes above the named size the reply holds the last fields %v, not %v (v0.46.8 held these where it delivered)", c.name, above, held, pinned.held)
				}
			}
		}
	}
}

// A prepare that is asked again by its receipt, while a procedure waits to be recovered, sets recovery metadata aside (512 or 2048
// bytes) before the reply is sized. The size the refusal names counts it: it is the plain size and the metadata, and a prepare at it
// delivers (a fixed margin of one byte named a size that was refused again; found by the confirmation audit of 0.46.9).
func TestPrepareRefusalNamedSizeHoldsWhileAProcedureWaits(t *testing.T) {
	f := newMCPWikiFlow(t)
	interimAddArticle(t, f.book, "CSV export filters and totals", strings.Repeat("The export filters stay on until the totals are checked.\n\n", 60))
	first := f.tool(map[string]any{"operation": "prepare", "work": map[string]any{"query": "CSV export filters", "request": strings.Repeat("a", 15000), "max_bytes": 60000}})
	receipt, _ := first.Structured["receipt"].(string)
	token, err := workDecode(receipt)
	if err != nil {
		t.Fatal(err)
	}
	// setWaiting saves the work state of the first preparation with a procedure waiting to be recovered, or without one.
	setWaiting := func(waits bool) {
		t.Helper()
		dir, err := openWorkSessions(f.book.Root)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		w, name, err := loadWorkState(dir, f.book.Scope, token)
		if err != nil {
			t.Fatal(err)
		}
		if w.Reasoning == nil {
			t.Fatal("the first preparation keeps a reasoning state")
		}
		if w.Reasoning.Procedure == nil {
			w.Reasoning.Procedure = &workProcedureProgress{}
		}
		w.Reasoning.Procedure.Pending = nil
		if waits {
			w.Reasoning.Procedure.Pending = &notebook.ProcedureSample{Snapshot: notebook.Source{ID: "zz00000000000000", Hash: "zz"}}
		}
		w.Reasoning.Procedure.Indexed = ""
		if err := saveWorkState(dir, name, f.book.Scope, token.Turn, w, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, mcp := range []bool{false, true} {
		ask := func(procedureWaits bool, maxBytes int) (string, bool) {
			t.Helper()
			setWaiting(procedureWaits)
			fields := map[string]any{"query": "CSV export filters", "receipt": receipt, "max_bytes": maxBytes}
			if mcp {
				answer := f.call(map[string]any{"operation": "prepare", "work": fields})
				return answer.Text, answer.IsError
			}
			_, err := workCall(t, f.book, "prepare", fields)
			if err != nil {
				return err.Error(), true
			}
			return "", false
		}
		plainText, refused := ask(false, workMinBudget)
		plain := neededBytesInRefusal.FindStringSubmatch(plainText)
		if !refused || plain == nil {
			t.Fatalf("mcp=%v: a prepare by receipt does not fit in 8,192, and the refusal names the size that fits: %.300s", mcp, plainText)
		}
		waitingText, refused := ask(true, workMinBudget)
		waiting := neededBytesInRefusal.FindStringSubmatch(waitingText)
		if !refused || waiting == nil {
			t.Fatalf("mcp=%v: with a procedure waiting the prepare is refused too, and names the size that fits: %.300s", mcp, waitingText)
		}
		plainNeeded, _ := strconv.Atoi(plain[1])
		needed, _ := strconv.Atoi(waiting[1])
		if needed-plainNeeded < 500 {
			t.Fatalf("mcp=%v: the size named while a procedure waits counts its recovery metadata (plain %d, waiting %d)", mcp, plainNeeded, needed)
		}
		if text, again := ask(true, needed); again {
			t.Fatalf("mcp=%v: a prepare at the named max_bytes %d delivers while a procedure waits: %.300s", mcp, needed, text)
		}
		if _, again := ask(true, needed-1); !again {
			t.Fatalf("mcp=%v: a prepare one byte below the named size is refused, or the named size was not the least (%d)", mcp, needed)
		}
	}
}
