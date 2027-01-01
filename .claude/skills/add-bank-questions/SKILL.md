---
name: add-bank-questions
description: Write new questions for QuizTool's question bank (MongoDB collection QuestionBank) for a course, level and lessons, the way the creative AI job fills the bank, and store them. Use whenever the user asks to add, generate, seed, top up or fill questions in the question bank or "the bank", to check which words lack questions, to make quizzes or Ghép bộ thủ exercises need no AI call, to fill the Ghép bộ thủ (Radicals) notes, or to prepare questions for HSK, YCT, vocab10 or Global Success lessons ahead of quizzes, even if they don't say "bank".
---

# Add questions to the question bank

You stand in for the creative model of `bank.Service.Fill`: the server's own code plans the questions, builds the
exact request the model would get, and checks and stores your answer. Your part is to write the questions, as well
as the model would and to the same rules. Background: "The question bank" in `AGENTS.md` and `Server/AGENTS.md`.

All commands run from `Server/` (it reads `Server/.env`), with `go run ./cmd/bank-questions`.

## The rule: no request may need the AI

Fill the bank until **no quiz or exercise a teacher can ask of the lesson needs the model**: any platform, any number
of questions, any choice of Game stages, alone or together with other lessons. (Only the "Hỏi chữ Hán" / "Hỏi từ tiếng
Anh" mode and requests with photos always ask it; nothing stored can change that.) Three parts, all counted by the
tool, never by you:

1. **Each word** has its questions (below).
2. **Each lesson** has enough for the largest quiz of every platform: the Game with all 6 stages at 10 questions each,
   GimKit, Blooket and Kahoot (stem up to 95 characters, options up to 60) at 50 questions, Wayground at 50 with its share of images. What is usually short is sentences to
   order (`word_order`, the Game's stage 6) and true/false statements (stage 1), and in a lesson of few words, a bit of
   everything. The tool plans those quizzes with the server's own planner (`LessonSpecs` in
   `Server/internal/bank/lesson_rule.go`), so there are no numbers to remember.
3. **Each Chinese book** has the notes its Ghép bộ thủ exercises need: meanings of characters, names of components.
   They are not questions and are filled apart, see step 6.

A lesson is complete only when `status` shows nothing missing for the words **and** "nothing more" for the largest
quizzes; a Chinese book only when `notes` shows 0 missing too.

### Each word

**Every testable word of a lesson must have at least 5 text-only questions and 3 image (visual) questions** in the
bank. A word no picture can show (a function word, an abstract idea, an idiom) needs only the 5 text ones: those are
listed in `Server/internal/bank/nopicture/<book>.txt`, and `status` and `--fill` count them so. So a request to add questions for a course, a level or a lesson means: check what each word already has, then
write what is missing, no more. The tool does the counting (`status`) and the planning (`prompt --fill`); the
numbers are `TextPerWord` and `VisualPerWord` in `Server/internal/bank/topup.go`.

- Only active questions count, and one that tests two words counts for both.
- The count is per lesson: a question written in a request that reaches a later lesson does not count for an earlier
  one. That is why filling goes **one lesson at a time**.

Only when the user names a number of questions ("add 20 questions") use `--count` instead (see step 3).

## 1. Settle the inputs

Take what the user gave; ask (AskUserQuestion, one round) only for what is missing:

- **Course** → `--course`, **level** → `--level`: `hsk3` (HSK 3.0, levels 1–4), `hsk2` (HSK 2.0, levels 1–3), `yct`
  (levels 1 and 6), `gs` (Tiếng Anh Global Success, the grade is the level: 10), `vocab10` (English "Ôn tập từ vựng
  lớp 10", no level). Books and lesson counts: `textbookRegistry` in `Server/internal/csvgen/textbooks.go`.
- **Lessons** → `--lessons`. When the user names none, it is every lesson of the book: don't ask.
- Don't ask how many questions or images: the rule decides.
- **Database**: default is the local dev bank, `MONGODB_URI` of `Server/.env` (Podman container `quiz-mongo`).
  For another database (e.g. the production Atlas cluster), the user gives the connection string. Pass it as
  `--mongo-uri`, never write it into a file, and don't repeat it in chat (the tool prints it without the password).
  `--database` / `--collection` default to `QuizDb` / `QuestionBank`.

## 2. Reach the database

For the local bank, follow "Local MongoDB (Podman)" in `AGENTS.md`: `podman ps -a --filter name=quiz-mongo`,
`podman machine start` and/or `podman start quiz-mongo` when stopped (a `podman ps` that fails with "Cannot
connect to Podman" means the machine is stopped). Note what was stopped, so you can stop it
again at the end.

Try the default (`localhost`, from `.env`) once with `status`. Podman's port forwarding on this machine often fails
(`localhost` drops the connection, `127.0.0.1` refuses it). Then reach the container on the Podman machine's own address, as `Server/run-server-podman.ps1` does:

```bash
M=$(podman machine inspect --format '{{.Name}}'); IP=$(wsl -d "$M" -- ip -4 -o addr show eth0 | awk '{print $4}' | cut -d/ -f1)
```

and pass `--mongo-uri "mongodb://$IP:27017"` to every command.

## 3. Check what is missing, then get the request

```bash
go run ./cmd/bank-questions status --course hsk3 --level 1                # one line per lesson of the book
go run ./cmd/bank-questions status --course hsk3 --level 1 --lessons 3    # each word: text and visual, easy/medium/hard, missing
```

Each lesson's line ends with what the largest quizzes still take, e.g. "for the largest quizzes 13 more (10 hard
word_order, 3 easy true_false)": a lesson whose words are all complete can still be missing these.

Tell the user in a line what is missing. An empty word needs 8 questions, so a lesson of 20 words can need 160 and a
whole book thousands. Go on without asking, but work lesson by lesson from the first incomplete one and store each
request before the next, so nothing is lost if the work stops. For each lesson, repeat steps 3–5 until it is complete:

```bash
go run ./cmd/bank-questions prompt --course hsk3 --level 1 --lessons 3 --fill --out <scratchpad>/bank-prompt.md
```

`--fill` plans exactly what the lesson lacks, first its words, word by word, then the largest quizzes, at most 80 questions a request (it says when more
are left): a word's 5 text questions are 2 easy, 2 medium and 1 hard, its 3 visual ones 2 easy and 1 medium, less what
it has. Every fourth easy text question is a true/false statement (the Game's stage 1), and the hard ones are mc or
word_order. The lines for the largest quizzes name the exact format, level and skills a stage takes: keep to all three,
or the question does not fill the place it was asked for. REQUEST lines ending "a visual question with an image" are the visual ones. When nothing is missing it
says so and writes no file.

For a number of questions the user named, use `--count N` (at most 80 per request) and, for images, `--visual M` in
place of `--fill`: it spreads them over the least covered words, 40% easy, 40% medium, 20% hard. If the user named
particular words, formats or levels, plan with the tool anyway and answer only the REQUEST lines that fit, adjusted
as needed, keeping the W ids of the WORD LIST.

Read the whole file with the Read tool (about 500 lines, 40 KB; `cat` gets cut off). Much of the SYSTEM PROMPT is
the shared quiz guidance written for CSV quizzes (CSV templates, IMAGE USAGE, rebuilding a lesson without material):
skim it for its teaching rules. What binds you: QUESTION FORMATS, SKILLS, PINYIN, OUTPUT FORMAT, then the LESSON
MATERIAL, the WORD LIST and the REQUEST, and, when the REQUEST asks for visual questions, IMAGE USAGE too (how a
visual question is phrased and where its picture comes from; its coverage target is not yours to meet).

## 4. Write the answer

Write `<scratchpad>/bank-answer.json` exactly as the system prompt's OUTPUT FORMAT says: one
`{"questions":[ ... ]}` object, one question per line, one question per REQUEST line in its order, `targets` as W
ids from the WORD LIST. Work as the model is told to: build from the lesson material and known vocabulary only,
real Vietnamese, natural Chinese/English, plausible distractors ordered most plausible first, and variety across
the questions.

A word can be asked for many times in a lesson of few words (up to ten sentences to order, or ten pictures, on one
word): give each its own sentence, situation or scene.

The questions of one word come one after another, so make each test it differently: another skill, sentence or
situation. **Never repeat a format, stem and answer together**, not even with another picture: the bank takes that as
the same question and drops it, leaving the word short. This bites the visual questions most: "这是什么？" → 饺子 can
exist once, so the word's other two need other stems ("他们在吃什么？", "桌子上有什么？"). `status` counts what
the bank holds but does not show it; the dry run names every repeat.

What the checks (`bank.Validate`) reject, so get it right the first time:

- `format`, `skill` not one of the listed values; `difficulty` not 1–3; a target that is not a W id of the list.
- Empty stem, answer or explanation.
- Chinese: any text with a Chinese character without its pinyin (stem, answer, every mc distractor, every chunk),
  except questions with skill `form`, where all pinyin stays empty. A true_false answer needs none. English
  (vocab10): leave every pinyin field `""` (the tool drops them anyway).
- mc with no distractor (write three); true_false answer other than `Đúng` / `Sai`.
- word_order: 2–8 chunks (the prompt asks 3–6) that, joined, are exactly the answer (spaces aside); distractors
  are wrong orderings of the same chunks, each written as a whole sentence.
- typed answer over 40 characters.
- A `visual` question whose `imageUrl` is not https, is on Wikimedia or Wikipedia (the platforms cannot load
  those), or does not load as an image (the tool fetches every link). Write `visual` only where the REQUEST asks.

Not rejected, but the question then does not count for the largest quizzes, and `status` keeps asking for it: the Game
needs options of at most 8 Chinese characters and about 6 other words, and no bare 1–4 as an option, so keep mc options
that short; GimKit, Blooket and Kahoot skip `typed` questions, and a word_order one without distractors.

### Visual questions

For each REQUEST line that asks for one:

1. **Keep the word of the line.** Each word needs its own 3 visual questions, so don't move one to another word. A
   concrete word (thing, food, place, person, action) is shown directly, by three different pictures. For an abstract
   or function word, show a scene that decides the answer, with the word itself as the answer or in it: for 没有, a
   photo of an empty bowl with "碗里有米饭吗？" → 没有. A picture that leaves the answer open does not work: an apple
   with "这是谁的苹果？" cannot tell whose it is. Use only words the learner knows.
2. **Search Pexels.** Use WebSearch with `allowed_domains: ["pexels.com"]` and a plain English query ("dumplings on
   a plate photo"). Don't write `site:` in the query, since it returns look-alike stock sites. Pick a result whose
   title names the subject plainly. Never invent or guess a URL.
3. **Build the direct link** from the photo page's numeric id (`pexels.com/photo/<slug>-<ID>/`):
   `https://images.pexels.com/photos/<ID>/pexels-photo-<ID>.jpeg?auto=compress&cs=tinysrgb&w=940`. Old, low ids
   often have no such file; then take the next result.
4. **Check the link:** `curl -sIL "<url>" | grep -iE "^HTTP|^content-type" | tail -2` must show `200` and
   `image/...`.
5. **Look at the picture.** Download it (`curl -sL -o <scratchpad>/img-<ID>.jpg "<url with w=400>"`) and view it
   with the Read tool. The tool only checks that the link is an image, not what it shows. The picture must show
   the word unmistakably to a Vietnamese learner (dumplings that look like 饺子, not 包子).
6. **Phrase the question** so the picture carries what is tested and the text leaves it out ("这是什么？" with
   its pinyin, answer 饺子), as IMAGE USAGE describes. A Chinese stem needs its pinyin here too. Every distractor
   must be clearly wrong for that picture: another thing of the same kind (lesson words first, then words of the
   known vocabulary). Never use a word that also fits the picture, such as 菜 (dish) under a photo of dumplings.
7. When no picture can decide a question on the word after an honest try (a few scenes and searches), leave that line
   out: don't write a text question in its place, which would not count, nor a visual one the picture doesn't answer.
   If no picture could ever show the word, add its line (`word|pinyin|pos`, as in the lesson's New words table) to
   `Server/internal/bank/nopicture/<book>.txt`. A word a photo could show but none was found for does not go there:
   it stays short of the rule; keep a list of these words for the report, and skip their visual lines when a later
   `--fill` plans them again. With `--count`, a text-only question on the word may take the line's place.

## 5. Check, then store

```bash
go run ./cmd/bank-questions insert --course hsk3 --level 1 --lessons 3 --file <scratchpad>/bank-answer.json --writer "claude-code (<your model id>)" --dry-run
```

It lists every rejected question and why (a visual one whose image does not load names the link and the answer it
got), and every one that repeats another, in the file or in the bank (same format, stem and answer).
Fix or replace the rejected and repeated ones and dry-run again until there are none left. Then run it without `--dry-run`.
For any database other than the local dev one, show the user the dry-run counts and get their go-ahead before
the real insert: the bank is shared by every teacher's quizzes. One go-ahead for the whole fill is enough if the user
gives it for that.

Then run `status` for the lesson. While it is missing questions you can write, go back to step 3; else take the next
lesson. If the lesson is only missing questions left out in step 4, it is done as far as it can be.

The insert stores only new questions, so running it twice is safe. The questions are used by quizzes only where the
server runs with `QUESTION_BANK=on`.

## 6. Fill the Ghép bộ thủ notes (Chinese books)

The notes are per book, not per lesson, and shared by all books. Do this once for each Chinese book worked on, after its
questions, and repeat until none is missing:

```bash
go run ./cmd/bank-questions notes --course hsk3 --level 3 --out <scratchpad>/notes-prompt.md    # counts, and asks for up to 120
go run ./cmd/bank-questions insert-notes --course hsk3 --level 3 --file <scratchpad>/notes-answer.json --writer "claude-code (<your model id>)" --dry-run
```

Read the request and write `notes-answer.json` as its OUTPUT section says: one JSON object with `words`, `chars` and
`components`, every item of the input answered under its exact key. The first note stored for a character stays and is
shown in every exercise of every book, so choose the senses learners meet first, use the real Hán-Việt name of a
component, and never invent an etymology. A component needs `name`, `pinyin` (`—` when it has none) and `meaning`.
Then store it without `--dry-run`, with the same go-ahead as in step 5 for a database that is not the local one.
`--notes-collection` defaults to `RadicalDetails`.

If `notes` lists words whose pinyin does not cut into syllables, no note helps: the lesson document needs correcting, so
report them.

## 7. Report

Run `status` again (without `--lessons` for a whole book), and `notes` for a Chinese book, and tell the user: questions stored (text and visual, by
lesson), notes stored, which lessons are complete and so need no AI for any request, and what still falls short of the rule: words without 3 visual questions because
no picture was found, what the largest quizzes still take, notes still missing, words added to the unpicturable list, and lessons not reached. Never call a lesson or course complete while `status` shows it missing some.
Leave Podman as you found it (`podman stop quiz-mongo`, `podman machine stop` if you
started them). Delete nothing from the bank unless the user asks; there is no command for it, and a stored question
may already be in a quiz.
