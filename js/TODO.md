# js — known gaps and follow-ups

The engine: lexer → parser (AST with positions) → scope analysis →
bytecode compiler → stack VM. Conformance is checked by `js/testdata/*.js`;
the expected `.out` files were generated with Node 20, plus small polyfills
for ES2024/2025 methods that Node 20 lacks. The test suite also includes the
hardening tests in `hardening_test.go`.

## Missing features
- **Intl** is not implemented.
  - The `toLocale*String`, `localeCompare` and `toLocale{Upper,Lower}Case`
    methods validate their `locales` argument (a malformed tag throws a
    RangeError), but otherwise ignore it.
  - Output uses fixed en-US formats. Collation uses the x/text/collate
    root locale.
- **Atomics** are missing. A `SharedArrayBuffer` constructor exists, but there
  is no cross-thread sharing, since a Runtime is single-threaded.
- **Explicit resource management** is not supported: no `using`,
  `await using`, `DisposableStack` or `Symbol.dispose`.
- **Other recent proposals** that are not done: `Math.sumPrecise`,
  `Uint8Array.fromBase64`/`toBase64`, and `Iterator.concat`.
- **Weak references are strong.**
  - `WeakMap`, `WeakSet` and `WeakRef` keep their keys and targets alive for
    the life of the Runtime.
  - `FinalizationRegistry` never calls its cleanup callbacks.
- **`caller` and `arguments` on functions.** Sloppy functions have no own
  `caller`/`arguments` properties, and `Function.prototype` has no poison-pill
  accessors (matching SpiderMonkey's observable shape for own keys).
- **Tail calls**: none (no engine ships them besides JSC).

## ES modules (`RunModule`, `ImportModule`, `SetModuleHost`)
- **Loading.**
  - Loading is synchronous through `ModuleHost`.
  - Import attributes (`with { type: "json" }`) are parsed but ignored, so
    there are no JSON or CSS modules.
- **Evaluation** is a simplified version of the spec's algorithm.
  - Modules run depth-first in post-order.
  - A module whose dependencies are all synchronous runs synchronously.
  - Pending top-level await in a dependency defers its dependents through
    promises.
  - Ordering between sibling async modules can differ from the spec in
    complex graphs that mix cycles and top-level await.
- **Direct eval and imports.** Direct `eval` inside a module cannot see
  *imported* bindings. Local module bindings are visible.
- **Failed loads and links.** A module whose load or link failed is not
  retried within the same Runtime: the cached error is returned.

## Semantics differences worth knowing
- **Math.** Math functions use Go's `math` package, which can differ from V8
  (fdlibm) in the last ulp.
  - The `**` operator and `Math.pow` with an integer exponent are computed
    correctly rounded.
- **Date.parse** is strict about out-of-range fields: `2020-02-30` is NaN,
  where V8 rolls it over. The legacy formats accepted are V8-like.
- **Error.prototype.stack** is an accessor returning
  `"Name: message\n    at fn (file:line:col)"` frames. It is captured when
  the error is constructed.
- **for-in over a Proxy** does not re-check `has` for each key while
  iterating (like V8).
- **Memory limit.** `SetMemoryLimit` measures the process-wide live Go heap.
  - The heap is sampled every 25 ms while script runs, and large allocations
    (strings, arrays, buffers, JSON) are charged up front.
  - With several Runtimes in one process, choose a process-wide budget.
  - The default is 1 GiB.

## Performance
- The interpreter runs at about 10–15 ns per simple opcode, with no JIT.
  fib(27) takes about 75 ms. On this machine, @babel/parser parses acorn
  (230 KB) in about 1 s.
- Inline caches cover:
  - own data properties;
  - data properties and getters found up to 4 levels down the prototype
    chain, validated by the identity and shape of each object on the path;
  - global bindings;
  - add-property shape transitions.
- Possible next steps:
  - keep `sp`/`stack` in locals inside `vm.run`;
  - give `Map`/`Set` string keys a cheaper hash than flattening ropes;
  - add a fast path for `"str" + number`;
  - call setters through the inline cache.

## Hardening: limits, and what is left (see `review_test.go`)
A hostile script must not crash or hang the process. The limits that
enforce this:
- **Go recursion.** A Go stack overflow is fatal, so every recursion that
  script controls is counted.
  - The parser counts nesting (`syntax.MaxDepth`, 1000), including nested
    function and class declarations, `new new …` and `a ** b ** …`.
  - The analyzer and compiler refuse trees deeper than `maxCompileDepth`
    (1200; the analyzer allows 4x). Operator, member and call chains are
    built in a loop by the parser, so this is what bounds them.
    **Compatibility gap:** `a + b + …` with more than about 1200 terms, or
    `else if` chains longer than 1000, are a SyntaxError. Real code rarely
    has them, but generated code can. Fixing it needs an iterative walk of
    left-deep chains in the analyzer and compiler.
  - Natives that walk nested values (JSON, `flat`, nested `join`, proxy
    chains) charge each level to the call depth (`enterNative`), so nesting
    walks inside callbacks cannot multiply their limits.
    `SetMaxCallDepth` is clamped to `MaxCallDepthLimit`.
  - `TestReviewRecursion` runs all of this with a 64 MB Go stack.
- **Memory.** One hostile Runtime can get the scripts of the *other*
  Runtimes in the process terminated, because the limit measures the
  process heap. Per-runtime accounting would be a large change.
  - The resident size can reach about twice the limit (garbage that the
    collector has not yet freed), and a single native call can overshoot by
    the size of its own result before the 25 ms sampler notices.
- **Regular expressions** are limited to 2^18 code units of source, 65535
  capturing groups and 1024 groups sharing one name.
- **BigInt** values are limited to 2^20 bits.
- Still slow but interruptible: `s = "x" + s` in a loop is quadratic (the
  rope is flattened on each prepend), as are thousands of labels on one
  statement.

Conformance bugs noticed during the review (no safety impact):
- `(function () { let x; { eval("var x") } })()` must be a SyntaxError.
- `%TypedArray%.prototype.slice` with a species result on the same buffer
  must copy byte by byte, front to back (overlap is observable).
- The completion value of `try { class B extends F {} }` leaks `null` when
  `F.prototype` is null.
- `toLowerCase` on strings longer than 64 KiB uses the streaming x/text
  transformer, whose handling of final sigma is correct; the whole-string
  `cases.Lower(...).String` used for short strings loses the context once
  its buffer grows (an x/text inconsistency), so the two can differ at
  position 513 of a long run of capital sigmas.

Cross-package (webapi): `console.*` goes through `js.Inspect`, which is now
bounded per value, but the console keeps no limit on the number or size of
messages: `for (;;) console.log("x".repeat(1e5))` is only stopped by the
time limit, and a top-level string argument is passed through whole.
