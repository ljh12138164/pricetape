export const SKIP_JUMP_DISCLAIMER_KEY = "pricetape-skip-jump-risk-date";

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export function localDateKey(now: Date = new Date()): string {
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, "0");
  const d = String(now.getDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function defaultStorage(): StorageLike | null {
  try {
    return typeof localStorage !== "undefined" ? localStorage : null;
  } catch {
    return null;
  }
}

export function isJumpDisclaimerSkipped(
  storage: StorageLike | null = defaultStorage(),
  now: Date = new Date(),
): boolean {
  if (!storage) return false;
  try {
    return storage.getItem(SKIP_JUMP_DISCLAIMER_KEY) === localDateKey(now);
  } catch {
    return false;
  }
}

export function skipJumpDisclaimerToday(
  storage: StorageLike | null = defaultStorage(),
  now: Date = new Date(),
): void {
  if (!storage) return;
  try {
    storage.setItem(SKIP_JUMP_DISCLAIMER_KEY, localDateKey(now));
  } catch {
    // Ignore storage quota or private-mode failures.
  }
}

export function parseOutboundTarget(rawUrl: string): { href: string; host: string } {
  try {
    const u = new URL(rawUrl);
    if (u.protocol !== "http:" && u.protocol !== "https:") {
      return { href: "", host: "" };
    }
    return { href: u.toString(), host: u.hostname };
  } catch {
    return { href: "", host: "" };
  }
}
