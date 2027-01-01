# AGENTS.md

This file provides guidance to AI when working with code in this repository.

## What this is

QuizTool turns photos of a Chinese (HSK) or English lesson into a quiz file that can be imported into GimKit,
Blooket, Wayground, or Kahoot, or into a quiz that QuizTool plays itself as a webcam gesture game
("Game"). A teacher can also hand a Game to students as a link ("Giao bài"): they play it
with no account and the teacher watches their leaderboard. Besides quizzes, the AI page builds one
exercise page, "Ghép bộ thủ" (the learner completes each character of the lesson's words by choosing its
missing component, see [Ghép bộ thủ](#ghép-bộ-thủ-the-radicals-exercise)). It is one git repo holding two independently built
and independently deployed projects, plus an optional browser extension:

- `Client/` — Angular 22 SPA (standalone components, ng-zorro-antd 22).
- `Server/` — Go (`net/http`) API with MongoDB persistence. Runs as a standalone binary / Docker
  image (`Server/Dockerfile`).
- `Extension/` — Chrome extension (plain JS, loaded unpacked, not deployed) that imports and
  publishes the quiz in the user's own Wayground, Gimkit or Kahoot tab: one extension, one download, for all three. See [Extension/AGENTS.md](Extension/AGENTS.md).

Both deploy together as one Vercel project via [Vercel Services](https://vercel.com/docs/services),
configured in the root `vercel.json`: the `client` service (Angular preset, SPA fallback to
`index.html`) and the `server` service (Go preset, which runs `Server/cmd/server` listening on
`PORT`). Top-level rewrites send `/api/*` and `/healthz` to `server` — with the path unchanged, so
the Go mux still sees `/api/...` — and everything else to `client`. The Vercel project's Root
Directory must be the repo root, and the server's env vars (`MONGODB_URI`, `JWT_SECRET`, …) are set
in the same project.

One kind of request does not run on Vercel: a creative AI job the model writes, which can take longer than a Vercel
function may run (300 s). The Vercel server forwards it, server side, to a second Go server, `Server/cmd/ai-server`,
a free Render web service defined in the root `render.yaml`: it serves only starting and retrying creative jobs
(`api.Server.AIServerHandler`, 400 for a formatted job) and the health check, runs them with no time limit, and
writes them to the same MongoDB, so the client follows them through the Vercel server's job list like any other. The
formatted jobs and the quizzes the question bank holds whole (they ask no model) stay on Vercel. The Vercel project's
`AI_SERVER_URL` names the Render service's URL (kept out of this public repo); unset, creative jobs run on Vercel
like the rest, which is also how local development runs. Both servers must share `MONGODB_URI`, `JWT_SECRET` and the
AI rate-limit settings. The Render service is public, so it only accepts job requests that carry the
`X-Proxy-Secret` header the Vercel proxy adds (`AI_SERVER_SECRET`, ≥ 32 bytes, the same on both; checked by
`fromMainServer`, `/healthz` stays open). The AI server refuses to start without it, and the main server refuses to
start with the URL but no secret.

**Models.** Every creative job asks one model, `LLM_CREATIVE_MODEL` (the quizzes, the question bank's questions and
the Radicals exercises), and the formatted mode its own, `LLM_MODEL`, which the creative mode also uses when
`LLM_CREATIVE_MODEL` is empty. There is no "Độ thông minh" choice any more: with the question bank
(`QUESTION_BANK`) building most quizzes without the model, one model is enough. The settings it had
(`LLM_INTELLIGENCE_MODELS`, `HIGH_INTELLIGENCE_SERVER_URL`, `HIGH_INTELLIGENCE_PROXY_SECRET`) stop either server at
start while they are still set, naming what replaced them.

**Free tier only.** This project is for personal use, so no hosting cost is accepted: every hosted service (Vercel,
Render, MongoDB, Cloudinary, and any added later) must run on its free tier. Never propose or configure a paid plan,
add-on or instance, and set the plan explicitly where a platform would otherwise default to a paid one (`plan: free`
in `render.yaml`).

Each project has its own `AGENTS.md` with the detail for that side — read
[Client/AGENTS.md](Client/AGENTS.md), [Server/AGENTS.md](Server/AGENTS.md) or
[Extension/AGENTS.md](Extension/AGENTS.md) before working inside that directory. This file covers only
what spans them.

There is no root-level build, no workspace/solution tying the two halves together, and no shared code or
generated client — the contract between them is hand-written on both sides and must be kept in sync
manually.

## Commands

Client (run from `Client/`):
```bash
npm start        # ng serve → http://localhost:4200
npm test         # Karma + Jasmine (specs: services, models, and the gesture quiz's engine, games and page)
npm run build    # ng build (production)
```

Server (run from `Server/`):
```bash
go test ./...
go run ./cmd/server   # http://localhost:7071; needs MongoDB and a .env (see Server/.env.example)
```

Running the full app locally means starting both: the SPA on 4200 and the API on 7071. `ng serve`
proxies `/api` to 7071 (`Client/proxy.conf.json`), so the browser only ever talks to 4200.

**Local MongoDB (Podman).** The server needs MongoDB at `MONGODB_URI` (`mongodb://localhost:27017` in `Server/.env`).
Run it as a Podman container named `quiz-mongo` (image `mongo:8`, port 27017, data in the container's volume):
```bash
podman ps -a --filter name=quiz-mongo        # check it first
podman start quiz-mongo                      # if it exists but is stopped
podman run -d --name quiz-mongo -p 27017:27017 -v quiz-mongo-data:/data/db mongo:8   # first time only
podman stop quiz-mongo                       # when done; the data stays
```
`podman compose up -d mongo` in `Server/` does the same through `compose.yaml`. If Podman's machine is not running,
`podman machine start` first. Leave a container that was already running as it was found.

**Verifying a UI change.** Start both with `preview_start` (`quiz-tool-client`, `quiz-tool-server` in
`.claude/launch.json`), never with a shell command, and open `http://localhost:4200/<page>` in the Browser pane.
The pane's session usually stays logged in (the silent refresh on boot), so `/ai` and the other guarded pages open
directly; if not, ask the user to log in. Prefer `find`/`read_page` and keyboard input over coordinate clicks
(overlays such as the ng-zorro select dropdown close between calls), and measure with `javascript_tool`. Stop both
with `preview_stop` when done.

## The client/server contract

All server routes are under `/api`. The client calls them by relative URL (`/api/...`) — there is
no configurable backend URL:

| Client caller | Server endpoint |
|---|---|
| `AuthService.login` / `.refreshToken` | `auth/login`, `auth/refresh` (`internal/api/auth_handlers.go`, anonymous) |
| `AuthService.logout` | `auth/logout` (`auth_handlers.go`) |
| — (no client caller) | `auth/logout-all` (`auth_handlers.go`) |
| — (admin only, `X-Admin-Key` header) | `users` (`auth_handlers.go`) |
| `AiCsvService.submitFormatted` / `.submitCreative` | `POST csv/jobs` (`internal/api/csv_handler.go`) |
| `AiJobService.refresh` / `.remove` | `GET csv/jobs`, `DELETE csv/jobs/{id}` (`csv_handler.go`) |
| `AiJobService.retry` | `POST csv/jobs/{id}/retry` (`csv_handler.go`) |
| `AiCsvService` (image upload) | `POST csv/uploads?count=N` (`csv_handler.go`, see [Retrying AI requests](#retrying-ai-requests)) |
| `AssignmentService.create` | `POST assignments` (`internal/api/assignment_handlers.go`) |
| `AssignmentService.list` / `.get` | `GET assignments`, `GET assignments/{id}` (`assignment_handlers.go`) |
| `AssignmentService.update` | `PATCH assignments/{id}` (`assignment_handlers.go`) |
| `AssignmentService.remove` / `.removePlayer` | `DELETE assignments/{id}`, `DELETE assignments/{id}/players/{playerId}` (`assignment_handlers.go`) |
| `SharedPlayService.load` / `.join` | `GET share/{code}`, `POST share/{code}/players` (`internal/api/share_handlers.go`, anonymous) |
| `SharedPlayService.startRun` | `POST share/{code}/runs` (`internal/api/run_handlers.go`, anonymous, `X-Player-Token` header) |
| `SharedPlayService.nextQuestion` / `.answer` | `POST share/{code}/runs/{runId}/next`, `POST share/{code}/runs/{runId}/answers` (`run_handlers.go`, anonymous, `X-Player-Token` header) |
| `SharedPlayService.setAvatar` | `PATCH share/{code}/player` (`share_handlers.go`, anonymous, `X-Player-Token` header) |
| `PublishExtensionService.downloadExtension` | `GET extension` (`internal/api/extension_handler.go`) |
| `RadicalsPageService.page` | `GET csv/jobs/{id}/page` (`csv_handler.go`) |
| `RadicalsPageService.edit` / `.revise` | `GET csv/jobs/{id}/radicals`, `PUT csv/jobs/{id}/radicals` (`internal/api/radicals_handlers.go`) |
| `SharedPlayService.leaderboard` | `GET share/{code}/leaderboard` (`share_handlers.go`, anonymous, optional `X-Player-Token` header) |

Three things make the wiring non-obvious:

- **Same-origin everywhere, no CORS.** On Vercel the SPA and API are services of one deployment
  (every preview included); locally the `ng serve` proxy puts them on one origin too. The browser never calls
  the AI server on Render: the Vercel server forwards the creative jobs to it. The server
  therefore has no CORS handling, and the refresh token is an `HttpOnly; Secure; SameSite=Strict`
  cookie (`Secure` is accepted on `http://localhost`). Serving the SPA and API from different
  origins is not supported: the browser would block the calls and never send the cookie, breaking
  the silent-refresh-on-boot flow in `app.config.ts`.
- **Auth is split across two mechanisms.** The access token is a Bearer JWT the client attaches via
  `AuthInterceptor`; only the `csv/jobs` and `assignments` routes require it (the latter being the teacher's
  half of [Giao bài](#giao-bài-assignments)), via the `authenticate` + `requireRole` middleware wrapped
  around that route (`Server/internal/api/middleware.go`).
  The refresh token lives only in the cookie and is never in a JSON body.
- **The student routes are anonymous and never answer 401.** `share/{code}` and its sub-routes are
  registered bare, with no `authenticate`: the link's code and the student's own token are their only
  credentials. A 401 would be wrong for a student, because `AuthInterceptor` answers every 401 by calling
  `auth/refresh` and retrying, and a student has no session to refresh. So a refusal there is always a 400,
  403, 404, 409 or 410, even when the request carries a bad or expired `Authorization` header
  (`TestStudentRoutesNeverAnswer401` pins it). Keep it that way for any route added under `share/`.

## The two AI generation modes

This is the one feature that only makes sense by reading both sides. The AI generation page
(`AiGeneration`, route `/ai`) offers `AIGenerationMode.Formatted` and `AIGenerationMode.Auto`, and they take
completely different paths through the system. First, what they share — **AI generation is a job**: `POST csv/jobs`
validates the request, stores a job in MongoDB (`store.Job`, collection `Jobs`, newest 30 kept per user),
answers `202 {"id"}` and keeps working in the same handler, detached from the client's connection, until
the model has answered and the result is saved on the job. The client does not wait for the result: the
`AiGeneration` page shows a "Đã gửi yêu cầu" notice, and the history table on its own page, "AI › Lịch sử" in the side menu (`/ai-history`, `AiJobs`), shows
the user's jobs from `GET csv/jobs`, which `AiJobService` polls every 3 s while any job runs. A job
finishing is announced wherever the user is in the app. The result is delivered from the table, not on
completion: **Formatted** jobs get a "Mở trong bảng" action, **Auto** jobs a "Tải file" action
and, for a Wayground job, also "Tiện ích tự publish" (the extension; disabled when it is not installed)
or, for a Game job, "Chơi ngay" (played in the app, see
[the gesture quiz](#the-gesture-quiz-game)): the user picks the delivery per job once the AI is done. A **failed** job
gets "Tạo lại" (see [Retrying AI requests](#retrying-ai-requests)). The table's search covers titles, errors and the generated
CSV; its filters are status, mode, platform, course type, HSK standard, level and lesson number (the server
keeps those on each creative job; jobs from before it did have none and drop out when one is set; a job of several
lessons matches each of them).

- **`Formatted`** → `POST csv/jobs` (only a `title` query param) → server's simple prompt
  (`Server/internal/csvgen/prompts/simple_system.txt`, two columns, `Câu hỏi`/`Đáp án`) → client parses the CSV
  with `CsvImportService.parseCsv` and **hands the rows to the vocabulary table** (`PendingImportService`,
  then navigates to `/quiz`) when the user clicks "Mở trong bảng" on the job, where the user edits
  them and later exports via `FileExportService.exportFile` (client-side builders synthesize the
  distractors).
- **`Auto`** (sent as `isCreative=true`, alongside `exportType`, `courseType`, `lessonNumbers`, and
  `level` depending on the course, for Game `gestureStages`/`questionsPerStage`, see
  [the gesture quiz](#the-gesture-quiz-game), and for the others `questionCount`, see [Quiz size](#quiz-size)) → server's creative prompt
  (`csvgen.buildCreativeRequest`, `prompts/creative_system.txt`), a long Chinese-teacher prompt that is told the exact
  column layout of the *target platform* via `exportTypeMessages` and asked to
  return **rows without a header** → client never touches the table: on "Tải file" it prepends the header through
  `CsvBuilderBase.buildFromCsvContent` and downloads (for the Game platform the job can instead be
  played in the app, its third delivery). **Images are optional in this
  mode.** The lesson is identified by `CourseType` (`Hsk`/`Yct`/`Other`/`VocabReview10`, another
  by-ordinal enum duplicated on both sides), a `level` required for HSK and YCT, and the lessons. **Only a course and
  level with a textbook is accepted** (see [Textbook lessons](#textbook-lessons)): anything else, `Other` (a course
  typed in by hand) included, is 400 `No textbook for this course and level.` (`csvgen.NoTextbookMessage`), so the
  model never makes a lesson up; the form offers only those courses and levels, and a failed job of such a course,
  made before this rule, is not retryable (`retryOptions`). For HSK the user
  also picks the standard, `HskStandard` 2.0 (levels 1–6, the server's default) or 3.0 (levels 1–9; the form's
  default), sent as `hskStandard=2|3` by value, not ordinal; the server rejects a level outside the standard's range.
  Everything the prompt needs travels in `csvgen.Options` (`Server/internal/csvgen/options.go`). Where the lesson's
  words come from depends on the course:
  - **A course with a textbook** (see [Textbook lessons](#textbook-lessons)): the server sends the lesson's own
    material, and the model builds the quiz from it alone. Photos, if any, only say which part to focus on (the form
    sends none in this mode).
  - **Any other course** is refused. The prompt's LESSON SOURCE path for a lesson without material (photos, or the
    model's own knowledge of the textbook) only serves the old jobs and the tests now.
  - **The web search tool** (Wayground only) is for finding illustrations and is never used to look up the lesson.

  **One quiz of several lessons.** The Bài field is a multiple select: the teacher picks 1 to 5 lessons
  (`MaxLessons` in `csvgen/options.go`, `MAX_LESSONS` in `Client/src/models/lesson-numbers.ts`, kept in step by
  hand), sent as `lessonNumbers=3,4,5` (ascending). Several lessons are still one job and one quiz: the prompt says "Lesson numbers: …",
  a textbook course sends the documents of all of them in one LESSON MATERIAL, and the creative prompt asks for the
  questions to be spread over the lessons and mixed. The quiz's size does not grow with the lessons (a Game keeps
  its questions per stage, the other platforms their [size](#quiz-size)): more lessons can mean words left out. Refusals: 400 `Invalid or missing lessonNumbers parameter.` (an empty, non-positive,
  non-integer or repeated element) and `At most 5 lessons per quiz.`. The job keeps `lessonNumbers` and `GET csv/jobs`
  returns it (`null` when none). Jobs stored with the single `lessonNumber` of before were migrated in the
  database to `lessonNumbers: [n]`; nothing reads the old field.

Consequences to keep in mind when changing anything here:

- The `ExportType` enum exists twice (`Client/src/models/export-type.ts` and
  `Server/internal/csvgen/options.go`) and is passed over the wire **by ordinal**: `GimKit`, `Blooket`,
  `Wayground`, `GestureQuiz`, `Radicals`, `Kahoot` (0–5). Adding or reordering a member on one side silently mis-maps the other.
- Adding a new export platform means three coordinated changes: a client `CsvBuilder` (with a
  `CsvHeader` matching what the platform expects on import), an `exportTypeMessages` case
  on the server describing the same columns to the LLM, and the enum entry on both sides. `GestureQuiz`
  bends the first one: its builder only prepends the header (the "columns" are the ones the game's own
  parser reads), and it throws if the vocabulary table ever asks it to build rows.
- A job outlives the connection that started it only if the host keeps the process alive after the
  client leaves. The handler flushes its `202` early with `Connection: close` and goes on working;
  where the platform buffers the response until the handler ends (Vercel's behaviour for a Go
  service is unverified), the client just gets the `202` late and polling still shows the job. While it works
  the handler records a heartbeat on the job every 30 s; a job still `running` with no heartbeat for 3 minutes
  (its process died, or Vercel cut its function off) is failed as "interrupted" and its call refunded the next
  time its owner lists jobs. The heartbeat, not a deadline, is what tells: a job on the Render AI server
  has none, yet is listed by the Vercel server. Render puts its free instance to sleep after 15 minutes
  without a request, so `cmd/ai-server` requests its own public URL (`RENDER_EXTERNAL_URL`) every 5 minutes
  while a job runs.
- Render may still stop that server mid-job (it restarts a free instance at will, and a deploy cuts off what
  still runs 30 s in), so a creative job is **resumed** rather than failed: `cmd/ai-server` looks every
  minute while it is up, starting at boot, for creative jobs with no heartbeat for 90 s
  (`Jobs.ClaimInterrupted`, `api.Server.ClaimInterruptedJob`) and runs each again from the start, the same job
  with the options and kept images it was made with, its AI call still counted (`ResumeJob`), at most twice per
  job. Meanwhile the Vercel server gives such a job 10 minutes before failing it (`store.ExpiryCutoffs`), and
  when its job list shows one waiting it requests the Render server's health check (at most once a minute) to
  wake it. The client sees the job keep running, its progress starting over.
- **Kahoot** is imported from an `.xlsx` laid out as Kahoot's official template
  (`kahoot.com/files/2018/08/KahootQuizTemplate-3.xlsx`, read on 2027-01-01), by place: the header on row 8, the
  questions from row 9, columns A to H being the number, the question, 4 answers, the seconds (5, 10, 20, 30, 60, 90
  or 120) and the correct answer's number. The CSV has those 8 columns; `KahootCsvBuilder` adds the 8 rows above the
  questions. Kahoot refuses a question over 95 characters or an answer over 60 (`csvgen.KahootMaxQuestion` /
  `KahootMaxAnswer`, the client's `models/kahoot.ts`, kept in step by hand): the prompt says so, the question bank
  leaves longer questions out (`bank.fitsKahoot`), and the client warns, on a download or a
  publish, how many are too long (Kahoot's import leaves them out). It takes no image from a spreadsheet.
- Export output format is per-platform: GimKit, Blooket and Game download as `.csv`, Wayground is
  converted to `.xlsx` via `xlsx` before download (`FileExportService.download`).

## Chinese and English

A quiz teaches one language, which the AI page asks for first, with a switch ("中 Tiếng Trung" / "EN Tiếng Anh") on
the left of the "Hướng dẫn sử dụng" button. Each language keeps its own course, level, lessons and platform on the
page. Everything else is shared; only what a language needs differs.

- **The wire.** `Language` (`Server/internal/csvgen/language.go`) and `QuizLanguage` (`Client/src/models/quiz-language.ts`),
  `Chinese` and `English` (0–1), travel **by ordinal** as `language` on `POST csv/jobs`, in both modes. Absent means
  Chinese, what every request was before English; anything else is 400 `Invalid language parameter.`.
- **Courses belong to a language.** `courseLanguages` on the server and `LANGUAGES[].courses` on the client, kept in
  step by hand: HSK and YCT are Chinese, `Other` (a course typed in by hand, refused now for want of a textbook, kept for
  the old jobs and the history's filter) belongs to every language. A course of the other language is 400 `Invalid or
  missing courseType parameter.`. English has two courses, `VocabReview10` (ordinal 3, "Ôn tập từ vựng lớp 10", see
  [Textbook lessons](#textbook-lessons)), which the form picks for the teacher when the language changes, and
  `GlobalSuccess` (ordinal 4, "Tiếng Anh Global Success", levels = grades); further books
  are added like the Chinese ones, with a `CourseType` member each.
- **Platforms.** Every platform works in both languages except Radicals ("Ghép bộ thủ", built from the components of
  characters): for English it is 400 `Radicals is only for Chinese.` and the form does not offer it.
- **Prompts.** `prompts/creative_system.txt` and `prompts/gesture_quiz_template.txt` are shared `text/template`
  skeletons; each language fills their `{{template}}` blocks from `prompts/<chinese|english>/` and has its own
  `simple_system.txt` and `gesture_quiz_stages.txt` there. The Chinese prompts render exactly as they did before the split.
- **The Game keeps one CSV layout.** An English Game has the same 12 columns with every pinyin column empty, so both
  parsers, the server's dealing and the assignments are unchanged. The "Hiện pinyin" switches (the player's, the
  assign dialog's and the leaderboard page's) are shown only for a quiz that has some pinyin (`hasPinyin`).
- **An assignment keeps the job's language** (`language` on `store.Assignment`, copied with the snapshot; every
  assignment view always sends it), and the history and "Bài đã giao" tables each show it as a "Ngôn ngữ" column.
- **The job keeps its language** (`language` on `store.Job`, omitted for Chinese; `GET csv/jobs` always sends it), so
  "Tạo lại" asks in the same language and the history can be filtered by it. The formatted mode is named after the
  language there and on the AI page ("Hỏi chữ Hán" / "Hỏi từ tiếng Anh").

## Textbook lessons

For eight Chinese books and one English book QuizTool holds the lessons themselves:

| Book | Course | Lessons |
|---|---|---|
| 《HSK标准教程1》 | HSK 2.0 level 1 | 15 |
| 《HSK标准教程2》 | HSK 2.0 level 2 | 15 |
| 《HSK标准教程3》 | HSK 2.0 level 3 | 20 |
| 《新HSK教程1》 | HSK 3.0 level 1 | 15 |
| 《新HSK教程2》 | HSK 3.0 level 2 | 15 |
| 《新HSK教程3》 | HSK 3.0 level 3 | 18 |
| 《新HSK教程4》 | HSK 3.0 level 4 | 20 |
| 《YCT标准教程1》 | YCT level 1 | 12 |
| 《YCT标准教程6》 | YCT level 6 | 15 |
| Ôn tập từ vựng lớp 10 | `VocabReview10` (English, no level) | 8 topics |
| Tiếng Anh 10 Global Success | `GlobalSuccess` level 10 (English, the grade is the level) | 10 units |

The English book is a vocabulary review, not a coursebook: each "lesson" is a topic (The Environment, The Family,
Culture, Employment, Education, Technology, Social Issues, Entertainment), a passage with bolded words and their
definitions. The AI form calls its lessons "Topic" and lists them by number and name (`lessonUnit` and `lessonNames`
of the client's `TEXTBOOKS` entry). A book with no level has `level` 0 on the server and none on the client, and its
request carries none.

`GlobalSuccess` is the school series "Tiếng Anh Global Success", one book per grade with the grade as its level
(only grade 10, `gs-10`, so far). Its source is a teacher's compilation of the unit word lists, so its lesson docs hold
New words only (no passages); the form calls its lessons "Unit".

- **What gets sent.** One curated markdown document per lesson is embedded in the server
  (`Server/internal/csvgen/textbooks/<book>/lesson-NN.md`) and sent with a request for that lesson as its
  LESSON MATERIAL. The document holds the lesson's new words (pinyin, part of speech, English, Vietnamese, ★ for
  words beyond the syllabus), its language points and its texts. The words of the earlier lessons and of the
  lower books are sent with it as the vocabulary the learner already knows. For several lessons the documents
  go in one message, and the known words are those of the lower books and of the book's lessons before the last
  chosen one that were not chosen.
- **Where it comes from.** The documents were written from the scanned books and their typed word lists, which
  live in `Textbooks/` together with the format (`Textbooks/LESSON_DOC_FORMAT.md`) and how to add a book
  (`Textbooks/README.md`). The PDFs and raw OCR there are gitignored.
- **The registry is hand-kept twice.** The server's `textbookRegistry` (`Server/internal/csvgen/textbooks.go`)
  and the client's `TEXTBOOKS` (`Client/src/models/textbook.ts`) must name the same books with the same lesson
  counts.
- **What each side does with it.**
  - The server refuses a lesson beyond the book: 400 `Lesson must be 1 to <M> for <title>.`
  - The client caps the lesson field's options the same way, and tells the user under it whether the course has a book.
- **The tests pin the documents.** `go test` fails when a registered lesson is missing or malformed. It also
  fails when a lesson's New words disagree with that book's `vocabulary-index.md`: a missing or extra word, its
  pinyin, or its ★.

## The question bank

With `QUESTION_BANK=on` the quizzes of the textbooks above are built from stored questions instead of written
whole by the model each time (details in [Server/AGENTS.md](Server/AGENTS.md)). This applies to GimKit, Blooket,
Wayground, Kahoot and the Game, for a request without images. It is server-only: the client sends and reads the same job as
before.

- **A quiz the bank holds whole** is a job that is `done` as soon as it is created. It counts no AI call, calls
  no model, and stays on the Vercel server.
- **A quiz it holds part of** is an AI job as before, but the model writes only the missing questions. They are
  checked and stored, and every later quiz on those lessons reuses them.
- **The bank starts empty** and grows from these jobs. The first quiz of a lesson asks the model for all of it,
  plus one extra question per word.
- **What every quiz guarantees.** Each new word of the chosen lessons is tested, as far as the quiz has places
  (see [Quiz size](#quiz-size); a Game may leave out a word whose stored questions fit none of its stages with room,
  rather than ask the model), the questions mix easy, medium and hard, and the least used questions come first.

## Quiz size

A quiz of Gimkit, Blooket, Wayground or Kahoot has the number of questions the teacher types in the AI form's "Số câu hỏi"
(10 to 50), or, left empty ("Tự động"), a quarter more than the lessons' words, 20 to 40 (`csvgen.QuizSize`; a lesson
of under 5 words gets 4 per word, never under 10). It never has more. A word is left out only when the quiz has fewer
places than words; the words left out then change from quiz to quiz, and each lesson keeps its share of the places.

- **The wire.** `questionCount=30` on `POST csv/jobs`, read only for those four platforms
  (`ExportType.TakesQuestionCount`, the client's `takesQuestionCount`): absent means `QuizSize`, out of range is 400
  `Invalid questionCount parameter.`, and the Game and Radicals ignore it. The limits are `csvgen.MinQuestionCount` /
  `MaxQuestionCount` and the client's `models/quiz-size.ts`, kept in step by hand.
- **The job keeps it** (`questionCount`, absent when left empty) so "Tạo lại" asks for the same quiz.
- **Both ways of building the quiz keep to it.** The question bank plans that many places (see
  [Server/AGENTS.md](Server/AGENTS.md)); a quiz the model writes whole is told "Number of questions: write exactly N rows.".

## The browser extension (Wayground, Gimkit and Kahoot)

These platforms have no public API QuizTool uses for creating quizzes, so `Extension/` drives each one's own
import UI in the user's logged-in tab (Wayground: spreadsheet import and Publish; Gimkit: New Kit, Import from
Spreadsheet and All Done; Kahoot: Import spreadsheet, Settings and Save), then hands the quiz's share link back. The SPA side is `PublishExtensionService`
(`PublishPlatform` is `'wayground' | 'gimkit' | 'kahoot'`, `platformFor(exportType)` maps an export type to one, `null` for
Blooket and the games):
- On the vocabulary table, when Wayground, Gimkit or Kahoot is the chosen platform, the page shows two buttons:
  **Tải file** (download the file for a manual import) and **Publish lên <platform>** (hand it to the
  extension, disabled with a tooltip when it is not installed, or, for Kahoot, older than 0.3, which ignores the request:
  `blockedReason`). The AI jobs table likewise shows both
  buttons on a finished job of these platforms. The extension is unavailable unless
  `<html data-quiztool-extension>` is present.
- With the extension chosen, `FileExportService` builds the file without downloading it (`ExportedFile.xlsx`
  for Wayground and Kahoot, `.csv` UTF-8 bytes for Gimkit) and the service `postMessage`s
  `{source: 'quiztool', type: '<platform>-import', requestId, title, fileName, base64}` to the
  extension's content script.
- The extension answers, possibly minutes later, with
  `{source: 'quiztool-extension', type: '<platform>-import-result', requestId, title, ok, shareUrl, error}`.
  The service shows it as its own notification (the share link, also copied to the clipboard) and
  ignores request ids it didn't send. On a failed result it downloads the file it kept for that
  request (`.xlsx` or `.csv`), so the user can finish the import by hand.

The message shapes are hand-kept in step on both sides. The QuizTool origins the extension listens on are
`http://localhost:4200` in `Extension/manifest.json`, plus the production URL, which is not in the repo: packing
the zip (`extension.Pack`) adds the server's `APP_ORIGIN` (the Vercel URL, set in the Vercel project) to the bridge
script's `matches`, and refuses a value that is not an `http(s)://host` origin. Vercel preview URLs are not
included. Wayground quizzes are published publicly with fixed settings (`PUBLISH_SETTINGS` in
`Extension/selectors.js`); Gimkit kits are public by default and filed under `GIMKIT_SETTINGS` in
`Extension/gimkit-selectors.js`; kahoots are saved as public, since Kahoot gives a private one no share link.

Logged-in users download the extension from the web app: `GET api/extension` (authenticated like
`csv/jobs`) answers the zip of `Extension/` (without `AGENTS.md`, under a `QuizTool-Extension/` folder), and
the usage guides of the AI and table pages fetch it with the token (`PublishExtensionService.downloadExtension`;
the table, open to anonymous users, shows the link only when logged in). The Go build cannot reach outside
`Server/`, so the zip is never committed: the server service's `buildCommand` in `vercel.json` runs `go generate
./internal/extension` (with `GOOS`/`GOARCH` cleared, so the generator runs on the build machine) and then the
`go build` to `$VERCEL_OUTPUT_FILE` itself, since a Go service's `buildCommand` replaces Vercel's own build. The
generator packs `../Extension` into `Server/internal/extension/packed/` (gitignored), and the
binary embeds it. A build without it (`go run ./cmd/server`, the Docker image) packs `../Extension` from disk
on the first download, or answers 404 `Extension not available.` when the folder is not there.

## The gesture quiz (Game)

`ExportType.GestureQuiz` (ordinal 3 on both sides) is the one platform that is not an import target:
QuizTool plays the quiz itself, as a game in which the learner answers with body gestures in front of a
webcam. For the pipeline it is an `Auto`-mode platform like the others (same `POST csv/jobs`, rate limit,
job and polling); only the prompt and what the client does with the finished job differ. Camera frames
are processed locally in the browser (MediaPipe), nothing is recorded or sent anywhere.

**The CSV contract.** The model returns headerless rows of exactly 12 fields, `Stage,Question,Question
Pinyin,Correct Answer,Correct Answer Pinyin,Wrong Answer 1,Wrong Answer 1 Pinyin,Wrong Answer 2,Wrong Answer 2
Pinyin,Wrong Answer 3,Wrong Answer 3 Pinyin,Explanation` (an unused column is an empty field), grouped by
stage. The stage, 1 to 6, fixes the row shape and, because the
prompt tells the model to classify each question by its real difficulty (the creative prompt's stage
rules replace its usual difficulty mixture), the difficulty too. The Question and the answers hold the hanzi
and the Vietnamese with no pinyin in them; each is followed by its own pinyin (tone marks, the blank `____` and
the punctuation kept in place, empty for a text without hanzi and for every text of a question about pinyin
itself, where the pinyin is the answer). Stage 6's Correct Answer Pinyin is cut by ` / ` like its chunks, one
per chunk. The pinyin is shown only when it is turned on (the player's switch for a quiz of their own, the
teacher's `showPinyin` for an assignment, see [Giao bài](#giao-bài-assignments)). The Explanation is one
Vietnamese sentence shown after the answer, the one text that mixes hanzi, pinyin and Vietnamese freely.
A row of any other length is dropped, so a quiz written in an older layout reads as one with no question. The stages are played easiest to hardest, one game each, and a stage is
passed with at least 70% right by default (`DEFAULT_PASS_PERCENT` / `passMark`: 4 of 5, 7 of 10; a teacher can
set another percentage per stage in an assignment, see [Giao bài](#giao-bài-assignments)), which opens the next stage the
quiz has (a quiz may have only some of the six, see *Choosing the games* below):

| Stage | Game (`GameKind`) | The learner… | Row shape |
|---|---|---|---|
| 1 | Đúng hay sai (`true-false`) | holds a thumb up or down | Correct Answer exactly `Đúng` or `Sai`, no wrong answers |
| 2 | Nghiêng đầu (`head-tilt`) | tilts or leans the head to the left or right card | Correct Answer + Wrong Answer 1 |
| 3 | Ếch đớp chữ (`frog-bite`) | moves the head to a lane and opens the mouth to bite | Correct Answer + Wrong Answer 1–2 |
| 4 | Chém hoa quả (`fruit-slice`) | slashes, with the index fingertip, the fruit whose colour (and icon on the answer box) matches the answer | Correct Answer + Wrong Answer 1–2 |
| 5 | Giơ ngón tay (`finger-count`) | shows 1–4 fingers (thumb ignored) for the option's number | Correct Answer + Wrong Answer 1–3 |
| 6 | Xếp câu (`word-order`) | points at word tiles in order, resting on a tile or pinching | Correct Answer = the sentence's chunks in the right order joined by ` / `, no wrong answers |

Stages 1, 4, 5 and 6 read the hand and 2 and 3 the face (MediaPipe's GestureRecognizer and FaceLandmarker);
every game also works with mouse, touch or keyboard, so a quiz is playable without a camera. The server's
`prompts/gesture_quiz_template.txt` (the model must not shuffle: the page shuffles the options and the
chunks itself) and the client's `parseGestureQuiz` (`Client/src/models/gesture-quiz.ts`) with the stage
table `STAGES` (`Client/src/game/stages.ts`) describe this one format from both ends, and, like the
other contracts, are kept in step by hand. The parser is forgiving: a header row is optional and rows that
break their stage's rules are dropped and counted (`skipped`, announced to the player), so a drifting
prompt shows up as missing questions, not as an error. The map shows only the stages that have questions, so a
stage left out of the quiz, or one whose rows were all dropped, is simply not there and blocks nothing.

**Choosing the games.** A quiz need not have all six stages. On the AI form the teacher ticks which games it has (any 1 to 6, all by
default) and how many questions each gets (4 to 10, 5 by default; four is the least for which the 70% pass
mark is not all-or-nothing). They travel as `gestureStages=4,6` and `questionsPerStage=7` on `POST csv/jobs`
and are read only for GestureQuiz (`csvgen.Options.GestureStages` / `.QuestionsPerStage`): absent means all
six and 5, a value out of range is 400 `Invalid gestureStages parameter.` or `Invalid questionsPerStage
parameter.`. The server's template then describes only those stages and asks for exactly that many rows of
each. The limits are constants on both sides (`csvgen`'s `Min`/`Max`/`DefaultQuestionsPerStage`, the client's
`models/gesture-quiz-options.ts`), kept in step by hand. The job keeps the choice (`gestureStages`,
`questionsPerStage`, absent on older jobs) only so "Tạo lại" can ask the model for the same quiz again: the stages
a quiz has are read from its CSV.

**The stage number stays the game's identity** everywhere it is stored or sent (the CSV's Stage column, the
progress, an assignment's `stageCounts`, results), so a quiz of Chém hoa quả and Xếp câu has rows with Stage 4
and 6. Only what a person reads is renumbered by position (`stagePosition` in `game/stages.ts`): that quiz
shows "Màn 1" and "Màn 2" on the map, in the game, on its result and on an assignment's leaderboard.

**Entry points.** On a finished GestureQuiz job the AI jobs table shows "Chơi ngay", which navigates to
`/play/<job id>` (login required; the page takes the job from `AiJobService`), and "Tải file", which
downloads `<title>-Game.csv` with the header prepended. A downloaded file, or the built-in sample
(`Client/src/game/demo-quiz.ts`), is opened on `/play`, which needs no login. The vocabulary table does not
offer this platform: its rows have no stages. Progress (stages passed, best result per stage) is kept in
`localStorage` per quiz, keyed by a hash of the questions rather than the title, so a job and the file
downloaded from it share it; nothing about the quiz or the player goes to the server, except when a teacher
hands the quiz out: the job also gets "Giao bài" (see [Giao bài](#giao-bài-assignments)), and a student who
opens its link plays the same game on `/play/s/<code>` (no login), through the server: under the name the
student typed, the server deals the questions one at a time and judges the answers, so the student's browser
never holds the answers. The teacher's own try-out of an assignment is
`/play/preview/<assignment id>` (login required, all stages open, nothing saved).

The camera needs HTTPS (or localhost) and the player's permission, and the two MediaPipe models are
fetched from Google's storage on first use. The specs run against fakes and synthetic landmarks, so they
cover the logic but not the recognition: how the real webcam behaves (lighting, distance, the gesture
thresholds) can only be checked by playing on a machine with a camera.

The Client's half (page, engine, MediaPipe loading) is in [Client/AGENTS.md](Client/AGENTS.md#gesture-quiz-play), the
prompt's in [Server/AGENTS.md](Server/AGENTS.md).

## Giao bài (assignments)

A teacher (any logged-in user) gives a finished Game job to students: the AI jobs table's "Giao bài"
makes an *assignment*, a link `<origin>/play/s/<code>` that anyone can open. A student types a name, picks an
avatar, plays the six-stage game above, dealt and judged question by question by the server; the teacher sees the
leaderboard ("Bảng xếp hạng") on `/assignments/<id>`, can close and reopen the assignment, set a closing time,
preview it, remove a student and download the leaderboard as CSV, and the students see its podium (the client draws ranks 1 to 3 of the top five the server sends) and their
own place on their stage map, unless the teacher hid it from them. A teacher may assign the same quiz several times (one per class), each with its
own link, label and leaderboard. The server half is `Server/internal/api/{assignment,share,run}_handlers.go`,
`leaderboard.go` and `avatars.go` over `store.Assignments`, with the quiz parser `Server/internal/gesturequiz`; the
client's is `AssignmentService` and `SharedPlayService`. The rules below are decided by the server, and the client
repeats a few of them (the pass mark, the stage lock, whether an assignment is open, the result grace) only to show
the right screen without a round trip.

- **The assignment is a snapshot.** Creating one copies the job's `title` and raw `csv` into the assignment
  (`POST assignments` takes a `jobId`, but only to read it: the job must be the caller's own, `done`,
  `creative` and `exportType` GestureQuiz, else 409 `Job is not a finished gesture quiz.`). The copy is why a
  live link survives the teacher deleting the job or the table pruning it (the newest 30 kept per user): the
  students' game needs a quiz that cannot disappear under it. The server parses the copy itself
  (`gesturequiz.Parse`, a port of the client's `parseGestureQuiz` with the same rules, see *The server plays the
  quiz* below) and keeps the number of questions of each stage as `stageCounts` (`{"1": 5, …}`, only the stages
  that have questions); a `stageCounts` sent by an older client is ignored, and a job with no playable question
  is 409 `Job is not a finished gesture quiz.`. The dialog counts the same way to show the numbers, and refuses a
  quiz with no questions.
- **The code** is 10 characters of Crockford base32 (digits and letters without `I L O U`, so it can be read
  out or typed from a projector), drawn from `crypto/rand` (`newShareCode`), 50 random bits; a clash with an
  existing code redraws, up to 3 attempts. It is stored upper-case and matched case-insensitively (a student's
  typing is trimmed and upper-cased). It is the only credential for opening the quiz: whoever has it can join
  and play. It never gives the quiz away: `GET share/{code}` sends no question at all, and a run deals them one
  at a time without their answers (see below). There is no IP restriction.
- **A student is a name, an avatar and a token, no account.** `POST share/{code}/players` takes `{name,
  avatar}`, creates the player and answers `{playerId, token, name, avatar}`. The token is 32 random bytes, base64url; only its SHA-256 (base64url, the same
  scheme as the refresh tokens) is stored, so reading the database does not let anyone play as somebody else.
  The browser keeps the identity per code in `localStorage` and sends the token as the `X-Player-Token`
  header on every request of a run, which is what makes a reload resume as the same student. "Không phải bạn?"
  forgets it on that device and the old player stays on the leaderboard until the teacher removes it; a 403 on a
  run or an avatar change (the teacher removed the player) also makes the client forget it.
- **Avatars** are picked from a fixed set of 24 animals, never uploaded: only the id travels and is stored
  (`Player.Avatar`). The ids are `avatarIDs` in `Server/internal/api/avatars.go` and `AVATARS` in
  `Client/src/models/avatar.ts` (which also has each one's emoji, Vietnamese name and disc colour), the same
  ids in the same order, kept in step by hand and pinned by a test on each side. On join the avatar is optional
  (empty for none, as from a page older than avatars), and a non-empty unknown id is 400 `Invalid avatar.`,
  checked right after the name. A student changes it later with `PATCH share/{code}/player` (`{avatar}` and the
  token header; checks in order: 404, 410 `Assignment closed`, 403 `Unknown player` for a missing or unknown
  token, the body, 400 `Invalid avatar.` for an empty or unknown id), which answers `{playerId, name, avatar}`.
  The client draws an empty or unknown id as the name's first letter on a neutral disc.
- **Names** are trimmed, with inner whitespace collapsed to one space, 1–40 characters, no control
  characters, and must be unique within the assignment as `strings.ToLower(name)` (`nameKey`: accents are
  kept, so "Nam" and "Năm" are different students, "Lan" and "lan" are not): 409 `Name taken`. The
  assignment takes at most 300 players (409 `Assignment is full`).
- **The server plays the quiz.** A student's browser never gets the CSV, an answer or an explanation before
  answering, and never reports a score: the server keeps the quiz, deals it out and judges it, so devtools cannot
  read the answers, lengthen the clock, skip a lock or a replay limit, or post full marks. All three run routes
  take the token header and their checks run in this order: 404 `Assignment not found`, 410 `Assignment closed`,
  403 `Unknown player`, then the route's own.
  - `POST share/{code}/runs` with `{stage}` starts a run of one stage. It needs the assignment open (410 with no
    grace), then 400 `Invalid stage.` for a stage the assignment does not have, 409 `Stage locked` when the
    stage lock is `sequential` and an earlier stage of the assignment is not passed, 409 `Replay limit reached`
    when the replay limit is used up. The run's questions are shuffled, and so are the options of stages 2–5 and
    the chunks of stage 6 (to an order that is not the answer, like the page's `shuffleChunks`); stage 1 is always
    `Đúng`, `Sai`. It answers 201 `{runId, stage, total, attempts, question}` with the first question already
    dealt. A question is `{index, question, options, chunks, timeLeftMs, graceMs}`: what the game shows and the
    time left on the server's clock (null without a time limit), never the answer. When the assignment shows the
    pinyin it also has `questionPinyin` and, beside `options` or `chunks` in the same shuffled order,
    `optionPinyins` or `chunkPinyins` (`""` for a text without); otherwise none of these keys is sent at all, so
    the network tab holds no pinyin either.
  - `POST share/{code}/runs/{runId}/next` deals the next question; asked again before it is answered, it sends the
    same one with its clock still running. 404 `Run not found` when the run is not the player's latest, 409 `Run is
    over` after its last question.
  - `POST share/{code}/runs/{runId}/answers` with `{index, choice}` (the option's index, the stage-6 chunks in the
    order picked, or `null` when the browser's time ran out) judges the question being asked and answers `{correct,
    timedOut, correctIndex | correctOrder, answer, explanation, result}`; `result` is `{correct, total, passed}` on
    the last question, whose answer also records the run. 404 `Run not found` as above, 400 `Invalid answer.` for
    an index that is not the question being asked or a choice of another JSON type. An index already answered is a
    resend (a lost answer): it gets its stored verdict and changes nothing, so the client may retry freely.
  - **The clock is the server's.** The seconds per question of each stage are the server's setting
    (`GAME_STAGE_SECONDS`, default `12,12,15,15,20,45`), and an assignment's limit is the teacher's time mode
    applied to them (`standard`, `extra` = ×1.5 rounded, `unlimited` = none). `GET share/{code}` and every
    assignment view send the result as `timeLimits` (stage → seconds, null when unlimited), which the page shows
    and the teacher's preview plays by; the client's own `STAGES` seconds only time practice from a file or a job.
    A question is timed from the moment it is dealt; an answer that arrives after the limit plus `graceMs` (5 s,
    `answerGrace`, for the network and a face game's calibration) is a timeout whatever it chose. The client counts
    down from `timeLeftMs` and gives up by itself at `timeLeftMs + graceMs - 1 s`, so an honest player never sees
    a late answer refused.
  - **One run at a time.** A player has one run, the latest: starting another replaces it, so a second tab cannot
    learn the answers in one run and use them in another, and the replaced run's requests get 404 `Run not
    found`. A run counts as an attempt the moment it starts (its first question is dealt then), finished or not;
    a run left unfinished records no score.
  - **The parser is on both sides.** The server's `gesturequiz` (the port of `parseGestureQuiz` together with
    `extractCsvContent` and `parseCsvRows`, and the stages' option counts of `STAGES`, `game/stages.ts`) is kept in
    step with the client's by hand: a rule changed on one side and not the other makes the server deal a quiz the
    teacher's dialog counted differently.
  Whether the stage was **passed** is decided by the server: `correct >= passMark(total, percent)`
  where `percent` is the assignment's pass percent for that stage (70 unless the teacher set another, see
  below) and `passMark(n, p) = (p*n+99)/100` in integer division, which is the client's
  `passMark(total, percent)` (`Math.floor((percent*total+99)/100)`, `game/stages.ts`); `TestPassMark` checks the
  70% case against `ceil(0.7n)` for every `n` up to 300. Changing the pass rule on one side means changing the other.
- **Best run per stage.** A finished run is merged into the player's results by one helper of
  `store/assignments.go`, which both stores use: each stage keeps the best `correct` so far, a pass once made
  stays, `attempts` counts every run started (`Player.Started`), and `bestAt` is when the best score was reached
  (or the pass made), which is what breaks ties. A replay can only raise a score, and a student can replay until the assignment closes, or until the
  stage's replay limit is used up (see `maxAttempts` below).
- **The leaderboard** (`buildLeaderboard`, `api/leaderboard.go`, computed on every `GET assignments/{id}` and
  `GET share/{code}/leaderboard`) orders players who
  have results by stages passed, then total correct (the sum of the best of each stage), then who reached that
  score first (`reachedAt`, the latest `bestAt` over the player's stages), then who joined first. Players equal
  on all three share a rank, like a race (1, 1, 3). Players who joined but have no result come last, in the
  order they joined, with `rank: null`. Only the assignment's stages count, and `possible` is the sum of the
  stage counts. The client shows the order as it arrives and never sorts. The teacher gets every player with
  the per-stage detail (`players` of `assignmentDetailView`, each a `leaderboardEntry` with its `avatar`).
- **The students' board** is `GET share/{code}/leaderboard` (`newStudentBoard`), anonymous like every share route,
  with an optional `X-Player-Token`: `{top, you, possible, stageCount, playerCount}`. `top` is the ranked
  players with rank 1 to 5 in leaderboard order, at most 10 rows (a tie for fifth can add some), each
  `{rank, name, avatar, stagesPassed, correct, you}`; `you` is the caller's own place (`rank` null before a
  result), or null for a missing or unknown token, which is never a 401 or 403. It carries no player ids: the
  whole class reads it. Unlike opening the link it answers while the assignment is closed, so the closed card
  can show the final board; it is `no-store`, since every result changes it. When the teacher hid the board
  (`showBoard` false, see below) it answers 404 `Board hidden` instead, open or closed, whatever the token.
- **Open, closed, closing time.** An assignment is closed by hand (`closedAt`) or scheduled (`closesAt`, in
  the future and at most 180 days ahead): it is *open* while `closedAt` is unset and `closesAt` is unset or
  still ahead. The server computes `open` for each response, and the client recomputes it from the two times
  (`isOpenAt`), since a page left open goes stale. Opening the link (`GET share/{code}`) and joining are
  refused with 410 `Assignment closed` the moment it is not open, and so is starting a run, but **a run in
  progress gets a 5 minute grace** (`store.ResultGrace`, counted from the earlier of the two times, for `next`
  and `answers`; the leaderboard page repeats it as `RESULT_GRACE_MS` to know how long to keep polling) so a
  student in the middle of a stage at the deadline does not lose it; after that they are a 410 too. `PATCH assignments/{id}` takes any of
  `label`, `closesAt` (null removes it), `closed` (`true` closes now, keeping the first moment if it was
  already closed; `false` reopens) and `showPinyin` (a JSON boolean), and a key left out stays as it is. A reopen is refused (400 `Invalid
  closing time.`) when the closing time that would remain is already past, because it would close again
  at once, so the client's reopen dialogs always send a new `closesAt` (or null). A page checks the link
  again before each stage and shows the closed card if it closed meanwhile.
- **Limits:** 100 assignments per user (409 `Too many assignments.`), 300 players per assignment, a label of
  at most 60 characters. Assignments are not AI calls: they use none of the rate-limit quota.
- **What is still possible.** The server decides every score, lock and limit, but it cannot see the classroom:
  a student can join under a second name to see the answers before playing under their own (the teacher sees
  both names and can remove one), get help from a neighbour, or use the 5 s of grace per question. Each run asks
  the questions in a new order, so answers learnt from one run have to be matched by their question text. That is
  accepted for a classroom: the leaderboard is a game's, not an exam's.
- **The contract is hand-kept, like the others.** `Client/src/models/assignment.ts` mirrors the JSON of
  `assignmentView`, `assignmentDetailView` (the assignment plus `csv` and the players in leaderboard order),
  `leaderboardEntry` (`LeaderboardEntry`), the students' board (`StudentBoard`) and the share answers; the
  plain-text error bodies are matched by the client as strings
  (`TEACHER_ERRORS` in the model, `GesturePlay`'s join messages for `Name taken` and `Assignment is full`);
  the time mode (`standard`, `extra`, `unlimited`) travels by name and is the same `TimeMode` the game's
  settings use. The teacher picks one time mode per assignment, which replaces the student's own setting.
  The teacher also picks a **stage lock**, `stageLock`: `sequential` (the default, and what an assignment from
  before the setting reads as) opens each stage once the one before it is passed, `open` lets the student play
  every stage from the start. It is sent on `POST assignments` (absent means `sequential`, any other value is
  400 `Invalid stage lock.`, checked right after the time mode), fixed for the assignment's life, and returned
  by `assignmentView` and `GET share/{code}`. The server enforces it when a run starts (409 `Stage locked`); the
  client's map shows the same locks from the student's results, which `GET share/{code}` returns as `results`
  (stage → `{correct, total, passed}`, the best of each stage, for the token's player; `{}` for none).
  The teacher also picks, per stage, the **pass percent** `passPercents` (stage `"1"`–`"6"` → integer 10–100):
  the share of a stage's questions that must be right to pass it, 70 for a stage not sent. It is sent on
  `POST assignments` (400 `Invalid pass percents.` for a key that is not `"1"`–`"6"` or a value that is not a
  plain integer 10–100, checked after the closing time; a key for a stage the quiz does not have is dropped),
  fixed for the assignment's life, and returned as a complete map for exactly the stages of `stageCounts` by
  `assignmentView` and `GET share/{code}`. The server uses it to decide `passed` when a run finishes; the client
  uses it for the rules line, the stage map and the leaderboard page (and for the verdict of a teacher's
  preview, which is played in the browser). Assignments stored without it read as all 70.
  With the `open` lock the teacher can also set a **replay limit** `maxAttempts` (1–10 runs per stage;
  null, the default, is unlimited). It is sent on `POST assignments` (400 `Invalid replay limit.` when it is not a
  plain integer 1–10 or the stage lock is not `open`), fixed for the assignment's life, and returned by
  `assignmentView` and `GET share/{code}` (`null` when unlimited). The server enforces it when a run starts:
  409 `Replay limit reached` when the player has already started `maxAttempts` runs of that stage, finished or
  not, since a run shows its questions from the start. To let a reload or another device know the count,
  `GET share/{code}` returns `attempts` (stage → runs started) for the player named by the optional
  `X-Player-Token` header, `{}` for no or an unknown token (never 401/403). The check and the count are one
  write guarded by the player's version, so two runs started at the same moment cannot both slip past it.
  The teacher also decides whether the students see the board, **`showBoard`** (true by default, and what an
  assignment from before the setting reads as), for a class whose students should not be compared with each
  other. It is sent on `POST assignments` (absent or null means true; anything but a JSON boolean is 400
  `Invalid board setting.`, checked after the replay limit), fixed for the assignment's life, and returned by
  `assignmentView` and `GET share/{code}`. With it false, `GET share/{code}/leaderboard` answers 404 `Board
  hidden` and the client mounts no board at all, under the map, on the closed card or in the teacher's
  preview; the teacher's own leaderboard is unchanged. A 404 rather than an empty board, because an empty board
  would tell the class that nobody has a result yet, and because the one page that cannot know the setting (a
  student who opens a link that is already closed gets a 410 from `GET share/{code}`, then shows the closed
  card's board) needs a final answer to stop asking. It is never a 401 or 403, like every student route.
  The teacher also decides whether the students see the pinyin, **`showPinyin`** (false by default, and what an
  assignment from before the setting reads as). It is sent on `POST assignments` (absent or null means false;
  anything but a JSON boolean is 400 `Invalid pinyin setting.`, checked after the board setting), returned by
  `assignmentView` and `GET share/{code}`, and, unlike the other settings, can be changed at any time with
  `PATCH assignments/{id}` (the "Hiện pinyin" switch of the leaderboard page). The server reads it on every
  question it deals, so a change applies from the student's next question; the student has no switch of their
  own, and the teacher's preview follows it.
  Adding or renaming a field, status or message means changing both sides and their specs together.

The Client's half is in [Client/AGENTS.md](Client/AGENTS.md#giao-bài-assignments), the Server's (the store, its
collections and indexes, the handlers' order of checks) in [Server/AGENTS.md](Server/AGENTS.md).

## Ghép bộ thủ (the radicals exercise)

`ExportType.Radicals` (ordinal 4) is an `Auto`-mode platform of the AI page that makes neither a CSV nor a quiz:
the job's result is an exercise, a standalone page in which each group shows an example and five words with one
component missing from a character, and the learner picks the six missing components from a tray (A–F). It is a
port of a Python toolkit, the "GhepBoThu KIT", which kept a model with code execution busy for minutes. Here the
model only answers what needs language knowledge, and `Server/internal/radicals` (pure Go, no LLM) does the rest.

- **The request.** Only the form fields of every `Auto` platform (course, level, lessons, photos): the
  platform has no option of its own. The page uses the engine's default colours (`jade`), and each lesson makes its
  own groups (earlier lessons of the exercise never fill one in).
- **Where the words come from**, per lesson (`csvgen.gatherRadicalsLessons`): the textbook lesson's New words and
  Proper nouns tables when the course is one of the embedded books (with pinyin, Vietnamese meaning and ★, so no model
  is needed); otherwise the model lists them from the photos or from the lesson as it knows it.
- **At most two model calls, one rate-limit unit.** (1) `prompts/radicals_vocabulary.txt`, only when some lesson's
  words are the model's or a word has no pinyin yet: JSON words with pinyin cut into one syllable per character,
  meanings, proper nouns and an `uncertain` flag. (2) `prompts/radicals_details.txt`, only for what the curated pools
  lack once the groups are known (`Draft.Needs`): meanings of words and characters, and the Hán-Việt name, reading
  and meaning of components. Both answers are JSON; a word left without a pinyin that splits into syllables is
  left out of the exercise. Everything the model wrote is listed in the exercise's `review`, which the client shows
  as "Cần xem lại".
- **The engine** (`radicals.Plan` → `Draft.Needs` → `Draft.Build`, then `RenderHTML`) decomposes characters with
  Make Me a Hanzi (`data/mmah.jsonl.gz`, trimmed to GB2312 and the components they use, with its licences in
  `data/MMAH-LICENSE.md`), solves the groups (the KIT's rules: which components may be answers, look-alike pairs
  kept apart, conflicts that would make another real character), and draws every glyph from MMAH's stroke outlines,
  so a component is exactly its strokes and needs no visual check. A lesson that cannot make a group of six is
  skipped and named in the review; when none can, the job fails with 422 `No lesson has enough words for a group.`
- **What is stored and served.** The job's `csv` field holds the exercise as JSON (`radicals.Exercise`: the page's
  data without the glyph outlines, so the jobs list stays small). `GET csv/jobs/{id}/page` draws the page from it
  (409 `Job is not a finished radicals exercise.` for any other job). The page is the KIT's template: student-facing
  text in Vietnamese, the fonts (LXGW WenKai, Be Vietnam Pro) loaded from CDNs with system fallbacks offline. The
  client shows it in a sandboxed frame on `/ai-history/radicals/<id>` ("Chơi ngay") and saves it as
  `<title>-GhepBoThu.html` ("Tải file"). Beside it the job keeps its `source` (`csvgen.radicalsSource`, JSON): every
  word with where its pinyin and meaning came from (the textbook, the model or the teacher), the words
  left out, the model's notes for the characters and components the pools lack, and the settings. `GET csv/jobs`
  never sends it.
- **The teacher's corrections** ("Sửa" on the page). `GET csv/jobs/{id}/radicals` answers the table of what can be
  corrected (`csvgen.RadicalsEdit`): `words` (each once, with its `lessons`, `pinyin`, `meaning` and the flags `ai`,
  `uncertain`, `dropped`) for the words whose pinyin or meaning the model wrote, the teacher changed, or that were left
  out; `chars` (`meaning`, `inWords`, `ai`) and `components` (`name`, `pinyin`, `meaning`, `inChars`, `ai`) for every
  character and component the pools lack. `PUT` takes the same table back with values changed (the flags are
  ignored) and `csvgen.ReviseRadicals` builds the exercise again from the source, **without the model and without the
  rate limit**: a value equal to the one shown changes nothing, a changed one becomes the teacher's and leaves the
  review's lists of what the model wrote (and its pinyin warnings), a pinyin given to a left-out word brings it back,
  and an empty pinyin leaves a word out. The questions depend only on the words' characters, so a corrected pinyin or
  note keeps the same groups; only a word brought back or left out can change them. It answers 200 with the job as
  `GET csv/jobs` lists it (the new exercise in `csv`) and saves exercise and source together (`Jobs.Revise`). Refusals:
  404 `Job not found`, 409 `Job is not a finished radicals exercise.`, 409 `Job cannot be edited.` (a job from before
  the source was kept), `readJSON`'s 400s, 400 `Invalid corrections.` (a word not in the exercise, a character that is
  not one Chinese character, a value over 200 characters, a pinyin over 100), 409 `No lesson has enough words for a
  group.`, and **422 with the table** (JSON) when a pinyin does not cut into one syllable per character (`problem:
  "pinyin"`, shown as typed) or a meaning the exercise needs is empty (`problem: "missing"`, which is also how the
  notes of a word brought back that the pools lack are asked for). Nothing is saved on a refusal.

## Rate limiting

AI calls are capped per user (`CALL_COUNT_ACCEPTED_IN_A_ROUND` per `ROUND_MINUTES`), with the counter
stored on the user's MongoDB document. The client has no matching UI state — it discovers the limit
only as a `403` with a plain-text body from `POST csv/jobs`, which
`AiGeneration.showGenerationError` turns into a "Hết lượt dùng AI" notification (a `403` with an
empty body is the role check instead, shown as "Không có quyền"). A job whose generation fails (recorded as
`502`/`504`) is given back (`RefundAICall`), so resubmitting after a failure does not use up the user's quota.
A quiz the question bank builds whole (see [The question bank](#the-question-bank)) is not an AI call and is not
counted.

Login is limited separately, per username (`LOGIN_MAX_ATTEMPTS` per `LOGIN_WINDOW_MINUTES`, see
[Server/AGENTS.md](Server/AGENTS.md)): beyond it `auth/login` answers `429` with `Retry-After`, which the login
page shows as the minutes to wait.

## Upload size and LLM timeout (Vercel limits)

Vercel functions reject request bodies over 4.5 MB (413) and stop after 300 s by default (504). The
two sides guard against both:

- The client shrinks images before upload (`ImageCompressionService.compressForUpload`): JPEG,
  longest side 2048 px, stepping down in size/quality until the batch fits a 4 MB budget, else it
  refuses the upload itself. The server sniffs each file's bytes and accepts only PNG, JPEG, WebP and GIF
  (400 `Unsupported image type.`), so the JPEG the client sends always passes.
- The server bounds each LLM call with `LLM_TIMEOUT_SECONDS` (default 280, under Vercel's limit); hitting
  it fails the job with `504 AI generation timed out.` and refunds the call. The upload itself is a
  separate, short request, so only the generation can hit the time limit. A creative job forwarded to
  the Render server has no time limit (its system prompt has no TIME LIMIT section either); the forwarding
  waits up to 2 minutes for that server's `202`, enough to wake a sleeping free instance.
- `AiGeneration.showGenerationError` maps 413 (or the client's own refusal) to a message asking the user to
  send fewer images; a failed job is announced by `AiJobService` with `failedJobMessage`, which words it by the
  job's `errorCode` (e.g. `timeout`, `truncated`, `overloaded`, `provider_config`; see Server/AGENTS.md).
- A running job shows only "Đang chạy" in the history table: the server records no progress while the model writes
  (a quiz the question bank builds would count the model's questions, not the quiz's rows). The row count
  ("Xong · 12 dòng") appears once the job is done, read from its CSV.
- Each LLM attempt is logged in one line (model, attempt, duration, status, request id, tokens); the response
  body only when the attempt failed, cut to 2 KB. A job's totals are stored on it as `usage`.

## Retrying AI requests

All retrying is on the server, inside the one request (`csvgen/retry.go`), following DeepSeek's error
codes (https://api-docs.deepseek.com/quick_start/error_codes): 429 (rate or concurrency limit), 500,
503 (overloaded), 502/504 from the proxy in front of it, and transport errors are retried up to 5
attempts with exponential backoff (2 s doubling to 20 s, plus up to half again of jitter), honouring
`Retry-After`. The calls stream (`stream: true`, `csvgen/stream.go`), so the 200 comes before the
generation, and a failure during it arrives inside the 200 and is retried too: a chat completion whose
`finish_reason` is `insufficient_system_resource` or `aborted`, a response whose `status` is `failed`, an
`error` event, a stream that ends before its final event, or a stream that stalls: once the model has
started, 90 s without an event gives the attempt up (before that, DeepSeek's keep-alives hold it, since the
request is still queued). A provider that ignores `stream` answers plain JSON, read as before (an empty
body, DeepSeek's keep-alive blank lines only, counts as interrupted). An answer the model itself cut short
(`finish_reason` `length`/`content_filter`, a response `incomplete`) fails the job without a retry,
like the other statuses (400/401/402/403/404/413/422). All attempts share the `LLM_TIMEOUT_SECONDS`
deadline, and a retry is skipped when less than 30 s would be left, so this never pushes past Vercel's
limit (one invocation cannot outlive 300 s). On the AI server there is no deadline over the
attempts.

The client submits each generation once (`AiCsvService` has no retry): a job that used the whole deadline
fails as `504`, and the user sends it again with **"Tạo lại"** on the failed job in the history table, or from
the page. "Tạo lại" (`AiJobService.retry`) is `POST csv/jobs/{id}/retry` (`retryJob`): the server starts a new job
with the request the failed one was made from (`retryOptions`: title, mode, platform, the lesson and,
for a Game, its games and question count) and its images, and deletes the failed one, which the new one replaces.
It uses a call of the rate limit like any submission. The refusals, in order: 404 `Job not found`, 409 `Job has not
failed.`, 409 `Job cannot be retried.` (a job from before the server kept its lesson or its games), 410 `Images
expired.`, then the rate limit's 403. The database never holds images: they are kept in Cloudinary
(`Server/internal/imagestore`, `CLOUDINARY_URL`, public assets under random IDs prefixed `quiztool-jobs/`) and their
URLs recorded on the job (`Job.Images`, `ImagesStoredAt`). The browser uploads them there itself (signed uploads):
`POST csv/uploads?count=N` (1 to 50) answers `{url, uploads: [{publicId, fields}]}`, each image is posted to `url`
with its `fields` (API key, timestamp, `public_id`, `allowed_formats`, SHA-1 signature; never the secret, and
without the access token, `AiCsvService` posting through `HttpBackend`), and the job request names them in
`imageId` fields instead of sending files. The server reads them back from `res.cloudinary.com` for the model (400
for a public ID it would not sign, one not uploaded, or one not an image) and records them on the job at once. A
server without `CLOUDINARY_URL` answers 404 to the signing, and the browser then sends the files with the job;
the server keeps no copy of files sent that way, so such a job cannot be retried. Uploaded images can be sent again for **30 days** (`imagesKeptFor`), by
any server and any instance of it; a retry's job takes the same images over and keeps the same deadline. Cloudinary
has no expiry of its own, so receiving uploaded images also deletes, at most once a day per process, the ones stored more
than 31 days ago (`DeleteStoredBefore`). Deleting a job does not delete its images: they go with the rest. `GET
csv/jobs` tells the client, per job, whether a retry would be taken (`retryable`) and, for a job with images, until
when (`retryUntil`): the menu item shows that day, survives a reload, and is disabled once it is past. A job without
images has no deadline. Without `CLOUDINARY_URL`, a job with images reads as not retryable, and the user submits again from the AI page. A failed creative job is retried on the Render
server (the Vercel server forwards the retry), which fetches the images from Cloudinary like Vercel would. Only a
failed *upload* (status 0, before the job exists) needs the user's retry for a connection reason; once the server
answers `202`, a dropped connection no longer matters.
