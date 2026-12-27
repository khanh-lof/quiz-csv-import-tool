package bank

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/store"
)

// Request is what a quiz is planned for: the platform, the words to test, and for the Game its stages and how many
// questions each gets, for the other platforms how many questions it has.
type Request struct {
	Platform   csvgen.ExportType
	Language   csvgen.Language
	Vocabulary csvgen.Vocabulary
	Stages     []int
	PerStage   int
	// Size is zero for csvgen.QuizSize of the words.
	Size int
}

// NewRequest is the Request of a creative job's options, false when the bank does not build that quiz: another
// platform, or a course without an embedded textbook.
func NewRequest(opts csvgen.Options) (Request, bool) {
	if !slices.Contains(Platforms, opts.ExportType) {
		return Request{}, false
	}
	vocabulary, ok := csvgen.LessonVocabulary(opts)
	if !ok {
		return Request{}, false
	}
	req := Request{Platform: opts.ExportType, Language: opts.Language, Vocabulary: vocabulary}
	if opts.ExportType == csvgen.GestureQuiz {
		req.Stages, req.PerStage = opts.GestureQuizStages(), opts.GestureQuizQuestions()
	} else {
		req.Size = opts.QuizQuestions(len(vocabulary.Words))
	}
	return req, true
}

const (
	easyShare    = 0.4
	mediumShare  = 0.4
	maxPlanSpecs = 80
)

// levelQuotas splits a quiz of n questions into easy, medium and hard ones: 40%, 40% and the rest, with at least
// one of each when there are three questions or more.
func levelQuotas(n int) [3]int {
	easy, medium := int(math.Round(float64(n)*easyShare)), int(math.Round(float64(n)*mediumShare))
	hard := n - easy - medium
	if n >= 3 && hard < 1 {
		hard = 1
		if medium >= easy {
			medium--
		} else {
			easy--
		}
	}
	return [3]int{easy, medium, hard}
}

// gapDifficulty is the level a gap of each Game stage is written at.
var gapDifficulty = [...]int{Easy, Easy, Medium, Medium, Hard, Hard}

// skillsFor are the skills asked for a gap of a level on the platforms other than the Game.
var skillsFor = [...][]string{
	Easy:   {SkillMeaning, SkillForm},
	Medium: {SkillFillBlank, SkillCollocation, SkillDiscrimination, SkillGrammar},
	Hard:   {SkillDialogue, SkillSituation, SkillTranslation, SkillDiscrimination},
}

// Pick is a question chosen for a quiz, with the Game stage it is played in (zero on the other platforms).
type Pick struct {
	Question store.Question
	Stage    int
}

// Plan is a quiz as far as the bank can build it: the questions it picked, the questions still to write (each
// testing one word, at a level and in a shape that fits where it goes), and the words the bank has no question on
// that fits the quiz.
type Plan struct {
	Picks    []Pick
	Gaps     []csvgen.QuestionSpec
	Unbanked []string
	// Size is the number of questions the quiz is meant to have: the picks and the gaps.
	Size int
	// stages are the Game stages asked for.
	stages []int
	// visualPercent is the least share of the picks that must be visual questions, zero when the platform shows
	// no image.
	visualPercent int
}

// Complete says whether the bank holds the whole quiz.
func (p Plan) Complete() bool { return len(p.Gaps) == 0 }

// Playable says whether the picks make a quiz worth giving although gaps are left: every Game stage has a question,
// and on the other platforms at least half the questions are there, on Wayground with its share of visual ones.
func (p Plan) Playable() bool {
	visual := 0
	for _, pick := range p.Picks {
		if pick.Question.Skill == SkillVisual {
			visual++
		}
	}
	if 100*visual < p.visualPercent*len(p.Picks) {
		return false
	}
	if len(p.stages) > 0 {
		for _, stage := range p.stages {
			if !slices.ContainsFunc(p.Picks, func(pick Pick) bool { return pick.Stage == stage }) {
				return false
			}
		}
		return true
	}
	return len(p.Picks) > 0 && 2*len(p.Picks) >= p.Size
}

// IDs are the ids of the picked questions.
func (p Plan) IDs() []string {
	ids := make([]string, len(p.Picks))
	for i, pick := range p.Picks {
		ids[i] = pick.Question.ID
	}
	return ids
}

