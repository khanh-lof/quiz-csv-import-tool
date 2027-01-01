import { Injectable } from '@angular/core';
import { BlooketCsvBuilder } from './blooket-csv-builder';

// The rows of Kahoot's official template (KahootQuizTemplate.xlsx), which are Blooket's: number, question, 4 answers,
// seconds, correct answer. The importer reads them by place: the header is the sheet's row 8 and the questions start on
// row 9, so the rows above the header must stay.
@Injectable({
  providedIn: 'root',
})
export class KahootCsvBuilder extends BlooketCsvBuilder {
  protected override readonly CsvHeader = ',,,,,,,\n' +
    ',Quiz template,,,,,,\n' +
    ',,,,,,,\n'.repeat(5) +
    ',Question - max 95 characters,Answer 1 - max 60 characters,Answer 2 - max 60 characters,Answer 3 - max 60 characters,' +
    'Answer 4 - max 60 characters,"Time limit (sec) - 5,10,20,30,60,90 or 120 secs",Correct answer(s) - choose at least one';
}
