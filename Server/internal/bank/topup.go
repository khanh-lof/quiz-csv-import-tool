package bank

import (
	"slices"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/store"
)

// MaxTopUp is the most questions TopUpSpecs plans in one go, as many as one model call is asked for.
const MaxTopUp = maxPlanSpecs

// trueFalseEvery makes one easy question in that many a true/false statement, which only the Game's first stage
// plays, so the bank holds some for it.
const trueFalseEvery = 4

// TopUpSpecs plans n questions to add to the bank for the words of a vocabulary outside any quiz (at most
// MaxTopUp): easy, medium and hard in the shares of a quiz, each given to the word the bank, with the questions
// planned so far, holds the fewest questions on at that level, then the fewest in all, the first in the book on a
// tie. They are shaped like a quiz's gaps on the platforms other than the Game, except that one easy question in
// trueFalseEvery is a true/false statement for the Game, whose last stage the hard ones (mc or word_order) serve.
// visual of the easy and medium multiple-choice ones, alternating between the two levels, become visual questions,
// which only Wayground shows. pool is the bank's questions for the vocabulary's book and language
// (store.QuestionBank.Pool); the ones testing other words do not count.
func TopUpSpecs(vocabulary csvgen.Vocabulary, pool []store.Question, n, visual int) []csvgen.QuestionSpec {
	n = min(n, MaxTopUp)
	if n <= 0 || len(vocabulary.Words) == 0 {
		return nil
	}
	held := Coverage(vocabulary, pool)
	quotas := levelQuotas(n)
	var specs []csvgen.QuestionSpec
	easy := 0
	for level := Easy; level <= Hard; level++ {
		for range quotas[level-1] {
			word := ""
			for _, w := range vocabulary.Words {
				if word == "" || fewer(held[w.Key()], held[word], level) {
					word = w.Key()
				}
			}
			c := held[word]
			c[level-1]++
			held[word] = c

			specs = append(specs, textSpec(word, level, &easy))
		}
	}
	makeVisual(specs, visual)
	return specs
}

// makeVisual turns up to n of the easy and medium multiple-choice specs into visual ones, taking an easy and a
// medium one in turn while both levels have some left.
func makeVisual(specs []csvgen.QuestionSpec, n int) {
	var byLevel [2][]int
	for i, s := range specs {
		if s.Format == FormatMC && s.Difficulty <= Medium {
			byLevel[s.Difficulty-1] = append(byLevel[s.Difficulty-1], i)
		}
	}
	for turn := 0; n > 0 && len(byLevel[0])+len(byLevel[1]) > 0; turn++ {
		level := turn % 2
		if len(byLevel[level]) == 0 {
			level = 1 - level
		}
		i := byLevel[level][0]
		byLevel[level] = byLevel[level][1:]
		specs[i].Skills, specs[i].Visual = []string{SkillVisual}, true
		n--
	}
}

// What every word of a lesson should have in the bank: this many text-only questions and this many visual ones
// (with an image), except that a word no picture can show (noPicture) needs no visual one. A lesson as a whole needs
// more than its words do (see LessonSpecs). FillSpecs plans what is missing of both.
const (
	TextPerWord   = 5
	VisualPerWord = 3
)

// The levels a word's questions are planned at, in the shares of a quiz. No hard visual question is written.
var (
	textLevels   = Counts{2, 2, 1}
	visualLevels = Counts{2, 1, 0}
)

// Held is how many text-only and visual questions test a word, per level.
type Held struct {
	Text, Visual Counts
	// NoPicture says no picture can show the word.
	NoPicture bool
}

// MissingText is how many text-only questions the word lacks to have TextPerWord.
func (h Held) MissingText() int { return max(0, TextPerWord-h.Text.Total()) }

// MissingVisual is how many visual questions the word lacks to have VisualPerWord, none for an unpicturable one.
func (h Held) MissingVisual() int {
	if h.NoPicture {
		return 0
	}
	return max(0, VisualPerWord-h.Visual.Total())
}

// Holdings counts, for every word of the vocabulary, the active questions of pool that test it, the visual ones
// apart from the text-only ones.
func Holdings(vocabulary csvgen.Vocabulary, pool []store.Question) map[string]Held {
	var text, visual []store.Question
	for _, q := range pool {
		if q.Skill == SkillVisual {
			visual = append(visual, q)
		} else {
			text = append(text, q)
		}
	}
	texts, visuals := Coverage(vocabulary, text), Coverage(vocabulary, visual)
	unpicturable := noPicture(vocabulary.Book)
	held := make(map[string]Held, len(vocabulary.Words))
	for _, w := range vocabulary.Words {
		held[w.Key()] = Held{Text: texts[w.Key()], Visual: visuals[w.Key()], NoPicture: unpicturable[w.Key()]}
	}
	return held
}

