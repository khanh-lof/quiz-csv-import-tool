package bank

import (
	"fmt"
	"slices"
	"testing"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/store"
)

func TestLevelQuotas(t *testing.T) {
	for n, want := range map[int][3]int{10: {4, 4, 2}, 25: {10, 10, 5}, 3: {1, 1, 1}, 4: {2, 1, 1}} {
		if got := levelQuotas(n); got != want {
			t.Errorf("levelQuotas(%d) = %v, want %v", n, got, want)
		}
	}
}

// fullPool has an easy, a medium and a hard question on every word of v.
func fullPool(v csvgen.Vocabulary) []store.Question {
	var pool []store.Question
	for i := range v.Words {
		pool = append(pool,
			mc(fmt.Sprintf("e%d", i), v, i, Easy, SkillMeaning),
			mc(fmt.Sprintf("m%d", i), v, i, Medium, SkillFillBlank),
			mc(fmt.Sprintf("h%d", i), v, i, Hard, SkillDialogue))
	}
	return pool
}

func levels(picks []Pick) [3]int {
	var n [3]int
	for _, p := range picks {
		n[p.Question.Difficulty-1]++
	}
	return n
}

func covered(picks []Pick) map[string]bool {
	words := map[string]bool{}
	for _, p := range picks {
		for _, t := range p.Question.Targets {
			words[t] = true
		}
	}
	return words
}

func TestPlanFromAFullBank(t *testing.T) {
	v := testVocabulary(8, 2)
	for seed := range uint64(5) {
		plan := PlanQuiz(request(csvgen.GimKit, v), fullPool(v), seed)
		if !plan.Complete() || len(plan.Picks) != 20 || plan.Size != 20 || len(plan.Unbanked) != 0 {
			t.Fatalf("seed %d: %d picks, %d gaps, uncovered %v", seed, len(plan.Picks), len(plan.Gaps), plan.Unbanked)
		}
		if got := levels(plan.Picks); got != [3]int{8, 8, 4} {
			t.Errorf("seed %d: levels %v, want 8/8/4", seed, got)
		}
		if words := covered(plan.Picks); len(words) != 8 {
			t.Errorf("seed %d: %d words covered, want 8", seed, len(words))
		}
		if ids := plan.IDs(); len(slices.Compact(slices.Sorted(slices.Values(ids)))) != 20 {
			t.Errorf("seed %d: a question picked twice: %v", seed, ids)
		}
	}
}

func TestPlanCoversEveryWordBeyondTheLevelQuotas(t *testing.T) {
	// Only easy questions, but on every word: covering comes first, so the easy part grows past its 8 places, and
	// the medium part, with the most room, gives the places back, so the quiz keeps its size.
	v := testVocabulary(12, 1)
	var pool []store.Question
	for i := range v.Words {
		pool = append(pool, mc(fmt.Sprintf("e%d", i), v, i, Easy, SkillMeaning))
	}
	plan := PlanQuiz(request(csvgen.Blooket, v), pool, 1)
	if len(covered(plan.Picks)) != 12 || len(plan.Unbanked) != 0 {
		t.Fatalf("covered %d words, uncovered %v", len(covered(plan.Picks)), plan.Unbanked)
	}
	// The medium and hard places left have nothing to take them: they are gaps at their level.
	var gapLevels [3]int
	for _, g := range plan.Gaps {
		gapLevels[g.Difficulty-1]++
		if g.Word == "" || g.Format == FormatTrueFalse {
			t.Errorf("gap %+v", g)
		}
	}
	if gapLevels != [3]int{0, 4, 4} || plan.Size != 20 {
		t.Errorf("gap levels %v, size %d", gapLevels, plan.Size)
	}
}

