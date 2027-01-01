import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { CommonModule, NgOptimizedImage } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { HttpStatusCode } from '@angular/common/http';
import { finalize } from 'rxjs';
import { NzButtonComponent } from 'ng-zorro-antd/button';
import { NzIconDirective } from 'ng-zorro-antd/icon';
import { NzInputDirective } from 'ng-zorro-antd/input';
import { NzInputNumberComponent } from 'ng-zorro-antd/input-number';
import { NzOptionComponent, NzSelectComponent } from 'ng-zorro-antd/select';
import { NzModalModule, NzModalService } from 'ng-zorro-antd/modal';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagComponent } from 'ng-zorro-antd/tag';
import { NzDropdownModule } from 'ng-zorro-antd/dropdown';
import { NzMenuModule } from 'ng-zorro-antd/menu';
import { NzNotificationService } from 'ng-zorro-antd/notification';
import { AiJob, AiJobStatus, failedJobMessage, filterJobs, lessonLabel } from '../../models/ai-job';
import { MessagePipe, Messages } from '../../i18n/messages';
import { ExportType } from '../../models/export-type';
import { GESTURE_QUIZ_COLUMNS } from '../../models/gesture-quiz';
import { CourseType } from '../../models/course-type';
import {
  CourseOption,
  LANGUAGES,
  languageSpec,
  languageTagColor,
  languageTagText,
  QuizLanguage,
  teachesCourse
} from '../../models/quiz-language';
import { hskMaxLevel, HskStandard } from '../../models/hsk-standard';
import { AiJobService } from '../../services/ai-job.service';
import { AiCsvService } from '../../services/ai-csv.service';
import { notifyAiRefusal } from '../../services/ai-refusal';
import { httpFailure } from '../../models/http-failure';
import { confirmDelete } from '../../services/confirm-delete';
import { CsvImportService } from '../../services/csv-import.service';
import { PendingImportService } from '../../services/pending-import.service';
import { KAHOOT_COLUMNS } from '../../models/kahoot';
import { FileExportService } from '../../services/file-export.service';
import { PublishExtensionService, PublishPlatform } from '../../services/publish-extension.service';
import { RadicalsPageService } from '../../services/radicals-page.service';
import { AssignDialog } from '../assignments/assign-dialog/assign-dialog';
import { NzTooltipDirective } from 'ng-zorro-antd/tooltip';

const PAGE_SIZE = 10;

// The columns of an Auto job's CSV, which has no header row: the platform's own import layout.
const CREATIVE_COLUMNS: Record<ExportType, string[]> = {
  [ExportType.GimKit]: ['Question', 'Correct Answer', 'Incorrect Answer 1', 'Incorrect Answer 2', 'Incorrect Answer 3'],
  [ExportType.Blooket]: ['Question #', 'Question Text', 'Answer 1', 'Answer 2', 'Answer 3', 'Answer 4', 'Time Limit (sec)', 'Correct Answer(s)'],
  [ExportType.Wayground]: ['Question Text', 'Question Type', 'Option 1', 'Option 2', 'Option 3', 'Option 4', 'Option 5',
    'Correct Answer', 'Time in seconds', 'Image Link', 'Answer explanation'],
  [ExportType.GestureQuiz]: GESTURE_QUIZ_COLUMNS,
  // Never shown: a finished Radicals job is JSON, opened as a page rather than viewed as rows.
  [ExportType.Radicals]: [],
  [ExportType.Kahoot]: KAHOOT_COLUMNS,
};

interface ResultTable {
  headers: string[];
  rows: string[][];
}

