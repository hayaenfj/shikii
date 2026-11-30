package notebook

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// topicWiki makes the topics of a wiki: for each scene the number of articles of each kind it holds. It returns the articles by scene.
func topicWiki(t *testing.T, b Book, src string, topics []topicSpec) map[string][]Page {
	t.Helper()
	made := map[string][]Page{}
	for _, topic := range topics {
		for _, kind := range []string{"rule", "howto", "criteria", "fact", "history"} {
			for i := 0; i < topic.kinds[kind]; i++ {
				title := fmt.Sprintf("%s %s %d", topic.scene, kind, i)
				made[topic.scene] = append(made[topic.scene], structureArticle(t, b, src, title, kind, topic.scene))
			}
		}
	}
	return made
}

type topicSpec struct {
	scene string
	kinds map[string]int
}

func scenesOf(task MaintenanceTask) []string {
	out := []string{}
	for _, s := range task.Scenes {
		out = append(out, s.Scene)
	}
	return out
}

// A task names at most twelve topics. The ones that say what the article's own scene says come first, then the others, most articles first.
func TestTheTopicsAnArticleIsOfferedPutTheOnesThatSayTheSameFirst(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	topics := []topicSpec{}
	for i := 0; i < 13; i++ {
		topics = append(topics, topicSpec{fmt.Sprintf("when topic %02d", i), map[string]int{"rule": 3}})
	}
	topics = append(topics, topicSpec{"when publishing the release notes", map[string]int{"rule": 2}}) // the 14th by the number of articles
	topicWiki(t, b, src, topics)
	related := structureArticle(t, b, src, "Lonely about notes", "rule", "when publishing release notes")
	unrelated := structureArticle(t, b, src, "Lonely about nothing", "rule", "when lonely")
	unfiled := structureArticle(t, b, src, "Unfiled about notes", "rule", "when publishing release notes")
	if err := b.RewriteWithoutKindScene(unfiled.ID); err != nil {
		t.Fatal(err)
	}
	task, ok := taskOf(t, b, related)
	if !ok || len(task.Scenes) != 12 || task.Scenes[0] != (SceneCount{Scene: "when publishing the release notes", Count: 2}) || task.Scenes[1] != (SceneCount{Scene: "when topic 00", Count: 3}) {
		t.Fatalf("the topic that says the same comes first, though it has the fewest articles, then the others as before: %+v", task.Scenes)
	}
	again, _ := taskOf(t, b, related)
	if !slices.Equal(scenesOf(task), scenesOf(again)) {
		t.Fatalf("the same wiki and article give the same order")
	}
	// an article with no scene has nothing to overlap: the topics keep the order by the number of articles
	if task, ok := taskOf(t, b, unfiled); !ok || len(task.Scenes) != 12 || task.Scenes[0].Scene != "when topic 00" {
		t.Fatalf("no scene, no overlap: %+v", task.Scenes)
	}
	task, ok = taskOf(t, b, unrelated)
	if !ok || len(task.Scenes) != 12 || task.Scenes[0] != (SceneCount{Scene: "when topic 00", Count: 3}) || slices.Contains(scenesOf(task), "when publishing the release notes") {
		t.Fatalf("an article whose scene shares no word keeps the order by the number of articles (a word that most topics have, like when, says nothing): %+v", task.Scenes)
	}
}

// scene-split: the article is in a topic, and another topic that says the same thing holds more articles of its kind.
func TestAnArticleInATopicIsAskedToMoveWhenAnotherTopicOfTheSameSubjectHoldsMoreOfItsKind(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := topicWiki(t, b, src, []topicSpec{
		{"when releasing a version", map[string]int{"rule": 2, "history": 1}},
		{"when releasing version notes", map[string]int{"history": 5}}, // five of the nine history articles of the wiki
		{"when writing docs", map[string]int{"rule": 2, "history": 3}},
		{"when running tests", map[string]int{"rule": 2}},
		{"when fixing bugs", map[string]int{"rule": 2}},
	})
	split := made["when releasing a version"][2] // the history article of the first topic
	task, ok := taskOf(t, b, split)
	if !ok || !slices.Contains(task.Reasons, "scene-split") || len(task.Scenes) == 0 || task.Scenes[0] != (SceneCount{Scene: "when releasing version notes", Count: 5}) {
		t.Fatalf("a history article in a topic whose subject another topic has, with more history articles, is asked, with that topic first: %+v", task)
	}
	for name, p := range map[string]Page{
		"a rule in the same topic (the other topic holds none)":                 made["when releasing a version"][0],
		"a history article in the topic that holds more (its own is bigger)":    made["when releasing version notes"][0],
		"a history article of a topic with no word of its own in another topic": made["when writing docs"][2],
		"an article of a topic that no topic repeats":                           made["when fixing bugs"][0],
	} {
		if task, ok := taskOf(t, b, p); !ok || slices.Contains(task.Reasons, "scene-split") || task.Scenes != nil {
			t.Fatalf("%s is not asked: %+v", name, task)
		}
	}
	// the same wiki gives the same answer, and a review that changes nothing settles it
	again, _ := taskOf(t, b, split)
	if !slices.Equal(scenesOf(task), scenesOf(again)) {
		t.Fatalf("not the same twice: %v, %v", scenesOf(task), scenesOf(again))
	}
	settle(t, b)
	if left, ok := taskOf(t, b, split); ok {
		t.Fatalf("a recorded review settles scene-split: %+v", left)
	}
}

