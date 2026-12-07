import { ChangeDetectionStrategy, Component, computed, ElementRef, inject, input, viewChild } from '@angular/core';
import { NzButtonComponent } from 'ng-zorro-antd/button';
import { NzIconDirective } from 'ng-zorro-antd/icon';
import { NzInputDirective } from 'ng-zorro-antd/input';
import { NzNotificationService } from 'ng-zorro-antd/notification';
import { NzQRCodeComponent } from 'ng-zorro-antd/qr-code';
import { MessagePipe, Messages } from '../../../i18n/messages';
import { shareUrl } from '../../../models/assignment';
import { copyShareLink } from '../../../services/copy-share-link';

// What a teacher hands to the students: the link of an assignment to copy, its code, and a QR code of the
// link for a phone or a projector. Compact, so it fits in a dialog and on the leaderboard page.
@Component({
  selector: 'kt-quiz-share-link',
  imports: [MessagePipe, NzButtonComponent, NzIconDirective, NzInputDirective, NzQRCodeComponent],
  templateUrl: './share-link.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './share-link.css',
})
export class ShareLink {
  readonly code = input.required<string>();
  readonly qrSize = input(180);

  protected readonly url = computed(() => shareUrl(this.code()));
  // The logo mark in the middle covers about a fifth of the code's width, which level H's error correction
  // (30% of the modules recoverable) reads through.
  protected readonly iconSize = computed(() => Math.round(this.qrSize() * 0.22));

  private readonly notificationService = inject(NzNotificationService);
  private readonly messages = inject(Messages);
  private readonly linkInput = viewChild.required<ElementRef<HTMLInputElement>>('linkInput');

  protected selectLink(): void {
    this.linkInput().nativeElement.select();
  }

  protected async copy(): Promise<void> {
    if (!await copyShareLink(this.notificationService, this.messages, this.code(), this.messages.get('assignments.share.fallbackManual'))) {
      this.selectLink();
    }
  }
}