// The history of the user's AI generations, kept on the server: the table shows each job's state
// (the page polls while one runs), lets the user search and filter what the AI produced, and hands a
// finished job to the table page or exports it, the way the result used to be handled on completion.
@Component({
  selector: 'kt-quiz-ai-jobs',
  imports: [
    CommonModule,
    FormsModule,
    NzTableModule,
    NzModalModule,
    NzButtonComponent,
    NzIconDirective,
    NzInputDirective,
    NzInputNumberComponent,
    NzSelectComponent,
    NzOptionComponent,
    NzTagComponent,
    NzDropdownModule,
    NzMenuModule,
    AssignDialog,
    NzTooltipDirective,
    MessagePipe,
    NgOptimizedImage,
  ],
  templateUrl: './ai-jobs.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './ai-jobs.css',
})
export class AiJobs implements OnInit {
  protected readonly pageSize = PAGE_SIZE;
  protected readonly ExportType = ExportType;
  protected readonly CourseType = CourseType;
  protected readonly HskStandard = HskStandard;
  protected lessonLabel(job: AiJob): string {
    return lessonLabel(job, this.messages);
  }

  protected failedJobMessage(job: AiJob): string {
    return failedJobMessage(job, this.messages);
  }

  protected readonly languages = LANGUAGES;
  private readonly messages = inject(Messages);
  // Lets the filter accept any level a job could have (HSK 3.0 goes to 9, an English course's grades to 12).
  protected readonly maxLevel = Math.max(hskMaxLevel(HskStandard.V3), 12);
  protected platformName(exportType: ExportType): string {
    return FileExportService.platformName(exportType, this.messages);
  }

  protected readonly search = signal('');
  protected readonly status = signal<AiJobStatus | null>(null);
  protected readonly creative = signal<boolean | null>(null);
  protected readonly language = signal<QuizLanguage | null>(null);
  // The courses of the chosen language, or of every language; "Khác" is always offered after them.
  protected readonly courseOptions = computed<CourseOption[]>(() => {
    const language = this.language();
    return LANGUAGES.filter(spec => language === null || spec.value === language).flatMap(spec => spec.courses);
  });
  protected readonly exportType = signal<ExportType | null>(null);
  protected readonly courseType = signal<CourseType | null>(null);
  protected readonly hskStandard = signal<HskStandard | null>(null);
  protected readonly level = signal<number | null>(null);
  protected readonly lessonNumber = signal<number | null>(null);
  // The job whose result is shown in the popup. Kept apart from `viewOpen` so the content stays while the popup fades out.
  protected readonly viewing = signal<AiJob | null>(null);
  protected readonly viewOpen = signal(false);
  // The job being given to students in the assign dialog. Kept apart from `assignOpen` for the same reason as `viewing`.
  protected readonly assigning = signal<AiJob | null>(null);
  protected readonly assignOpen = signal(false);
  // Failed jobs being sent again, so a second click cannot submit the same job twice.
  protected readonly retrying = signal<ReadonlySet<string>>(new Set());
  protected readonly viewTable = computed<ResultTable | null>(() => {
    const job = this.viewing();
    return job && job.status === 'done' ? this.resultTable(job) : null;
  });
  protected readonly filtered = computed(() => filterJobs(this.jobs(), {
    search: this.search(),
    status: this.status(),
    creative: this.creative(),
    language: this.language(),
    exportType: this.exportType(),
    courseType: this.courseType(),
    hskStandard: this.hskStandard(),
    level: this.level(),
    lessonNumber: this.lessonNumber(),
  }));
  protected readonly isFiltering = computed(() =>
    this.search().trim() !== '' || this.status() !== null || this.creative() !== null || this.language() !== null || this.exportType() !== null
    || this.courseType() !== null || this.hskStandard() !== null || this.level() !== null || this.lessonNumber() !== null);
  // inject() rather than a constructor parameter: the fields below read the service while being initialized.
  private readonly jobService = inject(AiJobService);
  protected readonly jobs = this.jobService.jobs;
  protected readonly loaded = this.jobService.loaded;

  constructor(
    private readonly aiCsvService: AiCsvService,
    private readonly csvImportService: CsvImportService,
    private readonly pendingImportService: PendingImportService,
    private readonly fileExportService: FileExportService,
    private readonly publishExtensionService: PublishExtensionService,
    private readonly radicalsPageService: RadicalsPageService,
    private readonly notificationService: NzNotificationService,
    private readonly modalService: NzModalService,
    private readonly router: Router,
  ) {
  }

