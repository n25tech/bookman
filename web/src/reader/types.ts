import type { Position } from '../lib/progress';

export interface ViewerApi {
  goTo(page: number, offset?: number): Promise<void>;
  next(): void;
  prev(): void;
  /** Scroll by one screen (PDF) or turn the page (comics). */
  pageDown(): void;
  pageUp(): void;
}

export type { Position };
