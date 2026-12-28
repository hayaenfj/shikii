package main

// Work records (.shikii/handoff/, 0.8.1): the place for work files that are rewritten along the way (audit reports, release steps and logs, diffs, images).
// Lessons go in the wiki, evidence as it stood when checked goes in the wiki's sources, and things rewritten as the work goes on go here.
// The CLI is shikii handoff, MCP is the handoff_* operations of shikii_wiki, and the page shows them under "Work records" in the knowledge section (read only).

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hayaenfj/shikii/internal/handoff"
)

func runHandoff(root string, req notebookRequest) (any, error) {
	b := handoff.Book{Store: root}
	req.Path = handoffName(root, req.Path)
	switch req.Operation {
	case "handoff_list":
		list, err := b.List()
		if err != nil {
			return nil, err
		}
		return map[string]any{"folder": ".shikii/handoff/", "files": list}, nil
	case "handoff_read":
		return b.Read(req.Path)
	case "handoff_write", "handoff_append":
		entry, err := b.Write(req.Path, req.Content, req.Operation == "handoff_append")
		if errors.Is(err, handoff.ErrNoText) {
			// the MCP tool and the HTTP endpoint take the text in content: left out or blank, handoff_write replaced the record
			// with 0 bytes (audit of 0.31.0). The CLI answers its own empty standard input before it gets here.
			return nil, errors.New(emptyHandoffText("content", req.Operation+" takes the text of the work record in it"))
		}
		if err != nil {
			return nil, err
		}
		return entry, nil
	}
	return nil, errors.New("usage: handoff_list / handoff_read / handoff_write / handoff_append")
}

// emptyHandoffText is the refusal of a write or an append whose text holds nothing to read (handoff.HasText), one sentence for
// every entry with the entry's own name for where the text goes: standard input on the CLI, content through the MCP tool.
func emptyHandoffText(where, reads string) string {
	return where + " was empty: " + reads + ", and nothing was written"
}

// cmdHandoff is shikii handoff list | read <path> | write <path> | append <path> (write and append take the body on standard input).
func cmdHandoff(args []string) error {
	if helpAsked(args, 1) {
		return printAgentUsage("handoff")
	}
	usage := usageRefusal("handoff", handoffProblem(args))
	if len(args) == 0 || handoffProblem(args) != "" {
		return usage
	}
	root, _, err := agentProjectStore()
	if err != nil {
		return err
	}
	req := notebookRequest{Operation: "handoff_" + args[0]}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return usage
		}
		list, err := (handoff.Book{Store: root}).List()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Fprintln(stdout, "No work records yet (.shikii/handoff/)")
			return nil
		}
		kind := map[string]string{"text": "text", "image": "image", "other": "other"}
		for _, e := range list {
			fmt.Fprintf(stdout, "%s\t%s\t%d\t%s\n", e.Modified.Local().Format("2006-01-02 15:04"), kind[e.Kind], e.Size, e.Path)
		}
		return nil
	case "read":
		if len(args) != 2 {
			return usage
		}
		f, err := (handoff.Book{Store: root}).Read(handoffName(root, args[1]))
		if err != nil {
			return err
		}
		if f.Content == "" && f.Note != "" {
			fmt.Fprintf(stdout, "%s (%d bytes): %s\n", f.Path, f.Size, f.Note)
			return nil
		}
		_, err = io.WriteString(stdout, f.Content)
		return err
	case "write", "append":
		if len(args) != 2 {
			return usage
		}
		data, err := io.ReadAll(io.LimitReader(stdin, (1<<20)+1))
		if err != nil {
			return err
		}
		if len(data) > 1<<20 {
			return errors.New("standard input is over 1 MiB. Split it into pieces of 1 MiB and append them")
		}
		if !handoff.HasText(string(data)) {
			// an agent's shell gives an empty standard input when nothing is piped: write replaced the record with 0 bytes. An
			// input of a byte order mark alone is as empty (it replaced the record with the mark)
			return usageRefusal("handoff", emptyHandoffText("standard input", "shikii handoff "+args[0]+" reads the text from it"), "handoff "+args[0]+" <work>/report.md")
		}
		req.Path, req.Content = args[1], string(data)
		res, err := runHandoff(root, req)
		if err != nil {
			return err
		}
		e := res.(handoff.Entry)
		fmt.Fprintf(stdout, "wrote: %s (%d bytes)\n", shownHandoffPath(root, e.Path), e.Size)
		return nil
	}
	return usage
}