func TestPlanListsTheGaps(t *testing.T) {
	v := testVocabulary(8, 2)
	// Questions on the first five words only.
	pool := fullPool(v)[:15]
	plan := PlanQuiz(request(csvgen.GimKit, v), pool, 3)
	want := []string{v.Words[5].Key(), v.Words[6].Key(), v.Words[7].Key()}
	if !slices.Equal(plan.Unbanked, want) {
		t.Fatalf("uncovered %v, want %v", plan.Unbanked, want)
	}
	for _, word := range want {
		if !slices.ContainsFunc(plan.Gaps, func(g csvgen.QuestionSpec) bool { return g.Word == word }) {
			t.Errorf("no gap for %s: %+v", word, plan.Gaps)
		}
	}
	if plan.Complete() || plan.Size != 20 || len(plan.Picks)+len(plan.Gaps) != 20 {
		t.Errorf("%d picks, %d gaps, size %d", len(plan.Picks), len(plan.Gaps), plan.Size)
	}
	if !plan.Playable() {
		t.Errorf("%d of %d questions is not playable", len(plan.Picks), plan.Size)
	}
}

func TestPlanKeepsToItsSize(t *testing.T) {
	// More words than the 40 places of a quiz left to its own size: 40 different words, never a 41st question.
	v := testVocabulary(60, 3)
	for seed := range uint64(5) {
		plan := PlanQuiz(request(csvgen.GimKit, v), fullPool(v), seed)
		if !plan.Complete() || plan.Size != 40 || len(covered(plan.Picks)) != 40 || len(plan.Unbanked) != 0 {
			t.Errorf("seed %d: complete %v, size %d, %d words covered", seed, plan.Complete(), plan.Size, len(covered(plan.Picks)))
		}
	}

	// Only easy questions on every word: covering moves places to the easy level, but the quiz stays at 40.
	var easy []store.Question
	for i := range v.Words {
		easy = append(easy, mc(fmt.Sprintf("e%d", i), v, i, Easy, SkillMeaning))
	}
	plan := PlanQuiz(request(csvgen.Blooket, v), easy, 1)
	if plan.Size != 40 || len(plan.Picks)+len(plan.Gaps) != 40 {
		t.Errorf("only easy questions: size %d, %d picks, %d gaps", plan.Size, len(plan.Picks), len(plan.Gaps))
	}
	words := covered(plan.Picks)
	for _, g := range plan.Gaps {
		words[g.Word] = true
	}
	if len(words) != 40 {
		t.Errorf("only easy questions: %d words tested, want 40", len(words))
	}

	// An empty bank: 40 gaps on 40 different words, spread over the three lessons of 20 words each.
	plan = PlanQuiz(request(csvgen.Wayground, v), nil, 2)
	perLesson := map[int]int{}
	gapWords := map[string]bool{}
	for _, g := range plan.Gaps {
		gapWords[g.Word] = true
		for _, w := range v.Words {
			if w.Key() == g.Word {
				perLesson[w.Lesson]++
			}
		}
	}
	if plan.Size != 40 || len(gapWords) != 40 || len(plan.Unbanked) != 60 {
		t.Errorf("empty bank: size %d, %d words, %d unbanked", plan.Size, len(gapWords), len(plan.Unbanked))
	}
	for lesson := 1; lesson <= 3; lesson++ {
		if n := perLesson[lesson]; n < 13 || n > 14 {
			t.Errorf("empty bank: lesson %d has %d of the 40 words, want 13 or 14", lesson, n)
		}
	}
}

func TestPlanTakesTheChosenSize(t *testing.T) {
	v := testVocabulary(8, 1)
	req := request(csvgen.GimKit, v)
	// 30 places (12 easy, 12 medium, 6 hard), and the bank has 8 questions of each level: 22 of them, and 8 to write.
	req.Size = 30
	plan := PlanQuiz(req, fullPool(v), 1)
	if plan.Size != 30 || len(plan.Picks) != 22 || len(plan.Gaps) != 8 || len(covered(plan.Picks)) != 8 {
		t.Errorf("30 of 8 words: size %d, %d picks, %d gaps, %d words", plan.Size, len(plan.Picks), len(plan.Gaps), len(covered(plan.Picks)))
	}
	req.Size = 10
	v = testVocabulary(20, 2)
	req.Vocabulary = v
	plan = PlanQuiz(req, fullPool(v), 1)
	if plan.Size != 10 || !plan.Complete() || len(covered(plan.Picks)) != 10 {
		t.Errorf("10 of 20 words: size %d, complete %v, %d words", plan.Size, plan.Complete(), len(covered(plan.Picks)))
	}
}

