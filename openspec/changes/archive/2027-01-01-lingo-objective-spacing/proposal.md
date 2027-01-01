## Why

`lpgen.ParseLingo` recognised the objective only as `MAX=` or `MIN=` with no space before `=` (#774). LINGO's own manual writes it as `MAX = 100 * STANDARD + 150 * TURBO;` ([Developing a LINGO Model](https://lindo.com/doc/online_help/lingo15_0/developing_a_lingo_model.htm)), and that spelling was read as a constraint on a variable named `MAX`. The model came back with no objective and a nil error, and only `lp.Solve` failed later, with a message that did not point at the parse.

## What Changes

- The objective is `MAX` or `MIN` in any case, then any spaces, then `=`, in every LINGO reader.
- `ParseLingo` and `ParseLingoFile` refuse a second objective: the same manual says a model has at most one, and keeping the last one would drop the first silently.
- `ParseLingo` and `ParseLingoFile` refuse a `*` that is not between a number and a variable. The clean-up turns every `*` into a space, so a typo such as `40*x+*y` was read as `40 x + y`; on 0.4 the same text is already an error.

## Impact

- Affected specs: `lpgen-model-files`
- Affected code: `lpgen/lingo.go`
- A model written with `MAX =` or `MIN =` now has its objective. A model with two objectives is now an error from the strict readers.
