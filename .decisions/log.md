## 2026-11-30 JSON wire format for tagged enums and Option[T]
- Level: council
- Options: A externally tagged ("Point", {"Circle": 2}, {"Rect": [3, 4]}; Option None->null, Some(x)->x) / B adjacently tagged ({"tag": "Circle", "value": [2]}) / C A or B with Option as a normal enum / D no support, hand-written MarshalJSON
- Picked: A (by: council, unanimous)
- Risk: Option[Option[T]] and Option[*T] write None and Some(nil) both as null, so a round trip loses data. Mitigation: write a nested Option as a normal enum or reject it; round-trip tests.
- First step: Marshal-only A in encoding/json v1, golden tests for every variant shape and Option. Unmarshal next, json/v2 after. (Council said behind a GODEBUG; dropped, the user's rules forbid behaviour flags unless asked.)
- Concern raised: no
- Own pick: A
- Built 2026-11-30: a Some whose payload encodes as null is a marshal error at
  run time, instead of rejecting the types Option[Option[T]] and Option[*T];
  Option[*User] (the docs' own example) must stay usable. The default engine
  is json/v2 in this toolchain, so v2 shipped in the same change.

## 2026-11-30 JSON per-field formats, XML and gob formats for tagged enums
- Level: quick
- Options: JSON: `format:` tag option / bare `adjacent` and `nullable` options. XML: repeated variant element per payload / positional `_i` children. Gob: new wire-type kind / ordinary struct with `Variant` and `P_<variant>_<i>` fields.
- Picked: bare `adjacent` (keys "tag" and "value", same payload rule as the default format, any member order, Option too) and `nullable` (Option only); XML positional `_i` children unless one payload always writes one element; gob ordinary struct (by: agent)
- Risk: `format:` is rejected by default in this toolchain, so bare options could clash with a future upstream option name. Mitigation: they reach the marshalers as a format, so moving to `format:` later is a parse change only. XML repeated elements would be ambiguous for slice payloads; positional children avoid it. Gob keeps the wire protocol unchanged.
- First step: JSON options on both engines, then XML, then gob, each with crafted-input decode tests.
- Concern raised: no

## 2026-12-01 Constructor inference: which gaps to close
- Level: quick
- Options: close all gaps / close comparison, assignment and generic-argument gaps only
- Picked: comparison, any assignment lhs, generic argument inferred from the other arguments (by: agent)
- Risk: changed evaluation order breaks code that compiles today; mitigated by applying it only to constructor calls that cannot infer from their own arguments, so those calls failed before
- First step: shared enumCtorCall predicate in call.go
- Concern raised: no; `:=`, `any` and a callee whose only source is the constructor stay errors (no target exists)

## 2026-12-04 Adjacent enum values that precede their tag
- Level: quick
- Options: require "tag" first / any order with a nesting cap / leave the quadratic decode open
- Picked: any order, "value" before "tag" nested at most 32 deep (by: user)
- Risk: valid but deeply nested input with "value" first is now an error.
- Concern raised: no