// bucket is a part of the quiz to fill: a Game stage, or on the other platforms a difficulty level (on
// Wayground, its visual or its text questions). capacity is how many questions it takes; an elastic bucket takes
// a place from another when that is what covers a word.
type bucket struct {
	stage      int
	difficulty int
	visual     bool
	capacity   int
	elastic    bool
	picked     []int
	gaps       int
	// candidates is how many questions of the pool it could take: the fewer, the sooner it is filled.
	candidates int
}

func (b *bucket) room() int { return b.capacity - len(b.picked) - b.gaps }

type planner struct {
	req     Request
	pool    []store.Question
	buckets []*bucket
	rng     *rand.Rand

	inV        map[string]bool
	covered    map[string]int
	planned    map[string]int
	used       map[int]bool
	skillCount map[string]int
	lastSkill  string
	picks      int
	candidates []int
	// sources is how many candidates test each word: a word few questions test is covered first, while they
	// still have a place.
	sources map[string]int
	// held are the words the bank has a question on, whether this quiz can use it or not.
	held map[string]bool
	// picturable are the words a visual candidate tests, and visualCount how many visual questions test each word
	// at each level, candidates and visual gaps together.
	picturable  map[string]bool
	visualCount map[string][3]int
	// wanted are the words the quiz sets out to test (see choose), in the order their gaps are written.
	wanted      map[string]bool
	wantedOrder []string
}

// PlanQuiz picks the questions of a quiz from the pool, the bank's questions for the book (see store.QuestionBank's
// Pool), and lists what is left to write. It first chooses the words to test, all of them unless the quiz has fewer
// places than words; then it picks, while it can, the question that tests the most of them no pick tests yet, and in
// the Game moves picks between stages for the words left without a place; then every word the bank has no question on
// becomes a gap, as long as a text place is left; then it fills what is left of each part of the quiz, preferring the
// words tested the least, and only a place no stored question fits becomes a gap. Among equals it
// prefers a skill the quiz has less of and a question picked by fewer quizzes before, with a little randomness from
// seed, so that the same request does not always get the same quiz. The quiz never has more questions than its size.
func PlanQuiz(req Request, pool []store.Question, seed uint64) Plan {
	p := &planner{
		req: req, pool: pool, rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)),
		inV: map[string]bool{}, covered: map[string]int{}, planned: map[string]int{}, used: map[int]bool{},
		skillCount: map[string]int{}, sources: map[string]int{}, held: map[string]bool{}, picturable: map[string]bool{}, visualCount: map[string][3]int{},
	}
	for _, w := range req.Vocabulary.Words {
		p.inV[w.Key()] = true
	}
	p.buckets = layout(req)
	for i := range pool {
		q := &pool[i]
		// The store's Pool already keeps to the book, the language and the lessons; the plan does not rely on it.
		if q.Book != req.Vocabulary.Book || q.Language != int(req.Language) || q.MaxLesson > req.Vocabulary.MaxLesson() ||
			q.Status != store.QuestionActive || !slices.ContainsFunc(q.Targets, func(t string) bool { return p.inV[t] }) {
			continue
		}
		for _, t := range q.Targets {
			p.held[t] = true
		}
		if !accepts(req.Platform, q) {
			continue
		}
		placeable := false
		for _, b := range p.buckets {
			if p.takes(b, q) {
				b.candidates++
				placeable = true
			}
		}
		if !placeable {
			continue
		}
		p.candidates = append(p.candidates, i)
		for _, t := range q.Targets {
			p.sources[t]++
			if q.Skill == SkillVisual && p.inV[t] {
				p.picturable[t] = true
				count := p.visualCount[t]
				count[q.Difficulty-1]++
				p.visualCount[t] = count
			}
		}
	}
	// Equal scores then come out in a different order for each seed.
	p.rng.Shuffle(len(p.candidates), func(i, j int) { p.candidates[i], p.candidates[j] = p.candidates[j], p.candidates[i] })
	p.placeVisual()
	p.choose()

	p.cover()
	p.rearrange()
	var gaps []csvgen.QuestionSpec
	for _, key := range p.wantedOrder {
		// A word the bank has questions on, but none this quiz has a place for, waits for fill: a stored question on another word comes
		// before asking the model, and a place nothing stored fits goes to an untested word first.
		if p.covered[key] > 0 || p.held[key] {
			continue
		}
		b := p.roomFor()
		if b == nil {
			break
		}
		gaps = append(gaps, p.reserve(b, key))
	}
	gaps = append(gaps, p.fill()...)

	var unbanked []string
	for _, w := range req.Vocabulary.Words {
		if p.sources[w.Key()] == 0 {
			unbanked = append(unbanked, w.Key())
		}
	}

	plan := Plan{Gaps: gaps, Unbanked: unbanked, stages: req.Stages}
	if req.Platform == csvgen.Wayground {
		plan.visualPercent = csvgen.VisualPercent
	}
	for _, b := range p.buckets {
		for _, i := range b.picked {
			plan.Picks = append(plan.Picks, Pick{Question: pool[i], Stage: b.stage})
		}
	}
	plan.Size = len(plan.Picks) + len(plan.Gaps)
	return plan
}

