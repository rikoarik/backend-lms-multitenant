# Code style

## Line length

**120 columns is the maximum. Aim for 100 where the code reads naturally.** The
100-column target leaves room for indentation and side-by-side reviews. The
120-column ceiling avoids excessive wrapping of typed signatures and JSX.

- Put JSX props, object fields, or call arguments on separate lines when the
  line no longer reads comfortably. Break SQL at clause boundaries and keep
  query parameters and clauses unchanged.
- Wrap long conditions at logical operators. Extract a named predicate only
  when the name makes the rule clearer. Do not abbreviate meaningful names or
  split a function solely to meet a line count.
- Do not change runtime strings just to shorten a line. Where useful, move a
  literal into a named value or split it without changing its contents.

## Enforcement

`npm run guard:lines` also runs from `npm run verify:static` and `npm run verify`,
alongside `npm run guard:lines:test` for the guard itself.
It checks authored Go, JS/TS (including JSX/TSX), CSS, shell and Dart source
under `backend/`, `frontend/`, `shared/` and `tools/`, including tests. Tabs
advance to the next four-column stop. Each other Unicode code point counts as
one column. URLs and comments count toward the limit.

The guard excludes hidden and build output directories, local promo renders,
translation catalogs, and generated files identified by their headers or
explicit paths. Applied `.sql` migrations, contract YAML, data files and docs
are outside this source-code check. SQL inside Go strings is checked.

### Existing long lines

`tools/line-length-baseline.json` records the contents of existing violations
as fingerprints scoped to each file, including the number of occurrences. An
unchanged line can move within its file. Changing it, copying it an extra time,
or moving it to another file does not carry the exemption over.

When a legacy line is removed or shortened, run
`npm run guard:lines -- --prune` and include the reduced baseline in the same
change. Pruning refuses to write if there are new violations. Do not add a
new violation or regenerate the baseline to make a change pass.
`npm run guard:lines -- --inventory` prints the baseline for the current tree;
use it to inspect debt or rebuild the file after an approved bulk change, never
to absorb a violation introduced by the change under review.
