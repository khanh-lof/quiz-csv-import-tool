package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"quiz-csv-import-tool/server/internal/csvgen"
	"quiz-csv-import-tool/server/internal/radicals"
	"quiz-csv-import-tool/server/internal/store"
)

// maxNotes is the most notes one request asks for.
const maxNotes = 120

// radicalNotes counts the notes the Radicals exercises of the book lack and writes the request for them, or stores
// the answer to it.
func radicalNotes(ctx context.Context, a args, opts csvgen.Options, collection *mongo.Collection, insert bool) error {
	needs, unreadable, err := csvgen.BookRadicalNotes(opts)
	if err != nil {
		return err
	}
	ids := csvgen.RadicalNoteIDs(needs)
	held, err := heldNotes(ctx, collection, ids)
	if err != nil {
		return fmt.Errorf("reading the notes: %w", err)
	}
	left := csvgen.RadicalNotesLeft(needs, held, 0)
	if insert {
		return insertNotes(ctx, a, left, collection)
	}

	missing := countNotes(left)
	fmt.Printf("The exercises of the book need %d notes beyond the curated ones: %d stored, %d missing (%d words, %d characters, %d components).\n",
		len(ids), len(ids)-missing, missing, len(left.Words), len(left.Chars), len(left.Components))
	if len(unreadable) > 0 {
		fmt.Printf("These words' pinyin does not cut into one syllable per character, so their exercises ask the model whatever the notes; correct the lesson document: %s\n",
			strings.Join(unreadable, ", "))
	}
	if missing == 0 || a.out == "" {
		return nil
	}
	asked := csvgen.RadicalNotesLeft(needs, held, maxNotes)
	instructions, message := csvgen.RadicalNotesPrompt(asked)
	text := "# SYSTEM PROMPT\n\n" + instructions + "\n\n# USER MESSAGE\n\n" + message + "\n"
	if err := os.WriteFile(a.out, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("Request for %d of them written to %s\n", countNotes(asked), a.out)
	if missing > maxNotes {
		fmt.Println("Run again for the rest once they are stored.")
	}
	return nil
}

func insertNotes(ctx context.Context, a args, left radicals.Needs, collection *mongo.Collection) error {
	raw, err := os.ReadFile(a.file)
	if err != nil {
		return err
	}
	details, rejected, err := csvgen.ParseRadicalNotes(string(raw), left, a.writer, time.Now())
	if err != nil {
		return fmt.Errorf("reading %s: %w", a.file, err)
	}
	for _, r := range rejected {
		fmt.Printf("  rejected %s: %s\n", r.Key, r.Reason)
	}
	fmt.Printf("%d notes valid, %d rejected.\n", len(details), len(rejected))
	if len(details) == 0 {
		return errors.New("nothing to store")
	}
	if a.dryRun {
		fmt.Printf("Dry run: %d would be stored, %d would still be missing. Nothing written.\n", len(details), countNotes(left)-len(details))
		return nil
	}
	if err := store.NewMongoRadicalDetails(collection).Save(ctx, details); err != nil {
		return fmt.Errorf("storing: %w", err)
	}
	fmt.Printf("Stored %d; %d still missing.\n", len(details), countNotes(left)-len(details))
	return nil
}

func countNotes(n radicals.Needs) int { return len(n.Words) + len(n.Chars) + len(n.Components) }

// heldNotes is which of the ids are stored and in use. It reads them itself because RadicalDetails.Lookup counts a
// use of each.
func heldNotes(ctx context.Context, collection *mongo.Collection, ids []string) (map[string]bool, error) {
	held := map[string]bool{}
	if len(ids) == 0 {
		return held, nil
	}
	cursor, err := collection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}, "status": store.RadicalActive},
		options.Find().SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return nil, err
	}
	var found []struct {
		ID string `bson:"_id"`
	}
	if err := cursor.All(ctx, &found); err != nil {
		return nil, err
	}
	for _, f := range found {
		held[f.ID] = true
	}
	return held, nil
}
