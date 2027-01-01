// Every reference to Kahoot's own page lives here, so a Kahoot UI change means editing only this file.
// Recorded from create.kahoot.it on 2027-01-01 with a free account. Kahoot marks its elements with
// `data-functional-selector`, which does not change with the language the teacher reads Kahoot in, so no
// visible text is used.
const fs = name => `[data-functional-selector="${name}"]`;
const KAHOOT = {
  // Paths, matched against location.pathname.
  loginPath: /^\/auth\//,
  // The creator; once the kahoot has questions Kahoot saves it as a draft and adds its id to the path.
  creatorPath: /^\/creator(?:\/([0-9a-f-]{36}))?\/?$/,
  creatorUrl: '/creator',

  // The kahoot's page, which is also the link Share gives for a public kahoot (it opens without an account).
  shareUrl: kahootId => `https://create.kahoot.it/details/${kahootId}`,

  // "Create new kahoot", shown over an empty creator.
  startDialog: fs('kahoot-creation-flow-dialog'),
  blankCanvas: fs('flow-option_blank'),

  // Add → Import → Import spreadsheet.
  addButton: fs('add-question-button'),
  importTab: fs('add-question-dialog-tab-import'),
  importSpreadsheet: fs('import-spreadsheet__sidebar-button'),
  fileInput: fs('dialog-import-spreadsheet__selectFileButton'),
  uploadButton: fs('dialog-import-spreadsheet__uploadButton'),
  // Shown instead of the success page when Kahoot refuses some questions: adds the others.
  continueButton: fs('dialog-import-spreadsheet__continueButton'),
  addQuestionsButton: fs('dialog-import-spreadsheet__addQuestionsButton'),

  // The questions listed on the left, and the delete button of each.
  question: '[data-functional-selector^="sidebar-block__kahoot-block-"]',
  questionItem: fs('sidebar-block'),
  deleteButton: fs('sidebar__remove'),
  confirmDelete: fs('dialog-confirm-delete-question__accept-button'),

  // Settings dialog.
  settingsButton: fs('top-bar__kahoot-summary-button'),
  settingsDialog: fs('dialog-information-kahoot'),
  titleInput: fs('dialog-information-kahoot__kahoot_title_input'),
  visibilityPublic: '#visibility__1',
  settingsDone: fs('dialog-information-kahoot__done-button'),

  saveButton: fs('top-bar__save-button'),
  // "Your kahoot is ready", shown once a complete kahoot is saved.
  readyDialog: fs('dialog-complete-kahoot__valid'),
};

// Kahoot refuses a longer title.
const KAHOOT_MAX_TITLE = 95;
