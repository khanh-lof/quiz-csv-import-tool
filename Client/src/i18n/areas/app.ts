export const app = {
  login: {
    failed: 'Đăng nhập thất bại',
    wrongCredentials: 'Sai tên đăng nhập hoặc mật khẩu.',
    tooManyAttempts: 'Sai quá nhiều lần. Thử lại sau %minutes% phút.',
    usernameRequired: 'Chưa nhập tên đăng nhập',
    passwordRequired: 'Chưa nhập mật khẩu',
    title: 'Đăng nhập',
    username: 'Tên đăng nhập',
    password: 'Mật khẩu',
    rememberUsername: 'Ghi nhớ tên đăng nhập',
    submit: 'Đăng nhập',
    skip: 'Dùng không cần đăng nhập'
  },
  offline: {
    notConnected: 'Chưa có kết nối',
    title: 'Mất kết nối Internet',
    retry: 'Thử kết nối lại',
    goHome: 'Về trang chủ'
  },
  workspace: {
    expandMenu: 'Mở rộng menu',
    collapseMenu: 'Thu gọn menu',
    navManualQuiz: 'Quiz thủ công',
    navAi: 'AI',
    navCreateQuiz: 'Tạo quiz',
    navHistory: 'Lịch sử',
    navRadicals: 'Ghép bộ thủ',
    navGame: 'Game',
    navPlayGame: 'Chơi game',
    navAssignments: 'Bài đã giao',
    logout: 'Đăng xuất',
    loggingOut: 'Đang đăng xuất…',
    loadingPage: 'Đang tải trang…',
    login: 'Đăng nhập'
  },
  usageGuide: {
    title: 'Hướng dẫn sử dụng'
  },
  table: {
    guideSteps: 'Nhập câu hỏi và đáp án, hoặc mở từ <b>AI › Lịch sử</b> (<b>Mở trong bảng</b>).',
    guideExport: 'Chọn nền tảng rồi tải file.',
    guideRules: 'Cần ít nhất %minRows% câu, không trùng nhau; dòng trống bị bỏ qua.',
    guideMultipleChoice: '<b>Trắc nghiệm</b>: đáp án sai lấy từ đáp án của các câu khác.',
    guidePublishLead: 'Wayground, Gimkit, Kahoot: có thể dùng',
    guideDownload: 'tải về',
    guideInstall: 'cách cài',
    noValidRows: 'File không có dòng hợp lệ.',
    platformNotChosen: 'Chưa chọn nền tảng',
    notEnoughQuestions: 'Chưa đủ câu hỏi',
    minRowsWithAnswer: 'Cần ít nhất %minRows% câu hỏi có đáp án.',
    duplicateExists: 'Có câu hỏi hoặc đáp án trùng',
    emptyCells: 'Còn ô trống',
    confirmDeleteAll: 'Xóa tất cả câu hỏi?',
    exportPlaceholder: 'Tạo quiz cho',
    duplicateQuestion: 'Trùng câu hỏi',
    duplicateAnswer: 'Trùng đáp án',
    questionTypePlaceholder: 'Chọn loại câu hỏi',
    deleteRow: 'Xóa dòng',
    question: 'Câu hỏi',
    answer: 'Đáp án',
    multipleChoice: 'Trắc nghiệm',
    fillInTheBlank: 'Điền từ',
    addRow: 'Thêm dòng',
    publishTo: 'Publish lên %platform%'
  },
  publish: {
    extensionDelivery: 'Tiện ích tự publish',
    extensionDownloadFailed: 'Không tải được tiện ích',
    publishFailed: '%platform% chưa publish được',
    downloadedImportManually: 'Đã tải %fileName%, import bằng tay.',
    published: 'Đã publish quiz trên %platform%',
    publishedBody: '"%title%"%copied%: %link%',
    copiedSuffix: ' (đã sao chép)'
  }
};
