import { Injectable } from '@angular/core';
import { Utils } from '../utils';
import { QuestionDefinition } from '../models/question-definition';
import { CsvBuilderBase } from './csv-builder-base';

@Injectable({
  providedIn: 'root',
})
export class BlooketCsvBuilder extends CsvBuilderBase {
  protected override readonly CsvHeader: string = '"Blooket\n' +
    'Import Template",,,,,,,\n' +
    'Question #,Question Text,Answer 1,Answer 2,Answer 3,Answer 4,Time Limit (sec),Correct Answer(s)';
  private separator = ',';

  public buildFromRows(rows: QuestionDefinition[]) {
    let csvResult = this.CsvHeader;

    csvResult += '\n' +
      rows
        .map(row => {
            const possibleIncorrectAnswer = rows.filter(x => x.question !== row.question);
            const cells = [rows.indexOf(row) + 1, row.question];
            const answers = Utils.shuffle(this.fillWithOtherAnswers([row.answer], 4, possibleIncorrectAnswer));
            return cells.concat([...answers, 20, (answers.indexOf(row.answer) + 1).toString()]).map(x => Utils.escapeCsvField(x)).join(this.separator);
          }
        )
        .join('\n');
    return csvResult;
  }
}
