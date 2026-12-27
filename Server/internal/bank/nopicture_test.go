package bank

import (
	"io/fs"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"quiz-csv-import-tool/server/internal/csvgen"
)

// A corrected lesson document changes a word's key, which would silently drop its exemption.
func TestNoPictureKeysNameWordsOfTheirBook(t *testing.T) {
	courses := map[string]url.Values{
		"hsk2-1":  {"courseType": {"Hsk"}, "hskStandard": {"2"}, "level": {"1"}},
		"hsk2-2":  {"courseType": {"Hsk"}, "hskStandard": {"2"}, "level": {"2"}},
		"hsk2-3":  {"courseType": {"Hsk"}, "hskStandard": {"2"}, "level": {"3"}},
		"hsk3-1":  {"courseType": {"Hsk"}, "hskStandard": {"3"}, "level": {"1"}},
		"hsk3-2":  {"courseType": {"Hsk"}, "hskStandard": {"3"}, "level": {"2"}},
		"hsk3-3":  {"courseType": {"Hsk"}, "hskStandard": {"3"}, "level": {"3"}},
		"hsk3-4":  {"courseType": {"Hsk"}, "hskStandard": {"3"}, "level": {"4"}},
		"yct-1":   {"courseType": {"Yct"}, "level": {"1"}},
		"yct-6":   {"courseType": {"Yct"}, "level": {"6"}},
		"gs-10":   {"courseType": {"GlobalSuccess"}, "level": {"10"}, "language": {"English"}},
		"vocab10": {"courseType": {"VocabReview10"}, "language": {"English"}},
	}
	files, err := fs.Glob(noPictureFiles, "nopicture/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no lists: %v", err)
	}
	for _, file := range files {
		book := strings.TrimSuffix(strings.TrimPrefix(file, "nopicture/"), ".txt")
		query, ok := courses[book]
		if !ok {
			t.Errorf("%s names no book", file)
			continue
		}
		words := map[string]bool{}
		for lesson := 1; ; lesson++ {
			query.Set("exportType", "GimKit")
			query.Set("lessonNumbers", strconv.Itoa(lesson))
			opts, err := csvgen.ParseCreativeOptions(query)
			if err != nil {
				break
			}
			vocabulary, _ := csvgen.LessonVocabulary(opts)
			for _, w := range vocabulary.Words {
				words[w.Key()] = true
			}
		}
		for key := range noPicture(book) {
			if !words[key] {
				t.Errorf("%s: %q is no testable word of the book", file, key)
			}
		}
	}
}

func TestUnpicturableWordNeedsNoVisualQuestion(t *testing.T) {
	v := testVocabulary(2, 1)
	v.Book = "hsk3-1"
	for key := range noPicture(v.Book) {
		parts := strings.Split(key, "|")
		v.Words[0].Word, v.Words[0].Pinyin, v.Words[0].POS = parts[0], parts[1], parts[2]
		break
	}
	if missing := len(wordSpecs(v, nil)); missing != 2*TextPerWord+VisualPerWord {
		t.Errorf("missing %d, want %d", missing, 2*TextPerWord+VisualPerWord)
	}
}
