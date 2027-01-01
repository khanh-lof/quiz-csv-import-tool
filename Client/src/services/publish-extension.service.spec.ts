import { TestBed } from '@angular/core/testing';
import { provideNzI18n } from 'ng-zorro-antd/i18n';
import { appLocale } from '../i18n/app-locale';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { NzNotificationService } from 'ng-zorro-antd/notification';
import { PublishExtensionService } from './publish-extension.service';
import { FileExportService } from './file-export.service';
import { ExportType } from '../models/export-type';

describe('PublishExtensionService', () => {
  let service: PublishExtensionService;
  let notifications: jasmine.SpyObj<NzNotificationService>;
  let sent: any[];
  let downloadXlsx: jasmine.Spy;

  beforeEach(() => {
    notifications = jasmine.createSpyObj('NzNotificationService', ['success', 'error']);
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), provideNzI18n(appLocale), {
        provide: NzNotificationService,
        useValue: notifications
      }]
    });
    service = TestBed.inject(PublishExtensionService);
    downloadXlsx = spyOn(TestBed.inject(FileExportService), 'downloadXlsx');
    sent = [];
    spyOn(window, 'postMessage').and.callFake((message: any) => sent.push(message));
    spyOn(navigator.clipboard, 'writeText').and.resolveTo();
  });

  function reply(data: object): void {
    window.dispatchEvent(new MessageEvent('message', {
      data,
      source: window,
      origin: window.location.origin
    }));
  }

  it('sends the file as base64 with a request id', () => {
    service.sendImport('wayground', 'HSK1-Bai1', 'HSK1-Bai1-Wayground.xlsx', new Uint8Array([80, 75]));

    expect(sent[0]).toEqual(jasmine.objectContaining(
      {
        source: 'quiztool',
        type: 'wayground-import',
        title: 'HSK1-Bai1',
        base64: 'UEs='
      }));
    expect(sent[0].requestId).toBeTruthy();
  });

  it('shows and copies the share link of its own request', async () => {
    service.sendImport('wayground', 'HSK1-Bai1', 'f.xlsx', new Uint8Array([1]));
    const shareUrl = 'https://wayground.com/admin/assessment/abc?source=lesson_share';
    reply({
      source: 'quiztool-extension',
      type: 'wayground-import-result',
      requestId: sent[0].requestId,
      title: 'HSK1-Bai1',
      ok: true,
      shareUrl
    });
    await Promise.resolve();
    await Promise.resolve();

    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(shareUrl);
    expect(notifications.success).toHaveBeenCalledWith('Đã publish quiz trên Wayground',
      jasmine.stringContaining(`href="${shareUrl}"`), jasmine.anything());
  });

  it('ignores results for requests it did not send', () => {
    reply({
      source: 'quiztool-extension',
      type: 'wayground-import-result',
      requestId: 'other',
      ok: true,
      shareUrl: 'https://wayground.com/x'
    });

    expect(notifications.success).not.toHaveBeenCalled();
    expect(notifications.error).not.toHaveBeenCalled();
  });

  it('reports a failed publish and downloads the file for a manual import', () => {
    const xlsx = new Uint8Array([1]);
    service.sendImport('wayground', '<b>x</b>', 'f.xlsx', xlsx);
    reply({
      source: 'quiztool-extension',
      type: 'wayground-import-result',
      requestId: sent[0].requestId,
      title: '<b>x</b>',
      ok: false,
      error: 'không bấm Publish được'
    });

    expect(downloadXlsx).toHaveBeenCalledWith('f.xlsx', xlsx);
    expect(notifications.error).toHaveBeenCalledWith('Wayground chưa publish được',
      jasmine.stringContaining('f.xlsx'), jasmine.anything());
  });

  it('does not download the file after a successful publish', async () => {
    service.sendImport('wayground', 'HSK1-Bai1', 'f.xlsx', new Uint8Array([1]));
    reply({
      source: 'quiztool-extension',
      type: 'wayground-import-result',
      requestId: sent[0].requestId,
      title: 'HSK1-Bai1',
      ok: true,
      shareUrl: 'https://wayground.com/x'
    });
    await Promise.resolve();

    expect(downloadXlsx).not.toHaveBeenCalled();
  });

  describe('Gimkit', () => {
    it('sends the csv under the gimkit type', () => {
      service.sendImport('gimkit', 'HSK1-Bai1', 'HSK1-Bai1-Gimkit.csv', new Uint8Array([80, 75]));

      expect(sent[0]).toEqual(jasmine.objectContaining(
        {
          source: 'quiztool',
          type: 'gimkit-import',
          fileName: 'HSK1-Bai1-Gimkit.csv',
          base64: 'UEs='
        }));
    });

    it('shows the platform name and the share link of its own request', async () => {
      service.sendImport('gimkit', 'HSK1-Bai1', 'f.csv', new Uint8Array([1]));
      const shareUrl = 'https://www.gimkit.com/view/abc';
      reply({
        source: 'quiztool-extension',
        type: 'gimkit-import-result',
        requestId: sent[0].requestId,
        title: 'HSK1-Bai1',
        ok: true,
        shareUrl
      });
      await Promise.resolve();
      await Promise.resolve();

      expect(navigator.clipboard.writeText).toHaveBeenCalledWith(shareUrl);
      expect(notifications.success).toHaveBeenCalledWith('Đã publish quiz trên Gimkit',
        jasmine.stringContaining(`href="${shareUrl}"`), jasmine.anything());
    });

    it('downloads the csv, not an xlsx, after a failed publish', () => {
      const downloadBlob = spyOn(TestBed.inject(FileExportService), 'downloadBlob');
      service.sendImport('gimkit', 'x', 'f.csv', new Uint8Array([1]));
      reply({
        source: 'quiztool-extension',
        type: 'gimkit-import-result',
        requestId: sent[0].requestId,
        title: 'x',
        ok: false,
        error: 'không chọn ảnh bìa được'
      });

      expect(downloadBlob).toHaveBeenCalledOnceWith('f.csv', jasmine.any(Blob));
      expect(downloadXlsx).not.toHaveBeenCalled();
      expect(notifications.error).toHaveBeenCalledWith('Gimkit chưa publish được',
        jasmine.stringContaining('f.csv'), jasmine.anything());
    });
  });

  describe('Kahoot', () => {
    it('sends the xlsx under the kahoot type and shows the link', async () => {
      service.sendImport('kahoot', 'HSK1-Bai1', 'HSK1-Bai1-Kahoot.xlsx', new Uint8Array([80, 75]));
      expect(sent[0]).toEqual(jasmine.objectContaining({ type: 'kahoot-import', fileName: 'HSK1-Bai1-Kahoot.xlsx', base64: 'UEs=' }));

      const shareUrl = 'https://create.kahoot.it/details/abc';
      reply({
        source: 'quiztool-extension',
        type: 'kahoot-import-result',
        requestId: sent[0].requestId,
        title: 'HSK1-Bai1',
        ok: true,
        shareUrl
      });
      await Promise.resolve();
      await Promise.resolve();

      expect(notifications.success).toHaveBeenCalledWith('Đã publish quiz trên Kahoot',
        jasmine.stringContaining(`href="${shareUrl}"`), jasmine.anything());
    });

    it('downloads the xlsx after a failed publish', () => {
      const xlsx = new Uint8Array([1]);
      service.sendImport('kahoot', 'x', 'f.xlsx', xlsx);
      reply({
        source: 'quiztool-extension',
        type: 'kahoot-import-result',
        requestId: sent[0].requestId,
        title: 'x',
        ok: false,
        error: 'không import file được'
      });

      expect(downloadXlsx).toHaveBeenCalledOnceWith('f.xlsx', xlsx);
      expect(notifications.error).toHaveBeenCalledWith('Kahoot chưa publish được',
        jasmine.stringContaining('f.xlsx'), jasmine.anything());
    });
  });

  describe('blockedReason', () => {
    afterEach(() => delete document.documentElement.dataset['quiztoolExtension']);

    it('asks for an update of an extension from before Kahoot, for Kahoot only', () => {
      expect(service.blockedReason('kahoot')).toBe('Chưa cài tiện ích QuizTool');

      document.documentElement.dataset['quiztoolExtension'] = '0.2.0';
      expect(service.blockedReason('kahoot')).toBe('Cần cập nhật tiện ích QuizTool');
      expect(service.blockedReason('wayground')).toBe('');

      for (const version of ['0.3.0', '0.10.0', '1.0']) {
        document.documentElement.dataset['quiztoolExtension'] = version;
        expect(service.blockedReason('kahoot')).toBe('');
      }
    });
  });

  describe('platformFor', () => {
    it('maps the platforms the extension can publish to and nothing else', () => {
      expect(PublishExtensionService.platformFor(ExportType.Wayground)).toBe('wayground');
      expect(PublishExtensionService.platformFor(ExportType.GimKit)).toBe('gimkit');
      expect(PublishExtensionService.platformFor(ExportType.Kahoot)).toBe('kahoot');
      expect(PublishExtensionService.platformFor(ExportType.Blooket)).toBeNull();
      expect(PublishExtensionService.platformFor(ExportType.GestureQuiz)).toBeNull();
      expect(PublishExtensionService.platformFor(null)).toBeNull();
    });
  });

  describe('extension download', () => {
    it('fetches the zip with the API and saves it', () => {
      const downloadBlob = spyOn(TestBed.inject(FileExportService), 'downloadBlob');
      const http = TestBed.inject(HttpTestingController);

      service.downloadExtension();
      const zip = new Blob(['zip']);
      http.expectOne('/api/extension').flush(zip);

      expect(downloadBlob).toHaveBeenCalledOnceWith('quiztool-extension.zip', zip);
      http.verify();
    });

    it('says so when the download fails', () => {
      const http = TestBed.inject(HttpTestingController);

      service.downloadExtension();
      http.expectOne('/api/extension').flush(new Blob(), { status: 500, statusText: 'Server Error' });

      expect(notifications.error).toHaveBeenCalled();
    });
  });
});
