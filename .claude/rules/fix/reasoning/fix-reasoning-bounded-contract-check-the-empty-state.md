---
description: Code whose result must stay within a range is checked on empty input, full input and both bounds — never only the nominal case
trigger: always_on
---

# RULE: A bounded contract is checked on the EMPTY state and at both bounds — never only the nominal case

## Rule

Before shipping code whose result must stay **within a range** — page number, offset, retry count, quota, position in a list:

1. **Walk through the boundary cases by hand**: **empty** input, **full** input, and one step on each side of each bound. Write the expected result for each before coding. Most of these contracts break on the empty case, never on the nominal one.
2. **Bound explicitly on the data you answer for**, rather than relying on an assumed invariant between two independent lengths (the `Content-Length` announced vs the bytes read, the `limit` asked vs the rows that exist).
3. **Write the boundary test, watch it fail on the faulty code, then keep it.**

### A range written in words copies the computed endpoints

1. **When a range goes into prose** (a page, a rule, a doc comment, `openapi.yaml`), **write its endpoints as numbers, taken from the values computed or tested**, with the edge that is excluded named: "`limit` from 1 to 100; 0 and 101 are refused", not "a reasonable page size".
2. **Reread the sentence against the boundary test**: each endpoint in the text matches a case of the test, and the excluded value is in neither.

### A guard is tested where it changes the result

1. **Before writing the test of a guard such as `max(0, n-1)` or `min(limit, 100)`, compute the guarded and the unguarded value at each candidate input.** The test uses an input where they differ: `n = 0` for `max(0, n-1)`, never `n = 1`, where both give 0.
2. **Find the smallest and largest values the callers really pass**, by reading them.

## Example

- ❌ **Before (wrong)**: the run history endpoint tested with a page of 20 runs out of 50 only → `?offset=50` on a workflow with exactly 50 runs answers 500.
- ✅ **After (right)**: tests with 0 runs, 1 run, exactly one page, one page plus one, and an offset past the end; each answers 200 with the right items, test verified red on the old version.
