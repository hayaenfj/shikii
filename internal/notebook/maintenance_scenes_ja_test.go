package notebook

import (
	"slices"
	"testing"
)

// Japanese scenes are split into pairs of characters, so scenes that share a word (here the word for "version", in katakana) overlap.
// The scenes, in English: "when releasing a version" (VER), "when looking at the record of released versions" (REC), "when running
// the tests", "when writing a document", "when writing the tests", "when writing to the wiki".
const (
	sceneVersion  = "\u30d0\u30fc\u30b8\u30e7\u30f3\u3092\u51fa\u3059\u6642"
	sceneRecord   = "\u30d0\u30fc\u30b8\u30e7\u30f3\u306e\u516c\u958b\u306e\u8a18\u9332\u3092\u898b\u308b\u6642"
	sceneRunTests = "\u30c6\u30b9\u30c8\u3092\u6d41\u3059\u6642"
	sceneDocument = "\u6587\u66f8\u3092\u66f8\u304f\u6642"
	sceneTests    = "\u30c6\u30b9\u30c8\u3092\u66f8\u304f\u6642"
	sceneWiki     = "wiki \u306b\u66f8\u304f\u6642"
)

func japaneseTopics(t *testing.T, b Book, src string) map[string][]Page {
	return topicWiki(t, b, src, []topicSpec{
		{sceneVersion, map[string]int{"rule": 3, "history": 1}},
		{sceneRecord, map[string]int{"history": 5}}, // five of the nine history articles of the wiki
		{sceneRunTests, map[string]int{"rule": 2, "history": 3}},
		{sceneDocument, map[string]int{"rule": 2}},
		{sceneTests, map[string]int{"rule": 2}},
		{sceneWiki, map[string]int{"rule": 2}},
	})
}

func TestJapaneseScenesOverlapByPairsOfCharacters(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := japaneseTopics(t, b, src)
	// the article that is alone: its scene is "when announcing a version", which shares the katakana word with two topics, and its ending with one of them
	lonely := structureArticle(t, b, src, "Lonely about versions", "rule", "\u30d0\u30fc\u30b8\u30e7\u30f3\u3092\u77e5\u3089\u305b\u308b\u6642")
	task, ok := taskOf(t, b, lonely)
	if !ok || len(task.Scenes) != 6 || scenesOf(task)[0] != sceneRecord || scenesOf(task)[1] != sceneVersion {
		t.Fatalf("the topics that share the word come first, the one that shares the ending of the scene too (the record topic) before the other: %v", scenesOf(task))
	}
	// the history article of the version topic: the record topic says the same thing and holds five history articles to its one
	split, ok := taskOf(t, b, made[sceneVersion][3])
	if !ok || !slices.Contains(split.Reasons, "scene-split") || scenesOf(split)[0] != sceneRecord {
		t.Fatalf("a history article in one topic of a subject, with more history in the other: %+v", split)
	}
	for name, p := range map[string]Page{
		"a rule of the same topic":                      made[sceneVersion][0],
		"the history of the topic that holds more":      made[sceneRecord][0],
		"the history of a topic that shares one ending": made[sceneRunTests][2], // it shares the last two characters with the version topic and nothing else
		"a rule of a topic that no other topic repeats": made[sceneDocument][0],
	} {
		if task, ok := taskOf(t, b, p); !ok || slices.Contains(task.Reasons, "scene-split") {
			t.Fatalf("%s is not asked: %+v", name, task)
		}
	}
}

// Two scenes that share only the last two characters (the ending "su toki" of "when releasing" and "when running") are not about the same
// thing, though the other topic holds more history articles.
func TestJapaneseScenesThatShareOnlyAnEndingAreNotSplit(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := topicWiki(t, b, src, []topicSpec{
		{sceneVersion, map[string]int{"rule": 3, "history": 1}},
		{sceneRunTests, map[string]int{"rule": 2, "history": 3}},
		{sceneDocument, map[string]int{"rule": 2}},
		{sceneTests, map[string]int{"rule": 2}},
		{sceneWiki, map[string]int{"rule": 2}},
	})
	if task, ok := taskOf(t, b, made[sceneVersion][3]); !ok || slices.Contains(task.Reasons, "scene-split") || task.Scenes != nil {
		t.Fatalf("one shared pair of characters is no overlap: %+v", task)
	}
}

// What the real wiki gave (the pairs the first scene-split asked about that were no reason to move): the scenes below are the ones of that
// wiki, in English "when releasing a version" (sceneVersion), "when changing the text that goes into the agent" (sceneAgentText), "when
// deciding what the next version holds" (sceneNext), "when writing to the wiki" (sceneWiki), "when writing a document" (sceneDocument) and
// "when looking at the record of released versions" (sceneRecord).
const (
	sceneAgentText = "\u30a8\u30fc\u30b8\u30a7\u30f3\u30c8\u306b\u5165\u308b\u6587\u3092\u76f4\u3059\u6642"
	sceneNext      = "\u6b21\u306e\u30d0\u30fc\u30b8\u30e7\u30f3\u306e\u4e2d\u8eab\u3092\u6c7a\u3081\u308b\u6642"
)