// layout is the parts of the quiz the request asks for.
func layout(req Request) []*bucket {
	if req.Platform == csvgen.GestureQuiz {
		buckets := make([]*bucket, len(req.Stages))
		for i, stage := range req.Stages {
			buckets[i] = &bucket{stage: stage, difficulty: gapDifficulty[stage-1], capacity: req.PerStage}
		}
		return buckets
	}
	size := req.Size
	if size == 0 {
		size = csvgen.QuizSize(len(req.Vocabulary.Words))
	}
	quotas := levelQuotas(size)
	var visual [3]int
	if req.Platform == csvgen.Wayground {
		visual = visualQuotas(size, quotas)
	}
	var buckets []*bucket
	for level := Easy; level <= Hard; level++ {
		quota := quotas[level-1]
		if req.Platform == csvgen.Wayground {
			buckets = append(buckets, &bucket{difficulty: level, visual: true, capacity: visual[level-1]})
			quota -= visual[level-1]
		}
		buckets = append(buckets, &bucket{difficulty: level, capacity: quota, elastic: true})
	}
	return buckets
}

// visualQuotas places the visual share of a Wayground quiz of size questions, rounded up, at the easy and medium
// levels, the easy one taking the odd one out: the bank writes no hard visual question (see makeVisual), so a hard
// visual place is only given to a hard visual question the bank already holds (see placeVisual).
func visualQuotas(size int, quotas [3]int) [3]int {
	total := (size*csvgen.VisualPercent + 99) / 100
	easy := min((total+1)/2, quotas[Easy-1])
	medium := min(total-easy, quotas[Medium-1])
	easy = min(total-medium, quotas[Easy-1])
	return [3]int{easy, medium, 0}
}

// placeVisual moves the visual places of a level with fewer visual candidates than places to a level with more,
// easy first and hard last, so that every visual question of the bank counts toward the visual share. Each level
// keeps its size: its text part gives or takes the place.
func (p *planner) placeVisual() {
	var visual, text [3]*bucket
	for _, b := range p.buckets {
		if b.stage > 0 {
			return
		}
		if b.visual {
			visual[b.difficulty-1] = b
		} else {
			text[b.difficulty-1] = b
		}
	}
	if visual[0] == nil {
		return
	}
	spare := func(level int) int {
		return min(visual[level].candidates, visual[level].capacity+text[level].capacity) - visual[level].capacity
	}
	for _, from := range []int{Medium - 1, Easy - 1} {
		for visual[from].capacity > visual[from].candidates {
			to := slices.IndexFunc([]int{Easy - 1, Medium - 1, Hard - 1}, func(level int) bool { return level != from && spare(level) > 0 })
			if to < 0 {
				break
			}
			visual[from].capacity--
			text[from].capacity++
			visual[to].capacity++
			text[to].capacity--
		}
	}
}

// choose sets the words the quiz tests: every word when it has a place for each, else as many as it has places,
// the words the bank has a question on first, spread over the lessons.
func (p *planner) choose() {
	places := 0
	for _, b := range p.buckets {
		places += b.capacity
	}
	var banked, unbanked []string
	for _, w := range p.req.Vocabulary.Words {
		if p.sources[w.Key()] > 0 {
			banked = append(banked, w.Key())
		} else {
			unbanked = append(unbanked, w.Key())
		}
	}
	chosen := p.spread(banked, places)
	chosen = append(slices.Clone(chosen), p.spread(unbanked, places-len(chosen))...)
	p.wanted, p.wantedOrder = make(map[string]bool, len(chosen)), chosen
	for _, key := range chosen {
		p.wanted[key] = true
	}
}

