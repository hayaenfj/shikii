package notebook

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

// SceneCount is a scene and the number of live articles filed under it.
type SceneCount struct {
	Scene string `json:"scene"`
	Count int    `json:"count"`
}

// topicGroup is the live articles of one scene that has two or more of them. scene is on one line (oneLine).
type topicGroup struct {
	scene string
	pages []Page
}

// groupTopics sorts the live pages into the scenes with two or more pages (most pages first, ties by the characters of the scene), the
// pages that stand alone in their scene, and the pages without a kind or a scene (the ones Unclassified lists). A scene is compared as
// the text of one line (oneLine: the spaces around it gone and every run of white space, an ideographic space included, one space), as
// the index writes it, so two spellings that differ only in the spaces are one topic and never two headings of the same name. The scene
// of a saved page is not rewritten. Every page is in exactly one of the three, and the pages of each are in index order (sortForIndex),
// so the same pages always give the same groups.
func groupTopics(live []Page) (topics []topicGroup, alone, unclassified []Page) {
	byScene := map[string][]Page{}
	for _, p := range live {
		scene := oneLine(p.Scene)
		if p.Kind == "" || scene == "" {
			unclassified = append(unclassified, p)
			continue
		}
		byScene[scene] = append(byScene[scene], p)
	}
	for scene, pages := range byScene {
		if len(pages) >= 2 {
			topics = append(topics, topicGroup{scene: scene, pages: pages})
		} else {
			alone = append(alone, pages...)
		}
	}
	sort.Slice(topics, func(i, j int) bool {
		if len(topics[i].pages) != len(topics[j].pages) {
			return len(topics[i].pages) > len(topics[j].pages)
		}
		return topics[i].scene < topics[j].scene
	})
	for _, t := range topics {
		sortForIndex(t.pages)
	}
	sortForIndex(alone)
	sortForIndex(unclassified)
	return topics, alone, unclassified
}

// sortForIndex puts pages in the order the index lists them: kind in the order of Kinds (history last, a kind that is not one of them
// after it), and by id within a kind.
func sortForIndex(pages []Page) {
	rank := func(kind string) int {
		if i := slices.Index(Kinds, kind); i >= 0 {
			return i
		}
		return len(Kinds)
	}
	sort.Slice(pages, func(i, j int) bool {
		if ri, rj := rank(pages[i].Kind), rank(pages[j].Kind); ri != rj {
			return ri < rj
		}
		return pages[i].ID < pages[j].ID
	})
}

// TopicSummary is what the session start tells of the wiki: the scenes that two or more live articles share, most articles first (the
// count the headings of the index have; a scene is given on one line, as the index writes it), how many live articles the wiki has, and
// the absolute path of index.md. IndexPath is empty unless index.md holds exactly the index the live articles make now, so a wiki whose
// index is still in an older form, or has none, is not pointed at.
type TopicSummary struct {
	Scenes    []SceneCount
	Articles  int
	IndexPath string
}

// Topics reads the live articles once and, only when some scene has two or more of them, index.md once, to compare it with the index
// the articles make. It never writes index.md: Lint and saving do.
func (b Book) Topics() (TopicSummary, error) {
	b = b.scopedRead()
	pages, _, err := b.pages()
	if err != nil {
		return TopicSummary{}, err
	}
	live := b.liveOf(pages, nil)
	groups, _, _ := groupTopics(live)
	out := TopicSummary{Scenes: sceneCounts(groups), Articles: len(live)}
	if len(groups) == 0 {
		return out, nil
	}
	if dir, err := b.directory(false, "pages"); err == nil {
		if path := filepath.Join(dir, "index.md"); fileHolds(path, indexOf(live)) {
			out.IndexPath = path
		}
	}
	return out, nil
}

// sceneCounts is the scenes of groups with their article counts, in the order of groups (a scene is given on one line, as the index
// writes it). It is empty, not nil, when there is no group.
func sceneCounts(groups []topicGroup) []SceneCount {
	out := make([]SceneCount, 0, len(groups))
	for _, g := range groups {
		out = append(out, SceneCount{Scene: g.scene, Count: len(g.pages)})
	}
	return out
}