  ngOnInit(): void {
    // Shows what the server has, and keeps polling when a job is still running (e.g. after a reload).
    this.jobService.watch();
  }

  protected clearFilters(): void {
    this.search.set('');
    this.status.set(null);
    this.creative.set(null);
    this.language.set(null);
    this.exportType.set(null);
    this.courseType.set(null);
    this.hskStandard.set(null);
    this.level.set(null);
    this.lessonNumber.set(null);
  }

  protected readonly languageColor = languageTagColor;
  protected languageTag(language: QuizLanguage | null): string {
    return languageTagText(language, this.messages);
  }


  // The formatted mode's name, which depends on the language it asked in.
  protected modeLabel(job: AiJob): string {
    return this.messages.get(job.creative ? 'ai.jobs.modeAutoShort' : languageSpec(job.language).formattedLabelKey);
  }

  // A course of another language is dropped with the choice of language.
  protected setLanguage(language: QuizLanguage | null): void {
    this.language.set(language);
    if (language !== null && !teachesCourse(language, this.courseType())) {
      this.setCourseType(null);
    }
  }

  // The HSK standard only means something for HSK, so its filter is hidden (and dropped) for other courses.
  protected setCourseType(courseType: CourseType | null): void {
    this.courseType.set(courseType);
    if (courseType !== CourseType.Hsk) {
      this.hskStandard.set(null);
    }
  }

  protected view(job: AiJob): void {
    this.viewing.set(job);
    this.viewOpen.set(true);
  }

  // The model's answer as the user would import it, without code fences or chatter around it.
  protected resultText(job: AiJob): string {
    return this.aiCsvService.extractCsvContent(job.csv);
  }

  protected rowCount(job: AiJob): number {
    const text = this.resultText(job);
    return text ? text.split(/\r?\n/).filter(line => line.trim() !== '').length : 0;
  }

  // A formatted job's rows go to the table page for review, like an import.
  protected openInTable(job: AiJob): void {
    const rows = this.csvImportService.parseCsv(this.resultText(job));
    if (rows.length === 0) {
      this.notificationService.warning(this.messages.get('common.noData'), '');
      return;
    }
    this.pendingImportService.set(rows);
    this.router.navigateByUrl('/quiz');
  }

  // A gesture quiz is played on QuizTool itself, straight from its job; the page loads the job by id.
  protected play(job: AiJob): void {
    this.router.navigateByUrl('/play/' + job.id);
  }

  // A "Ghép bộ thủ" exercise opens on its own page, with what the teacher should check beside it.
  protected openRadicals(job: AiJob): void {
    this.router.navigateByUrl('/ai-history/radicals/' + job.id);
  }

  protected downloadRadicals(job: AiJob): void {
    this.radicalsPageService.page(job.id).subscribe({
      next: html => this.radicalsPageService.download(job, html),
      error: () => this.notificationService.error(this.messages.get('ai.history.loadFailed'), this.messages.get('common.tryAgain')),
    });
  }

  // Giving a gesture quiz to students happens in a dialog; it opens at the form each time.
  protected assign(job: AiJob): void {
    this.assigning.set(job);
    this.assignOpen.set(true);
  }

  // A creative job is already a whole quiz: build the platform's file, then download it, or (only
  // where the extension can, the user's choice per job) let the extension publish it.
  protected exportJob(job: AiJob, publish: boolean): void {
    const exportType = job.exportType!;
    const exported = this.fileExportService.exportFileFromCsvContent(
      FileExportService.buildFileName(job.title, exportType, this.messages), this.resultText(job), exportType, !publish);
    if (!exported) {
      this.notificationService.warning(this.messages.get('common.noData'), '');
      return;
    }
    const platform = PublishExtensionService.platformFor(exportType);
    const bytes = exported.xlsx ?? exported.csv;
    if (publish && platform && bytes) {
      this.publishExtensionService.sendImport(platform, job.title, exported.fileName, bytes);
      this.publishExtensionService.notifyStarted(platform);
    } else if (exportType === ExportType.GestureQuiz) {
      this.notificationService.success(this.messages.get('ai.history.downloaded.title'),
        this.messages.get('ai.history.downloaded.body'));
    }
    // Kahoot leaves these questions out, whoever imports the file.
    if (exported.tooLong) {
      this.notificationService.warning(this.messages.get('common.kahootTooLong.title', { count: exported.tooLong }),
        this.messages.get('common.kahootTooLong.body'));
    }
  }

