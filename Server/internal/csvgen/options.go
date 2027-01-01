// Package csvgen turns lesson images into quiz CSV through an OpenAI-compatible vision model.
package csvgen

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"quiz-csv-import-tool/server/internal/gesturequiz"
)

// ExportType is the quiz platform the CSV is meant for. The client sends it by ordinal, so the
// order must match Client/src/models/export-type.ts exactly.
type ExportType int

const (
	GimKit ExportType = iota
	Blooket
	Wayground
	// GestureQuiz is not an import target: QuizTool plays the quiz itself as a webcam gesture game.
	GestureQuiz
	// Radicals is not a quiz either: the "Ghép bộ thủ" exercise, built by package radicals from the lesson's
	// words, which QuizTool plays and downloads as a page.
	Radicals
	// Kahoot is imported from a spreadsheet like Wayground; the client writes the .xlsx of Kahoot's own template.
	Kahoot
)

var exportTypeNames = []string{"GimKit", "Blooket", "Wayground", "GestureQuiz", "Radicals", "Kahoot"}

// TakesQuestionCount says whether the request may choose how many questions the quiz has (Options.QuestionCount).
func (t ExportType) TakesQuestionCount() bool {
	return t == GimKit || t == Blooket || t == Wayground || t == Kahoot
}

// The most characters Kahoot's importer takes in a question and in an answer, as its template states them. Keep in
// step with Client/src/models/kahoot.ts.
const (
	KahootMaxQuestion = 95
	KahootMaxAnswer   = 60
)

// CourseType identifies the course a lesson belongs to. Sent by ordinal; keep in the same order
// as Client/src/models/course-type.ts. Each course teaches one language, see courseLanguages.
type CourseType int

const (
	Hsk CourseType = iota
	Yct
	Other
	// VocabReview10 is the English "Ôn tập từ vựng lớp 10" vocabulary review, a single book with no levels.
	VocabReview10
	// GlobalSuccess is the English "Tiếng Anh Global Success" school series, one book per grade, the grade being the level.
	GlobalSuccess
)

var courseTypeNames = []string{"Hsk", "Yct", "Other", "VocabReview10", "GlobalSuccess"}

// hasLevels says whether the course is taught in levels. Other may have one or not; a single-book course has none.
func (c CourseType) hasLevels() bool {
	return c != VocabReview10
}

// HskStandard is the version of the HSK standard an HSK lesson follows. Sent by value (2 or 3), not
// by ordinal; keep in step with Client/src/models/hsk-standard.ts.
type HskStandard int

const (
	// Hsk2 is the 2009 six-level HSK, taught from the original 《HSK标准教程》. The default, since
	// it is what Vietnamese classrooms mostly still use.
	Hsk2 HskStandard = 2
	// Hsk3 is the nine-level HSK 3.0 (GF 0025-2021).
	Hsk3 HskStandard = 3
)

// MaxLevel is the highest level of the standard: HSK 2.0 stops at 6, HSK 3.0 goes to 9.
func (s HskStandard) MaxLevel() int {
	if s == Hsk3 {
		return 9
	}
	return 6
}

// GestureStageCount is how many games (stages) a Game can have. A stage's number, 1 to
// GestureStageCount, is the identity of its game in the CSV, so it never changes when a quiz leaves
// other stages out. Keep in step with STAGES in Client/src/game/stages.ts.
const GestureStageCount = gesturequiz.LastStage

// The number of questions a gesture quiz asks for in each of its stages. Four is the minimum because
// a stage is passed with 70% right, and with fewer questions it would be all-or-nothing. Keep in step
// with Client/src/models/gesture-quiz-options.ts.
const (
	MinQuestionsPerStage     = 4
	MaxQuestionsPerStage     = 10
	DefaultQuestionsPerStage = 5
)

// The number of questions a teacher may choose for a quiz of GimKit, Blooket, Wayground or Kahoot. Keep in step with
// Client/src/models/quiz-size.ts.
const (
	MinQuestionCount = 10
	MaxQuestionCount = 50
)

