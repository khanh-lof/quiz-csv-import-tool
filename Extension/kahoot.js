// Runs on create.kahoot.it. When the background worker holds an import job for this tab, it drives Kahoot's own
// UI: a blank kahoot → Add → Import → Import spreadsheet → deletes the empty question it started with → Settings
// (title, public) → Save → reports the kahoot's link back to QuizTool, and the background closes the tab. When a
// step gets stuck, the tab stays open with a banner so the teacher can finish by hand.

// What the runner is doing, named in the banner if it gets stuck.
let step = '';

// A full page load restarts this script. What is already in the kahoot survives that in the tab's session
// storage, so a restart does not import the questions twice.
const STATE_KEY = 'quiztool-kahoot';
const readState = () => {
  try {
    return JSON.parse(sessionStorage.getItem(STATE_KEY) ?? '{}');
  } catch {
    return {};
  }
};
const writeState = patch => sessionStorage.setItem(STATE_KEY, JSON.stringify({...readState(), ...patch}));

(async () => {
  const job = await chrome.runtime.sendMessage({type: 'get-job'});
  if (job?.platform !== 'kahoot') return;
  // A job from an earlier attempt must not leave its state behind for this one.
  if (readState().requestId !== job.requestId) sessionStorage.removeItem(STATE_KEY);
  writeState({requestId: job.requestId});

  try {
    // Kahoot sends a logged-out user to its login page; wait there, for as long as the background keeps the job.
    if (KAHOOT.loginPath.test(location.pathname)) {
      banner('Đăng nhập Kahoot, QuizTool sẽ tự tạo kahoot tiếp sau đó.');
      step = 'đăng nhập Kahoot';
      await waitFor(() => !KAHOOT.loginPath.test(location.pathname), 10 * 60_000);
    }
    if (!KAHOOT.creatorPath.test(location.pathname)) {
      // Logging in may end on another page of Kahoot. Go back to the creator once, never in a loop.
      if (readState().redirected) return;
      writeState({redirected: true});
      location.assign(KAHOOT.creatorUrl);
      return;
    }

    if (!readState().imported) {
      banner('QuizTool đang import câu hỏi…');
      await importSpreadsheet(job);
    }
    banner('QuizTool đang lưu kahoot…');
    await deleteEmptyQuestions();
    await fillSettings(job.title);
    const shareUrl = await save();
    // Shown in case the tab stays open (the QuizTool tab was closed in the meantime).
    banner(`QuizTool đã tạo kahoot. Link chia sẻ: ${shareUrl}`, 'done');
    chrome.runtime.sendMessage({type: 'finish-job', ok: true, shareUrl});
  } catch (error) {
    const reason = error instanceof StepTimeout ? `không ${step} được` : String(error);
    banner(`QuizTool dừng lại (${reason}). Làm tiếp bằng tay trong tab này nhé; ` +
      `file ${job.fileName} cũng đã được tải về.`, 'error');
    chrome.runtime.sendMessage({type: 'finish-job', ok: false, error: reason});
  }
})();

// The progress banner, in a purple close to Kahoot's own.
function banner(text, kind = 'info') {
  showBanner(text, kind, {info: '#46178f', done: '#1f8a4c', error: '#b3261e'});
}

async function importSpreadsheet(job) {
  step = 'mở trang tạo kahoot';
  await waitFor(() => find(KAHOOT.addButton), 60_000);
  await closeStartDialog();

  step = 'mở "Import spreadsheet"';
  (await waitFor(() => find(KAHOOT.addButton))).click();
  // The tabs are Radix's, which switch on mouse down, not on click.
  (await waitFor(() => find(KAHOOT.importTab)))
    .dispatchEvent(new MouseEvent('mousedown', {bubbles: true, cancelable: true, button: 0}));
  (await waitFor(() => find(KAHOOT.importSpreadsheet))).click();

  step = 'chọn file';
  setInputFile(await waitFor(() => find(KAHOOT.fileInput)), fileFromJob(job));
  (await waitFor(() => enabled(KAHOOT.uploadButton))).click();

  step = 'import file';
  // "Add questions" when the file is fine. When Kahoot refuses some questions (too long, as QuizTool has warned),
  // "Continue" adds the others.
  const add = await waitFor(() => find(KAHOOT.addQuestionsButton) ?? find(KAHOOT.continueButton), 60_000);

  step = 'thêm câu hỏi';
  // The questions there before the import are the empty one every new kahoot starts with.
  const before = questionCount();
  add.click();
  await waitFor(() => questionCount() > before, 30_000);
  writeState({imported: true, empty: before});
}

// "Create new kahoot" covers a new creator, but not one that already has a draft; it may take a moment to show.
async function closeStartDialog() {
  try {
    (await waitFor(() => find(KAHOOT.blankCanvas), 5_000)).click();
  } catch (error) {
    if (!(error instanceof StepTimeout)) throw error;
    return;
  }
  step = 'chọn "Blank canvas"';
  await waitFor(() => !find(KAHOOT.startDialog));
}

// The imported questions come after the empty one a new kahoot starts with, which Kahoot would not let pass.
async function deleteEmptyQuestions() {
  step = 'xoá câu trống';
  while (readState().empty > 0) {
    const count = await waitFor(questionCount);
    (await waitFor(() => enabled(`${KAHOOT.questionItem} ${KAHOOT.deleteButton}`))).click();
    (await waitFor(() => find(KAHOOT.confirmDelete))).click();
    await waitFor(() => questionCount() < count);
    writeState({empty: readState().empty - 1});
  }
}

// Kahoot gives a share link only for a public kahoot; a private one opens for nobody but its owner.
async function fillSettings(title) {
  step = 'mở Settings';
  (await waitFor(() => find(KAHOOT.settingsButton))).click();
  step = 'đặt tên kahoot';
  setInputValue(await waitFor(() => find(KAHOOT.titleInput)), title.slice(0, KAHOOT_MAX_TITLE));
  step = 'chọn chế độ Public';
  const isPublic = () => find(KAHOOT.visibilityPublic)?.getAttribute('aria-checked') === 'true';
  const option = await waitFor(() => find(KAHOOT.visibilityPublic));
  if (!isPublic()) option.click();
  await waitFor(isPublic);
  step = 'lưu Settings';
  find(KAHOOT.settingsDone).click();
  await waitFor(() => !find(KAHOOT.settingsDialog));
}

// Saves the kahoot and returns its link.
async function save() {
  step = 'bấm Save';
  (await waitFor(() => enabled(KAHOOT.saveButton), 30_000)).click();
  step = 'lưu kahoot';
  await waitFor(() => find(KAHOOT.readyDialog), 60_000);
  const kahootId = await waitFor(() => location.pathname.match(KAHOOT.creatorPath)?.[1]);
  return KAHOOT.shareUrl(kahootId);
}

function questionCount() {
  return document.querySelectorAll(KAHOOT.question).length;
}

function find(selector) {
  return document.querySelector(selector);
}

function enabled(selector) {
  const element = find(selector);
  return element && !element.disabled ? element : null;
}
