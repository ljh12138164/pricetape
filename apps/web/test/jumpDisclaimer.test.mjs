import test from "node:test";
import assert from "node:assert/strict";
import {
  isJumpDisclaimerSkipped,
  localDateKey,
  parseOutboundTarget,
  SKIP_JUMP_DISCLAIMER_KEY,
  skipJumpDisclaimerToday,
} from "../src/lib/jumpDisclaimer.ts";

function memoryStorage() {
  const map = new Map();
  return {
    getItem(key) {
      return map.has(key) ? map.get(key) : null;
    },
    setItem(key, value) {
      map.set(key, String(value));
    },
  };
}

test("skip-today flag matches only the same local calendar day", () => {
  const storage = memoryStorage();
  const today = new Date(2026, 11, 26, 20, 15, 0);
  const laterToday = new Date(2026, 11, 26, 23, 59, 0);
  const tomorrow = new Date(2026, 11, 27, 0, 1, 0);

  assert.equal(localDateKey(today), "2026-12-26");
  assert.equal(isJumpDisclaimerSkipped(storage, today), false);

  skipJumpDisclaimerToday(storage, today);
  assert.equal(storage.getItem(SKIP_JUMP_DISCLAIMER_KEY), "2026-12-26");
  assert.equal(isJumpDisclaimerSkipped(storage, laterToday), true);
  assert.equal(isJumpDisclaimerSkipped(storage, tomorrow), false);
});

test("storage errors fail open without throwing", () => {
  const broken = {
    getItem() {
      throw new Error("blocked");
    },
    setItem() {
      throw new Error("quota");
    },
  };
  assert.equal(isJumpDisclaimerSkipped(broken), false);
  assert.doesNotThrow(() => skipJumpDisclaimerToday(broken));
});

test("parseOutboundTarget accepts http/https URLs and rejects unsafe schemes", () => {
  assert.deepEqual(
    parseOutboundTarget("https://www.16688.store/goods/G67076955?ref=1"),
    { href: "https://www.16688.store/goods/G67076955?ref=1", host: "www.16688.store" },
  );
  assert.deepEqual(parseOutboundTarget("http://shop.example.com/item/1"), {
    href: "http://shop.example.com/item/1",
    host: "shop.example.com",
  });
  for (const bad of ["javascript:alert(1)", "data:text/html,hi", "", "not a url", "ftp://example.com/a"]) {
    assert.deepEqual(parseOutboundTarget(bad), { href: "", host: "" }, bad);
  }
});