func TestPlanLeavesOutQuestionsItMayNotUse(t *testing.T) {
	v := testVocabulary(4, 1)
	var pool []store.Question
	add := func(change func(*store.Question)) {
		q := mc(fmt.Sprintf("q%d", len(pool)), v, len(pool)%4, Easy, SkillMeaning)
		change(&q)
		pool = append(pool, q)
	}
	add(func(q *store.Question) { q.MaxLesson = 2 })  // written for a later lesson
	add(func(q *store.Question) { q.Book = "other" }) // another book
	add(func(q *store.Question) { q.Language = 1 })   // another language
	add(func(q *store.Question) { q.Status = store.QuestionRetired })
	add(func(q *store.Question) { q.Targets = []string{"其他|qítā|pron."} }) // no word of the lessons
	add(func(q *store.Question) { q.Skill = SkillVisual })                 // an image GimKit cannot show
	add(func(*store.Question) {})                                          // fine
	if plan := PlanQuiz(request(csvgen.GimKit, v), pool, 1); !slices.Equal(plan.IDs(), []string{"q6"}) {
		t.Errorf("picked %v, want only q6", plan.IDs())
	}
}

func TestPlanGame(t *testing.T) {
	v := testVocabulary(6, 1)
	var pool []store.Question
	for i := range v.Words {
		pool = append(pool,
			trueFalse(fmt.Sprintf("tf%d", i), v, i),
			mc(fmt.Sprintf("fb%d", i), v, i, Medium, SkillFillBlank),
			wordOrder(fmt.Sprintf("wo%d", i), v, i))
	}
	req := gameRequest(v, []int{1, 4, 6}, 4)
	plan := PlanQuiz(req, pool, 7)
	if !plan.Complete() || plan.Size != 12 {
		t.Fatalf("%d picks, %d gaps", len(plan.Picks), len(plan.Gaps))
	}
	perStage := map[int]int{}
	for _, p := range plan.Picks {
		perStage[p.Stage]++
		if !fitsStage(&p.Question, p.Stage) {
			t.Errorf("%s does not fit stage %d", p.Question.ID, p.Stage)
		}
	}
	if perStage[1] != 4 || perStage[4] != 4 || perStage[6] != 4 {
		t.Errorf("per stage %v", perStage)
	}
	if len(covered(plan.Picks)) != 6 {
		t.Errorf("covered %d of 6 words", len(covered(plan.Picks)))
	}

	// Without word-order questions stage 6 is all gaps, each a sentence to order, and with no question at all
	// in a stage the plan is not playable.
	plan = PlanQuiz(req, slices.DeleteFunc(slices.Clone(pool), func(q store.Question) bool { return q.Format == FormatWordOrder }), 7)
	for _, g := range plan.Gaps {
		if g.Format != FormatWordOrder || g.Difficulty != Hard {
			t.Errorf("stage 6 gap %+v", g)
		}
	}
	if len(plan.Gaps) != 4 || plan.Playable() {
		t.Errorf("%d gaps, playable %v", len(plan.Gaps), plan.Playable())
	}
}

