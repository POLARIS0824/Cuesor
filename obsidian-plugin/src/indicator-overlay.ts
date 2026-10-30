import { App, EventRef } from 'obsidian';
import { CaretAnchor, readCaretAnchor } from './caret-geometry';
import {
  computeIndicatorView,
  IndicatorCornerView,
  IndicatorDotView,
  IndicatorLabelView,
  IndicatorView,
} from './indicator-view';
import { StateSnapshot, StateStore } from './state-store';
import { ImeMode } from './types';

export class IndicatorOverlay {
  private readonly app: App;
  private readonly store: StateStore;
  private snapshot: StateSnapshot | null = null;
  private dotEl: HTMLDivElement | null = null;
  private labelEl: HTMLDivElement | null = null;
  private cornerEl: HTMLDivElement | null = null;

  private lastKnownMode: ImeMode | null = null;
  private lastModeChangeAt: number | null = null;
  private lastKeystrokeAt: number | null = null;
  private composing = false;

  private frame: number | null = null;
  private timer: number | null = null;
  private destroyed = false;
  private initialized = false;
  private readonly workspaceRefs: EventRef[] = [];

  constructor(app: App, store: StateStore) {
    this.app = app;
    this.store = store;
  }

  public initialize(): void {
    if (this.initialized || this.destroyed) {
      return;
    }
    this.initialized = true;
    this.createElements();
    this.attachListeners();
  }

  public render(snapshot: StateSnapshot): void {
    if (this.destroyed) {
      return;
    }

    this.snapshot = snapshot;
    const connected = snapshot.bridgeConnected && snapshot.mode !== 'unknown';

    if (!connected) {
      this.lastKnownMode = null;
      this.lastModeChangeAt = null;
    } else if (this.lastKnownMode === null) {
      this.lastKnownMode = snapshot.mode;
    } else if (snapshot.mode !== this.lastKnownMode) {
      this.lastKnownMode = snapshot.mode;
      this.lastModeChangeAt = Date.now();
    }

    this.requestUpdate();
  }

  public destroy(): void {
    this.destroyed = true;

    if (this.frame !== null) {
      window.cancelAnimationFrame(this.frame);
      this.frame = null;
    }
    if (this.timer !== null) {
      window.clearTimeout(this.timer);
      this.timer = null;
    }

    document.removeEventListener('scroll', this.onGeometryChange, true);
    document.removeEventListener('selectionchange', this.onGeometryChange);
    document.removeEventListener('keydown', this.onKeyDown, true);
    document.removeEventListener('compositionstart', this.onCompositionStart, true);
    document.removeEventListener('compositionend', this.onCompositionEnd, true);
    document.removeEventListener('focusin', this.onGeometryChange);
    document.removeEventListener('focusout', this.onGeometryChange);
    window.removeEventListener('resize', this.onGeometryChange);
    window.removeEventListener('blur', this.onWindowBlur);
    window.removeEventListener('focus', this.onGeometryChange);

    for (const ref of this.workspaceRefs) {
      this.app.workspace.offref(ref);
    }
    this.workspaceRefs.length = 0;

    for (const el of [this.dotEl, this.labelEl, this.cornerEl]) {
      if (el?.parentNode) {
        el.parentNode.removeChild(el);
      }
    }
    this.dotEl = null;
    this.labelEl = null;
    this.cornerEl = null;
    this.snapshot = null;
  }

  private createElements(): void {
    this.dotEl = document.createElement('div');
    this.dotEl.id = 'cuesor-ime-dot';
    this.dotEl.setAttribute('aria-hidden', 'true');
    this.dotEl.setAttribute('data-mode', 'en');
    this.dotEl.setAttribute('data-shape', 'circle');
    this.dotEl.setAttribute('data-visible', 'false');
    this.dotEl.style.display = 'none';
    document.body.appendChild(this.dotEl);

    this.labelEl = document.createElement('div');
    this.labelEl.id = 'cuesor-ime-label';
    this.labelEl.setAttribute('aria-hidden', 'true');
    this.labelEl.setAttribute('data-mode', 'en');
    this.labelEl.setAttribute('data-visible', 'false');
    this.labelEl.style.display = 'none';
    document.body.appendChild(this.labelEl);

    this.cornerEl = document.createElement('div');
    this.cornerEl.id = 'cuesor-ime-corner';
    this.cornerEl.setAttribute('aria-hidden', 'true');
    this.cornerEl.setAttribute('data-mode', 'en');
    this.cornerEl.setAttribute('data-visible', 'false');
    this.cornerEl.style.display = 'none';
    document.body.appendChild(this.cornerEl);
  }

  private attachListeners(): void {
    document.addEventListener('scroll', this.onGeometryChange, true);
    document.addEventListener('selectionchange', this.onGeometryChange);
    document.addEventListener('keydown', this.onKeyDown, true);
    document.addEventListener('compositionstart', this.onCompositionStart, true);
    document.addEventListener('compositionend', this.onCompositionEnd, true);
    document.addEventListener('focusin', this.onGeometryChange);
    document.addEventListener('focusout', this.onGeometryChange);
    window.addEventListener('resize', this.onGeometryChange);
    window.addEventListener('blur', this.onWindowBlur);
    window.addEventListener('focus', this.onGeometryChange);

    this.workspaceRefs.push(
      this.app.workspace.on('active-leaf-change', this.onLeafChange),
      this.app.workspace.on('editor-change', this.onGeometryChange)
    );
  }

