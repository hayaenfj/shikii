package notebook

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

// The topics an article could be filed under are the scenes that two or more live articles share. A wiki has dozens of them, and a task
// names at most maintenanceScenes, so which ones it names matters: the ones that say the same thing as the article's own scene come
// first (the overlap in the words the wiki's search splits a text into), the others follow most articles first, as they always did.
//
// A word that most topics have in their scene ("when", the particles of Japanese, the last syllable of a Japanese scene that ends in the word for "time") says nothing about
// whether two scenes are about the same thing, so a term counts only when at most half of the topics have it. Which terms those are is
// counted over the topics of the wiki at hand, not listed: another wiki, another language, another way of phrasing a scene, the same rule.
const (
	// sceneOverlapNeeded is the overlap below which two scenes are not said to be about the same thing: a single shared term of the
	// ordinary kind (one pair of Han characters, one English word, however long) is a coincidence as often as not, so scene-split asks for
	// at least two of them, or one identifier (a word with a digit or an underscore in it, which weighs identifierWeight).
	sceneOverlapNeeded = 2
	identifierWeight   = 2
)

// topicScenes is the topics of a wiki with the distinctive terms of each topic's scene.
type topicScenes struct {
	topics []topicGroup
	terms  []map[string]int // for each topic, the terms of its scene that at most half of the topics share, with their weight
	kinds  []map[string]int // for each topic, how many of its articles are of each kind
	totals map[string]int   // for each kind, how many live articles of it the wiki holds: the ones in the topics, alone in their scene, and unclassified
}

// sceneTerms are the terms of a scene as the search splits it, without the ones that carry no content (particles, hiragana only), each
// with its weight: an identifier says more than a pair of characters or an English word. The search calls every long word of letters
// and digits an identifier, but a scene is a sentence, and "using" or "release" in it is a plain word, so here only a word with a digit
// or an underscore in it is one (a version, a name in code).
func sceneTerms(scene string) map[string]int {
	out := map[string]int{}
	for term := range searchTerms(scene) {
		if !isContentTerm(term) {
			continue
		}
		out[term] = 1
		if isIdentifierTerm(term) && strings.ContainsFunc(term, func(r rune) bool { return r == '_' || unicode.IsDigit(r) }) {
			out[term] = identifierWeight
		}
	}
	return out
}

// newTopicScenes is the topics with their distinctive terms. topics, alone and unclassified are the three groups groupTopics makes of the
// live articles, so the wiki's articles of a kind are counted over all three, as every live article is in exactly one of them.
func newTopicScenes(topics []topicGroup, alone, unclassified []Page) topicScenes {
	all := make([]map[string]int, len(topics))
	have := map[string]int{}
	for i, t := range topics {
		all[i] = sceneTerms(t.scene)
		for term := range all[i] {
			have[term]++
		}
	}
	for i := range all {
		for term := range all[i] {
			if have[term]*2 > len(topics) {
				delete(all[i], term)
			}
		}
	}
	kinds := make([]map[string]int, len(topics))
	totals := map[string]int{}
	for i, t := range topics {
		kinds[i] = map[string]int{}
		for _, p := range t.pages {
			kinds[i][p.Kind]++
			totals[p.Kind]++
		}
	}
	for _, p := range slices.Concat(alone, unclassified) {
		totals[p.Kind]++
	}
	return topicScenes{topics: topics, terms: all, kinds: kinds, totals: totals}
}

// overlapWith is how much of own (the terms of an article's scene) the topic i says: the weight of the distinctive terms they share.
func (ts topicScenes) overlapWith(own map[string]int, i int) int {
	total := 0
	for term, weight := range own {
		if _, shared := ts.terms[i][term]; shared {
			total += weight
		}
	}
	return total
}

// named is ordered cut to the number of topics a task names.
func (ts topicScenes) named(scene string, lead []int) []SceneCount {
	out := ts.ordered(scene, lead)
	return out[:min(len(out), maintenanceScenes)]
}

