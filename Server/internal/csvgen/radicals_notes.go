package csvgen

import (
	"cmp"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"quiz-csv-import-tool/server/internal/radicals"
	"quiz-csv-import-tool/server/internal/store"
)

// A Radicals exercise of an embedded textbook asks the model only for the notes neither the curated pools nor the
// store of notes hold (radicals_cache.go). This file lets another writer (cmd/bank-questions) fill that store for a
// whole book ahead of the exercises, so that none of them asks.

// maxNoteLength is the longest note a writer may store, in characters.
const maxNoteLength = 200

// BookRadicalNotes are the notes the Radicals exercises of the book of opts need beyond the curated pools, each once,
// and the words whose pinyin the exercise cannot cut into syllables, for which it asks the model whatever the notes.
// Which components an exercise shows depends on its lessons together, so besides every lesson it plans every two
// lessons and every run of three to MaxLessons; other choices of lessons practically never show another component.
func BookRadicalNotes(opts Options) (needs radicals.Needs, unreadable []string, err error) {
	book := textbookFor(opts)
	if book == nil || opts.Language != Chinese {
		return needs, nil, errors.New(NoTextbookMessage)
	}
	sets := lessonSets(book.lessons)
	found, errs := make([]radicals.Needs, len(sets)), make([]error, len(sets))
	var wg sync.WaitGroup
	slots := make(chan struct{}, max(1, runtime.NumCPU()-1))
	for i, set := range sets {
		one := opts
		one.LessonNumbers = set
		lessons := gatherRadicalsLessons(one)
		if len(set) == 1 {
			for _, w := range lessons[0].Words {
				if !hasReading(w.Word) {
					unreadable = appendNew(unreadable, w.Hanzi)
				}
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			draft, err := (&radicalsSource{Lessons: lessons}).plan()
			if errors.Is(err, radicals.ErrNothingToPlay) {
				return
			}
			if err != nil {
				errs[i] = err
				return
			}
			found[i] = draft.Needs()
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	first := func(id string) bool {
		was := seen[id]
		seen[id] = true
		return !was
	}
	for i, n := range found {
		if errs[i] != nil {
			return radicals.Needs{}, nil, errs[i]
		}
		for _, w := range n.Words {
			if first(wordNoteID(w)) {
				needs.Words = append(needs.Words, w)
			}
		}
		for _, c := range n.Chars {
			if first(charNoteID(c)) {
				needs.Chars = append(needs.Chars, c)
			}
		}
		for _, c := range n.Components {
			if first(componentNoteID(c)) {
				needs.Components = append(needs.Components, c)
			}
		}
	}
	return needs, unreadable, nil
}

// lessonSets are the choices of lessons BookRadicalNotes plans: each lesson first, so a note's hints come from it.
func lessonSets(lessons int) [][]int {
	var sets [][]int
	for n := 1; n <= lessons; n++ {
		sets = append(sets, []int{n})
	}
	for a := 1; a <= lessons; a++ {
		for b := a + 1; b <= lessons; b++ {
			sets = append(sets, []int{a, b})
		}
	}
	for size := 3; size <= MaxLessons; size++ {
		for a := 1; a+size-1 <= lessons; a++ {
			var set []int
			for i := range size {
				set = append(set, a+i)
			}
			sets = append(sets, set)
		}
	}
	return sets
}

func wordNoteID(n radicals.WordNeed) string {
	return store.RadicalDetailID(store.RadicalWord, wordDetailKey(n))
}
func charNoteID(n radicals.CharNeed) string { return store.RadicalDetailID(store.RadicalChar, n.Char) }
func componentNoteID(n radicals.ComponentNeed) string {
	return store.RadicalDetailID(store.RadicalComponent, n.Component)
}

// RadicalNoteIDs are the ids (store.RadicalDetailID) the notes are stored under.
func RadicalNoteIDs(needs radicals.Needs) []string {
	var ids []string
	for _, n := range needs.Words {
		ids = append(ids, wordNoteID(n))
	}
	for _, n := range needs.Chars {
		ids = append(ids, charNoteID(n))
	}
	for _, n := range needs.Components {
		ids = append(ids, componentNoteID(n))
	}
	return ids
}

// RadicalNotesLeft is needs without the notes held, at most limit of them (all when limit is zero).
func RadicalNotesLeft(needs radicals.Needs, held map[string]bool, limit int) radicals.Needs {
	left := radicals.Needs{Words: []radicals.WordNeed{}, Chars: []radicals.CharNeed{}, Components: []radicals.ComponentNeed{}}
	take := func(id string) bool { return !held[id] && (limit == 0 || needCount(left) < limit) }
	for _, n := range needs.Words {
		if take(wordNoteID(n)) {
			left.Words = append(left.Words, n)
		}
	}
	for _, n := range needs.Chars {
		if take(charNoteID(n)) {
			left.Chars = append(left.Chars, n)
		}
	}
	for _, n := range needs.Components {
		if take(componentNoteID(n)) {
			left.Components = append(left.Components, n)
		}
	}
	return left
}

// RadicalNotesPrompt is the request the model would get for the notes: its instructions and its message.
func RadicalNotesPrompt(needs radicals.Needs) (instructions, message string) {
	req := buildRadicalsDetailsRequest("", needs)
	return req.Instructions, req.Input[0].Content[0].Text
}

// RejectedNote is an answered note that cannot be stored, and why.
type RejectedNote struct{ Key, Reason string }

// ParseRadicalNotes reads an answer to RadicalNotesPrompt as the notes to store, written by writer. Only notes among
// needs are taken; an incomplete, overlong or unasked one is rejected.
func ParseRadicalNotes(text string, needs radicals.Needs, writer string, now time.Time) ([]store.RadicalDetail, []RejectedNote, error) {
	var answer detailsAnswer
	if err := decodeJSONAnswer(text, &answer); err != nil {
		return nil, nil, err
	}
	var kept []store.RadicalDetail
	var rejected []RejectedNote
	known := map[string]bool{}
	for _, d := range noteDetails(answer, needs, writer, now) {
		// noteDetails names a word by its pinyin too, the answer by its characters alone.
		name, _, _ := strings.Cut(d.Key, "|")
		known[d.Kind+name] = true
		switch {
		case d.Meaning == "":
			rejected = append(rejected, RejectedNote{d.ID, "no meaning"})
		case d.Kind == store.RadicalComponent && (d.Name == "" || d.Pinyin == ""):
			rejected = append(rejected, RejectedNote{d.ID, `a component needs a name and a pinyin ("—" for none)`})
		case utf8.RuneCountInString(d.Meaning) > maxNoteLength || utf8.RuneCountInString(d.Name) > maxNoteLength:
			rejected = append(rejected, RejectedNote{d.ID, "too long"})
		default:
			kept = append(kept, d)
		}
	}
	unknown := func(kind, key string) {
		if !known[kind+key] {
			rejected = append(rejected, RejectedNote{store.RadicalDetailID(kind, key), "empty, already stored or not asked for"})
		}
	}
	for key := range answer.Words {
		unknown(store.RadicalWord, key)
	}
	for key := range answer.Chars {
		unknown(store.RadicalChar, key)
	}
	for key := range answer.Components {
		unknown(store.RadicalComponent, key)
	}
	slices.SortFunc(rejected, func(a, b RejectedNote) int { return cmp.Compare(a.Key, b.Key) })
	return kept, rejected, nil
}