func TestPlanGameUsesTheBankBeforeAskingTheModel(t *testing.T) {
	// Words 0 to 3 have a true/false and a word-order question, words 4 to 7 only a true/false one: whatever cover
	// picks first, the quiz can test all eight words, with stage 6 for the first four.
	v := testVocabulary(8, 1)
	var pool []store.Question
	for i := range v.Words {
		pool = append(pool, trueFalse(fmt.Sprintf("tf%d", i), v, i))
		if i < 4 {
			pool = append(pool, wordOrder(fmt.Sprintf("wo%d", i), v, i))
		}
	}
	for seed := range uint64(20) {
		plan := PlanQuiz(gameRequest(v, []int{1, 6}, 4), pool, seed)
		if !plan.Complete() || len(covered(plan.Picks)) != 8 {
			t.Errorf("seed %d: gaps %+v, %d of 8 words tested", seed, plan.Gaps, len(covered(plan.Picks)))
		}
		if ids := plan.IDs(); len(slices.Compact(slices.Sorted(slices.Values(ids)))) != 8 {
			t.Errorf("seed %d: a question picked twice: %v", seed, ids)
		}
	}

	// Six words have only a true/false question and there are four places for them: two words are left out rather
	// than written by the model, since stored questions on the others fill stage 6.
	pool = slices.DeleteFunc(pool, func(q store.Question) bool { return q.ID == "wo0" || q.ID == "wo1" })
	for _, id := range []string{"x", "y"} {
		pool = append(pool, wordOrder("wo2"+id, v, 2), wordOrder("wo3"+id, v, 3))
	}
	for seed := range uint64(20) {
		plan := PlanQuiz(gameRequest(v, []int{1, 6}, 4), pool, seed)
		if !plan.Complete() || plan.Size != 8 || len(covered(plan.Picks)) != 6 {
			t.Errorf("seed %d: gaps %+v, size %d, %d words tested, want 6", seed, plan.Gaps, plan.Size, len(covered(plan.Picks)))
		}
	}

	// Stage 6 alone: only words 2 and 3 have a sentence to order, but enough of them for its four places.
	if plan := PlanQuiz(gameRequest(v, []int{6}, 4), pool, 1); !plan.Complete() || plan.Size != 4 {
		t.Errorf("stage 6 alone: size %d, gaps %+v", plan.Size, plan.Gaps)
	}

	// A word the bank has no question on is still asked of the model.
	pool = slices.DeleteFunc(pool, func(q store.Question) bool { return q.ID == "tf7" })
	plan := PlanQuiz(gameRequest(v, []int{1, 6}, 4), pool, 1)
	if len(plan.Gaps) != 1 || plan.Gaps[0].Word != v.Words[7].Key() {
		t.Errorf("gaps %+v, want one on %s", plan.Gaps, v.Words[7].Key())
	}
}

func TestPlanGameSharesQuestionsBetweenStages(t *testing.T) {
	// A medium discrimination question fits stages 3 and 5, a hard one only stage 5 and an easy meaning only stage 3
	// (of the two): with just enough of all, neither stage may take what the other needs.
	v := testVocabulary(4, 1)
	var pool []store.Question
	for i := range v.Words {
		pool = append(pool, mc(fmt.Sprintf("d%d", i), v, i, Medium, SkillDiscrimination))
	}
	pool = append(pool, mc("e0", v, 0, Easy, SkillMeaning), mc("e1", v, 1, Easy, SkillMeaning),
		mc("h0", v, 2, Hard, SkillDialogue), mc("h1", v, 3, Hard, SkillDialogue))
	for seed := range uint64(30) {
		plan := PlanQuiz(gameRequest(v, []int{3, 5}, 4), pool, seed)
		if ids := slices.Compact(slices.Sorted(slices.Values(plan.IDs()))); !plan.Complete() || len(ids) != 8 {
			t.Errorf("seed %d: %d questions, gaps %+v", seed, len(ids), plan.Gaps)
		}
		for _, p := range plan.Picks {
			if !fitsStage(&p.Question, p.Stage) {
				t.Errorf("seed %d: %s does not fit stage %d", seed, p.Question.ID, p.Stage)
			}
		}
	}
}

