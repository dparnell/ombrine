# js/regexp — status and known gaps

## Implemented
- Full ES2024 pattern grammar, plus ES2025 duplicate named groups (only allowed
  in different alternatives) and pattern modifiers `(?ims-ims:...)`.
- Annex B web-compat syntax in non-unicode mode: lone `]`, `{`, `}`; `a{`, `a{,5}`
  as literals; legacy octal escapes; `\8`, `\9`; `\c` quirks inside and outside
  classes; identity escapes; `\k` as a literal when the pattern has no named
  groups; `[\d-z]`; quantified lookaheads.
- u-mode: matching by code point, `\u{...}`, combined `\uD83D\uDE00`, a lastIndex
  that falls inside a surrogate pair moves back to the pair start (as V8 does),
  and backreferences/literals never split a pair.
- v-mode: nested classes, `&&`, `--`, `\q{...}`, folded set arithmetic under `i`
  (MaybeSimpleCaseFolding and CharacterComplement over the folded universe), and
  properties of strings.
- Canonicalize: simple case folding in u/v mode; toUppercase in legacy mode,
  using the SpecialCasing multi-character exception list.
- `\p{...}`: General_Category, Script, Script_Extensions, and all binary
  properties in the spec table.
- Backtracking VM with an explicit backtrack/undo stack (no Go recursion that
  grows with input length). Atomic lookarounds. Lookbehind runs right-to-left.
  Spec empty-check and per-iteration capture reset.
- Limits: step budget (`SetStepLimit`, `DefaultStepLimit` = 200M, about 1 s),
  interrupt hook (`SetInterrupt`), `ExecContext`, backtrack-stack bound
  (`SetStackLimit`, `DefaultStackLimit` = 8M entries, about 128 MB), nesting
  depth 500, program size 2M instructions.
- Scan acceleration: literal prefix search, first-code-unit set filter,
  `^`-anchored early exit, and follow-char skipping when a greedy
  single-character loop gives back characters.

## Known gaps
- Unicode data versions are mixed. gc, sc and most binary properties come from
  Go's `unicode` package (Unicode 17). Emoji*, Extended_Pictographic,
  Bidi_Mirrored, Case_Ignorable, Default_Ignorable_Code_Point, Changes_When_*,
  the XID_* adjustments and the Script_Extensions deltas come from UCD 15.0
  (generated from Perl's unicore into `unicode_tables.go`). Characters added in
  Unicode 16/17 may be missing from those properties.
- Properties of strings (v-mode) are reconstructed because emoji-sequences.txt
  and emoji-zwj-sequences.txt are not available offline:
  - Emoji_Keycap_Sequence and RGI_Emoji_Tag_Sequence are exact.
  - RGI_Emoji_Flag_Sequence is the ISO 3166 list plus AC CP CQ DG EA EU IC TA
    UN XK.
  - RGI_Emoji_Modifier_Sequence is every Emoji_Modifier_Base character times
    the 5 modifiers.
  - Basic_Emoji is derived from Emoji_Presentation and Emoji+FE0F.
  - **RGI_Emoji_ZWJ_Sequence is empty.**
  Regenerating these from the real UCD files would fix them.
- scf (simple case folding) is derived from Go's SimpleFold orbits with a small
  rule set (`casefold.go`). TestScfConsistency checks it against known values.
- Error messages approximate V8's wording. They are not guaranteed to be
  identical.
- Performance: no memoization or linear-time fallback, so pathological patterns
  hit the step limit. No Boyer-Moore. Patterns like `(\w+)\s+cat` on large text
  run at about 15 MB/s.
- No `RegExp.escape` / `lastIndex` / `flags` / `source` escaping. Those belong to
  the JS engine's RegExp builtin.

## Notes for the JS engine (package js)
- `*SyntaxError` → throw SyntaxError with `err.Error()`. Its text is
  "Invalid regular expression: /src/flags: reason".
- `ErrStepLimit`, `ErrBacktrackLimit`, `ErrInterrupted` and `ErrInputTooLong`
  come from `ExecErr`/`ExecContext`. The engine should probably throw an
  uncatchable interrupt or a RangeError. `Exec` returns nil for these.
- Groups object: iterate `re.NamedGroups()` (source order) and use
  `m.Names[name]` to find the group index. A group that did not participate has
  `Indices[g] == [-1,-1]`, which means undefined.
- In u/v mode, use `Indices[0][0]` as the match index rather than lastIndex,
  because a lastIndex inside a surrogate pair is moved back one unit.
- `SetStepLimit`, `SetInterrupt` and `SetStackLimit` mutate the Regexp. Call them
  before sharing it across goroutines.
