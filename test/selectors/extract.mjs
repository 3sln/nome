// Turns WPT's selectors.js into JSON, so the harness needs no JavaScript.
//
// The file is plain object literals guarded by `var` declarations, so it is
// evaluated rather than parsed -- and it is evaluated HERE, once, with the
// result committed. A gate that needed node to run would be a gate that
// breaks on a machine without it.
import { readFileSync, writeFileSync } from 'node:fs';
const src = readFileSync('selectors.js', 'utf8');
const sandbox = {};
const fn = new Function(src + '; return {invalidSelectors, validSelectors};');
const { invalidSelectors, validSelectors } = fn();
writeFileSync('selectors.json', JSON.stringify({
  invalid: invalidSelectors.map(s => ({ name: s.name, selector: s.selector })),
  valid: validSelectors.map(s => ({
    name: s.name, selector: s.selector, expect: s.expect,
    exclude: s.exclude || [], level: s.level, testType: s.testType,
  })),
}, null, 1));
console.log(invalidSelectors.length, 'invalid,', validSelectors.length, 'valid');
