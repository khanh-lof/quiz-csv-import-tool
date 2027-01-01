import { ExportType } from './export-type';
import { QUESTION_COUNT_MAX, QUESTION_COUNT_MIN, questionCountOf, takesQuestionCount } from './quiz-size';

describe('quiz size', () => {
  it('keeps the limits the server enforces', () => {
    expect(QUESTION_COUNT_MIN).toBe(10);
    expect(QUESTION_COUNT_MAX).toBe(50);
  });

  it('belongs to the platforms a quiz is imported into', () => {
    expect(takesQuestionCount(ExportType.GimKit)).toBeTrue();
    expect(takesQuestionCount(ExportType.Blooket)).toBeTrue();
    expect(takesQuestionCount(ExportType.Wayground)).toBeTrue();
    expect(takesQuestionCount(ExportType.Kahoot)).toBeTrue();
    expect(takesQuestionCount(ExportType.GestureQuiz)).toBeFalse();
    expect(takesQuestionCount(ExportType.Radicals)).toBeFalse();
    expect(takesQuestionCount(null)).toBeFalse();
  });

  describe('questionCountOf', () => {
    it('keeps an integer within the range', () => {
      expect(questionCountOf(10)).toBe(10);
      expect(questionCountOf(25)).toBe(25);
      expect(questionCountOf(50)).toBe(50);
    });

    it('gives null, the server\'s size, for anything else', () => {
      for (const value of [9, 51, 0, -20, 12.5, NaN, '20', null, undefined, [], {}, true]) {
        expect(questionCountOf(value)).toBeNull();
      }
    });
  });
});