// The size of a quiz of GimKit, Blooket, Wayground or Kahoot when the teacher does not choose it: a quarter more
// questions than words, at least minQuizSize and at most maxQuizSize, so lessons of more words than that leave some out. A
// lesson of very few words reaches minQuizSize with no more than maxPadPerWord questions on each, and never has
// fewer than smallestQuizSize.
const (
	minQuizSize      = 20
	maxPadPerWord    = 4
	smallestQuizSize = MinQuestionCount
	maxQuizSize      = 40
	sizePerWord      = 1.25
)

// QuizSize is how many questions a quiz of that many words has when the teacher does not choose, the Game aside.
func QuizSize(words int) int {
	n := int(math.Ceil(float64(words) * sizePerWord))
	least := max(smallestQuizSize, min(minQuizSize, maxPadPerWord*words))
	return max(least, min(n, maxQuizSize))
}

// MaxLessons is how many lessons one quiz may cover together. It keeps the material and the quiz to a size
// a single quiz can cover. The client mirrors it as MAX_LESSONS in Client/src/models/lesson-numbers.ts.
const MaxLessons = 5

// AllGestureStages returns every stage number, the quiz a teacher gets without choosing games.
func AllGestureStages() []int {
	stages := make([]int, GestureStageCount)
	for i := range stages {
		stages[i] = i + 1
	}
	return stages
}

// Options is everything the creative prompt needs to know about the lesson. Level is optional for
// CourseType Other, and images are optional altogether: without them the model falls back to the
// canonical word list of the lesson.
type Options struct {
	// Language is the language the quiz teaches; its zero value, Chinese, is also the formatted mode's default.
	Language   Language
	ExportType ExportType
	CourseType CourseType
	// CourseName is free text, only used when CourseType is Other.
	CourseName string
	// HskStandard is only used when CourseType is Hsk.
	HskStandard HskStandard
	Level       *int
	// LessonNumbers are the lessons one quiz covers together (ascending, unique, 1 to MaxLessons of them).
	// ParseCreativeOptions always fills them.
	LessonNumbers []int
	// GestureStages (ascending, unique, each 1..GestureStageCount) and QuestionsPerStage describe the
	// quiz of the GestureQuiz platform and stay zero for the other platforms. ParseCreativeOptions
	// always fills them for GestureQuiz; the accessors below also give a hand-built Options its defaults.
	GestureStages     []int
	QuestionsPerStage int
	// QuestionCount is the number of questions the teacher chose for a quiz of GimKit, Blooket, Wayground or Kahoot, zero
	// when they left it to QuizSize; always zero for the other platforms.
	QuestionCount int
}

// QuizQuestions is how many questions a quiz of GimKit, Blooket, Wayground or Kahoot on that many words has: the teacher's
// choice, else QuizSize.
func (o Options) QuizQuestions(words int) int {
	if o.QuestionCount > 0 {
		return o.QuestionCount
	}
	return QuizSize(words)
}

// GestureQuizStages returns the stage numbers of a gesture quiz, all of them when none were chosen.
func (o Options) GestureQuizStages() []int {
	if len(o.GestureStages) == 0 {
		return AllGestureStages()
	}
	return o.GestureStages
}

// GestureQuizQuestions returns how many questions each stage of a gesture quiz gets.
func (o Options) GestureQuizQuestions() int {
	if o.QuestionsPerStage == 0 {
		return DefaultQuestionsPerStage
	}
	return o.QuestionsPerStage
}