// FillSpecs plans the questions the vocabulary lacks (see Lacking), the words' first, at most MaxTopUp of them.
// missing is how many are lacking in all, planned or not.
func FillSpecs(language csvgen.Language, vocabulary csvgen.Vocabulary, pool []store.Question) (specs []csvgen.QuestionSpec, missing int) {
	word, lesson := Lacking(language, vocabulary, pool)
	specs = slices.Concat(word, lesson)
	return specs[:min(len(specs), MaxTopUp)], len(specs)
}

// Lacking is what the vocabulary's words lack each (wordSpecs), and what the lesson lacks beyond that once those
// questions are written (LessonSpecs). With neither, no quiz of the lesson needs the model.
func Lacking(language csvgen.Language, vocabulary csvgen.Vocabulary, pool []store.Question) (word, lesson []csvgen.QuestionSpec) {
	word = wordSpecs(vocabulary, pool)
	pool = slices.Clone(pool)
	for _, spec := range word {
		pool = append(pool, standIn(spec, language, vocabulary, len(pool)))
	}
	return word, LessonSpecs(language, vocabulary, pool)
}

// wordSpecs plans the questions every word of the vocabulary lacks to have TextPerWord text-only and VisualPerWord
// visual ones (none for an unpicturable word), word by word in the book's order, so that a request cut off at MaxTopUp
// completes the words it reaches. A word's questions go to the levels it is furthest behind at, and as in TopUpSpecs
// one easy text question in trueFalseEvery is a true/false statement.
func wordSpecs(vocabulary csvgen.Vocabulary, pool []store.Question) (specs []csvgen.QuestionSpec) {
	held := Holdings(vocabulary, pool)
	easy := 0
	for _, w := range vocabulary.Words {
		h := held[w.Key()]
		for range h.MissingText() {
			level := furthestBehind(h.Text, textLevels)
			h.Text[level-1]++
			specs = append(specs, textSpec(w.Key(), level, &easy))
		}
		for range h.MissingVisual() {
			level := furthestBehind(h.Visual, visualLevels)
			h.Visual[level-1]++
			specs = append(specs, csvgen.QuestionSpec{
				Word: w.Key(), Format: FormatMC, Skills: []string{SkillVisual}, Difficulty: level, Options: 4, Visual: true,
			})
		}
	}
	return specs
}

// furthestBehind is the level at which have lacks the most questions to reach want, the easiest on a tie.
func furthestBehind(have, want Counts) int {
	best := Easy
	for level := Medium; level <= Hard; level++ {
		if want[level-1]-have[level-1] > want[best-1]-have[best-1] {
			best = level
		}
	}
	return best
}

// textSpec is a text-only question on word at a level; easy counts the easy ones planned so far.
func textSpec(word string, level int, easy *int) csvgen.QuestionSpec {
	spec := csvgen.QuestionSpec{Word: word, Format: FormatMC, Skills: skillsFor[level], Difficulty: level, Options: 4}
	switch level {
	case Easy:
		if *easy%trueFalseEvery == trueFalseEvery-1 {
			spec = csvgen.QuestionSpec{Word: word, Format: FormatTrueFalse, Difficulty: level}
		}
		*easy++
	case Hard:
		// A hard question may also be a sentence to put in order.
		spec.Format = ""
	}
	return spec
}

// Counts are how many questions test a word at each level, easy first.
type Counts [3]int

// Total is the questions at every level.
func (c Counts) Total() int { return c[0] + c[1] + c[2] }

// Coverage counts, for every word of the vocabulary, the active questions of pool that test it, per level.
func Coverage(vocabulary csvgen.Vocabulary, pool []store.Question) map[string]Counts {
	held := make(map[string]Counts, len(vocabulary.Words))
	for _, w := range vocabulary.Words {
		held[w.Key()] = Counts{}
	}
	for _, q := range pool {
		if q.Status != store.QuestionActive || q.Difficulty < Easy || q.Difficulty > Hard {
			continue
		}
		for _, key := range slices.Compact(slices.Sorted(slices.Values(q.Targets))) {
			if c, ok := held[key]; ok {
				c[q.Difficulty-1]++
				held[key] = c
			}
		}
	}
	return held
}

// fewer says whether a word with counts a should get a question of the level before one with counts b.
func fewer(a, b Counts, level int) bool {
	if a[level-1] != b[level-1] {
		return a[level-1] < b[level-1]
	}
	return a.Total() < b.Total()
}
