package bank

import (
	"fmt"
	"slices"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/gesturequiz"
	"quiz-csv-import-tool/server/internal/store"
)

// The rule for a lesson: the bank holds enough questions on it for the largest quiz a teacher can ask of it on every
// platform, so that no request for the lesson, alone or with others, needs the model. What that takes is not a list of
// numbers kept here: LessonSpecs plans those quizzes with PlanQuiz, and the gaps it finds are what is missing, so a
// change of the quiz sizes, the Game's stages or the visual share changes the rule with it.

// ruleSeeds is how many random quizzes of each kind must be complete.
const ruleSeeds = 5

// largestRequests are the quizzes that ask the most of a lesson: the Game with every stage at its most questions, and
// the largest quiz of the other platforms. The Game comes first since its questions are the most particular, and
// serve the others too. Blooket takes what GimKit takes, and Kahoot the shorter of them.
func largestRequests(language csvgen.Language, vocabulary csvgen.Vocabulary) []Request {
	base := Request{Language: language, Vocabulary: vocabulary}
	game, kahoot, gimkit, wayground := base, base, base, base
	game.Platform, game.PerStage = csvgen.GestureQuiz, csvgen.MaxQuestionsPerStage
	for stage := gesturequiz.FirstStage; stage <= gesturequiz.LastStage; stage++ {
		game.Stages = append(game.Stages, stage)
	}
	kahoot.Platform, kahoot.Size = csvgen.Kahoot, csvgen.MaxQuestionCount
	gimkit.Platform, gimkit.Size = csvgen.GimKit, csvgen.MaxQuestionCount
	wayground.Platform, wayground.Size = csvgen.Wayground, csvgen.MaxQuestionCount
	return []Request{game, kahoot, gimkit, wayground}
}

// LessonSpecs plans the questions to add to pool (the bank's for the vocabulary's book and language) for the largest
// quizzes of the vocabulary to need no model. Each goes to the word with the fewest questions of its kind, a visual
// one to a word a picture can show.
func LessonSpecs(language csvgen.Language, vocabulary csvgen.Vocabulary, pool []store.Question) []csvgen.QuestionSpec {
	if len(vocabulary.Words) == 0 {
		return nil
	}
	pool = slices.Clone(pool)
	unpicturable := noPicture(vocabulary.Book)
	var specs []csvgen.QuestionSpec
	for _, req := range largestRequests(language, vocabulary) {
		for seed := uint64(1); seed <= ruleSeeds; seed++ {
			// The questions planned for the gaps fill them, so the second round finds none; the bound is for safety.
			for range 3 {
				gaps := PlanQuiz(req, pool, seed).Gaps
				if len(gaps) == 0 {
					break
				}
				for _, spec := range gaps {
					if spec.Format == FormatMC {
						// Three wrong answers, so that every platform can show the question.
						spec.Options = 4
					}
					spec.Word = leastHeld(vocabulary, pool, spec, unpicturable)
					specs = append(specs, spec)
					pool = append(pool, standIn(spec, language, vocabulary, len(pool)))
				}
			}
		}
	}
	return specs
}

// leastHeld is the word with the fewest questions of the spec's kind, then the fewest in all, the first in the book on
// a tie. A visual question skips the unpicturable words, unless every word is.
func leastHeld(vocabulary csvgen.Vocabulary, pool []store.Question, spec csvgen.QuestionSpec, unpicturable map[string]bool) string {
	kind, all := map[string]int{}, map[string]int{}
	for i := range pool {
		q := &pool[i]
		same := (q.Skill == SkillVisual) == spec.Visual && (spec.Format == "" || q.Format == spec.Format) && q.Difficulty == spec.Difficulty
		for _, t := range q.Targets {
			all[t]++
			if same {
				kind[t]++
			}
		}
	}
	best := ""
	for _, skipUnpicturable := range []bool{spec.Visual, false} {
		for _, w := range vocabulary.Words {
			key := w.Key()
			if skipUnpicturable && unpicturable[key] {
				continue
			}
			if best == "" || kind[key] < kind[best] || (kind[key] == kind[best] && all[key] < all[best]) {
				best = key
			}
		}
		if best != "" {
			break
		}
	}
	return best
}

// standIn is a question as the spec asks for it, for planning only: what the pool will hold once it is written.
func standIn(spec csvgen.QuestionSpec, language csvgen.Language, vocabulary csvgen.Vocabulary, n int) store.Question {
	q := store.Question{
		ID: fmt.Sprintf("planned-%d", n), Book: vocabulary.Book, Language: int(language), Targets: []string{spec.Word},
		MaxLesson: vocabulary.MaxLesson(), Format: spec.Format, Skill: SkillMeaning, Difficulty: spec.Difficulty,
		Answer: store.Text{Text: "a"}, Status: store.QuestionActive,
	}
	if q.Format == "" {
		q.Format = FormatMC
	}
	if len(spec.Skills) > 0 {
		q.Skill = spec.Skills[n%len(spec.Skills)]
	}
	if q.Format != FormatTrueFalse {
		q.Distractors = []store.Text{{Text: "b"}, {Text: "c"}, {Text: "d"}}
	}
	if q.Format == FormatWordOrder {
		q.Chunks = []store.Text{{Text: "a"}, {Text: "b"}, {Text: "c"}}
	}
	return q
}
