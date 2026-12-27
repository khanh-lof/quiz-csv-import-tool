package csvgen

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"quiz-csv-import-tool/server/internal/radicals"
	"quiz-csv-import-tool/server/internal/store"
)

func TestBookRadicalNotesLeaveNothingToAsk(t *testing.T) {
	level := 2
	opts := Options{ExportType: Radicals, CourseType: Hsk, HskStandard: Hsk2, Level: &level}
	needs, unreadable, err := BookRadicalNotes(opts)
	if err != nil || len(unreadable) > 0 || needCount(needs) == 0 {
		t.Fatalf("%d notes, unreadable %v, %v", needCount(needs), unreadable, err)
	}
	ids := RadicalNoteIDs(needs)
	if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
		t.Error("a note is listed twice")
	}

	// Once they are stored, no exercise asks for anything, choices of lessons that were not planned included.
	notes := store.NewMemoryRadicalDetails()
	var details []store.RadicalDetail
	for _, id := range ids {
		details = append(details, store.RadicalDetail{ID: id, Status: store.RadicalActive})
	}
	if err := notes.Save(context.Background(), details); err != nil {
		t.Fatal(err)
	}
	client := &Client{RadicalDetails: notes, logger: slog.Default()}
	for _, set := range [][]int{{3}, {6, 14}, {1, 7, 13}, {2, 5, 9, 15}, {3, 6, 7, 10, 13}} {
		opts.LessonNumbers = set
		draft, err := (&radicalsSource{Lessons: gatherRadicalsLessons(opts)}).plan()
		if err != nil {
			t.Fatal(err)
		}
		if _, left := client.cachedDetails(context.Background(), draft.Needs()); needCount(left) > 0 {
			t.Errorf("lessons %v still ask for %+v", set, left)
		}
	}
}

func TestParseRadicalNotes(t *testing.T) {
	needs := radicals.Needs{
		Words:      []radicals.WordNeed{{Hanzi: "就", Pinyin: "jiù"}},
		Chars:      []radicals.CharNeed{{Char: "图"}, {Char: "书"}},
		Components: []radicals.ComponentNeed{{Component: "柬"}, {Component: "冬"}},
	}
	answer := `{"words":{"就":"thì"},"chars":{"图":"tranh","书":" ","猫":"mèo"},
"components":{"柬":{"name":"Giản","pinyin":"jiǎn","meaning":"thiệp"},"冬":{"name":"Đông","meaning":"mùa đông"}}}`
	details, rejected, err := ParseRadicalNotes(answer, needs, "me", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var kept, refused []string
	for _, d := range details {
		kept = append(kept, d.ID)
		if d.Model != "me" || d.Status != store.RadicalActive {
			t.Errorf("stored as %+v", d)
		}
	}
	for _, r := range rejected {
		refused = append(refused, r.Key)
	}
	if want := []string{"word:就|jiù", "char:图", "component:柬"}; !slices.Equal(kept, want) {
		t.Errorf("kept %v, want %v", kept, want)
	}
	if want := []string{"char:书", "char:猫", "component:冬"}; !slices.Equal(refused, want) {
		t.Errorf("rejected %v, want %v", refused, want)
	}

	left := RadicalNotesLeft(needs, map[string]bool{"char:图": true}, 2)
	if needCount(left) != 2 || len(left.Chars) != 1 || left.Chars[0].Char != "书" {
		t.Errorf("left %+v", left)
	}
}