// spread is n of the words, all of them in their order when there are no more: else each lesson in proportion to
// its words, shuffled by the quiz's seed.
func (p *planner) spread(words []string, n int) []string {
	if len(words) <= n {
		return words
	}
	lessonOf := map[string]int{}
	for _, w := range p.req.Vocabulary.Words {
		lessonOf[w.Key()] = w.Lesson
	}
	byLesson := map[int][]string{}
	for _, key := range words {
		byLesson[lessonOf[key]] = append(byLesson[lessonOf[key]], key)
	}
	// A word's rank is how far into its own lesson's words it comes, so the first n take each lesson's share.
	rank := map[string]float64{}
	for _, lesson := range slices.Sorted(maps.Keys(byLesson)) {
		keys := byLesson[lesson]
		p.rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		for i, key := range keys {
			rank[key] = (float64(i) + 0.5) / float64(len(keys))
		}
	}
	order := slices.Clone(words)
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(rank[a], rank[b]) })
	return order[:n]
}

// takes says whether the part of the quiz can hold q.
func (p *planner) takes(b *bucket, q *store.Question) bool {
	if b.stage > 0 {
		return fitsStage(q, b.stage)
	}
	if q.Difficulty != b.difficulty {
		return false
	}
	return !b.visual || q.Skill == SkillVisual
}

// cover picks, one at a time, the question that tests the most still untested words, into the part of the quiz
// that suits it best, until none tests a new word or none has a place. Only when no such question has a free place
// does an elastic part take one from another elastic part (see donor): covering every word matters more than the
// mix of levels, but not more than the size of the quiz.
func (p *planner) cover() {
	for {
		best, place := p.bestCover(false)
		if best < 0 {
			if best, place = p.bestCover(true); best < 0 {
				return
			}
		}
		if place.room() <= 0 {
			p.donor(place).capacity--
			place.capacity++
		}
		p.pick(best, place)
	}
}

// rearrange finds a place in the Game for the words cover left untested although the bank has questions on them: the
// stages those questions fit are full, while another stage, which takes other formats, still has room. The other
// platforms need none of this, since their parts take places from each other (see donor).
func (p *planner) rearrange() {
	if p.req.Platform != csvgen.GestureQuiz {
		return
	}
	for _, key := range p.wantedOrder {
		if p.covered[key] == 0 && p.sources[key] > 0 {
			p.place(key, map[*bucket]bool{})
		}
	}
}

// place picks a question on the untested word key, the least served first: in a stage with room, else instead of a
// pick whose words other picks test too, or whose one word can be placed again in the same way. A stage is searched
// once (seen), which is enough since all its picks are tried. It changes nothing when it returns false.
func (p *planner) place(key string, seen map[*bucket]bool) bool {
	var questions []int
	for _, i := range p.candidates {
		if !p.used[i] && slices.Contains(p.pool[i].Targets, key) {
			questions = append(questions, i)
		}
	}
	slices.SortStableFunc(questions, func(a, b int) int { return cmp.Compare(p.pool[a].ServedCount, p.pool[b].ServedCount) })
	for _, i := range questions {
		if b := p.placeFor(&p.pool[i], false); b != nil {
			p.pick(i, b)
			return true
		}
	}
	for _, i := range questions {
		for _, b := range p.buckets {
			if seen[b] || !p.takes(b, &p.pool[i]) {
				continue
			}
			seen[b] = true
			for _, old := range slices.Clone(b.picked) {
				p.unpick(old, b)
				p.pick(i, b)
				lost := p.untested(&p.pool[old])
				if len(lost) == 0 || (len(lost) == 1 && p.place(lost[0], seen)) {
					return true
				}
				p.unpick(i, b)
				p.pick(old, b)
			}
		}
	}
	return false
}

