// The most characters Kahoot's importer takes, as its own template states them. Keep in step with KahootMaxQuestion
// and KahootMaxAnswer in Server/internal/csvgen/options.go.
export const KAHOOT_MAX_QUESTION = 95;
export const KAHOOT_MAX_ANSWER = 60;

// A row of Kahoot's template: question number, question, answers 1 to 4, time limit, correct answer(s).
export const KAHOOT_COLUMNS = ['Question #', 'Question', 'Answer 1', 'Answer 2', 'Answer 3', 'Answer 4', 'Time limit (sec)', 'Correct answer(s)'];

// Whether Kahoot would refuse the question: its text or one of its answers is too long.
export function isTooLongForKahoot(row: readonly string[]): boolean {
  const [, question = '', ...rest] = row;
  return [...question].length > KAHOOT_MAX_QUESTION
    || rest.slice(0, 4).some(answer => [...answer].length > KAHOOT_MAX_ANSWER);
}
