package bank

import (
	"fmt"
	"slices"
	"testing"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/store"
)

// filled is pool with the questions the specs ask for.
func filled(v csvgen.Vocabulary, pool []store.Question, specs []csvgen.QuestionSpec) []store.Question {
	pool = slices.Clone(pool)
	for _, spec := range specs {
		pool = append(pool, standIn(spec, csvgen.Chinese, v, len(pool)))
	}
	return pool
}

func TestAFilledLessonNeedsNoModel(t *testing.T) {
	// A lesson of one word, a usual one and one of more words than a quiz has places.
	for _, words := range []int{1, 2, 12, 60} {
		t.Run(fmt.Sprint(words), func(t *testing.T) {
			t.Parallel()
			v := testVocabulary(words, 1)
			word, lesson := Lacking(csvgen.Chinese, v, nil)
			if len(word) != words*(TextPerWord+VisualPerWord) {
				t.Errorf("%d questions for the words, want %d", len(word), words*(TextPerWord+VisualPerWord))
			}
			pool := filled(v, nil, slices.Concat(word, lesson))
			if word, lesson := Lacking(csvgen.Chinese, v, pool); len(word)+len(lesson) > 0 {
				t.Errorf("still lacking %d and %d once filled", len(word), len(lesson))
			}
			var reqs []Request
			for size := csvgen.MinQuestionCount; size <= csvgen.MaxQuestionCount; size += 5 {
				for _, platform := range []csvgen.ExportType{csvgen.GimKit, csvgen.Blooket, csvgen.Wayground, csvgen.Kahoot} {
					req := request(platform, v)
					req.Size = size
					reqs = append(reqs, req)
				}
			}
			for mask := 1; mask < 1<<csvgen.GestureStageCount; mask++ {
				var stages []int
				for stage := 1; stage <= csvgen.GestureStageCount; stage++ {
					if mask>>(stage-1)&1 == 1 {
						stages = append(stages, stage)
					}
				}
				for _, per := range []int{csvgen.MinQuestionsPerStage, 7, csvgen.MaxQuestionsPerStage} {
					reqs = append(reqs, gameRequest(v, stages, per))
				}
			}
			for _, req := range reqs {
				// Seeds the rule was not planned with.
				for seed := uint64(100); seed < 103; seed++ {
					if plan := PlanQuiz(req, pool, seed); !plan.Complete() {
						t.Fatalf("platform %d, size %d, stages %v of %d, seed %d: gaps %+v", req.Platform, req.Size, req.Stages, req.PerStage, seed, plan.Gaps)
					}
				}
			}
		})
	}
}

func TestLessonSpecsAskForWhatTheWordRuleMisses(t *testing.T) {
	// Every word has what the word rule asks, but no sentence to order.
	v := testVocabulary(20, 1)
	word, _ := Lacking(csvgen.Chinese, v, nil)
	specs := LessonSpecs(csvgen.Chinese, v, filled(v, nil, word))
	perWord := map[string]int{}
	for _, s := range specs {
		if s.Format == FormatWordOrder {
			perWord[s.Word]++
		}
	}
	if len(perWord) != csvgen.MaxQuestionsPerStage {
		t.Errorf("sentences to order on %d words, want %d different ones: %+v", len(perWord), csvgen.MaxQuestionsPerStage, specs)
	}
}

func TestLessonSpecsKeepVisualQuestionsToPicturableWords(t *testing.T) {
	v := testVocabulary(3, 1)
	spec := csvgen.QuestionSpec{Format: FormatMC, Difficulty: Easy, Visual: true}
	first, second := v.Words[0].Key(), v.Words[1].Key()
	if got := leastHeld(v, nil, spec, map[string]bool{first: true}); got != second {
		t.Errorf("visual question on %q, want %q", got, second)
	}
	all := map[string]bool{first: true, second: true, v.Words[2].Key(): true}
	if got := leastHeld(v, nil, spec, all); got != first {
		t.Errorf("with no picturable word: %q, want %q", got, first)
	}
}