// CourseDisplayName is the course name handed to the model. For HSK and YCT it names the textbook,
// since lesson numbers only exist there (the exam syllabuses have levels but no lessons). A book whose
// lessons are embedded (see textbooks.go) is named exactly.
func (o Options) CourseDisplayName() string {
	if book := textbookFor(o); book != nil {
		if book.level == 0 {
			return fmt.Sprintf("%s, the %s textbook", book.fullName(), book.course)
		}
		return fmt.Sprintf("%s, the %s level %d textbook", book.fullName(), book.course, book.level)
	}
	switch o.CourseType {
	case Hsk:
		if o.HskStandard == Hsk3 {
			return "HSK 3.0 (the nine-level standard GF 0025-2021), taught from the HSK 3.0 edition of 《HSK标准教程》 HSK Standard Course (Giáo trình chuẩn HSK 3.0)"
		}
		return "HSK 2.0 (the six-level standard), taught from 《HSK标准教程》 HSK Standard Course (Giáo trình chuẩn HSK)"
	case Yct:
		return "YCT (Youth Chinese Test), taught from 《YCT标准教程》 YCT Standard Course (Giáo trình chuẩn YCT)"
	}
	if strings.TrimSpace(o.CourseName) == "" {
		return "an unnamed " + o.Language.String() + " course"
	}
	return o.CourseName
}

// MaxCourseNameLength is the longest courseName accepted, in characters. Keep it equal to the
// course name input's maxlength in Client/src/components/ai-generation/ai-generation.html.
const MaxCourseNameLength = 100

// NoTextbookMessage refuses a creative request for a course and level none of the embedded textbooks covers.
const NoTextbookMessage = "No textbook for this course and level."

// HasTextbook says whether an embedded textbook covers the course and level of opts.
func HasTextbook(opts Options) bool {
	return textbookFor(opts) != nil
}

// ParseCreativeOptions reads the creative-mode query parameters. The error text is returned to
// the client as-is.
func ParseCreativeOptions(q url.Values) (Options, error) {
	exportType, ok := parseEnum(q.Get("exportType"), exportTypeNames)
	if !ok {
		return Options{}, errors.New("Invalid or missing exportType parameter.")
	}
	courseType, ok := parseEnum(q.Get("courseType"), courseTypeNames)
	if !ok {
		return Options{}, errors.New("Invalid or missing courseType parameter.")
	}
	language, err := ParseLanguage(q)
	if err != nil {
		return Options{}, err
	}
	if !CourseType(courseType).Teaches(language) {
		return Options{}, errors.New("Invalid or missing courseType parameter.")
	}
	// The exercise is built from the components of Chinese characters.
	if ExportType(exportType) == Radicals && language != Chinese {
		return Options{}, errors.New("Radicals is only for Chinese.")
	}
	opts := Options{Language: language, ExportType: ExportType(exportType), CourseType: CourseType(courseType)}

	if opts.CourseType == Hsk {
		opts.HskStandard = Hsk2
		if raw := strings.TrimSpace(q.Get("hskStandard")); raw != "" {
			standard, err := strconv.Atoi(raw)
			if err != nil || (HskStandard(standard) != Hsk2 && HskStandard(standard) != Hsk3) {
				return Options{}, errors.New("Invalid hskStandard parameter.")
			}
			opts.HskStandard = HskStandard(standard)
		}
	}

	if opts.CourseType == Other {
		opts.CourseName = strings.TrimSpace(q.Get("courseName"))
		if opts.CourseName == "" {
			return Options{}, errors.New("Invalid or missing courseName parameter.")
		}
		// The name goes into the model's prompt verbatim, so it is kept to one short line.
		if utf8.RuneCountInString(opts.CourseName) > MaxCourseNameLength || strings.ContainsFunc(opts.CourseName, unicode.IsControl) {
			return Options{}, fmt.Errorf("courseName must be one line of at most %d characters.", MaxCourseNameLength)
		}
	}

	if raw := strings.TrimSpace(q.Get("level")); raw != "" {
		level, err := strconv.Atoi(raw)
		if err != nil {
			return Options{}, errors.New("Invalid level parameter.")
		}
		if opts.CourseType == Hsk && (level < 1 || level > opts.HskStandard.MaxLevel()) {
			return Options{}, fmt.Errorf("HSK %d.0 has levels 1 to %d.", opts.HskStandard, opts.HskStandard.MaxLevel())
		}
		opts.Level = &level
	} else if opts.CourseType.hasLevels() && opts.CourseType != Other {
		// Only a free-form course or a single-book course may come without a level.
		return Options{}, errors.New("Invalid or missing level parameter.")
	}

	lessons, err := parseLessonNumbers(q.Get("lessonNumbers"))
	if err != nil {
		return Options{}, err
	}
	opts.LessonNumbers = lessons
	// A quiz is only made from the material of a book we hold: without it the model would make the lesson up.
	book := textbookFor(opts)
	if book == nil {
		return Options{}, errors.New(NoTextbookMessage)
	}
	if lessons[len(lessons)-1] > book.lessons {
		return Options{}, fmt.Errorf("Lesson must be 1 to %d for %s.", book.lessons, book.title)
	}

	// The two gesture quiz settings belong to that platform alone: for the others they are ignored,
	// even when invalid, so a stale parameter cannot make a GimKit request fail.
	if opts.ExportType == GestureQuiz {
		if opts.GestureStages, err = parseGestureStages(q.Get("gestureStages")); err != nil {
			return Options{}, err
		}
		opts.QuestionsPerStage = DefaultQuestionsPerStage
		if raw := strings.TrimSpace(q.Get("questionsPerStage")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < MinQuestionsPerStage || n > MaxQuestionsPerStage {
				return Options{}, errors.New("Invalid questionsPerStage parameter.")
			}
			opts.QuestionsPerStage = n
		}
	}
	// Likewise the question count belongs to the platforms a quiz is imported into.
	if opts.ExportType.TakesQuestionCount() {
		if raw := strings.TrimSpace(q.Get("questionCount")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < MinQuestionCount || n > MaxQuestionCount {
				return Options{}, errors.New("Invalid questionCount parameter.")
			}
			opts.QuestionCount = n
		}
	}
	return opts, nil
}

