import { afterNextRender, ChangeDetectorRef, Directive, inject } from '@angular/core';
import { NgControl } from '@angular/forms';
import { NzSegmentedComponent } from 'ng-zorro-antd/segmented';

// Every nz-segmented of the app, by its own selector: import it beside NzSegmentedComponent. Works around two bugs of
// ng-zorro 22.2.1 that make the thumb appear at the new option instead of sliding there; with no slide no transition
// ends, so the library also leaves the option unselected until the next change.
// - The thumb's start is measured when the form writes the value, before the options are laid out, so the first
//   change has none. Writing the same value again once they are rendered lets the segmented measure it.
// - On a change the library moves the thumb to the new option in an animation frame, expecting change detection to
//   have drawn it at the old one first; with coalesced change detection, which also waits for a frame, that order is
//   left to chance. Checking the segmented as soon as the library has handled the click or key settles it.
@Directive({
  selector: 'nz-segmented',
  host: {
    '(click)': 'drawThumb()',
    '(keydown)': 'drawThumb()',
  },
})
export class SegmentedThumb {
  private readonly changeDetector = inject(ChangeDetectorRef);

  constructor() {
    const segmented = inject(NzSegmentedComponent);
    const control = inject(NgControl, { self: true, optional: true });
    afterNextRender(() => {
      const value: unknown = control?.value;
      if (typeof value === 'string' || typeof value === 'number') {
        segmented.writeValue(value);
      }
    });
  }

  // The options' own listeners, on the labels inside, have run by the time the event bubbles here.
  protected drawThumb(): void {
    this.changeDetector.detectChanges();
  }
}