func TestPlanGameStageFit(t *testing.T) {
	v := testVocabulary(1, 1)
	long := mc("long", v, 0, Easy, SkillMeaning)
	long.Answer.Text = "một câu trả lời rất dài hơn sáu chữ"
	finger := mc("finger", v, 0, Hard, SkillDialogue)
	finger.Distractors[0].Text = "2"
	for _, tt := range []struct {
		q     store.Question
		stage int
		want  bool
	}{
		{mc("ok", v, 0, Easy, SkillMeaning), 2, true},
		{mc("ok", v, 0, Easy, SkillMeaning), 4, false}, // a usage stage
		{mc("ok", v, 0, Medium, SkillFillBlank), 4, true},
		{long, 2, false},
		{finger, 5, false},
		{mc("ok", v, 0, Hard, SkillDialogue), 5, true},
		{trueFalse("tf", v, 0), 1, true},
		{wordOrder("wo", v, 0), 6, true},
		{wordOrder("wo", v, 0), 5, false},
	} {
		if got := fitsStage(&tt.q, tt.stage); got != tt.want {
			t.Errorf("%s in stage %d: %v, want %v", tt.q.ID, tt.stage, got, tt.want)
		}
	}
}

func TestPlanWaygroundReservesTheVisualShare(t *testing.T) {
	v := testVocabulary(8, 1)
	plan := PlanQuiz(request(csvgen.Wayground, v), fullPool(v), 2)
	visual := 0
	for _, g := range plan.Gaps {
		if g.Visual {
			visual++
			if !slices.Equal(g.Skills, []string{SkillVisual}) {
				t.Errorf("visual gap %+v", g)
			}
		}
	}
	// 20 questions, csvgen.VisualShare of them visual, rounded up, all easy or medium; the bank has no visual
	// question, so each is a gap.
	want := (20*csvgen.VisualPercent + 99) / 100
	if visual != want || plan.Size != 20 || len(plan.Picks)+visual != plan.Size {
		t.Fatalf("%d visual gaps (want %d), %d picks, size %d", visual, want, len(plan.Picks), plan.Size)
	}
	for _, g := range plan.Gaps {
		if g.Visual && g.Difficulty == Hard {
			t.Errorf("hard visual gap %+v", g)
		}
	}

	// With visual questions in the bank, it is complete.
	pool := fullPool(v)
	for i := range v.Words {
		for level := Easy; level <= Hard; level++ {
			q := mc(fmt.Sprintf("v%d-%d", i, level), v, i, level, SkillVisual)
			q.ImageURL = "https://images.pexels.com/photos/1/pexels-photo-1.jpeg"
			pool = append(pool, q)
		}
	}
	plan = PlanQuiz(request(csvgen.Wayground, v), pool, 2)
	visual = 0
	for _, p := range plan.Picks {
		if p.Question.Skill == SkillVisual {
			visual++
		}
	}
	if !plan.Complete() || visual < want {
		t.Errorf("complete %v with %d visual questions", plan.Complete(), visual)
	}
}

func TestPlanWaygroundCountsEveryVisualQuestion(t *testing.T) {
	v := testVocabulary(8, 1)
	visual := func(id string, word, level int) store.Question {
		q := mc(id, v, word, level, SkillVisual)
		q.ImageURL = "https://images.pexels.com/photos/1/pexels-photo-1.jpeg"
		return q
	}
	countVisual := func(picks []Pick) int {
		n := 0
		for _, p := range picks {
			if p.Question.Skill == SkillVisual {
				n++
			}
		}
		return n
	}

	// An easy, a medium and a hard visual question for four places: the hard one takes a medium place, and the one
	// left to write tests a word a visual question shows but not yet at its level.
	pool := append(fullPool(v), visual("ve", 0, Easy), visual("vm", 1, Medium), visual("vh", 2, Hard))
	plan := PlanQuiz(request(csvgen.Wayground, v), pool, 4)
	if countVisual(plan.Picks) != 3 || len(plan.Gaps) != 1 || plan.Size != 20 {
		t.Fatalf("%d visual picks, gaps %+v, size %d", countVisual(plan.Picks), plan.Gaps, plan.Size)
	}
	if g := plan.Gaps[0]; !g.Visual || g.Difficulty != Easy || (g.Word != v.Words[1].Key() && g.Word != v.Words[2].Key()) {
		t.Errorf("gap %+v", g)
	}
	if got := levels(plan.Picks); got != [3]int{7, 8, 4} {
		t.Errorf("levels %v, want 7/8/4 and the easy gap", got)
	}

	// Four easy visual questions and no medium one: the medium places go to the easy level, and the bank holds it all.
	pool = fullPool(v)
	for i := range 4 {
		pool = append(pool, visual(fmt.Sprintf("ve%d", i), i, Easy))
	}
	plan = PlanQuiz(request(csvgen.Wayground, v), pool, 4)
	if !plan.Complete() || countVisual(plan.Picks) != 4 || levels(plan.Picks) != [3]int{8, 8, 4} {
		t.Errorf("complete %v, %d visual picks, levels %v", plan.Complete(), countVisual(plan.Picks), levels(plan.Picks))
	}
}

