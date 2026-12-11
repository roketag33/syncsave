// The screens under the panel (E05-REQ-39, E05-REQ-40): at most two levels
// below it; B goes up one level and does nothing on the panel itself.

/** The deepest level under the panel. */
export const maxDepth = 2;

export class Navigation<T> {
  private readonly stack: T[] = [];

  /** 0 on the panel. */
  get depth(): number {
    return this.stack.length;
  }

  /** The screen shown, undefined on the panel. */
  get top(): T | undefined {
    return this.stack[this.stack.length - 1];
  }

  /** Opens a screen one level down; refused (false) below the second level. */
  push(screen: T): boolean {
    if (this.stack.length >= maxDepth) return false;
    this.stack.push(screen);
    return true;
  }

  /** B: up one level; false on the panel, where nothing happens. */
  back(): boolean {
    return this.stack.pop() !== undefined;
  }

  /** Back to the panel. */
  reset(): void {
    this.stack.length = 0;
  }
}
