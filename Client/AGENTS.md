# AGENTS.md

This file provides guidance to AI when working with code in this repository.

## What this is

The Angular (v22, standalone components) frontend for QuizTool. It lets a user build a table of
question/answer vocabulary pairs (manually, via CSV import, or via AI generation), then export
them as a CSV formatted for GimKit or Blooket import, or as an `.xlsx` for Wayground or Kahoot. The AI can also
write a "Game" quiz, which is not exported anywhere: the app plays it itself, on a full-screen
page that reads the player's gestures from the webcam (see [Gesture quiz](#gesture-quiz-play)), and a teacher
can give that quiz to students as a link and watch their leaderboard (see [Giao bài](#giao-bài-assignments)). Auth (JWT access token + HttpOnly
refresh cookie) and the AI generation jobs are served by the sibling `../Server` Go API
(see `../Server/AGENTS.md`).

## Commands

Run from this directory (`Client/`):

```bash
npm start              # ng serve, dev config, http://localhost:4200
npm run dev-start       # same as above, explicit --configuration development
npm run build           # ng build (production config by default)
npm run watch           # ng build --watch --configuration development
npm test                # ng test (Karma + Jasmine)
```

To run a single spec file, pass it to the Karma builder, e.g.:
```bash
ng test --include='**/csv-import.service.spec.ts'
ng test --watch=false --browsers=ChromeHeadless   # one-shot run, e.g. for CI
```

There is no e2e test setup and no lint script configured in `package.json`.

## Architecture

### Backend URL

There are no environment files: every HTTP service calls the API by relative URL (`/api/...`),
because the API is always on the SPA's own origin. In production the root `vercel.json` routes
`/api/*` to the Go service of the same deployment (the client's build command, output dir and SPA
fallback live in its `client` service); locally `ng serve` proxies `/api` to
`http://localhost:7071` via `proxy.conf.json` (the `proxyConfig` option in `angular.json`).

### Auth flow (access token in memory, refresh token in cookie)

- `AuthService` holds the access token only in memory (a plain field, not persisted) — a page
  reload always starts logged-out until the refresh flow below runs.
- `AuthService` calls `POST /api/auth/login` and `POST /api/auth/refresh`; being same-origin, the
  browser sends and stores the server's HttpOnly `SameSite=Strict` refresh cookie on its own. On
  success it pushes the returned `accessToken` into `AuthService`.
- `app.config.ts` calls `AuthService.refreshToken()` via `provideAppInitializer`, swallowing
  errors — so on every app boot, an existing refresh cookie silently re-establishes a session
  before any component renders.
- `AuthInterceptor` (registered via the legacy `HTTP_INTERCEPTORS` DI token, not
  `HttpInterceptorFn`) attaches `Authorization: Bearer <token>` to every request, and on a 401
  (except from `/api/auth/refresh` itself, to avoid a loop) transparently calls `refreshToken()`,
  queues any other in-flight requests behind a `BehaviorSubject` until the refresh resolves, then
  retries with the new token. A failed refresh clears the token but does not redirect.
- `/quiz` (the vocabulary table), `/play` (the gesture quiz, from a file or the sample) and `/play/s/:code`
  (a student's link to an assignment, which has no account) are open to anonymous users; only `/ai` (AI
  generation), `/ai-history` (its history), `/ai-history/radicals/:jobId` (a "Ghép bộ thủ" exercise), `/play/:jobId` (a gesture quiz taken from one of the user's AI jobs), `/play/preview/:assignmentId`
  and the `/assignments` pages need a login, enforced by `authGuard` (`services/auth.guard.ts`), which redirects to
  `/login?returnUrl=/ai`. `LoginComponent` navigates to `returnUrl` after login (only in-app paths
  are accepted, otherwise `/quiz`). A 401 from the AI endpoint sends the user the same way. The login page never
  stays in the history: the menu's login item and the AI page's 401 open it with `goToLogin`
  (`services/login-redirect.ts`), which marks the entry so that logging in goes back to the page's own entry; any
  other arrival is replaced by `returnUrl`. Logging out replaces the page with `/quiz`. The
  table survives these trips (and reloads) because `VocabularyTable` keeps its rows and template as
  a draft in `localStorage` (`vocabulary-table-draft`).

### Vocabulary table & CSV pipeline

`Workspace` (`src/components/workspace/`) is the shell of the main screens: a collapsible side menu (an
inline `nz-menu` built from `NAV`: "Quiz thủ công", then the groups "AI" with "Tạo quiz" and "Lịch sử", and
"Game" with "Chơi game" and "Bài đã giao", plus the login/logout item at its foot and, at its
top, the collapse switch: a double-left/double-right icon button), a breadcrumb (`breadcrumbFor`, with its spec: group › page, and "Bảng xếp hạng" under "Bài đã giao" on an
assignment's leaderboard, which is why that page has no back link) and the title. The pages are highlighted via
`nzMatchRouter`, "Chơi game" never is because it leaves the frame for the full-screen `/play` page (see
[Gesture quiz](#gesture-quiz-play)). The groups are open whenever the menu is; collapsed, the menu shows only
icons and the groups become fly-outs. The menu is one `ng-template` placed by the screen's width, which the CDK's
`BreakpointObserver` follows live (`narrow`, under 768px): on a wide screen in an `nz-sider` (220px, 80px collapsed,
`nzTrigger` null since the head's switch toggles it), whose collapse is remembered in `localStorage`
(`workspace-nav-collapsed`); on a phone in an `nz-drawer` from the left, opened by a button beside the title
(`menuOpen`) and closed by its mask, Esc, picking a page, or any other navigation (the drawer's own
`nzCloseOnNavigation`), always showing the whole menu (`menuCollapsed` is false there). The sider's background and
the drawer's mask and panel are global styles (`.workspace-sider`, `.workspace-drawer` in `styles.css`). The menu navigates between its child routes
`/quiz` (`VocabularyTable`), `/ai` (`AiGeneration`, `src/components/ai-generation/`), `/ai-history` (`AiJobs`, below) and the teacher's
`/assignments` pages (see [Giao bài](#giao-bài-assignments)); `WorkspaceMode` knows all four, and logging out
on any page but `/quiz`, which all need a login, falls back to `/quiz`. The AI
request runs on the server (see below), so `/ai` can be left freely once it has been sent. Each screen has a `UsageGuide` (`src/components/usage-guide/`), a "Hướng dẫn sử dụng" button above the table or AI form
that opens the how-to in a popup (`nz-modal`), so the page keeps its full width; keep its text in step with the screen when the flow changes.

`VocabularyTable` (`src/components/vocabulary-table/`) is the manual screen: a reactive `FormArray`
of `question`/`answer` `FormGroup`s (`QuestionDefinitionForm`), with a form-level
`duplicateValidator` that cross-checks all rows for duplicate questions or answers and tags the
offending controls with a custom `duplicate` error (see `Utils.addError`/`removeError`, which
merge/split error keys without clobbering other validators' errors on the same control).

Three ways to populate rows, all converging on `QuestionDefinition[]`:
1. Manual row add/edit/delete in the table.
2. `importFromCsv` → `CsvImportService.parseCsv`, a hand-rolled RFC4180-ish CSV parser (handles
   quoted fields, escaped quotes, `\r\n`/`\n`) that locates the question/answer columns by matching
   diacritic-stripped headers `"cauhoi"`/`"dapan"` (i.e. Vietnamese "Câu hỏi"/"Đáp án" with accents
   removed), falling back to columns 0/1 if headers don't match.
3. The `/ai` page, `AiGeneration` (drag-drop / paste / file-picker for one or more images,
   `AIGenerationMode.Formatted` or `.Auto` chosen in the page's form) →
   `AiCsvService.submitFormatted`/`submitCreative` posts it to the Server's `/api/csv/jobs`, which answers
   `202 {id}` at once and goes on working. The page then shows a "Đã gửi yêu cầu" notice, whose "AI › Lịch sử" is a router link
   (an `ng-template` handed to the notification, closing it on click); the result is not awaited. `AiJobService` (root service) keeps the user's jobs in a signal (`GET /api/csv/jobs`),
   polling every 3 s while any job runs (`watch(idlePolls)`; stops after N answers without a running job
   or 10 failed ones, and is reset by `AuthService.cleared$` on logout) and announcing each job that
   finishes. `AiJobs` (`src/components/ai-jobs/`, the page of "AI › Lịch sử" in the menu, `/ai-history`) is the history table: client-side search
   (`filterJobs` in `models/ai-job.ts`: accent- and case-insensitive over title, error and the generated
   CSV) and status/mode/language/platform/course type/HSK standard/level/lesson filters (the last four match the
   lesson fields the server keeps on creative jobs), a "Thao tác" dropdown (`⋯`) on each finished row, which holds every action of the job: "Xem kết quả" (the result as a table in a popup; Auto jobs' headerless CSV gets the platform's column names, `CREATIVE_COLUMNS` in `ai-jobs.ts`), the delivery actions below, and "Xóa" (confirmed in a modal, because a popconfirm cannot live inside a menu item). A failed job's menu also has "Tạo lại" (`AiJobs.retry` → `AiJobService.retry`, `POST /api/csv/jobs/{id}/retry`: the server sends the same request and images again as a new job, which replaces the failed one). It shows until when the server keeps the job's images (`retryUntil`), and is disabled, with a title saying why, when `AiJobService.canRetry` is false: the images expired or the job is too old to rebuild, see [../AGENTS.md](../AGENTS.md#retrying-ai-requests). A running job has no menu.
   The delivery actions per job: The two modes diverge there (see
   [../AGENTS.md](../AGENTS.md#the-two-ai-generation-modes) for the full picture):
   - **`Formatted`** → on "Mở trong bảng", the job's text is cleaned by `AiCsvService.extractCsvContent` (strips markdown
     code fences, or extracts from the first Vietnamese CSV header it finds) → re-parsed by the same
     `CsvImportService.parseCsv` → rows left in `PendingImportService` (in memory) and the app
     navigates to `/quiz`, where `VocabularyTable.ngOnInit` takes them and adds them like any other
     import.
   - **`Auto`** (requires `courseType`/`lessonNumbers`/`exportType` in the page's form, plus `level`
     for HSK/YCT — with `hskStandard` 2.0/3.0 for HSK — and for Game
     `gestureStages`, a toggle card per game (`GestureStageCard`, compact, numbered "Màn N" among the chosen ones) with at least one chosen, and `questionsPerStage`, 4–10; images are
     optional here. The two quiz controls are validated only for that platform, their limits and the sanitizers
     that read them back from the saved settings are `models/gesture-quiz-options.ts`, and `AiCsvService` sends
     them only for GestureQuiz; for Gimkit, Blooket, Wayground and Kahoot the optional `questionCount`, 10–50, empty
     ("Tự động") for the server's size, see [Quiz size](../AGENTS.md#quiz-size), its limits and sanitizer in
     `models/quiz-size.ts`; the form defaults to HSK 3.0) → the job's CSV
     has no header rows → on "Tải file" (or, for Wayground, "Tiện ích tự publish") `AiJobs.exportJob(job, publish)` passes it to
     `FileExportService.exportFileFromCsvContent`, which
     calls the matching `CsvBuilder.buildFromCsvContent` to prepend the platform's `CsvHeader` and
     downloads (or the extension takes it, when the user clicked the publish button). A Game
     job also has "Chơi ngay" (`AiJobs.play(job)`, navigates to `/play/<job id>`), the primary action
     there, with "Tải file" only keeping the quiz, and "Giao bài" (`AiJobs.assign(job)`, which opens
     `AssignDialog`, see [Giao bài](#giao-bài-assignments)). The vocabulary table is never touched in this path.

**Layout.** The toolbar holds the language and the mode switches. The form is two `.qt-panel` sections, "Bài học"
(course fields; the creative mode has no photos, every course it offers has a book) and "Tạo cho" (one tile per platform, `PLATFORMS` in
`ai-generation.ts`: native radios bound to `exportType`, then the Game options: the question count on the games'
label line and the six cards in one row), and a sticky action bar with the send button. The
formatted mode shows only the photos, their zone sized to the free height at 1280×650, and the button. With the
Game options open, or 6 photos in the formatted mode, the page fits a 14" laptop's browser (1280×650) without
scrolling, the menu open; keep it so when adding to the form.

**Language.** The page's first choice, a large `nz-segmented` on the left of the guide button (`.page-toolbar`),
each option with its tag ("中", "EN"), is the `language` control: `models/quiz-language.ts` (`QuizLanguage`,
`LANGUAGES` with each language's tag, courses and the formatted mode's name, `teachesCourse`, `offersExportType`)
decides the course options (each language's, `offersCourse`; never "Khác", which only the history's filter keeps for
old jobs) and hides "Ghép bộ thủ" for English. Each language keeps its
own `LANGUAGE_CHOICES` (course, name, standard, level, lessons, platform and the Game options; the mode is
shared): switching saves the shown language's choices in `choicesByLanguage` and puts the other's
back, as pristine fields. The saved settings are `{language, AIMode, byLanguage}` (an older save's `intelligence`
is not read); a save from before reads as its language's choices. `fitChoicesToLanguage` then clears a course or
platform of the other language, or a saved "Khác", and picks the language's `defaultCourse` (English: its one book).
Both `AiCsvService` submits send it; the history table names the formatted mode by the job's language and filters by
it. See [../AGENTS.md](../AGENTS.md#chinese-and-english).

**Textbooks.** `models/textbook.ts` (`TEXTBOOKS`, `textbookFor(courseType, hskStandard, level)`, with its spec) is a
hand-kept mirror of the server's registry of curated books (`Server/internal/csvgen/textbooks.go`): HSK 2.0 and 3.0 levels 1–3,
YCT 1 and 6, and the English "Ôn tập từ vựng lớp 10" (`CourseType.VocabReview10`, 8 topics). That book has no
level (`level` is optional, `courseHasLevels` hides the Cấp field and drops `level` from the request), calls its
lessons "Topic" (`lessonUnit`, the select's label and placeholder) and lists them as "3. Culture" (`lessonNames`,
`lessonOptionLabel`). Each language has a `defaultCourse` the form picks when it replaces the other language's course
(English: `VocabReview10`). For these the server sends the lesson's real material to the AI, so no photo is needed.
**Auto mode only asks for a lesson of a book**: the Cấp field is a select of `levelOptions` (`bookLevels(courseType,
hskStandard)`: HSK 2.0 and 3.0 levels 1–3, YCT 1 and 6), `fitLevelToCourse` clears a level without a book when the course or
standard changes and picks the only one when a course has a single such level; the server refuses anything else (400 `No textbook for this course and
level.`). `AiGeneration` looks the book up from course type, standard and level (the `textbook` getter) and shuts the
photos in Auto mode (`photosDisabled`), even before a level is picked: the drop zone (the right column of the "Bài học" section,
as high as the title and fields beside it, with no label or hint) is greyed out, says why in a tooltip ("Có sẵn …,
không cần ảnh.", or "Câu hỏi lấy từ sách, không cần ảnh." before a book is picked; also its accessible name,
`photosDisabledReason`) and takes no drop, paste or pick, and `shownImages`, what is shown and sent, is empty, though
photos added stay for the formatted mode; the Bài select offers lessons 1 to the book's `lessons` (none before a level
is picked), and a lesson left over the cap (HSK 3.0 level 3 lesson 18, then level 1) gets a `max` error from the form
validator, so the form cannot be submitted; `lessonOptions`
keeps an option for such a lesson, since ng-zorro's select hides a value without one and it could not be removed. Adding a book
means editing both lists together; the server also checks the lesson numbers (400 `Lesson must be 1 to <M> …`).

**Several lessons.** The Bài select is `nzMode="multiple"`, up to `MAX_LESSONS` (5, `models/lesson-numbers.ts`, the
server's `MaxLessons`): the AI makes one quiz of all of them (see
[../AGENTS.md](../AGENTS.md#the-two-ai-generation-modes)). `AiCsvService` sends them as `lessonNumbers=3,4,5`, sorted.
`lessonNumbersOf` reads them back from the saved settings; `formatLessonNumbers` writes them for people, "3–5, 7" in the jobs table's `lessonLabel` and
"3-5+7" in the job's title (`HSK3.0-3-Bai3-5+7`). A job's `lessonNumbers` is a list (`null` without a lesson), and
the table's single "Bài" filter matches a job that has that lesson among its own.

Export: `exportFile()` validates the form, then `FileExportService` dispatches to `GimkitCsvBuilder`,
`BlooketCsvBuilder`, `WaygroundCsvBuilder`, or `KahootCsvBuilder` (Blooket's rows under Kahoot's header; all extend `CsvBuilderBase`, selected by the
`exportType` form control, `ExportType` enum) based on the target platform's required CSV shape. A fourth,
`GestureQuizCsvBuilder` (`services/gesture-quiz-csv-builder.ts`), serves only the AI's Game output: it
carries the header (`GESTURE_QUIZ_COLUMNS`) for `buildFromCsvContent`, while its `buildFromRows` throws, because
the table's rows have no stages, so the vocabulary table's platform select does not list the platform.
GimKit/Blooket builders synthesize incorrect-answer distractors by randomly sampling other rows'
answers via `Utils.getRandomItem`/`shuffle`, so a builder run needs at least a few rows or the "pick
a distinct wrong answer" loop can spin/repeat. `Utils.escapeCsvField` handles quoting for the
generated CSV (not the same code path as the import parser). `FileExportService.buildFile` then
picks the output format per platform (Kahoot is an `.xlsx` from `buildKahootXlsx`, which keeps every text a text, and
its `ExportedFile.tooLong` counts the questions Kahoot will refuse, for a warning): GimKit/Blooket/Game download as `.csv` directly; Wayground is
converted to `.xlsx` via the `xlsx` package first (`FileExportService.buildXlsx`). Both export methods
return an `ExportedFile` (`fileName`, plus the `xlsx` bytes for Wayground and Kahoot and the `csv` bytes for Gimkit) and take a
`download` flag.
`buildFileName` makes `<label>-<platform>.csv` with spaces turned into dashes in the platform's name too
(`platformName` of Game is "Game", so `HSK3-Bai5-Game.csv`).
For Wayground, Gimkit and Kahoot the table page and the AI jobs table (on each finished job) both show a download button
and a publish button, the publish one disabled without `../Extension` (or, for Kahoot, with one older than 0.3: `blockedReason`). When the
extension is used, the file is not downloaded and `PublishExtensionService.sendImport` hands the bytes to it. The
extension imports and publishes the quiz in the user's tab of the platform, and the service later shows the
share link it sends back (see [../AGENTS.md](../AGENTS.md#the-browser-extension-wayground-gimkit-and-kahoot)).

### Ghép bộ thủ (`ExportType.Radicals`)

The exercise page the AI page can build instead of a quiz; the contract and the server's half are in
[../AGENTS.md](../AGENTS.md#ghép-bộ-thủ-the-radicals-exercise).
- **Form.** "Ghép bộ thủ" has no field of its own: the course, level, lessons and photos, like every
  `Auto` platform, and `AiCsvService.submitCreative` sends nothing more for it.
- **History.** A finished job has "Chơi ngay" (`/ai-history/radicals/<id>`) and "Tải file" (`RadicalsPageService`
  fetches `GET csv/jobs/{id}/page` and saves `<title>-GhepBoThu.html`), and no "Xem kết quả": its `csv` is the
  exercise's JSON. A failed job is worded by `failedJobMessage` (422 no lesson had enough words, 502, 504, else "Không rõ lỗi."), never with the server's text.
- **Page.** `RadicalsPlay` (`components/radicals-play/`, lazy, inside `Workspace`; the breadcrumb is AI › Lịch sử ›
  Ghép bộ thủ through `NavPage.childLabel`) takes the job from `AiJobService` (fetching the list once on a direct
  link), shows the server's page in an `iframe` whose `srcdoc` is that HTML and whose `sandbox` is `allow-scripts
  allow-popups` without `allow-same-origin`, so the page's scripts run as another origin and cannot reach the session.
  Above it, "Cần xem lại" lists what the AI wrote or doubted (`reviewLines` over the job's `review`), and the topbar
  has "Sửa", "Tải file" and "Toàn màn hình" (full-screens the frame).
- **Phones.** The exercise lays itself out for a phone held upright (its tray stays on top and several questions
  show under it), while on a phone on its side the tray leaves room for one or two. So above the frame
  `RotatePrompt` asks a phone on its side to stand upright (`to="portrait"`, the frame's box as the full-screen
  target, see [Rotate prompt](#gesture-quiz-play)). The frame is never taller than the screen (`.frame-box`
  `max-height: calc(100dvh - 24px)`, and at least `min(600px, 100dvh - 24px)`), so once the page is scrolled to it
  the whole exercise is in view and only the exercise scrolls.
- **Sửa.** "Sửa" loads the table of what can be corrected (`RadicalsPageService.edit`, `GET csv/jobs/{id}/radicals`;
  `models/radicals-edit.ts` mirrors `csvgen.RadicalsEdit`) and shows it in place of "Cần xem lại", above the frame:
  three `nz-table`s, Từ (pinyin and meaning inputs, tags AI / AI không chắc / Đã bỏ, and under a pinyin the
  dictionary's readings when the review warns about it), Chữ (meaning) and Bộ (name, pinyin, meaning). Every change
  goes through `withWord` / `withChar` / `withComponent`, which also clear the row's `problem`. While editing, the
  topbar has "Lưu" and "Hủy"; "Hủy", leaving the page (`unsavedChangesGuard`) or closing the tab after typing asks first.
  The router's `canceledNavigationResolution: 'computed'` (`app.config.ts`) makes a refused Back move the browser
  forward again rather than overwrite the entry it landed on, and the `beforeunload` listener is only attached while
  there are changes, so the page stays eligible for the back/forward cache. "Lưu" sends the whole table (`revise`, `PUT`), and on 200 puts the returned job in
  `AiJobService` (`replace`), so the review follows, and loads the page again into the frame. A 422 brings the table
  back with rows flagged (`flaggedEdit`), shown as red inputs with "Pinyin không khớp số chữ" or "Chưa nhập"; other
  refusals are worded by `radicalsEditError`. The inputs' `maxlength` are the server's limits
  (`MAX_EDIT_PINYIN_LENGTH`, `MAX_EDIT_NOTE_LENGTH`).
- **Specs:** `models/radicals-review.spec.ts`, `models/radicals-edit.spec.ts`, `components/radicals-play/radicals-play.spec.ts`
  (`reviewLines`, and the page's edit flow over `HttpTestingController`), `services/radicals-page.service.spec.ts`, and
  the platform's cases in `services/ai-csv.service.spec.ts`, `models/ai-job.spec.ts` and `workspace.spec.ts`.

### Gesture quiz (`/play`)

The AI's Game output (`ExportType.GestureQuiz`, ordinal 3) is played in the app, not imported
anywhere; the CSV contract, the stage ladder (1 to 6 of the six games, chosen on the AI form) and the pass rule are in
[../AGENTS.md](../AGENTS.md#the-gesture-quiz-game). This section is the client's half.

**Routes.** `app.routes.ts` declares four `loadComponent` routes for `GesturePlay`, placed *outside* the
`Workspace` route so the game fills the screen with no menu: `play` (a file or the sample), `play/s/:code` (a
student's assignment, no guard), `play/preview/:assignmentId` and `play/:jobId` (both with `authGuard`).
The page picks its *mode* from which parameter the route has (see [Giao bài](#giao-bài-assignments)).
These were the app's first lazy routes: the page, the six games and MediaPipe stay out of the initial
bundle, and a player who never opens `/play` never downloads them. `OnlineStatusService` leaves every
`/play` URL alone when the connection drops (`GESTURE_PLAY_URL` matches `/play` and anything below it, so
`/play/:jobId`, `/play/s/:code` and `/play/preview/...` too) instead of sending the player to `/offline` (shown with
`skipLocationChange`, so it is no history entry and the address keeps the page that comes back once online),
since a loaded game runs entirely in the browser (a student's run, which the server deals question by
question, shows "Mất kết nối" with a "Thử lại" instead, see below).

**The page** (`components/gesture-play/`, `GesturePlay`) is a state machine over a `screen` signal:
`loading`/`error` (every mode but `/play`; for `/play/:jobId` the job is taken from `AiJobService.jobs()` or,
when the list is empty, fetched once with `refresh()`, and a job that is missing, still running, failed or
not a GestureQuiz shows its own message; the other two fetch their quiz from the server), `join` (a student's
first screen on `/play/s/:code`, `ShareJoin`), `load` (`/play`: "Mở file quiz" reads a `.csv` with `FileReader`, "Chơi thử quiz
mẫu" uses `game/demo-quiz.ts`; both go through `quizFromCsvText` (`models/gesture-quiz.ts`: the BOM stripped, `extractCsvContent`, `parseCsvRows` and `parseGestureQuiz`, the one pipeline every caller uses), with
a warning when rows were `skipped`), `map` (`GestureStageMap`, `stage-map/`: a card for each stage the quiz has, numbered by its
position (`stagePosition`), with its questions, best result and passed/locked status, the time-mode, sound and pinyin settings and a progress reset), `intro`
(the stage's hint, camera switch and preview, status chips, and on an upright phone the rotate prompt, see *Rotate prompt*), `playing` and `result` (`GestureStageResult`,
`stage-result/`: the verdict against the pass mark, the missed questions with their explanations, next
stage / retry / map). `gesture-engine.ts` holds the pure part, with its spec: `prepareQuestion` turns a
`GestureQuestion` into what is played (stage 1 is always `['Đúng', 'Sai']`, stages 2–5 shuffle the correct
answer in with the wrong ones, stage 6 shuffles the chunks to an order that is not the answer),
`judge`/`timeoutReveal`, `correctAnswerText`, `timeLimitFor` (the stage's seconds, ×1.5 or none, per
`TimeMode`) and `titleFromFileName`. The page keeps the run (questions, score, streak, missed list) and
records it with `GestureProgressService.record` when the run finishes (after the last question's feedback);
a teacher's preview does not record. A student's run is the exception: the server deals its questions, judges
the answers and records it, and the page only shows what it is dealt (see [Giao bài](#giao-bài-assignments)).

**History.** The `intro`, `playing` and `result` screens of a stage are one history entry, `?stage=N`, so the
browser's Back (a phone's back gesture) returns to the map, stopping a run like "Về bản đồ", instead of leaving the
page, and Forward reopens the stage's intro. An effect pushes the entry when a stage opens from the map (marked
`gestureStageEntry` in the history state), replaces it for the next stage, and leaves it with `Location.back()`
when the page goes back to the map itself; an address it did not make (a reload in a new tab) is replaced.
`loading` keeps the address as it is. Only the router's `popstate` navigations move the screen (`followHistory`).
The spec's router needs `initialNavigation()` to follow `Location.back()`.

**Mobile fit.** Students play on phones, so every screen of the page (`load`, `join`, `map`, `intro`, `playing`,
`result`) and every game must fit a phone without horizontal scrolling and, while `playing`, without vertical
scrolling: the header, HUD, stage and feedback all stay on one screen. Check 375×812 portrait and 812×375
landscape. The page is `100dvh` high; `gesture-play.css` shrinks the bars under 600px wide and under 500px tall in
landscape, and the games size to their stage (`min-width: 0`, container queries) rather than to the window. The
word-order game's unit follows the stage's width on an upright stage (`@container (max-aspect-ratio: 3 / 4)`), so
its tiles stay finger-sized and eight chunks still fit. Keep it so when adding a screen or a game, and mind touch:
no hover-only hints (`@media (hover: none)`), a hint names the finger rather than the mouse on a touch screen
(`(pointer: coarse)`, as the fruit game's "Vuốt ngón tay qua quả để chém"), and every game stays playable by touch.

**Rotate prompt.** `RotatePrompt` (`components/rotate-prompt/`, shared with [Ghép bộ thủ](#ghép-bộ-thủ-exporttyperadicals))
asks a phone held the wrong way to turn and renders nothing otherwise (its host is then `display: none`, so it adds
no gap). `to="landscape"` shows on an upright phone (portrait, coarse pointer, at most 600px wide), `to="portrait"`
on a phone on its side (landscape, coarse pointer, at most 600px tall); the query is watched live. It reads "Xoay
ngang điện thoại" or "Xoay dọc điện thoại" beside a phone outline that makes the turn. Where the browser can lock
the orientation (`canLock`: Chromium on Android, not Safari) it is a button that full-screens `fullscreenTarget`
and locks the orientation, which the browser releases when full screen ends; elsewhere it is plain text. The game
places it on the `intro` with `to="landscape"` and the page's host as target. Portrait stays playable; the prompt
only suggests. Its spec is `rotate-prompt.spec.ts`.

**The engine** (`src/game/`, shared by the page and the games):
- `stage-game.ts` is the contract between the page and a game. `StageGameBase` is an abstract directive:
  inputs `question` (`QuestionView`, which carries `questionPinyin` and `optionPinyins`/`chunkPinyins` only when
  the pinyin is shown; a game then draws a `.play-pinyin` line, a global style of `styles.css`, above each text
  that has one), `reveal` (`Reveal | null`), `paused`, `cameraActive`; output `choose`
  (a `Choice`: the index into `options`, or for stage 6 the chunks in the order pointed at); a `ready` signal
  (a face game holds it false until the player's neutral pose is calibrated, and the page's timer waits);
  and the hooks `onFrame(frame, now)` and `tick(dt, now)`. Each game component provides itself as
  `StageGameBase` (`useExisting`), so the page reaches whichever one is on screen with a single
  `viewChild(StageGameBase)`. The page owns shuffling, judging, the timer, the score and the feedback; a game
  only turns input into a `Choice` and shows the `reveal` it is sent, and while a `reveal` is set or the page
  is `paused` it must ignore all input and not emit.
- `vision.service.ts` (`VisionService`, root) owns the camera and both MediaPipe models. `startCamera` never
  throws (every failure becomes a `cameraState` and a Vietnamese `cameraMessage`: the quiz stays playable
  with the mouse), the one `<video>` element is reused for the whole session (the page moves it into the
  stage or the intro preview and mirrors it with CSS; MediaPipe is fed the unmirrored frame, so a game that
  draws on the preview flips x itself with `mirrorX`/`mapToStage`), and `detect(kind, now)` returns the latest
  `HandFrame` (landmarks + canned gesture, from MediaPipe's GestureRecognizer) or `FaceFrame` (landmarks +
  blendshapes, from the FaceLandmarker), or `null` when there is nothing new.
- `gestures.ts` has the pure detectors, tested with synthetic landmarks: `HoldGate` ("return to neutral,
  then hold one choice"), `TiltGate`/`eyeRoll`/`headSignal`, `countExtendedFingers` (index to pinky; the thumb
  is ignored), `PinchDetector`, `BiteDetector` (jawOpen blendshape), `thumbChoice`, `segHit` (a slash tested
  as a segment, so a fast swipe cannot jump over a fruit between two frames), the 1-euro smoothers and the
  mapping helpers. `hold-select.ts` adds what the two hold-a-pose games (true/false and finger count) share:
  `HoldSelector` (a `HoldGate` plus its sounds), `StableReading` (a pose must be reported several frames in a
  row before it counts) and the key/ring helpers. `game-audio.ts` (`GameAudio`) synthesizes every sound with
  Web Audio (no files) and must be `resume()`d from a user gesture. `stages.ts` is the `STAGES` table (game,
  icon, hint, vision kind, option count, seconds per question, which only time practice from a file or a job:
  an assignment's limits are the server's `timeLimits`), `DEFAULT_PASS_PERCENT`, `passMark(total, percent)` and `stagePosition`
  (the number a stage is shown with: its position among the stages a quiz has, while the stage number stays
  the game's identity in data). The intro, the HUD and the result (`StageRunResult.position`) show it too.

**The loop.** `GesturePlay` runs one `requestAnimationFrame` loop outside the Angular zone (one frame every
16 ms must not trigger change detection): while a stage is playing and not paused it calls
`vision.detect(def.vision, now)` → `game.onFrame` → `game.tick`, then either advances after a judged answer
(2.5 s after a right one, 4 s after a wrong one, so the explanation can be read) or runs the question's
timer, which only counts while `game.ready()`. Whatever a frame changes on screen goes through a signal, or
through `inZone` when the whole page must be checked (a game's `choose` can arrive from the loop). A hidden tab
pauses the game; `P` pauses and `Enter` moves on after a judged answer.

**Games** live in `components/gesture-play/games/<kind>-game/` (`true-false-game`, `head-tilt-game`,
`frog-bite-game`, `fruit-slice-game`, `finger-count-game`, `word-order-game`), each a component plus its
template/stylesheet and a `*-logic.ts` (`fruit-slice-physics.ts` for the fruit game) with the rules as pure
functions. The two face games share `head-tilt-game/face-common.ts` (head pose, the one-second calibration
of the neutral pose, status messages) and `face-calibration-panel.ts`; `face-fixture.ts` makes synthetic
`FaceFrame`s for specs only. Besides the camera every game takes mouse or touch, and keys (digits pick the
option; the head-tilt game also ← →; the frog moves with ← ↓ → and bites with Space; the word-order game uses
digits for tiles and Backspace to undo).

**The look of the play area.** The stage does not follow the app's pink/blue style: each game is its own world,
saturated enough to survive a classroom projector. `game-themes.css` defines each game's world as custom
properties keyed by `data-game` (`--g-scene`: 1 a violet game-show stage, 2 a sunset, 3 a pond, 4 dark wooden
planks, 5 sunny yellow polka dots, 6 a chalkboard in a wooden frame; `--g-frame`, `--g-scrim`, `--g-inset`), and
three components list it among their styles. `GesturePlay` puts `data-game` on the stage, where `play-themes.css`
paints the scene behind the game, the frame and, while the camera is on, a scrim over the picture: the scene's
colours at the top and bottom edges, clear in the middle where the player sees themselves. Each stage card
(`GestureStageCard`, `stage-card/`, a `button[appGestureStageCard]` that sets `data-game` on itself) wears the
frame's colour and a band of the scene (the icon on a white disc, a projected `cardTag` status tag; the texts
stay below it on white, and a disabled or unchosen card's band is faded), so a game looks the same on the map
as once opened. `GestureStageMap` and `AiGeneration`'s game choice place it, and each lists `game-themes.css`
itself, because the card's host is styled by its placer's encapsulated selectors. The scrim is the stage's first element on purpose:
`VisionService`'s video is prepended before it, so it lies between the picture and the game. A game's own
palette (its cards, its accents) is in its stylesheet, and every game marks the shared meanings with the
`--play-*` tokens of `styles.css`: `--play-ok` green with a ✓ stamp, `--play-bad` red with a ✗ stamp,
`--play-charge` gold for "hold to confirm" (rings, dwell, the hand cursor), dark `--play-ink` on the light
cards that carry answers. Game stylesheets do not use the app's `--qt-*` colours (the font, radius and
transition tokens are fine). The fruit game's answer boxes show their fruit's icon besides its colour, so a
red-green colour-blind player can match them by shape.

**MediaPipe loading.** `@mediapipe/tasks-vision` is pinned to `1.2.0` (exact, no range) and imported with a
dynamic `import()` inside `VisionService.loadRuntime` (the rest of the file only imports its *types*), so it
becomes a lazy chunk fetched when a player turns the camera on. The WASM runtime is not bundled: an `assets`
glob in `angular.json` copies only the two builds it needs, `vision_wasm_internal` and
`vision_wasm_nosimd_internal`, from `node_modules/@mediapipe/tasks-vision/wasm` to `/mediapipe/wasm`, and
`FilesetResolver.forVisionTasks('/mediapipe/wasm')` loads it from the app's own origin. The models
(`gesture_recognizer.task`, `face_landmarker.task`, float16) are too big to ship and are fetched from
`storage.googleapis.com/mediapipe-models/…`, first the kind the opened stage needs, then (once that one is
ready and the camera is on) the other kind the quiz needs, in the background and never while playing. Both
models try the GPU delegate and fall back to the CPU one. A load has a 30 s timeout; a model that fails 6 detections in a row is dropped and rebuilt on the next
`ensureModel`. A model that cannot be loaded does not block the game: the chips and a notice say so and the
mouse and keyboard still work. Upgrading MediaPipe means checking that the two WASM file names above still
exist.

**Storage.** `GestureProgressService` keeps `localStorage['gesture-quiz-progress']`: per quiz `key` (a content
hash from `parseGestureQuiz`, not the title), the stages passed and the best result of each. A stage is
unlocked when every earlier stage that has questions is passed (`isUnlocked`); `record` re-reads the storage
before writing so a second tab's progress is not overwritten, and a pass is never taken back. The player's
settings (`GestureSettingsService`, `localStorage['gesture-quiz-settings']`: `timeMode`, `sound`, `showPinyin`
(the map's "Hiện pinyin" switch, off by default, shown only for a quiz of the player's own: `prepareQuestion(question,
showPinyin)` then fills the view's pinyin), and `useCamera`, which makes the next stage or visit start the camera
by itself and is cleared when the player turns the camera off or it cannot be started) are separate. Both stores are sanitized on load and survive blocked storage.
A student's progress on an assignment lives in the same store under its own key (`asg:<CODE>:<playerId>`),
and the player's `timeMode` setting is ignored for an assignment, see [Giao bài](#giao-bài-assignments).

**Specs** (Karma/Jasmine, no camera needed): `models/gesture-quiz.spec.ts` (the parser), `services/gesture-progress.service.spec.ts`,
`game/gestures.spec.ts`, `game/hold-select.spec.ts`, `game/vision.service.spec.ts` (with a fake camera; the
MediaPipe-result converters are tested from plain objects), `gesture-engine.spec.ts`, `gesture-play.spec.ts`
(the page against a `FakeVision`, including its shared and preview modes), and a `*-game.spec.ts` plus `*-logic.spec.ts` for every game; the Quiz
cử chỉ export is covered in `file-export.service.spec.ts`. None of them runs MediaPipe, so real recognition
(lighting, distance, thresholds) can only be tried by hand on a machine with a webcam.

### Giao bài (assignments)

A teacher gives a finished Game job to students, who play it by link with no account; the rules
(snapshot, code, player token, avatar, result and leaderboard contract, closing) are in
[../AGENTS.md](../AGENTS.md#giao-bài-assignments). This section is the client's half. The shapes of the API
are `src/models/assignment.ts` (`Assignment`, `AssignmentDetail`, `LeaderboardEntry`, `SharedQuiz`, `StudentBoard`,
`NewAssignment`, `AssignmentChange`, `PlayerIdentity`, and a student's run: `SharedRunStart`, `SharedQuestion`,
`SharedVerdict`, `SharedStageResult`; kept in step with the Go JSON by hand), and the avatar set
is `src/models/avatar.ts` (`AVATARS`: id, emoji, Vietnamese name and disc colour, the same ids in the same order as
the server's `avatarIDs`; `avatarDef`, `randomAvatar`). `assignment.ts` also holds the pure helpers: `shareUrl`
(`<origin>/play/s/<code>`), `placeholderQuiz` (the `GestureQuiz` a student's page holds: each stage of the share
answer's `stageCounts` with that many blank questions, which give the map and the intro the quiz's shape and are
never played), `isOpenAt` and `assignmentStatusText` (recomputed from the two times, since the `open` flag is only
as fresh as the response), `assignmentErrorMessage` (the server's plain-text bodies in Vietnamese) and
`leaderboardCsv`.

**Routes and menu.** Inside `Workspace`, `assignments` (`AssignmentList`) and `assignments/:id`
(`AssignmentLeaderboard`) are lazy `loadComponent` routes with `authGuard`, and "Bài đã giao" (`trophy` icon,
`nzMatchRouter`) is their menu item. `play/s/:code` and `play/preview/:assignmentId` are the two `GesturePlay`
routes added for this (see above for their guards).

**Services.**
- `AssignmentService` (`services/assignment.service.ts`, the teacher's side) is stateless HTTP: `create`,
  `list`, `get`, `update`, `remove`, `removePlayer`. Every page asks the server for what it shows, so the
  list and a leaderboard page never disagree over an old copy. `remove`/`removePlayer` treat a 404 as done, like an
  AI job's delete.
- `SharedPlayService` (`services/shared-play.service.ts`, the student's side, used only by the lazy page):
  `load(code)` and `join(code, name, avatar)`; `setAvatar(code, avatar)` (`PATCH share/{code}/player`: on 200 it
  updates the stored identity, on 403 it forgets it and rethrows, and with no identity it fails as a 403 without a
  request); `leaderboard(code)` (`GET share/{code}/leaderboard`, with the token when this device joined; a 404,
  `Assignment not found` or `Board hidden`, is left to the caller);
  `identity(code)` and `forget(code)` over
  `localStorage['gesture-shared-players']` (`{CODE: {playerId, token, name, avatar}}`, an identity stored before
  avatars reads as `avatar: ''`; sanitized on read, and kept in memory when `localStorage` is blocked); and a
  run, which the server plays: `startRun(code, stage)` (`POST share/{code}/runs`, emits `SharedRunStart` with the
  first question), `nextQuestion(code, runId)` (`…/runs/{runId}/next`, emits the `SharedQuestion`) and
  `answer(code, runId, index, choice)` (`…/runs/{runId}/answers`, `choice` null when the time ran out, emits the
  `SharedVerdict`). All three send the token and, like `setAvatar`, fail as a 403 without a request when this
  device has not joined, forget the identity on a server 403 and rethrow every failure. `nextQuestion` and
  `answer` are answered the same way twice by the server, so they retry a transient failure (status 0 or 5xx)
  twice, after 1 s and 2 s; `startRun` does not, because a second start would be a second run. Nothing is
  queued: an older version kept unsent results in `localStorage['gesture-shared-pending']`, which the service
  only clears.

**`GesturePlay` modes.** `mode` (`local` | `job` | `shared` | `preview`) is taken from the route's parameters
(`code`, `assignmentId`, `jobId`, none) and re-evaluated when they change under the same component:

| | `local` | `job` | `shared` | `preview` |
|---|---|---|---|---|
| Route | `/play` | `/play/:jobId` | `/play/s/:code` | `/play/preview/:assignmentId` |
| Quiz comes from | a file or the sample | `AiJobService` | the server, one question at a time | `AssignmentService.get`, the snapshot |
| Topbar link | Về Quiz thủ công, Mở quiz khác | Về Lịch sử | none | Về Bảng xếp hạng |
| Progress key | the quiz's hash | the quiz's hash | `asg:<CODE>:<playerId>` | the quiz's hash, never written |
| Time mode | the player's setting | the player's setting | the teacher's, fixed | the teacher's, fixed |
| Map | locks, reset | locks, reset | locks (or all open, by the teacher's `stageLock`), no reset | every stage open, no reset |
| Before a stage | | | the closed check | |
| Answers judged by | the page | the page | the server | the page |
| Finished run | recorded locally | recorded locally | recorded by the server, mirrored locally | nothing recorded or sent |

- **Shared mode.** The share answer carries no question: `baseQuiz` is `placeholderQuiz` of its `stageCounts`
  (no stage at all is the "Bài này chưa có câu hỏi" card). `quiz` is `baseQuiz` under the key
  `asg:<CODE>:<playerId>` (the code upper-cased), so `GestureProgressService` keeps each student's locks and
  bests apart from other students' and from the same quiz played as a file or a job (a student who joins again
  under a new name starts over). That progress only mirrors the server's: `syncProgress` overwrites it with the
  share answer's `results` (`GestureProgressService.replace`) after loading and after each stage check, so the
  map's locks are the ones the server enforces. A quiz the device
  already joined goes straight to the map, otherwise to the `join` screen, which is `ShareJoin`
  (`gesture-play/share-join/`: inputs `title`, `label`, `closesAt`, `error`, `busy`, output `join` with a
  `JoinRequest`, the trimmed name and the avatar). It collects the name and the avatar (an `AvatarPicker`
  that starts on a random one, shown big above the title): the page does the join and words the failure in
  `joinProblem` (`Name taken`, `Assignment is full`, a bad name, offline). The map shows the student's line,
  projected into `GestureStageMap`: their avatar as a button, the name (a `MarqueeText`, so a long one scrolls),
  "Không phải bạn?" (a link that forgets the identity and returns to the join screen) and the closing time.
  The avatar button opens a dialog with an `AvatarPicker`; "Lưu" calls `setAvatar`: success updates the line
  (and refreshes the board), a 403 goes back to the join screen, a 410 shows the closed card, anything else
  keeps the dialog open with an error notification. While the change is on its way the dialog cannot be closed.
- **The students' board.** `StudentLeaderboard` (`gesture-play/student-leaderboard/`: inputs `code`, `refreshKey`)
  shows `SharedPlayService.leaderboard`: a `LeaderboardPodium` of the ranked players of rank 1 to 3 (ranks 4 and 5
  of the server's `top` are not drawn), and the student's own place: a "Chúc mừng!" line when they are on the podium,
  otherwise their own row under it (rank, avatar, marquee name, "Bạn" tag, "Hạng N · N/M màn · C/P câu"). A student
  who comes onto the podium hears `GameAudio`'s `finish` fanfare once per arrival (not on each poll; leaving the
  podium and returning plays it again). It also shows
  "Chưa ai có kết quả." on an empty board. It loads on
  init and when `code` or `refreshKey` changes, every 30 s (`BOARD_POLL_MS`) while the tab is visible and once
  when it comes back; a failed load quietly keeps the last board and an older answer never replaces a newer
  one; nothing is drawn before the first answer. The page mounts it under the map in shared mode, with
  `boardKey` as `refreshKey` (it goes up on every `saved` result and avatar change), in a preview for the
  assignment's code (the teacher sees what the class sees), and on the closed error card (`closedBoard`: shared
  mode, the "Bài này đã đóng" message from loading, the stage check, a run's request or an avatar change, and a
  device that joined) as the final board; the route answers while the assignment is closed for that reason. When
  the teacher hid the board
  (`showBoard` false), none of the three mounts it: the page keeps the setting in `assignmentShowBoard`, from the
  share answer or the preview's detail. That signal is null while unknown, which is only the closed card of a
  link that was already closed when opened (`GET share/{code}` answered 410); the board is mounted there and the
  server answers it 404 `Board hidden`, which `StudentLeaderboard` takes as final: it draws nothing and stops
  asking (polls, the tab coming back, `refreshKey`) until `code` changes.
  The timer reads `effectiveTimeMode`, the teacher's `assignmentTimeMode` before the player's own setting, and
  for an assignment (shared and preview) the seconds are the server's `timeLimits` (its `GAME_STAGE_SECONDS`
  with the time mode applied), never `STAGES`' own.
  A student has no way out of the page, and the error cards (not found, closed, could not load) have no link.
- **The check before each stage** (`guardSharedStage`, for opening a stage's intro, replaying it and "Màn tiếp
  theo"): the stored identity must still be there (a refused request or another tab may have removed it,
  otherwise the join screen comes back), the stage must be open for this student, and the page asks the server
  again (`SharedPlayService.load`, with a 4 s timeout, behind a spinner). A 404 or 410
  shows the error card ("Không tìm thấy bài này", or "Bài này đã đóng"); any other failure (offline, slow, 5xx)
  still opens the intro, where starting the run reports its own failure. An answer refreshes the label, the
  closing time, the runs used and the progress, and the stage is checked again against them (the server may know
  of fewer passes or more runs than the page did, from another tab or device).
- **A run, played by the server.** "Bắt đầu" (`begin`, and "Chơi lại" after the stage check) calls
  `startSharedRun`: `starting` puts the button in its loading state, and the answer's `attempts` become the runs
  used of the stage. A 410 shows the closed card, a 403 the join screen, a 404 not found; 409 `Stage locked` goes
  back to the map and re-reads the progress, 409 `Replay limit reached` marks the stage used up, both with a
  notification; anything else stays on the intro with a notification. The run's questions are `PlayQuestion`s
  built from each `SharedQuestion` with a blank answer (`sharedPlayQuestion`); `totalQuestions` is the run's
  `total`, and only the questions dealt so far are in `questions`. A choice, or the time running out, goes to
  `sendAnswer`: `answering` makes the page ignore further input and stops the clock, the feedback bar says
  "Đang chờ kết quả…", and the verdict fills the question's answer and explanation in (`withVerdict`) before it
  is revealed like a local one (a `timedOut` verdict as "Hết giờ", whatever was chosen); score, streak and the
  missed list follow from the verdicts. "Tiếp" (`nextShared`) fetches the next question while the verdict stays
  on screen (`advancing`), so the game component is not recreated, or, after the verdict that carried `result`,
  shows the result with the server's numbers, mirrors them into the progress and sets `saveState` `saved`
  ("Đã lưu kết quả cho thầy cô ✓"). Every request of the run goes through `watchRun`: a counter (`runSeq`, moved
  by `resetRun`) drops an answer that comes back for a run the page has left or replaced. A connection failure
  after the service's retries keeps the screen and shows "Mất kết nối" with a "Thử lại" (`retryConnection`) that
  sends the same request again; a 404 `Run not found`, 409 `Run is over` or 400 ends the run with a notification
  and goes back to the map.
- **The server's clock.** `startServerClock` counts down from the question's `timeLeftMs` (none when null),
  still waiting for a face game's calibration like a local question, but a shared question also has a hard
  `deadline` at receipt + `timeLeftMs` + `graceMs` - 1 s (`DEADLINE_MARGIN_MS`), past which time is up whatever
  `ready()` says; the HUD shows the smaller of the two. Because the server's clock cannot be stopped, a timed
  shared question cannot be paused (`pauseLocked`: the button is disabled, `P` is ignored and a hidden tab does
  not pause); during a verdict it can.
- **Preview.** The teacher's try-out of an assignment: `loadPreview` takes `AssignmentService.get`'s snapshot
  and time mode, every stage with questions is open (`allOpen` on the map, `openIntro` skips the lock check),
  `finishRun` works the verdict out with `passMark` instead of recording, and `hasNext` is true whenever a later
  stage has questions (so `GestureStageResult` offers "Màn tiếp theo" on `hasNext` alone, not only after a
  pass). No result is recorded or sent anywhere. A banner says so on every screen but loading and error. It
  reads (never writes) the quiz's own progress key, so the map may show the teacher's earlier results of the
  same quiz from `/play`. It
  works on a closed assignment, and a missing one gets an error card with a link to `/assignments`.
- **Inputs added to the map and the result.** `GestureStageMap`: `lockedTimeMode` (the teacher's mode, shown as
  text instead of the segmented switch), `allowReset` (false hides "Chơi lại từ đầu": a student's results are the
  teacher's), `allOpen`, and a content projection above its summary. `GestureStageResult`: `saveState`.

- **The stage lock.** An assignment's `stageLock` (`sequential` | `open`, `StageLock` in `models/assignment.ts`) reaches
  the page with the time mode (`assignmentStageLock`). `allStagesOpen` is true in a preview or when it is `open`,
  and then the map's `allOpen`, `openIntro`, `guardSharedStage` and `hasNext` skip `GestureProgressService.isUnlocked`.
  Passing is still recorded either way. The server enforces the lock when a run starts; the page's check only
  saves the student a refused start. `AssignDialog` offers it as a radio under the time mode.
- **The pass percent and the replay limit.** `passPercents` (`passPercentOf` falls back to 70) reaches the page as
  `assignmentPassPercents` and drives the preview's verdict in `finishRun`, the intro's rules line, the result's
  `passMark` and the stage map (a student's verdict is the server's `passed`); `AssignDialog` has one number input
  per stage the quiz has. `maxAttempts` (open lock only) is a switch plus number in the dialog; on the page the
  runs used per stage are the server's: the share answer's `attempts` (sent with the player's `X-Player-Token`),
  then the `attempts` of each run started, since a run counts from its start. A stage with none left cannot be
  started, the map shows "Hết lượt" / "Còn N lượt" and the result hides replay; a 409 `Replay limit reached` on a
  start marks the stage used up. A preview is never limited.
- **The board's visibility.** `showBoard` is a field of `AssignDialog`, the switch "Học sinh xem bảng xếp
  hạng" (on by default, sent on every create). Off, the students get no board (see *The students' board* above)
  and the teacher's leaderboard page says "Học sinh không xem bảng xếp hạng" on its meta line.
- **The pinyin.** `showPinyin` is the last field of `AssignDialog`, the switch "Hiện pinyin" (off by default, sent
  on every create), and the leaderboard page has the same switch among its actions (`toggleShowPinyin`, a PATCH;
  the switch is `nzControl`, so it shows the server's answer and stays as it was when the change is refused). A
  student's page shows the pinyin the server deals with each question (`sharedPlayQuestion` copies it into the
  view) and has no switch; a preview follows the assignment's `showPinyin` (`assignmentShowPinyin`).

**Leaderboard building blocks** (`src/components/leaderboard/`, each with its spec), shared by the teacher's
page and the students' board:
- `PlayerAvatar` (`kt-quiz-player-avatar`: `avatar`, `name`, `size` `sm|md|lg|xl`, `ring` `gold|silver|bronze|null`)
  draws the avatar's emoji on its disc, or the name's first letter on a neutral disc for an empty or unknown id.
  It is `aria-hidden`: the name is always shown beside it. `--avatar-size` on it or an ancestor overrides the size.
- `AvatarPicker` (`kt-quiz-avatar-picker`, `[(value)]`) is the 6-column radio grid of the 24 avatars (roving
  tabindex, arrows, Home/End) with a "🎲 Ngẫu nhiên" button.
- `MarqueeText` (`kt-quiz-marquee-text`, `text`) is a one-line name that scrolls only when it does not fit: right to
  left in a seamless loop (the text twice, 40 px apart, 40 px/s, holding still for the first 12% of each loop),
  like an LED ad sign. It measures on render, on a resize (`ResizeObserver`) and once the fonts have loaded,
  pauses under the pointer, and stays still with an ellipsis under `prefers-reduced-motion`; the full name is always its `title`. It needs a bounded width (`min-width: 0` in a
  grid or flex cell).
- `LeaderboardPodium` (`kt-quiz-leaderboard-podium`: `entries` of `PodiumEntry`, `stageCount`, `possible`, `large`)
  is the top three: first in the middle and taller, second on its left, third on its right, by explicit grid
  column so the list reads 1, 2, 3. `podiumSteps` (`podium.ts`) groups the entries by rank 1 to 3: players tied
  on a rank share a step (three avatars, then "+N", and the names in one marquee), and a rank nobody holds
  (after a tie) has no step.

**Teacher components** (`src/components/assignments/`, all with their own spec):
- `AssignDialog` (`assign-dialog/`, `kt-quiz-assign-dialog`: input `job`, `[(open)]`, output `created`) is mounted by
  `AiJobs` and opened by "Giao bài" on a done GestureQuiz job. It parses the job's CSV the way the game does
  (`quizFromCsvText`) to show the question count and build `stageCounts`,
  and refuses a quiz with no questions. The form is the label (optional, 60 characters), the closing time
  (`DeadlinePicker`) and the time mode (all students share it); "Xem thử" there opens the plain job,
  `/play/<job id>`, in a new tab. After `create` the dialog shows the link (`ShareLink`), "Xem thử" (now
  `/play/preview/<id>`) and "Xem bảng xếp hạng". It starts over each time it is opened.
- `DeadlinePicker` (`deadline-picker/`: `value = model<Date | null>()`) offers, in an `nz-segmented`, no closing
  time, 45 minutes, the end of today, or a time of the teacher's own, picked with an `nz-date-picker` (`nzShowTime`,
  `HH:mm dd/MM/yyyy`, past days and times disabled). The presets are the pure
  `deadlineFromPreset(preset, now, custom)` in `deadline-picker-logic.ts` (the end of today is 23:59, or of
  tomorrow when under 10 minutes of today are left). A closing time in the past is flagged, since the server
  refuses it.
- `ShareLink` (`share-link/`: inputs `code`, `qrSize`) shows the link with a copy button (the field is selected
  for Ctrl+C when the clipboard is not available), an `nz-qrcode` of it and the code.
- `AssignmentList` (`assignment-list/`, `/assignments`): a table of the assignments, newest first, with the
  title and label, the status tag (`assignmentStatusText`), the student count and when it was assigned. Row
  actions, all in one "Thao tác" dropdown: "Bảng xếp hạng", copy link, QR (a popup with `ShareLink`), "Đóng bài" (confirmed in a modal) or "Mở lại" (a popup
  with `DeadlinePicker`: a reopen always sends a closing time or `null`, because the server refuses one that
  would close at once), and "Xóa" (confirmed in a modal, it also deletes the students' results). A 30 s tick makes an
  assignment whose closing time passes show as closed without a reload.
- `AssignmentLeaderboard` (`assignment-leaderboard/`, `/assignments/:id`, with `assignment-leaderboard-logic.ts`
  for the pure parts: `shouldPoll`, `medal`, `stageCell`, `stagePip`, `scorePercent`, `rankMoves`, `moveMark`,
  `orderChanged`, `fileNameFor`, and `flip.ts` for the row slide). The header has the status and time mode and
  the actions: copy link, QR (a big code for a projector), "Xem thử" (`/play/preview/<id>`), "Đóng bài" and
  "Hẹn giờ đóng" while it is open, "Mở lại" when closed, "Tải bảng xếp hạng" and "Toàn màn hình" (full-screens the
  board card, not the page). The board card ("Bảng xếp hạng", with "Làm mới")
  shows the server's order, never re-sorted: the `LeaderboardPodium` of the ranked players, then
  `ol.entries`, one `li.entry[data-player-id]` per ranked player (a subgrid of the list, so the columns line
  up): the rank (🥇🥈🥉, else the number), the avatar, the name in a `MarqueeText` with its move mark, one pip
  per stage of the quiz (the game's icon and the best `correct/total`, ✓ and green when passed, gold when played
  but not passed, "–" when not played; its `title` says "Màn 2 · Nghiêng đầu: 4/5 ✓ · 3 lần"), the score
  `correct/possible` over a bar, attempts, last played, and a confirmed "remove student". Students without a
  result follow under "Chưa có kết quả (N)" in neutral rows (avatar, name, when they joined, remove), never as
  the last places. **Moves:** `rankMoves` compares each answer's ranks with the previous one (by player id, the
  rank and not the position) and keeps a change for 30 s (`MOVE_KEEP_MS`), shown as ▲N or ▼N with an
  `aria-label`; a new or newly ranked student has none. **Slide:** when an answer changes the order (not the
  first one), `captureRows` takes the rows' places before it is shown and `playFlip` slides each row from there
  (FLIP), skipped under `prefers-reduced-motion`. **Projector:** in full screen the podium is `large`, rows and
  avatars are bigger, and attempts, last played and remove are hidden. **Phone:** under 768px each row is two
  lines (rank, avatar, name and remove; pips and score). It polls
  `GET assignments/{id}` every 5 s while `shouldPoll` (open, or less than 5 minutes after the effective close,
  which mirrors the server's `ResultGrace`) and the tab is visible; otherwise there is only the "Làm mới"
  button, and a tab that comes back to the front catches up at once. Requests are numbered and an answer older
  than the one on screen is dropped, so a poll sent before a close or a removal cannot undo it; a change's
  answer is merged into the page keeping the students; a failed poll quietly keeps the last data; a 404 shows a not-found state. "Tải bảng xếp hạng" is `leaderboardCsv` (stage columns headed `Màn 1 (Chém hoa quả)`, a BOM so Excel reads UTF-8, CRLF
  line ends, a leading apostrophe on a name that starts with `=`, `+`, `-`, `@`, tab or CR so a spreadsheet does
  not run it as a formula), named `<title>[-<label>]-bang-xep-hang.csv` by `fileNameFor`.

**Specs** (Karma/Jasmine): `models/assignment.spec.ts`, `services/assignment.service.spec.ts`,
`services/shared-play.service.spec.ts` (join and identity, `setAvatar` and `leaderboard`, `startRun`,
`nextQuestion` and `answer` with their retries, blocked storage), one per component under `components/assignments/` plus
`assignment-leaderboard-logic.spec.ts`, `flip.spec.ts` and
`deadline-picker-logic.spec.ts`, `gesture-play/share-join/share-join.spec.ts`,
`gesture-play/student-leaderboard/student-leaderboard.spec.ts`, one per component under `components/leaderboard/`
plus `podium.spec.ts` and `models/avatar.spec.ts`, and in `gesture-play.spec.ts` the
groups "a shared quiz (a student)" (opening and joining, quizzes that cannot be opened, the map and topbar,
progress, the check before a stage, a run played against a scripted fake server: starting, verdicts, the
clock, the failures and "Thử lại", the avatar and the board) and "a preview (the teacher)". `GestureStageMap` and
`GestureStageResult` have no spec of their own: their new inputs are covered through the page spec.

### UI library

ng-zorro-antd (Ant Design for Angular) components are imported individually per-component (e.g.
`NzButtonComponent`, `NzTableModule`) rather than as one shared module, consistent with standalone
component conventions. Styling is centralized so every library component looks the same on every screen, including
overlays (modals, confirms, dropdowns, notifications) that render outside any component:
- The look is light pink: a pink-to-blue page (`--qt-page`) ruled like a Vietnamese notebook, giấy ô li
  (`--qt-page-ruled`, the body's background), white sheets on it (`--qt-sheet`, the cards, the
  side menu and `.qt-panel`), plum ink (`--qt-text`, `-muted`, `-faint`), pink rules (`--qt-border`, `--qt-border-strong` for inputs),
  one light pink accent (`--qt-accent`, with `-dark` and `-soft`) for the selection, `--qt-accent-ink` where the
  accent is text (links, the selected page), and a blue focus ring
  (`--qt-focus`). `--qt-paper` and `--qt-surface` are the flat pink tints for fills. The pink-to-blue
  `--qt-gradient` fills the primary button and the chosen option of a segmented switch, with white text; no hover lifts. The UI font is
  Be Vietnam Pro; headings (`h1`–`h3`, card, modal and notification titles) use `--qt-font-display`, Bricolage
  Grotesque (both loaded in `index.html`). The logo (`public/logo.webp`, tab icon `public/favicon.ico`) heads the side menu, the login card and
  the loader.
- `src/theme.less` sets ng-zorro's Less variables (primary pink, text and border colors, radius, font, …).
- `src/styles.css` holds the design tokens (`--qt-*` custom properties on `:root`), the page
  background, the `.qt-centered-page` layout helper, `.text-error`, and global overrides of `.ant-*`
  classes for what Less variables can't express (the primary gradient, flat secondary buttons, the segmented
  switches' gradient, the focus ring, the side menu's panel).
- **Version and what it provides.** ng-zorro-antd is on 22.x, the line that matches Angular 22 (its major
  follows Angular's). Prefer its own component to a hand-made one: a segmented choice is `nz-segmented` (with
  `label[nz-segmented-item]` children, which take any content; clicks land on the label, so specs click the label,
  not its hidden input; give it an `[attr.aria-label]`, or it reads as "segmented control"; give each label
  `[class.qt-picked]="<value> === <its value>"` from the form's own value, since the library marks the option
  selected only once its sliding thumb has landed and the label would stay dark on the gradient meanwhile; and import
  `SegmentedThumb` from `components/segmented-thumb/` beside it, which works around ng-zorro 22.2.1's thumb appearing
  at the new option without sliding, on the first change and whenever its frame beats change detection), the side menu is
  `nz-sider` / `nz-drawer`. Since v21 ng-zorro animates with CSS, so the app has neither `@angular/animations` nor
  `provideAnimations*`; since v22 the date components need a date adapter, `provideNzDateFnsAdapter()` in
  `app.config.ts`. Don't use APIs marked deprecated (e.g. popconfirm's `nzOkDanger`: use
  `[nzOkButtonProps]="{ nzDanger: true }"`). `NzI18nService` is a root singleton, so a component-level `NZ_I18N`
  provider does nothing.
- The workspace frame draws each page's title (the breadcrumb's last crumb, as an `h1`, with the crumbs before it
  above): pages inside the frame have no title of their own.
  `--qt-font-han` is the font stack of the gesture quiz's hanzi: Latin UI fonts first (they have no CJK
  glyphs, so Vietnamese and pinyin keep a readable face), then the Kai (handwriting-style) faces, so only
  the hanzi fall through to a Kai font. Use it on text that shows Chinese characters instead of naming
  a CJK font. The `--play-*` tokens are the colours the gesture quiz's six games share (see
  [the look of the play area](#gesture-quiz-play)).
- Component stylesheets hold only layout and sizing. Don't restyle library colors there or reach
  for `::ng-deep` without `:host` (that leaks globally); add or change a global override instead,
  and use `nzType`/`nzSize` (e.g. `nzType="primary"` for the main action) rather than CSS. The
  exceptions are the gesture quiz's games and the leaderboards: `game-themes.css`, `play-themes.css`, the stage
  map's cards, the six games' stylesheets, the components of `components/leaderboard/`, the teacher's leaderboard
  rows and the students' board own their colours (they style no library component). The medal colours they share
  are the `--qt-gold`, `--qt-silver` and `--qt-bronze` tokens (each with a `-soft` fill) of `styles.css`.
- Read https://ng.ant.design/llms-full.txt and understand NG-ZORRO components. Use this knowledge when writing code with NG-ZORRO
`provideNzI18n(appLocale)` is set in `app.config.ts`: `src/i18n/app-locale.ts` is ng-zorro's `vi_VN` plus an `App` section
holding every user message (`src/i18n/areas/*.ts`, merged in `vi-messages.ts`). Components read them with the `msg` pipe
or `Messages.get(key, params)` (`src/i18n/messages.ts`, keys typed, `%name%` placeholders); strings used in more than one
area live in `areas/common.ts`: reuse a key instead of repeating the text. `provideNzConfig` there also places every notification at the top, so call sites pass no `nzPlacement`.

Shared helpers to reuse rather than repeat: `models/http-failure.ts` (`httpFailure`: the status and plain-text body
of a refused request), `services/ai-refusal.ts` (the rate-limit, role and offline notices of an AI request),
`services/confirm-delete.ts`, `services/copy-share-link.ts`, `services/fullscreen.ts`, `services/file-name.ts`,
`models/csv-text.ts` (`extractCsvContent`, `parseCsvRows`; the services' methods delegate to them) and
`models/time-mode.ts`. The server's student refusals are named constants in `models/assignment.ts` beside
`TEACHER_ERRORS`.

### User messages
UI text (notifications, hints, helper text, empty states, modal text, tooltips) is kept to the minimum: the
goal is a clean, simple UI. The default is no text; each message must earn its place.
- **Add one only when the user would otherwise be stuck or misled**: a result they cannot see (where it went),
  a refusal and what to do about it, a non-obvious next step, or a rule with a number. When unsure, leave it out.
- **No message for the self-evident**: a control whose label says what it does, a result visible on screen (a
  download, rows appearing, a dialog closing, a navigation). Never repeat the title or the button just pressed.
- **Don't explain**: no why, no how it works, no background, no reassurance. NEVER put technical things into user
  messages (status codes, server, model, storage, ids).
- **As short as possible**: the title carries the point; a body, when needed, is one short clause. No "Vui lòng",
  "bạn" or particles ("nhé"), no examples or lists in hints. Prefer making the control clear (label,
  placeholder, icon) over adding helper text.
- When changing a feature, remove the text it no longer needs.