// splitTitles are the titles of the articles the maintenance bundle asks to move (scene-split): every task it offers is reviewed with no
// change until it offers none, and the ones that carry the reason are kept.
func splitTitles(t *testing.T, b Book) []string {
	t.Helper()
	found := []string{}
	for round := 0; round < 200; round++ {
		tasks, err := b.Maintenance()
		if err != nil {
			t.Fatal(err)
		}
		if len(tasks) == 0 {
			slices.Sort(found)
			return found
		}
		for _, task := range tasks {
			if slices.Contains(task.Reasons, "scene-split") {
				found = append(found, task.Title)
			}
			reviewNoChange(t, b, task)
		}
	}
	t.Fatal("the reviews never settle")
	return nil
}

func titlesOf(pages []Page) []string {
	out := []string{}
	for _, p := range pages {
		out = append(out, p.Title)
	}
	slices.Sort(out)
	return out
}

// Scenes that share only how a scene is phrased (a particle, the stem of a verb and the word for "time" at its end), or one pair of
// katakana characters by chance, are not about the same thing; a topic that is not a collection of the article's kind is no place to
// move it to; and a history topic that holds the history of a topic of the same subject is.
func TestSceneSplitAsksOnlyForTheTopicThatIsACollectionOfTheKind(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := topicWiki(t, b, src, []topicSpec{
		{sceneVersion, map[string]int{"rule": 3, "howto": 4, "criteria": 1, "fact": 1, "history": 4}},
		{sceneAgentText, map[string]int{"rule": 7}},
		{sceneWiki, map[string]int{"rule": 2, "howto": 6}},
		{sceneDocument, map[string]int{"rule": 5, "howto": 1}},
		{sceneNext, map[string]int{"rule": 1, "howto": 3}},
		{sceneRecord, map[string]int{"history": 14, "rule": 1}},
		{sceneRunTests, map[string]int{"rule": 2}},
		{sceneTests, map[string]int{"rule": 2}},
	})
	want := titlesOf(made[sceneVersion][9:13]) // the four history articles
	if got := splitTitles(t, b); !slices.Equal(got, want) {
		t.Fatalf("only the history of the version topic is asked to move, to the record topic:\n got %v\nwant %v", got, want)
	}
}

// An article in a topic that is itself the collection of its kind has no reason to move, though another topic holds more of the kind.
func TestSceneSplitIsNotAskedOfAnArticleWhoseTopicIsTheCollectionOfItsKind(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	topicWiki(t, b, src, []topicSpec{
		{sceneVersion, map[string]int{"rule": 2, "howto": 3, "history": 8}},
		{sceneRecord, map[string]int{"history": 14, "rule": 1}},
		{sceneDocument, map[string]int{"rule": 2}},
		{sceneRunTests, map[string]int{"rule": 2}},
		{sceneTests, map[string]int{"rule": 2}},
	})
	if got := splitTitles(t, b); len(got) != 0 {
		t.Fatalf("eight of the thirteen articles of the topic are history, so it is a history topic: %v", got)
	}
}

// Two topics that each hold the other's minority are not told to swap them: each is the collection of its own kind.
func TestTwoTopicsThatEachHoldTheOthersMinorityAreNotToldToSwapThem(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	topicWiki(t, b, src, []topicSpec{
		{"when writing release notes", map[string]int{"rule": 1, "howto": 4}},
		{"when checking release notes", map[string]int{"rule": 4, "howto": 1}},
		{"when fixing bugs", map[string]int{"rule": 2}},
		{"when running tests", map[string]int{"rule": 2}},
		{"when auditing docs", map[string]int{"rule": 2}},
	})
	if got := splitTitles(t, b); len(got) != 0 {
		t.Fatalf("a rule of the howto topic would go to the rule topic and a howto of the rule topic to the howto topic, and neither is asked: %v", got)
	}
}

// A few English scenes among Japanese ones: "when" and "using" are in two of the six topics, so the count of words keeps them, and they are
// all the two scenes share. In English the other scenes are "when making a release", "when fixing a setting", "when writing a document" and
// "when running an examination". The wiki keeps how-to articles in every topic, so the git topic is no place where they are gathered.
func TestSceneSplitIsNotAskedForTwoEnglishScenesAmongJapaneseOnes(t *testing.T) {
	specs := []topicSpec{
		{"when using docker images", map[string]int{"rule": 3, "howto": 1}},
		{"when using git hooks", map[string]int{"howto": 3}},
	}
	for _, scene := range []string{"\u30ea\u30ea\u30fc\u30b9\u3092\u4f5c\u308b\u6642", "\u8a2d\u5b9a\u3092\u76f4\u3059\u6642", "\u6587\u66f8\u3092\u66f8\u304f\u6642", "\u8a66\u9a13\u3092\u6d41\u3059\u6642"} {
		specs = append(specs, topicSpec{scene, map[string]int{"rule": 2, "howto": 2}})
	}
	if split, scenes := howtoSplitOf(t, specs, "when using docker images"); split {
		t.Fatalf("the topics share \"when\" and \"using\" only: %v", scenes)
	}
}
