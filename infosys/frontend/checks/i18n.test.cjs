const assert = require("node:assert/strict");
const { test } = require("node:test");
const { dictionary, checkSources } = require("./i18n-audit.cjs");

test("Hindi and Kannada have complete key parity for localized strings", () => {
  const locales = dictionary();
  const english = locales.get("en");
  assert.ok(english?.size);
  for (const lang of ["hi", "kn"]) {
    const entries = locales.get(lang);
    assert.deepEqual([...entries.keys()].sort(), [...english.keys()].sort());
    for (const [key, value] of entries) assert.ok(value.trim(), `${lang}.${key} is empty`);
  }
  for (const key of checkSources().references) assert.ok(english.has(key), `Missing translation: ${key}`);
});