func TestRoomForTakesATextPlace(t *testing.T) {
	p := &planner{buckets: []*bucket{
		{difficulty: Easy, visual: true, capacity: 2},
		{difficulty: Easy, capacity: 1, elastic: true},
	}}
	if b := p.roomFor(); b == nil || b.visual {
		t.Errorf("roomFor = %+v, want the text part", b)
	}
	p.buckets[1].gaps = 1
	if b := p.roomFor(); b != nil {
		t.Errorf("roomFor = %+v, want none once the text part is full", b)
	}
}

func TestPlanPrefersTheLeastServed(t *testing.T) {
	v := testVocabulary(8, 1)
	pool := fullPool(v)
	for i := range v.Words {
		// A second set, picked by many quizzes already.
		for _, q := range []store.Question{mc(fmt.Sprintf("se%d", i), v, i, Easy, SkillMeaning), mc(fmt.Sprintf("sm%d", i), v, i, Medium, SkillFillBlank)} {
			q.ServedCount = 100
			pool = append(pool, q)
		}
	}
	served, picks := 0, 0
	for seed := range uint64(10) {
		for _, p := range PlanQuiz(request(csvgen.GimKit, v), pool, seed).Picks {
			picks++
			if p.Question.ServedCount > 0 {
				served++
			}
		}
	}
	if served > 5 {
		t.Errorf("%d of %d picks were questions served 100 times, with fresh ones to spare", served, picks)
	}
}

func TestPlanDependsOnTheSeed(t *testing.T) {
	v := testVocabulary(8, 1)
	pool := append(fullPool(v), fullPool(v)...)
	for i := len(pool) / 2; i < len(pool); i++ {
		pool[i].ID, pool[i].Fingerprint = pool[i].ID+"b", pool[i].ID+"b"
	}
	first := PlanQuiz(request(csvgen.GimKit, v), pool, 1).IDs()
	if again := PlanQuiz(request(csvgen.GimKit, v), pool, 1).IDs(); !slices.Equal(first, again) {
		t.Error("the same seed made another quiz")
	}
	differs := false
	for seed := uint64(2); seed < 6 && !differs; seed++ {
		differs = !slices.Equal(first, PlanQuiz(request(csvgen.GimKit, v), pool, seed).IDs())
	}
	if !differs {
		t.Error("every seed made the same quiz")
	}
}

func TestSpecsForAsksForTheLeftOutWordsFirst(t *testing.T) {
	plan := Plan{
		Gaps:     []csvgen.QuestionSpec{{Word: "a", Difficulty: Easy}, {Word: "b", Difficulty: Hard}},
		Unbanked: []string{"a", "b", "c", "d"},
	}
	var words []string
	for _, spec := range specsFor(plan) {
		words = append(words, spec.Word)
	}
	// The gaps, then one more for each unbanked word: those no gap writes first.
	if want := []string{"a", "b", "c", "d", "a", "b"}; !slices.Equal(words, want) {
		t.Errorf("asked for %v, want %v", words, want)
	}
}
