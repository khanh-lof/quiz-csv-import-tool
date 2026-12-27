package bank

import (
	"embed"
	"strings"
)

// The words no picture can show (function words, abstract ideas, idioms), which need no visual question: a file a
// book, named after its folder, with one csvgen.LessonWord.Key a line. A word that was only hard to find a picture
// for does not belong here.
//
//go:embed nopicture/*.txt
var noPictureFiles embed.FS

// noPicture is the keys of a book's unpicturable words, empty for a book without a list.
func noPicture(book string) map[string]bool {
	data, _ := noPictureFiles.ReadFile("nopicture/" + book + ".txt")
	keys := map[string]bool{}
	for line := range strings.Lines(string(data)) {
		if key := strings.TrimSpace(line); key != "" {
			keys[key] = true
		}
	}
	return keys
}
