import { Injectable } from '@angular/core';
import { Messages } from '../i18n/messages';
import { GimkitCsvBuilder } from './gimkit-csv-builder';
import { BlooketCsvBuilder } from './blooket-csv-builder';
import { QuestionDefinition } from '../models/question-definition';
import { ExportType } from '../models/export-type';
import { WaygroundCsvBuilder } from './wayground-csv-builder';
import { KahootCsvBuilder } from './kahoot-csv-builder';
import { GestureQuizCsvBuilder } from './gesture-quiz-csv-builder';
import { fileSafeLabel } from './file-name';
import { parseCsvRows } from '../models/csv-text';
import { isTooLongForKahoot } from '../models/kahoot';
import * as XLSX from 'xlsx';

// What an export built. For Wayground and Kahoot it also carries the .xlsx itself and for Gimkit the .csv's UTF-8
// bytes, so the same file (with the same randomly drawn wrong answers) can be handed to the QuizTool
// browser extension. `tooLong` is how many questions Kahoot will refuse for their length.
export interface ExportedFile {
  fileName: string;
  tooLong?: number;
  xlsx?: Uint8Array;
  csv?: Uint8Array;
}

// The rows of Kahoot's sheet above its first question, the last of them the header.
const KAHOOT_HEADER_ROWS = 8;

@Injectable({
  providedIn: 'root',
})
export class FileExportService {

  constructor(private readonly gimKitCsvBuilder: GimkitCsvBuilder,
              private readonly blooketCsvBuilder: BlooketCsvBuilder,
              private readonly waygroundCsvBuilder: WaygroundCsvBuilder,
              private readonly kahootCsvBuilder: KahootCsvBuilder,
              private readonly gestureQuizCsvBuilder: GestureQuizCsvBuilder) {
  }

  public static platformName(exportType: ExportType, messages: Messages): string {
    switch (exportType) {
      case ExportType.GimKit:
        return 'Gimkit';
      case ExportType.Blooket:
        return 'Blooket';
      case ExportType.Wayground:
        return 'Wayground';
      case ExportType.Kahoot:
        return 'Kahoot';
      case ExportType.GestureQuiz:
        return messages.get('ai.platform.game');
      case ExportType.Radicals:
        return messages.get('ai.platform.radicals');
      default:
        return 'Quiz';
    }
  }

  // A download name that says what the file is, e.g. "HSK3-Bai5-Gimkit.csv". Characters a file system
  // rejects are dropped and spaces become dashes, in the platform's name too ("HSK3-Bai5-Game.csv").
  public static buildFileName(label: string, exportType: ExportType, messages: Messages): string {
    const platform = FileExportService.platformName(exportType, messages).replace(/\s+/g, '-');
    return `${fileSafeLabel(label)}-${platform}.csv`;
  }

  // Reads the CSV text into a workbook and writes it back out as .xlsx bytes.
  public static buildXlsx(csvData: string): Uint8Array {
    const workbook = XLSX.read(csvData, { type: 'string' });
    return new Uint8Array(XLSX.write(workbook, {
      type: 'array',
      bookType: 'xlsx'
    }));
  }

  // Kahoot's sheet from its rows. The texts stay texts (buildXlsx would read an answer such as "3/4" as a date); only the
  // question number and the seconds are numbers, as in Kahoot's template.
  public static buildKahootXlsx(rows: string[][]): Uint8Array {
    const cells = rows.map((row, r) => row.map((text, c) =>
      text === '' ? null : r >= KAHOOT_HEADER_ROWS && (c === 0 || c === 6) && Number.isFinite(Number(text)) ? Number(text) : text));
    const workbook = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(workbook, XLSX.utils.aoa_to_sheet(cells), 'Sheet1');
    return new Uint8Array(XLSX.write(workbook, { type: 'array', bookType: 'xlsx' }));
  }