// parseLessonNumbers reads the comma-separated lesson numbers, in any order, and returns them ascending.
// A blank list, an empty element, a number below 1, a non-integer and a repeat are all invalid rather than
// guessed at.
func parseLessonNumbers(raw string) ([]int, error) {
	var lessons []int
	for _, part := range strings.Split(raw, ",") {
		lesson, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || lesson < 1 || slices.Contains(lessons, lesson) {
			return nil, errors.New("Invalid or missing lessonNumbers parameter.")
		}
		lessons = append(lessons, lesson)
	}
	if len(lessons) > MaxLessons {
		return nil, fmt.Errorf("At most %d lessons per quiz.", MaxLessons)
	}
	slices.Sort(lessons)
	return lessons, nil
}

// parseGestureStages reads the comma-separated stage numbers, in any order, and returns them
// ascending. A stage is a single digit, so anything else (an empty element, 0, 7, "03", "+3", a
// repeat) is invalid rather than guessed at. An absent or blank value means every stage.
func parseGestureStages(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return AllGestureStages(), nil
	}
	var stages []int
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if len(part) != 1 || part[0] < '1' || part[0] > '0'+GestureStageCount {
			return nil, errors.New("Invalid gestureStages parameter.")
		}
		stage := int(part[0] - '0')
		if slices.Contains(stages, stage) {
			return nil, errors.New("Invalid gestureStages parameter.")
		}
		stages = append(stages, stage)
	}
	slices.Sort(stages)
	return stages, nil
}

// Name is the member's name, the one parseEnum accepts; "#n" for an ordinal out of range. Not a String
// method, so formatting a value with %v keeps printing its ordinal.
func (t ExportType) Name() string { return enumName(exportTypeNames, int(t)) }

// Name is CourseType's ExportType.Name.
func (c CourseType) Name() string { return enumName(courseTypeNames, int(c)) }

func enumName(names []string, n int) string {
	if n >= 0 && n < len(names) {
		return names[n]
	}
	return "#" + strconv.Itoa(n)
}

// parseEnum accepts an ordinal or a member name (case-insensitive).
func parseEnum(raw string, names []string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if n, err := strconv.Atoi(raw); err == nil {
		return n, n >= 0 && n < len(names)
	}
	for i, name := range names {
		if strings.EqualFold(raw, name) {
			return i, true
		}
	}
	return 0, false
}
