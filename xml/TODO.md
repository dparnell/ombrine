# xml — known gaps and cross-package notes

## Not implemented / simplified
- No DTD validation. The internal subset is tokenized, and only its basic
  syntax is checked. `<!ELEMENT>`, `<!ATTLIST>` and `<!NOTATION>` are skipped.
- `<!ATTLIST>` defaults are not applied. This includes `#FIXED` `xmlns`
  defaults, so a document that relies on an ATTLIST to declare its namespace
  ends up with elements in no namespace. Expat (Firefox) applies these defaults
  from the internal subset.
- Attribute types from ATTLIST are ignored. Every attribute is treated as CDATA,
  so there is no extra normalization for tokenized types, and `ID`-typed
  attributes are not registered.
- External entities and the external DTD subset are never loaded. There is no
  I/O except reading the given reader.
  - A reference to an external parsed entity in content is dropped silently.
  - The same reference in an attribute value is an error (WFC: No External
    Entity References).
  - Unparsed (NDATA) entities are treated like external entities.
- Parameter entities are never expanded. After the first `%pe;` reference in
  the internal subset, later `<!ENTITY>` declarations are ignored (§5.1).
  PE references inside markup declarations of the internal subset are errors
  (WFC: PEs in Internal Subset).
- Undeclared entity references are errors, except when the document has an
  external subset or a PE reference and is not `standalone="yes"`. In that case
  they are dropped (non-validating processor rule).
- Errors inside entity replacement text are reported at the position of the
  outermost entity reference in the document. The message names the entity.
- Only XML 1.0 is supported. `version="1.x"` is accepted and parsed with
  1.0 rules, so there are no XML 1.1 name or line-end rules (NEL, U+2028).
- The `MaxAttrValueLen` check runs on both the raw (source) value length and
  the normalized value length.
- Encodings: UTF-8, UTF-16LE/BE (BOM, or `<?` sniffing), and every
  ASCII-compatible encoding that `x/text/encoding/htmlindex` knows. Per WHATWG,
  ISO-8859-1 is decoded as windows-1252. UTF-32 and EBCDIC are rejected. A BOM
  wins over a conflicting `encoding=` declaration. Legacy decoders replace
  invalid bytes with U+FFFD and do not report an error.
- `doc.CharacterSet` is set to the detected encoding ("UTF-8", "UTF-16LE",
  "windows-1252", ...). Labels come from htmlindex in lower case, for example
  "windows-1252", not "ISO-8859-2"-style casing.
- No xml:base or xml:id processing. No XInclude.

## Cross-package notes
- ARCHITECTURE.md (`xml` row and the `### xml` contract) still says
  "no DTD/entity expansion beyond predefined". The parser now expands internal
  general entities from the internal subset, within strict budgets
  (`Limits.MaxEntity*`), because Illustrator SVG exports need them. Whoever
  owns ARCHITECTURE.md should update that text. The public API is a superset
  of the contract: Limits, DefaultLimits, Options, SyntaxError, Parse,
  ParseBytes, ParseString.
- The `dom.Document.CharacterSet` doc comment says it is always "UTF-8". For
  XML documents the parser stores the real source encoding (see above).
- No bugs found in other packages so far.