// donor is the elastic part other than b with the most room, which keeps a place, nil when none has room to give.
func (p *planner) donor(b *bucket) *bucket {
	var most *bucket
	for _, d := range p.buckets {
		if d != b && d.elastic && d.room() > 0 && d.capacity > 1 && (most == nil || d.room() > most.room()) {
			most = d
		}
	}
	return most
}

// bestCover is the best question testing a new word and its place, overflow allowed or not; -1 when none.
func (p *planner) bestCover(overflow bool) (int, *bucket) {
	best, bestScore, place := -1, math.Inf(-1), (*bucket)(nil)
	for _, i := range p.candidates {
		if p.used[i] || p.newWords(&p.pool[i]) == 0 {
			continue
		}
		b := p.placeFor(&p.pool[i], overflow)
		if b == nil {
			continue
		}
		if s := p.score(i, false); s > bestScore {
			best, bestScore, place = i, s, b
		}
	}
	return best, place
}

// fill fills what is left of each part, the parts with the fewest candidates first, and returns a gap for every
// place no question fits even when picks move between parts (see resupply), each testing the word the quiz tests the least.
func (p *planner) fill() []csvgen.QuestionSpec {
	order := slices.Clone(p.buckets)
	slices.SortStableFunc(order, func(a, b *bucket) int { return a.candidates - b.candidates })
	var gaps []csvgen.QuestionSpec
	for _, b := range order {
		for b.room() > 0 {
			if !p.resupply(b, map[*bucket]bool{}) {
				break
			}
		}
		for b.room() > 0 && len(p.req.Vocabulary.Words) > 0 {
			gaps = append(gaps, p.reserve(b, p.gapWord(b)))
		}
	}
	return gaps
}

// resupply gives the part one more pick: the best question left that fits it, else a pick of another part that fits
// it too and that the other part can replace in the same way (two stages of the Game may take the same question). A
// part is asked once (seen). It changes nothing when it returns false: no choice of questions fills the place.
func (p *planner) resupply(b *bucket, seen map[*bucket]bool) bool {
	best, bestScore := -1, math.Inf(-1)
	for _, i := range p.candidates {
		if p.used[i] || !p.takes(b, &p.pool[i]) {
			continue
		}
		if s := p.score(i, true); s > bestScore {
			best, bestScore = i, s
		}
	}
	if best >= 0 {
		p.pick(best, b)
		return true
	}
	seen[b] = true
	for _, from := range p.buckets {
		if seen[from] {
			continue
		}
		// Whether the other part finds a replacement does not depend on which of its picks it gives.
		at := slices.IndexFunc(from.picked, func(i int) bool { return p.takes(b, &p.pool[i]) })
		if at < 0 {
			continue
		}
		moved := from.picked[at]
		if p.resupply(from, seen) {
			from.picked = slices.Delete(from.picked, at, at+1)
			b.picked = append(b.picked, moved)
			return true
		}
	}
	return false
}

// placeFor is the part of the quiz that should take q: of those with room that can hold it, the one with the
// fewest candidates, then the most room; failing that, when overflow is allowed, an elastic one that can hold it and
// has a donor.
func (p *planner) placeFor(q *store.Question, overflow bool) *bucket {
	var best *bucket
	for _, b := range p.buckets {
		if b.room() <= 0 || !p.takes(b, q) {
			continue
		}
		if best == nil || b.candidates < best.candidates || (b.candidates == best.candidates && b.room() > best.room()) {
			best = b
		}
	}
	if best != nil || !overflow {
		return best
	}
	for _, b := range p.buckets {
		if b.elastic && p.takes(b, q) && p.donor(b) != nil {
			return b
		}
	}
	return nil
}

// roomFor is the text part with the most room, for a gap on a word no pick tests: nothing shows the word can be
// pictured, so a visual place is left to fill, which prefers a word that can. Nil when no text place is left.
func (p *planner) roomFor() *bucket {
	var best *bucket
	for _, b := range p.buckets {
		if !b.visual && b.room() > 0 && (best == nil || b.room() > best.room()) {
			best = b
		}
	}
	return best
}

