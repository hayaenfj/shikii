package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
)

func (s Store) appendJSONL(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MaxLineBytes {
		return fmt.Errorf("record too large: %d bytes > %d (inputs must stay under the line limit)", len(b), MaxLineBytes)
	}
	return s.appendJSONLBytes(path, append(b, '\n'))
}

// jsonlScans counts the scans of a records or labels file in this process, whether or not the file exists.
var jsonlScans atomic.Uint64

// JSONLScans returns how many times this process scanned a records or labels file (tests hold checks that run back to back to one
// scan per file).
func JSONLScans() uint64 { return jsonlScans.Load() }

func (s Store) scanJSONL(path string, fn func(line []byte) error) error {
	return s.scanJSONLLong(path, fn, nil)
}

// errLongLine is a line longer than the reader takes; a reader whose result decides what is removed cannot skip it.
var errLongLine = errors.New("a line is longer than the reader takes")

// scanJSONLLong is scanJSONL with what to do on a line longer than the reader takes: nil skips it like a broken line and reads on.
func (s Store) scanJSONLLong(path string, fn func(line []byte) error, long func() error) error {
	jsonlScans.Add(1)
	f, err := s.openFile(path, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64<<10)
	limit := 2 * MaxLineBytes // larger than the writer's limit (so old records and hand-edited lines can still be read)
	var line []byte
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		if !tooLong {
			line = append(line, chunk...)
			if len(line) > limit+1 {
				tooLong, line = true, nil
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil && err != io.EOF {
			return err
		}
		if tooLong {
			if long != nil {
				if lerr := long(); lerr != nil {
					return lerr
				}
			}
		} else if text := strings.TrimSpace(string(line)); text != "" {
			if ferr := fn([]byte(strings.TrimRight(string(line), "\r\n"))); ferr != nil {
				return ferr
			}
		}
		line, tooLong = line[:0], false
		if err == io.EOF {
			return nil
		}
	}
}

// AppendLabelsOnce appends labels that are not already there with the same trace, spec hash, model, truth and source, under a lock on
// the spec's labels (0.9.3). Outcome truths are decided by hooks that can race (the original session's hook gives up its lock after
// 2 seconds) or retry after a failed save; this makes each one land once. A different truth for the same trace is still written.
func (s Store) AppendLabelsOnce(ls []Label) error {
	if len(ls) == 0 {
		return nil
	}
	path := s.labelsPath(ls[0].SpecID)
	return s.withJSONLAppendLock(path, func() error {
		key := func(l Label) string {
			return l.TraceID + "\x00" + l.SpecHash + "\x00" + l.Model + "\x00" + l.Truth + "\x00" + l.Source
		}
		have := map[string]bool{}
		if err := s.scanJSONL(path, func(line []byte) error {
			var l Label
			if json.Unmarshal(line, &l) == nil {
				have[key(l)] = true
			}
			return nil
		}); err != nil && !os.IsNotExist(err) {
			return err
		}
		var fresh []Label
		for _, l := range ls {
			if !have[key(l)] {
				have[key(l)] = true
				fresh = append(fresh, l)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		buf, err := marshalLabels(fresh)
		if err != nil {
			return err
		}
		return s.appendJSONLBytesLocked(path, buf)
	})
}