  // Both exports return the file they built (Wayground's and Kahoot's become .xlsx), or null when there was nothing
  // to export. The file is downloaded unless `download` is false, as when the extension takes the
  // file instead.
  public exportFile(filename: string, rows: QuestionDefinition[], exportType: ExportType = ExportType.GimKit,
                    download = true): ExportedFile | null {
    if (!rows || !rows.length) return null;

    const csvResult = this.buildCsvStringForExportTypeFromRows(exportType, rows);
    return this.buildFile(filename, csvResult, exportType, download);
  }

  public exportFileFromCsvContent(filename: string, csvContent: string, exportType: ExportType = ExportType.GimKit,
                                  download = true): ExportedFile | null {
    if (!csvContent || !csvContent.length) return null;

    const csvResult = this.buildCsvStringForExportTypeFromCsvContent(exportType, csvContent);
    return this.buildFile(filename, csvResult, exportType, download);
  }

  public downloadXlsx(fileName: string, xlsx: Uint8Array): void {
    this.downloadBlob(fileName, new Blob([xlsx as BlobPart],
      { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }));
  }

  private buildCsvStringForExportTypeFromRows(exportType: ExportType, rows: QuestionDefinition[]) {
    switch (exportType) {
      case ExportType.GimKit:
        return this.gimKitCsvBuilder.buildFromRows(rows);
      case ExportType.Blooket:
        return this.blooketCsvBuilder.buildFromRows(rows);
      case ExportType.Wayground:
        return this.waygroundCsvBuilder.buildFromRows(rows);
      case ExportType.Kahoot:
        return this.kahootCsvBuilder.buildFromRows(rows);
      case ExportType.GestureQuiz:
        return this.gestureQuizCsvBuilder.buildFromRows(rows);
      default:
        throw new Error(`Unsupported export type: ${exportType}`);
    }
  }

  private buildCsvStringForExportTypeFromCsvContent(exportType: ExportType, csvContent: string): string {
    switch (exportType) {
      case ExportType.GimKit:
        return this.gimKitCsvBuilder.buildFromCsvContent(csvContent);
      case ExportType.Blooket:
        return this.blooketCsvBuilder.buildFromCsvContent(csvContent);
      case ExportType.Wayground:
        return this.waygroundCsvBuilder.buildFromCsvContent(csvContent);
      case ExportType.Kahoot:
        return this.kahootCsvBuilder.buildFromCsvContent(csvContent);
      case ExportType.GestureQuiz:
        return this.gestureQuizCsvBuilder.buildFromCsvContent(csvContent);
      default:
        throw new Error(`Unsupported export type: ${exportType}`);
    }
  }

  public downloadBlob(filename: string, blob: Blob) {
    const link = document.createElement('a');
    const url = URL.createObjectURL(blob);
    link.href = url;
    link.download = filename;
    link.click();
    URL.revokeObjectURL(url);
  }

  private buildFile(filename: string, csvResult: string, exportType: ExportType, download: boolean): ExportedFile {
    switch (exportType) {
      case ExportType.Wayground: {
        const xlsx = FileExportService.buildXlsx(csvResult);
        const xlsxName = filename.replace(/\.csv$/i, '') + '.xlsx';
        if (download) this.downloadXlsx(xlsxName, xlsx);
        return {
          fileName: xlsxName,
          xlsx
        };
      }
      case ExportType.Kahoot: {
        const rows = parseCsvRows(csvResult);
        const xlsxName = filename.replace(/\.csv$/i, '') + '.xlsx';
        const xlsx = FileExportService.buildKahootXlsx(rows);
        if (download) this.downloadXlsx(xlsxName, xlsx);
        return {
          fileName: xlsxName,
          tooLong: rows.slice(KAHOOT_HEADER_ROWS).filter(isTooLongForKahoot).length,
          xlsx
        };
      }
      case ExportType.GimKit: {
        if (download) this.downloadBlob(filename, new Blob([csvResult], { type: 'text/csv;charset=utf-8' }));
        return {
          fileName: filename,
          csv: new TextEncoder().encode(csvResult)
        };
      }
      case ExportType.Blooket:
      case ExportType.GestureQuiz:
      default:
        if (download) this.downloadBlob(filename, new Blob([csvResult], { type: 'text/csv;charset=utf-8' }));
        return { fileName: filename };
    }
  }
}