  private readonly onGeometryChange = (): void => {
    this.requestUpdate();
  };

  private readonly onKeyDown = (event: KeyboardEvent): void => {
    if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey) {
      return;
    }
    const typingKey =
      event.key.length === 1 ||
      event.key === 'Backspace' ||
      event.key === 'Delete' ||
      event.key === 'Enter';
    if (!typingKey || !this.isEditorEvent(event)) {
      return;
    }
    this.lastKeystrokeAt = Date.now();
    this.requestUpdate();
  };

  private readonly onCompositionStart = (event: CompositionEvent): void => {
    if (!this.isEditorEvent(event)) {
      return;
    }
    this.composing = true;
    this.requestUpdate();
  };

  private readonly onCompositionEnd = (event: CompositionEvent): void => {
    if (!this.isEditorEvent(event)) {
      return;
    }
    this.composing = false;
    this.requestUpdate();
  };

  private readonly onWindowBlur = (): void => {
    this.composing = false;
    this.requestUpdate();
  };

  private readonly onLeafChange = (): void => {
    this.composing = false;
    this.requestUpdate();
  };

  private isEditorEvent(event: Event): boolean {
    const target = event.target;
    return target instanceof Element && target.closest('.cm-content') !== null;
  }

  private requestUpdate(): void {
    if (this.destroyed || this.frame !== null) {
      return;
    }
    this.frame = window.requestAnimationFrame(() => {
      this.frame = null;
      if (this.destroyed) {
        return;
      }
      this.update();
    });
  }

  private update(): void {
    if (!this.snapshot) {
      return;
    }

    const anchor: CaretAnchor | null = readCaretAnchor(this.app);
    const mode: ImeMode = this.snapshot.bridgeConnected ? this.snapshot.mode : 'unknown';
    const view = computeIndicatorView({
      mode,
      anchor,
      windowFocused: document.hasFocus(),
      composing: this.composing,
      now: Date.now(),
      lastModeChangeAt: this.lastModeChangeAt,
      lastKeystrokeAt: this.lastKeystrokeAt,
      settings: this.snapshot.settings,
      colors: this.store.getEffectiveColors(),
    });

    this.apply(view, mode);
    this.scheduleTimer(view.nextDeadlineAt);
  }

  private apply(view: IndicatorView, mode: ImeMode): void {
    const activeMode = mode === 'zh' || mode === 'en' ? mode : null;

    if (activeMode && view.dot) {
      this.showDot(view.dot, activeMode);
    } else {
      this.hide(this.dotEl);
    }

    if (activeMode && view.label) {
      this.showLabel(view.label, activeMode);
    } else {
      this.hide(this.labelEl);
    }

    if (activeMode && view.corner) {
      this.showCorner(view.corner, activeMode);
    } else {
      this.hide(this.cornerEl);
    }
  }

  private showDot(dot: IndicatorDotView, mode: 'zh' | 'en'): void {
    const el = this.dotEl;
    if (!el) {
      return;
    }

    el.setAttribute('data-mode', mode);
    el.setAttribute('data-shape', dot.shape);
    el.style.left = `${Math.round(dot.x)}px`;
    el.style.top = `${Math.round(dot.y)}px`;
    el.style.width = `${dot.size}px`;
    el.style.height = `${dot.size}px`;
    el.style.backgroundColor = dot.color;
    el.style.opacity = String(dot.opacity);
    this.reveal(el, false);
  }

  private showLabel(label: IndicatorLabelView, mode: 'zh' | 'en'): void {
    const el = this.labelEl;
    if (!el) {
      return;
    }

    el.textContent = label.text;
    el.setAttribute('data-mode', mode);
    el.style.left = `${Math.round(label.x)}px`;
    el.style.top = `${Math.round(label.y)}px`;
    el.style.backgroundColor = label.color;
    this.reveal(el, true);
  }

  private showCorner(corner: IndicatorCornerView, mode: 'zh' | 'en'): void {
    const el = this.cornerEl;
    if (!el) {
      return;
    }

    el.textContent = corner.text;
    el.setAttribute('data-mode', mode);
    el.style.backgroundColor = corner.color;
    this.reveal(el, true);
  }

  private reveal(el: HTMLElement, fade: boolean): void {
    const wasVisible = el.getAttribute('data-visible') === 'true';
    el.setAttribute('data-visible', 'true');
    el.style.display = 'block';

    if (fade) {
      if (!wasVisible) {
        el.classList.remove('is-visible');
        // Reflow between removing and adding the class so a repeated switch replays the fade.
        void el.offsetWidth;
      }
      el.classList.add('is-visible');
    }
  }

  private hide(el: HTMLElement | null): void {
    if (!el || el.getAttribute('data-visible') === 'false') {
      return;
    }
    el.setAttribute('data-visible', 'false');
    el.style.display = 'none';
    el.classList.remove('is-visible');
  }

  private scheduleTimer(deadline: number | null): void {
    if (this.timer !== null) {
      window.clearTimeout(this.timer);
      this.timer = null;
    }
    if (deadline === null) {
      return;
    }

    const delay = Math.max(0, deadline - Date.now());
    this.timer = window.setTimeout(() => {
      this.timer = null;
      if (this.destroyed) {
        return;
      }
      this.requestUpdate();
    }, delay + 1);
  }
}