// Not too many: one shared plain word is no overlap, an equal number of the kind is no reason, and a wiki with only a few topics cannot tell
// which words most topics share.
func TestSceneSplitIsNotAskedOnAWeakOverlapOrAnEqualCount(t *testing.T) {
	t.Run("one shared word of two letters is no overlap", func(t *testing.T) {
		b := Book{Root: t.TempDir(), Scope: "/work/project"}
		src := seed(t, b, 1)
		made := topicWiki(t, b, src, []topicSpec{
			{"when going to prod", map[string]int{"rule": 2, "history": 1}},
			{"when pushing to staging", map[string]int{"history": 3}},
			{"when writing docs", map[string]int{"rule": 2}},
			{"when running tests", map[string]int{"rule": 2}},
			{"when fixing bugs", map[string]int{"rule": 2}},
		})
		if task, ok := taskOf(t, b, made["when going to prod"][2]); !ok || slices.Contains(task.Reasons, "scene-split") {
			t.Fatalf("the topics share only \"to\" and \"when\": %+v", task)
		}
	})
	t.Run("an equal number of the kind is not more", func(t *testing.T) {
		b := Book{Root: t.TempDir(), Scope: "/work/project"}
		src := seed(t, b, 1)
		made := topicWiki(t, b, src, []topicSpec{
			{"when releasing a version", map[string]int{"rule": 2, "history": 2}},
			{"when releasing version notes", map[string]int{"history": 2}},
			{"when writing docs", map[string]int{"rule": 2}},
			{"when running tests", map[string]int{"rule": 2}},
			{"when fixing bugs", map[string]int{"rule": 2}},
		})
		if task, ok := taskOf(t, b, made["when releasing a version"][2]); !ok || slices.Contains(task.Reasons, "scene-split") {
			t.Fatalf("the other topic holds as many history articles as this one: %+v", task)
		}
	})
	// A plain English word of any length is one coincidence, like a pair of Han characters: only an identifier (a digit or an underscore in
	// it) is worth two terms. "using" and "release" are not identifiers.
	t.Run("one shared plain English word is no overlap, however long", func(t *testing.T) {
		for _, pair := range [][2]string{{"when using docker images", "when using git hooks"}, {"when writing release notes", "when testing release scripts"}} {
			b := Book{Root: t.TempDir(), Scope: "/work/project"}
			src := seed(t, b, 1)
			made := topicWiki(t, b, src, []topicSpec{
				{pair[0], map[string]int{"rule": 3, "howto": 1}},
				{pair[1], map[string]int{"howto": 3}},
				{"when releasing", map[string]int{"rule": 2}},
				{"when deploying", map[string]int{"rule": 2}},
			})
			for _, p := range made[pair[0]] {
				if p.Kind != "howto" {
					continue
				}
				if task, ok := taskOf(t, b, p); !ok || slices.Contains(task.Reasons, "scene-split") {
					t.Fatalf("%q and %q share one plain word, which says nothing of their subject: %+v", pair[0], pair[1], task)
				}
			}
		}
	})
	t.Run("a word that most topics have says nothing", func(t *testing.T) {
		b := Book{Root: t.TempDir(), Scope: "/work/project"}
		src := seed(t, b, 1)
		made := topicWiki(t, b, src, []topicSpec{
			{"when checking the build", map[string]int{"rule": 2, "history": 1}},
			{"when checking the docs", map[string]int{"history": 3}},
			{"when checking the tests", map[string]int{"rule": 2}},
			{"when checking the logs", map[string]int{"rule": 2}},
		})
		if task, ok := taskOf(t, b, made["when checking the build"][2]); !ok || slices.Contains(task.Reasons, "scene-split") {
			t.Fatalf("every topic says \"checking\" and \"the\", so they do not tie these two topics together: %+v", task)
		}
	})
}

