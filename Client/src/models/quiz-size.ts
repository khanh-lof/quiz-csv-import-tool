import { ExportType } from './export-type';

// Keep in step with MinQuestionCount and MaxQuestionCount in Server/internal/csvgen/options.go.
export const QUESTION_COUNT_MIN = 10;
export const QUESTION_COUNT_MAX = 50;

export function takesQuestionCount(exportType: ExportType | null): boolean {
  return exportType === ExportType.GimKit || exportType === ExportType.Blooket || exportType === ExportType.Wayground
    || exportType === ExportType.Kahoot;
}

// Null, the server's own size, unless the value is an integer within the range.
export function questionCountOf(value: unknown): number | null {
  return typeof value === 'number' && Number.isInteger(value)
  && value >= QUESTION_COUNT_MIN && value <= QUESTION_COUNT_MAX
    ? value
    : null;
}
