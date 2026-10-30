import { App, MarkdownView } from 'obsidian';

export interface CaretRect {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

export interface CaretAnchor {
  readonly rect: CaretRect;
  readonly clip: CaretRect;
}

interface CodeMirrorView {
  readonly hasFocus: boolean;
  coordsAtPos(offset: number): CaretRect | null;
  readonly scrollDOM: HTMLElement;
}

interface EditorWithCodeMirror {
  getCursor(): { line: number; ch: number };
  posToOffset(pos: { line: number; ch: number }): number;
  cm?: CodeMirrorView;
}

interface ContentWithCodeMirror {
  cmView?: {
    view?: CodeMirrorView;
  };
}

function isFiniteRect(rect: CaretRect): boolean {
  return (
    Number.isFinite(rect.left) &&
    Number.isFinite(rect.top) &&
    Number.isFinite(rect.right) &&
    Number.isFinite(rect.bottom)
  );
}

export function readCaretAnchor(app: App): CaretAnchor | null {
  try {
    if (!app.workspace || typeof app.workspace.getActiveViewOfType !== 'function') {
      return null;
    }

    const view = app.workspace.getActiveViewOfType(MarkdownView);
    if (!view || view.getMode() !== 'source') {
      return null;
    }

    const editor = view.editor as unknown as EditorWithCodeMirror;
    if (typeof editor.getCursor !== 'function' || typeof editor.posToOffset !== 'function') {
      return null;
    }

    const contentEl = view.containerEl.querySelector('.cm-content') as unknown as
      | ContentWithCodeMirror
      | null;
    const cm = editor.cm ?? contentEl?.cmView?.view;
    if (
      !cm ||
      typeof cm.coordsAtPos !== 'function' ||
      !cm.scrollDOM ||
      typeof cm.scrollDOM.getBoundingClientRect !== 'function' ||
      !cm.hasFocus
    ) {
      return null;
    }

    const offset = editor.posToOffset(editor.getCursor());
    const caret = cm.coordsAtPos(offset);
    if (!caret || !isFiniteRect(caret)) {
      return null;
    }

    const viewport = cm.scrollDOM.getBoundingClientRect();
    const container = view.containerEl.getBoundingClientRect();
    const clip: CaretRect = {
      left: Math.max(viewport.left, container.left, 0),
      top: Math.max(viewport.top, container.top, 0),
      right: Math.min(viewport.right, container.right, window.innerWidth),
      bottom: Math.min(viewport.bottom, container.bottom, window.innerHeight),
    };

    if (!isFiniteRect(clip) || clip.right <= clip.left || clip.bottom <= clip.top) {
      return null;
    }

    if (
      caret.right < clip.left ||
      caret.left > clip.right ||
      caret.bottom < clip.top ||
      caret.top > clip.bottom
    ) {
      return null;
    }

    return { rect: caret, clip };
  } catch {
    return null;
  }
}
