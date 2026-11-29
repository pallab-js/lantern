// Keyboard shortcut registry. Handlers are registered by features on mount.
// Phase 0 ships the plumbing (Ctrl/Cmd-K command palette hook) without a palette.

type Handler = () => void;

const handlers = new Map<string, Handler>();

export function registerHotkey(combo: string, handler: Handler): () => void {
  handlers.set(combo, handler);
  return () => handlers.delete(combo);
}

function comboFromEvent(e: KeyboardEvent): string {
  const parts: string[] = [];
  if (e.ctrlKey || e.metaKey) parts.push("mod");
  if (e.shiftKey) parts.push("shift");
  parts.push(e.key.toLowerCase());
  return parts.join("+");
}

export function installHotkeyListener(): () => void {
  const onKey = (e: KeyboardEvent) => {
    const handler = handlers.get(comboFromEvent(e));
    if (handler) {
      e.preventDefault();
      handler();
    }
  };
  window.addEventListener("keydown", onKey);
  return () => window.removeEventListener("keydown", onKey);
}