// handoffOperations is what each operation of shikii handoff takes: how many paths, and whether it reads a text from standard
// input. Only an operation listed with text is told where its text goes.
var handoffOperations = map[string]struct {
	paths int
	text  bool
}{"list": {0, false}, "read": {1, false}, "write": {1, true}, "append": {1, true}}

// handoffProblem says what is wrong with the arguments of shikii handoff ("" when only the operation is missing).
func handoffProblem(args []string) string {
	if len(args) == 0 {
		return ""
	}
	takes, known := handoffOperations[args[0]]
	switch {
	case !known:
		return fmt.Sprintf("handoff has no operation %q", args[0])
	case len(args) > 1 && strings.HasPrefix(args[1], "-"):
		return "handoff " + args[0] + " takes no flags"
	case len(args)-1 < takes.paths:
		return "handoff " + args[0] + " needs the path of a work record"
	case len(args)-1 > takes.paths && takes.paths == 0:
		return "handoff list takes no arguments"
	case len(args)-1 > takes.paths && takes.text:
		return "handoff " + args[0] + " takes one path (the text goes on standard input, not as an argument)"
	case len(args)-1 > takes.paths:
		// read prints a record and reads nothing: it was told that "the text goes on standard input" (audit of 0.31.0)
		return "handoff " + args[0] + " takes one path (one work record at a time)"
	}
	return ""
}

// handleHandoffList lists what one folder of the work records holds (dir, relative to the place), for the page when a person opens
// the folder: {entries, more}, more counting the older entries past handoff.FolderMax. A bad path is 400, a folder that is not there 404, a place or a folder above that cannot be read 500.
func (s *server) handleHandoffList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, errors.New("the work record endpoint only accepts GET"))
		return
	}
	dir := r.URL.Query().Get("dir")
	entries, more, err := (handoff.Book{Store: s.o.storeDir}).Folder(dir)
	if err != nil {
		code := 500 // the place or the folder could not be read (a place that is a link, a permission): not a folder that is missing
		if _, cerr := handoff.Clean(dir); cerr != nil && dir != "" {
			code = 400
		} else if errors.Is(err, fs.ErrNotExist) {
			code = 404
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, 200, map[string]any{"entries": entries, "more": more})
}

// handleHandoffFile is the endpoint the page uses to read one work record (GET ?path=). Images are served as images and text as text/plain (never rendered as HTML).
func (s *server) handleHandoffFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, errors.New("the work record endpoint only accepts GET"))
		return
	}
	f, e, err := (handoff.Book{Store: s.o.storeDir}).Open(r.URL.Query().Get("path"))
	if err != nil {
		code := 404
		if _, cerr := handoff.Clean(r.URL.Query().Get("path")); cerr != nil { // a bad path (outside the folder, hidden name, ...) is 400; a missing file is 404
			code = 400
		}
		writeErr(w, code, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "no-store")
	switch e.Kind {
	case "image":
		h.Set("Content-Type", handoff.ImageTypes[strings.ToLower(path.Ext(e.Path))])
	case "text":
		h.Set("Content-Type", "text/plain; charset=utf-8")
	default:
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", "attachment")
	}
	h.Set("Content-Length", fmt.Sprint(e.Size))
	_, _ = io.Copy(w, io.LimitReader(f, e.Size))
}

// handoffName takes the whole path shownHandoffPath prints back to the name in the place, on which the place's own checks then run.
// Any other path stays as it was given.
func handoffName(root, p string) string {
	if name, ok := strings.CutPrefix(p, filepath.Join(root, "handoff")+string(filepath.Separator)); ok {
		return filepath.ToSlash(name)
	}
	return p
}

// shownHandoffPath is how a written work record is named to the person: .shikii/handoff/<name> when the project's folder is the
// current one, else the whole path. From a subfolder or a worktree kept under the project the short form names a file that is not there.
func shownHandoffPath(root, name string) string {
	if cwd, err := os.Getwd(); err == nil && sameFolder(cwd, filepath.Dir(root)) {
		return ".shikii/handoff/" + name
	}
	return filepath.Join(root, "handoff", filepath.FromSlash(name))
}