// ordered is every topic as the task names them: first the ones whose scene overlaps the scene, the most overlap first, then the rest in
// the order of the topics (most articles first). lead topics go before all of them, in the order given. The topic that has exactly the
// scene (an article that is filed in it already) is not counted as an overlap. The same wiki and the same scene give the same order.
func (ts topicScenes) ordered(scene string, lead []int) []SceneCount {
	own := sceneTerms(scene)
	line := oneLine(scene)
	overlap := make([]int, len(ts.topics))
	for i, t := range ts.topics {
		if t.scene != line {
			overlap[i] = ts.overlapWith(own, i)
		}
	}
	order := make([]int, len(ts.topics))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return overlap[order[a]] > overlap[order[b]] })
	out := make([]SceneCount, 0, len(order))
	for _, i := range lead {
		out = append(out, SceneCount{Scene: ts.topics[i].scene, Count: len(ts.topics[i].pages)})
	}
	for _, i := range order {
		if !containsInt(lead, i) {
			out = append(out, SceneCount{Scene: ts.topics[i].scene, Count: len(ts.topics[i].pages)})
		}
	}
	return out
}

func containsInt(list []int, n int) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

// sceneNoun reports whether a term of a scene carries the thing the scene is about rather than how a scene is phrased. A Japanese scene
// ends in a particle, the stem of a verb and the word for "time" ("...wo naosu toki"), and those pairs of characters hold hiragana; the
// parts that name something are kanji, katakana, letters and digits. A term with a hiragana in it is how the scene is put, so it does not
// show that two scenes say the same thing, however many topics end alike. No term is listed: it is the kind of character that decides.
func sceneNoun(term string) bool {
	for _, r := range term {
		if unicode.In(r, unicode.Hiragana) {
			return false
		}
	}
	return true
}

// nounOverlap is the weight of the terms that name something (sceneNoun) and that two topics' scenes share.
func (ts topicScenes) nounOverlap(a, b int) int {
	total := 0
	for term, weight := range ts.terms[a] {
		if _, shared := ts.terms[b][term]; shared && sceneNoun(term) {
			total += weight
		}
	}
	return total
}

// collectionOf reports whether more than half of the articles of topic i are of kind: the topic is the place where that kind of article
// is kept.
func (ts topicScenes) collectionOf(i int, kind string) bool {
	return ts.kinds[i][kind]*2 > len(ts.topics[i].pages)
}

// gathersTheKind reports whether topic i holds more than half of the live articles of kind that the wiki holds (totals): the wiki keeps that
// kind of article there. The count of words that two scenes share can be fooled (a word most topics lack, however the scenes of a wiki
// are phrased), so a topic is asked to take an article in only when it gathers the kind: in a wiki that keeps a kind in many topics, no
// topic is where it belongs.
func (ts topicScenes) gathersTheKind(i int, kind string) bool {
	return ts.kinds[i][kind]*2 > ts.totals[kind]
}

// asks reports whether an article of kind in topic from is a candidate to move to topic to: the scenes of the two say the same thing in
// the words that name something (at least sceneOverlapNeeded), the topic it would move to is a collection of the kind and holds more of
// it, and the topic it is in is not a collection of the kind (the article is a minority there).
func (ts topicScenes) asks(from, to int, kind string) bool {
	return ts.kinds[from][kind] > 0 && !ts.collectionOf(from, kind) && ts.collectionOf(to, kind) && ts.kinds[to][kind] > ts.kinds[from][kind] &&
		ts.nounOverlap(from, to) >= sceneOverlapNeeded
}

// splitsOf are the topics an article of kind in topic i is asked to move to (see asks) that gather the kind of the wiki (gathersTheKind),
// most overlap first and then the order of the topics. Two topics that would each be asked to hand the other its minority (a rule of a
// how-to topic to the rule topic and a how-to article of the rule topic to the how-to topic) are the collections of two kinds of one
// subject, and neither is asked. That is decided by asks, before gathersTheKind, so the added condition only takes topics away.
func (ts topicScenes) splitsOf(i int, kind string) []int {
	out := []int{}
	for j := range ts.topics {
		if j == i || !ts.asks(i, j, kind) || !ts.gathersTheKind(j, kind) {
			continue
		}
		swap := false
		for other := range ts.kinds[j] {
			swap = swap || ts.asks(j, i, other)
		}
		if !swap {
			out = append(out, j)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return ts.nounOverlap(i, out[a]) > ts.nounOverlap(i, out[b]) })
	return out
}