// reserve keeps a place of the part for a question to write about word, and says what that question must be.
func (p *planner) reserve(b *bucket, word string) csvgen.QuestionSpec {
	b.gaps++
	p.planned[word]++
	if b.stage > 0 {
		spec := stageSpecOf(b.stage)
		return csvgen.QuestionSpec{Word: word, Format: spec.format, Skills: spec.skills, Difficulty: b.difficulty, Options: spec.options}
	}
	if b.visual {
		count := p.visualCount[word]
		count[b.difficulty-1]++
		p.visualCount[word] = count
		return csvgen.QuestionSpec{Word: word, Format: FormatMC, Skills: []string{SkillVisual}, Difficulty: b.difficulty, Options: 4, Visual: true}
	}
	spec := csvgen.QuestionSpec{Word: word, Format: FormatMC, Skills: skillsFor[b.difficulty], Difficulty: b.difficulty, Options: 4}
	if b.difficulty == Hard {
		// A hard question may also be a sentence to put in order.
		spec.Format = ""
	}
	return spec
}

// gapWord is the word a gap in the part tests: the one the quiz tests the least, but for a visual place, when the
// bank shows some words in visual questions, the one of them with the fewest visual questions at that level, then
// the one the quiz tests the least: the model often fails to picture a word nothing shows can be pictured.
func (p *planner) gapWord(b *bucket) string {
	if !b.visual || len(p.picturable) == 0 {
		return p.leastPlanned()
	}
	level, best := b.difficulty-1, ""
	for _, w := range p.req.Vocabulary.Words {
		key := w.Key()
		if !p.picturable[key] {
			continue
		}
		if best == "" || p.visualCount[key][level] < p.visualCount[best][level] ||
			(p.visualCount[key][level] == p.visualCount[best][level] && p.planned[key] < p.planned[best]) {
			best = key
		}
	}
	return best
}

// leastPlanned is the word the quiz tests the least, picked and still to write together, a chosen word first, then
// the first in the book.
func (p *planner) leastPlanned() string {
	best, bestCount := "", math.MaxInt
	for _, w := range p.req.Vocabulary.Words {
		key := w.Key()
		if n := p.planned[key]; n < bestCount || (n == bestCount && p.wanted[key] && !p.wanted[best]) {
			best, bestCount = key, n
		}
	}
	return best
}

func (p *planner) pick(i int, b *bucket) {
	q := &p.pool[i]
	p.used[i] = true
	b.picked = append(b.picked, i)
	for _, t := range q.Targets {
		if p.inV[t] {
			p.covered[t]++
			p.planned[t]++
		}
	}
	p.skillCount[q.Skill]++
	p.lastSkill = q.Skill
	p.picks++
}

// unpick takes back a pick of the part.
func (p *planner) unpick(i int, b *bucket) {
	q := &p.pool[i]
	delete(p.used, i)
	b.picked = slices.DeleteFunc(b.picked, func(picked int) bool { return picked == i })
	for _, t := range q.Targets {
		if p.inV[t] {
			p.covered[t]--
			p.planned[t]--
		}
	}
	p.skillCount[q.Skill]--
	p.picks--
}

// untested are the words of q the quiz sets out to test that no pick tests yet.
func (p *planner) untested(q *store.Question) []string {
	var words []string
	for _, t := range q.Targets {
		if p.wanted[t] && p.covered[t] == 0 {
			words = append(words, t)
		}
	}
	return words
}

// newWords is how many of q's words no pick tests yet.
func (p *planner) newWords(q *store.Question) int { return len(p.untested(q)) }

// score ranks a candidate: the new words it tests, the fewer other questions test them the better (while covering),
// or how little its words are tested already (while filling); its words of the lessons, a skill the quiz has less
// of, fewer quizzes before, and some chance.
func (p *planner) score(i int, filling bool) float64 {
	q := &p.pool[i]
	inV, tested := 0, 0
	for _, t := range q.Targets {
		if p.inV[t] {
			inV++
			tested += p.covered[t]
		}
	}
	s := 2 * float64(inV)
	if filling {
		s -= 1.5 * float64(tested)
	} else {
		for _, t := range q.Targets {
			if p.wanted[t] && p.covered[t] == 0 {
				s += 10 + 12/float64(p.sources[t])
			}
		}
	}
	if q.Skill == p.lastSkill {
		s -= 3
	}
	s -= 4 * float64(p.skillCount[q.Skill]) / float64(p.picks+1)
	s -= math.Log2(1 + float64(q.ServedCount))
	return s + p.rng.Float64()
}
