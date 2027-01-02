## Why

`lpgen.ParseLingo` recognised the objective only as `MAX=` or `MIN=` with no space before `=` (#774). LINGO's own manual writes it as `MAX = 100 * STANDARD + 150 * TURBO;` ([Developing a LINGO Model](https://lindo.com/doc/online_help/lingo15_0/developing_a_lingo_model.htm)). On this line the same check also refused the compact spelling the issue shows working on 0.3.x, `MAX=40*x+50*y;`: the clean-up left the sign glued to the next term (`40 x +50 y`), and the linear check read `+50` as a number where a sign was due. An exponent such as `1e-5` was also split into `1e -5`, because it was joined before the space was put in front of the sign.

## What Changes

- The objective is `MAX` or `MIN` in any case, then any spaces, then `=`.
- `ParseLingo` and `ParseLingoFile` refuse a second objective: the same manual says a model has at most one, and keeping the last one would drop the first silently.
- The linear check splits a sign from the term after it, and the exponent is joined after the sign spacing, as on 0.3.x.

## Impact

- Affected specs: `lpgen-model-files`
- Affected code: `lpgen/lingo.go`
- A model written with `MAX =`, `MIN =`, or without spaces at all now reads. A model with two objectives is now an error.