// One shared identifier is enough: a word with a digit or an underscore in it (a version, a name in code) names one thing, and two
// plain English words that two scenes share are enough too.
func TestSceneSplitIsAskedOnOneSharedIdentifierOrTwoSharedEnglishWords(t *testing.T) {
	for name, pair := range map[string][2]string{
		"a word with a digit":       {"when migrating oauth2", "when testing oauth2"},
		"a word with an underscore": {"when changing max_retries", "when testing max_retries"},
		"two plain words":           {"when updating docker images", "when scanning docker images"},
	} {
		t.Run(name, func(t *testing.T) {
			b := Book{Root: t.TempDir(), Scope: "/work/project"}
			src := seed(t, b, 1)
			made := topicWiki(t, b, src, []topicSpec{
				{pair[0], map[string]int{"rule": 3, "howto": 1}},
				{pair[1], map[string]int{"howto": 3}},
				{"when releasing", map[string]int{"rule": 2}},
				{"when deploying", map[string]int{"rule": 2}},
			})
			for _, p := range made[pair[0]] {
				if p.Kind != "howto" {
					continue
				}
				task, ok := taskOf(t, b, p)
				if !ok || !slices.Contains(task.Reasons, "scene-split") || len(task.Scenes) == 0 || task.Scenes[0].Scene != pair[1] {
					t.Fatalf("%q and %q name the same things, and the other topic holds more how-to articles: %+v", pair[0], pair[1], task)
				}
			}
		})
	}
}

// howtoSplitOf builds the wiki and reports whether the maintenance of a how-to article of the topic from carries scene-split, and the
// topics the task names.
func howtoSplitOf(t *testing.T, specs []topicSpec, from string) (bool, []string) {
	t.Helper()
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := topicWiki(t, b, src, specs)
	for _, p := range made[from] {
		if p.Kind == "howto" {
			task, ok := taskOf(t, b, p)
			return ok && slices.Contains(task.Reasons, "scene-split"), scenesOf(task)
		}
	}
	t.Fatalf("the topic %q holds no how-to article", from)
	return false, nil
}

// The count of words can still be fooled by two scenes that share only how a scene is put (here "when" and "using", which most topics of a
// wiki that phrases its scenes in many ways do not share, or which a few English scenes among Japanese ones do not). A topic is asked to
// take an article in only when it is where the wiki gathers that kind: it holds more than half of the wiki's live articles of the kind.
// In a wiki that keeps how-to articles in many topics, no one topic is that place.
func TestSceneSplitIsNotAskedToATopicThatDoesNotGatherTheKindOfTheWiki(t *testing.T) {
	specs := []topicSpec{
		{"when using docker images", map[string]int{"rule": 3, "howto": 1}},
		{"when using git hooks", map[string]int{"howto": 3}}, // three of the twelve how-to articles of the wiki
	}
	for _, scene := range []string{"before releasing", "before deploying", "after merging", "after tagging"} {
		specs = append(specs, topicSpec{scene, map[string]int{"rule": 2, "howto": 2}})
	}
	if split, scenes := howtoSplitOf(t, specs, "when using docker images"); split {
		t.Fatalf("the topics share \"when\" and \"using\" only, and the how-to articles of the wiki are in every topic: %v", scenes)
	}
}

// Whatever the words, the topic an article is sent to holds more than half of the live articles of its kind in the wiki; exactly half is
// not more. Here two scenes share two plain words and the other topic holds three how-to articles to one, and the rest of the wiki's how-to
// articles decide.
func TestSceneSplitIsAskedOnlyToTheTopicThatHoldsMoreThanHalfOfTheKindInTheWiki(t *testing.T) {
	for _, tc := range []struct {
		name      string
		elsewhere int // the how-to articles of the wiki outside the two topics
		split     bool
	}{
		{"three of five", 1, true},
		{"three of six is half", 2, false},
		{"three of eight", 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			split, scenes := howtoSplitOf(t, []topicSpec{
				{"when updating docker images", map[string]int{"rule": 3, "howto": 1}},
				{"when scanning docker images", map[string]int{"howto": 3}},
				{"when releasing", map[string]int{"rule": 2, "howto": tc.elsewhere}},
				{"when deploying", map[string]int{"rule": 2}},
			}, "when updating docker images")
			if split != tc.split || (split && scenes[0] != "when scanning docker images") {
				t.Fatalf("split %v (%v), want %v with the docker topic first", split, scenes, tc.split)
			}
		})
	}
}

func TestSceneSplitIsNotPartOfTheKey(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	made := topicWiki(t, b, src, []topicSpec{
		{"when releasing a version", map[string]int{"rule": 2, "history": 1}},
		{"when releasing version notes", map[string]int{"history": 3}},
		{"when writing docs", map[string]int{"rule": 2}},
		{"when running tests", map[string]int{"rule": 2}},
		{"when fixing bugs", map[string]int{"rule": 2}},
	})
	split := made["when releasing a version"][2]
	task, _ := taskOf(t, b, split)
	raw, _ := json.Marshal(struct {
		Revision     string
		Dependencies map[string]string
	}{task.Revision, task.Dependencies})
	if task.Key != digest(raw)[:16] {
		t.Fatalf("the key is made of the revision and the related revisions alone, whatever structural reasons there are: %s", task.Key)
	}
}