  // The platform the extension can publish this job to, or null.
  protected publishPlatformOf(job: AiJob): PublishPlatform | null {
    return PublishExtensionService.platformFor(job.exportType);
  }

  protected publishBlockedReason(job: AiJob): string {
    return this.publishExtensionService.blockedReason(this.publishPlatformOf(job));
  }

  protected canRetry(job: AiJob): boolean {
    return this.jobService.canRetry(job) && !this.retrying().has(job.id);
  }

  // The tooltip of a disabled "Tạo lại"; empty while it can be used or is being sent.
  protected retryBlockedReason(job: AiJob): string {
    if (this.canRetry(job) || this.retrying().has(job.id)) {
      return '';
    }
    return this.messages.get(job.imageCount > 0 ? 'ai.history.imagesExpired' : 'ai.history.tooOld');
  }

  // Sends the failed job's request again; the new job takes the failed one's place in the table.
  protected retry(job: AiJob): void {
    if (!this.canRetry(job)) {
      return;
    }
    this.retrying.update(ids => new Set(ids).add(job.id));
    this.jobService.retry(job).pipe(
      finalize(() => this.retrying.update(ids => new Set([...ids].filter(id => id !== job.id)))),
    ).subscribe({
      error: err => this.showRetryError(err),
    });
  }

  // A menu item cannot hold a popconfirm (the menu closes under it), so deleting asks in a modal.
  protected confirmRemove(job: AiJob): void {
    confirmDelete(this.modalService, this.messages, {
      title: this.messages.get('ai.history.removeTitle'),
      content: job.title,
      onOk: () => this.remove(job),
    });
  }

  protected statusLabel(job: AiJob): string {
    switch (job.status) {
      case 'running':
        return this.messages.get('ai.jobs.running');
      case 'done':
        return this.messages.get('ai.jobs.done');
      default:
        return this.messages.get('ai.jobs.failed');
    }
  }

  // The result as rows and columns. A Formatted job's CSV carries its own header row; an Auto job's has
  // none, so the columns are named after the platform it was made for.
  private resultTable(job: AiJob): ResultTable {
    const rows = this.csvImportService.parseCsvRows(this.resultText(job)).filter(row => row.some(cell => cell !== ''));
    if (job.creative && job.exportType !== null) {
      const labels = CREATIVE_COLUMNS[job.exportType];
      const width = Math.max(labels.length, ...rows.map(row => row.length));
      return {
        headers: Array.from({ length: width }, (_, i) => labels[i] ?? ''),
        rows
      };
    }
    const [headers = [], ...body] = rows;
    return {
      headers,
      rows: body
    };
  }

  // The retry's own refusals, worded as the AI page words a submit's; a job that fails later is announced by AiJobService.
  private showRetryError(err: unknown): void {
    const failure = httpFailure(err);
    const status = failure.status;
    if (notifyAiRefusal(this.notificationService, this.messages, failure)) {
      return;
    }
    if (status === HttpStatusCode.Gone || status === HttpStatusCode.NotFound || status === HttpStatusCode.Conflict) {
      // The table was older than the server (the images expired, another tab sent or deleted the job): catch up.
      this.notificationService.error(this.messages.get('ai.history.retryFailed'), this.messages.get(
        status === HttpStatusCode.Gone ? 'ai.history.imagesExpired' : 'ai.history.resend'));
      this.jobService.watch();
    } else {
      this.notificationService.error(this.messages.get('ai.history.retryFailed'), this.messages.get('common.tryAgain'));
    }
  }

  private remove(job: AiJob): void {
    this.jobService.remove(job.id).subscribe({
      error: () => this.notificationService.error(this.messages.get('ai.history.removeFailed'), this.messages.get('common.tryAgain')),
    });
  }

}