// fileHolds reports whether the regular file at path (not a link) holds exactly want. At most one byte more than want is read.
func fileHolds(path string, want []byte) bool {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return false
	}
	got, err := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
	return err == nil && bytes.Equal(got, want)
}

// writeIndex writes index.md of the wiki in dir. It is the only place that writes the file: a save (publishIngest, which every
// operation that changes which articles are live goes through, under the page lock) and Lint call it.
func writeIndex(dir string, index []byte) error {
	return writeFile(filepath.Join(dir, "index.md"), index)
}

// index is the contents of index.md for pages (all the pages of the wiki): the live ones, by topic.
func (b Book) index(pages []Page) []byte {
	return indexOf(b.liveOf(pages, nil))
}

// indexOf is the index of the live pages: a heading for each scene that two or more of them share (most articles first), then the
// articles that are alone in their scene (Other topics) and the ones with no kind or scene (Unclassified). A section with no article is
// not written. The same pages give the same bytes.
func indexOf(live []Page) []byte {
	var out strings.Builder
	out.WriteString("# Wiki grown from conversations\n\nAn index of lessons the AI summarized from source records. Each lesson is a hypothesis, not permission to act or a correct answer.\n\nRead an article in full with `shikii wiki query lesson:<id>`.\n")
	topics, alone, unclassified := groupTopics(live)
	for _, t := range topics {
		writeIndexSection(&out, t.scene, t.pages, false)
	}
	writeIndexSection(&out, "Other topics", alone, true)
	writeIndexSection(&out, "Unclassified", unclassified, true)
	out.WriteString("\nChange history: [log.md](log.md)\n")
	return []byte(out.String())
}

// writeIndexSection writes the heading and the lines of one section; nothing when it has no page. withScene adds the scene to a line.
// The heading, the title and the scene are written by indexText, so none of them is more than text.
func writeIndexSection(out *strings.Builder, heading string, pages []Page, withScene bool) {
	if len(pages) == 0 {
		return
	}
	fmt.Fprintf(out, "\n## %s (%d)\n\n", indexText(heading), len(pages))
	for _, p := range pages {
		fmt.Fprintf(out, "- [%s](%s.md) \u2014 ", indexTitle(p), p.ID)
		if p.Kind != "" {
			out.WriteString(p.Kind + ", ")
		}
		out.WriteString("lesson:" + p.ID)
		if scene := oneLine(p.Scene); withScene && scene != "" {
			out.WriteString(", scene: " + indexText(scene))
		}
		out.WriteString("\n")
	}
}

// oneLine is s as a single line: every run of white space (a line break included) becomes one space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// indexText is s as text on one line of the index, whatever it holds: line breaks and runs of white space become one space, and what
// could end the link text, start raw HTML or open a code span that runs from a title over the link to the scene of the same line gets
// an escape (a backslash, a square bracket and a backtick a backslash before it, a less-than sign "&lt;", and an ampersand "&amp;" so that
// a text that holds "&lt;" is not the text that holds "<"). An asterisk or an underscore
// is left as it is: it cannot cross the end of the link text or of the line, so it only styles the words it is in, and the title stays
// as the person wrote it for the agent that reads the file as plain text. The heading of a topic, the title of a line and the scene of a
// line are all written through this, so one text is escaped one way wherever it stands.
func indexText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "`", "\\`", "<", "&lt;", "&", "&amp;").Replace(oneLine(s))
}

// indexTitle is the title of p as the text of a Markdown link on one line (indexText). The id stands in for a title that is empty.
func indexTitle(p Page) string {
	if oneLine(p.Title) == "" {
		return p.ID
	}
	return indexText(p.Title)
}

func logEvent(dir, key string) error {
	path := filepath.Join(dir, "log.md")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	_, _ = f.Seek(max(int64(0), info.Size()-(1<<20)), io.SeekStart)
	tail, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return err
	}
	if !bytes.Contains(tail, []byte(" | "+key+"\n")) {
		start := ""
		if len(tail) > 0 && tail[len(tail)-1] != '\n' {
			start = "\n" // an interrupted write left the last line without its newline
		}
		_, err = fmt.Fprintf(f, "%s- %s | %s\n", start, time.Now().UTC().Format(time.RFC3339), key)
	}
	return err
}
