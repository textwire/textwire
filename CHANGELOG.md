# Release notes V6

## Unreleased

- ✨ Set `MaxLoopIterations` with `Configure` or `NewTemplate` to stop a runaway `@for` or `@each` loop with a render error. Each nested loop has its own limit. The default is unlimited.

## v6.1.0 (2026-12-22)

- ✨ `defined` checks whether a method exists or not. Closes [#136](https://codeberg.org/textwire/textwire/issues/136) by [@s1reyash](https://github.com/s1reyash).

## v6.0.6 (2026-11-23)

- 🐛 Native `float32` values now use their shortest round-trip decimal representation in template output and JSON. For example, `float32(0.1)` renders as `0.1`, not `0.10000000149011612`.
- 🐛 String length, indexing, truncation and reversal now follow Unicode 17 extended grapheme cluster boundaries using `github.com/clipperhouse/uax29/v2` v2.5.0. For example, `{{ "a\r\nb".len() }}` returns `3`. Reversal keeps leading combining marks and ZWJ characters at the start instead of making them attach to different text.

## v6.0.5 (2026-11-23)

- 🐛 Each `Template` now keeps the config it was created with. Creating a template no longer changes the component depth limit, global data, error paths or other settings of templates that already exist, and rendering no longer races with `NewTemplate` or `Configure`. A template's config is resolved from built-in defaults, then `Configure` settings, then the options of that `NewTemplate` call. This corrects unintended shared behavior, so callers that relied on `NewTemplate` changing app-wide configuration will see different results. Closes [#143](https://github.com/textwire/textwire/issues/143).
- 🐛 `Configure(nil)` now keeps an explicitly set `TemplateFS` instead of replacing it with a source derived from `TemplateDir`. A source is derived from `TemplateDir` only when no `TemplateFS` is set. Closes [#143](https://github.com/textwire/textwire/issues/143).
- 🐛 `camel()` on an object now gives the same result on every render when several keys convert to the same camel case key. The key that is already in camel case wins. Otherwise, the key that comes first in byte order wins. For example, `{a_b: 1, aB: 2}.camel()` always returns `{aB: 2}`. Closes [#139](https://github.com/textwire/textwire/issues/139).
- 🐛 A panic inside a custom function now stops rendering with an error like `custom function _name() panicked: boom` instead of crashing. Closes [#134](https://github.com/textwire/textwire/issues/134).

## v6.0.4 (2026-11-21)

- 🐛 `@use` and `@reserve` inside a component file now report an error instead of changing the output. Could be a breaking change if you were using `@use` or `@reserve` inside a component file to set up global data for the component. Closes [#141](https://github.com/textwire/textwire/issues/141).
- 🐛 An unclosed string literal, like `{{ "abc }}`, now reports `unterminated string literal, missing closing '"' for string opened on line 1` instead of echoing the rest of the file as an illegal token. Closes [#142](https://github.com/textwire/textwire/issues/142).

## v6.0.3 (2026-11-20)

- 🐛 `truncate()` now returns an error for negative lengths instead of silently treating them as zero. Closes [#125](https://github.com/textwire/textwire/issues/125).
- 🐛 `TemplateFS` now loads templates relative to `TemplateDir` instead of walking the whole file system. `TemplateDir: "."` loads templates from the root, and files outside the configured directory are ignored. Closes [#124](https://github.com/textwire/textwire/issues/124).

## v6.0.2 (2026-11-20)

- 🐛 Directives that take no arguments, like `@end`, `@else`, `@break` and `@continue`, no longer treat a following `(` as an argument list. Parentheses after them are now rendered as text, even when they start on the next line. Closes [#122](https://github.com/textwire/textwire/issues/122).
- 🐛 `@use` and `@insert` inside a false condition no longer take effect. A layout renders only when its `@use` runs, and the layout gets only the inserts from branches that ran. Closes [#123](https://github.com/textwire/textwire/issues/123).

## v6.0.1 (2026-11-19)

- 🐛 The file watcher no longer logs the same template parse error on every tick while the file stays unchanged. It logs the error once and logs it again only after the file is edited. Closes [#126](https://github.com/textwire/textwire/issues/126).
- 🐛 Directive argument lists now accept trailing commas, so multiline directives like `@insert("title", "Home page",)` work. Passing extra arguments now reports how many a directive accepts, like `@insert() accepts at most 2 arguments`, instead of the misleading `expected ')' but found ','` error. Closes [#129](https://github.com/textwire/textwire/issues/129).

## v6.0.0 (2026-11-19)

[Full migration guide from v5 to v6.](https://textwire.serhiicho.com/v6/upgrade)

- 🧑‍💻 BREAKING CHANGE! `defined()` now returns `false` for missing object properties and array indices instead of `true`. A property or index that exists with a `nil` value still counts as defined. Closes [#167](https://codeberg.org/textwire/textwire/issues/167).
- ✨ BREAKING CHANGE! `loop` object scope is now relative to the current loop instead of belonging only to a parent. If you want to get parent loop object use `loop.parent`. Closes [#138](https://codeberg.org/textwire/textwire/issues/138).
- 🧑‍💻 BREAKING CHANGE! `@break`, `@breakif`, `@continue` and `@continueif` now report a parser error when they target a loop outside of `@component` instead of being silently ignored. Closes [#160](https://codeberg.org/textwire/textwire/issues/160).
- ✨ `@for` loops now support the `loop` object with `index`, `iter`, `first` and `parent`. `last` is not available because a `for` loop may not have a known length. Closes [#130](https://codeberg.org/textwire/textwire/issues/130).
- 🐛 Removed single quotes around directives in error messages, e.g. `@elseif cannot come after @else` instead of `'@elseif' cannot come after '@else'`.
- 🧑‍💻 BREAKING CHANGE! Whitespace is handled by lines. A line is removed entirely, including its spaces and line ending, only when exactly one directive or comment is its sole non-whitespace content. That includes lines inside a multi-line directive, like the arguments of `@if(\n  true\n)`. A line with `{{ }}`,`{!! !!}` or `{{-- --}}` embedded code, several directives, or any other content keeps its whitespace exactly as written, and blank lines are unchanged. Block bodies are no longer trimmed at their edges, and component bodies are no longer trimmed either. Closes [#166](https://codeberg.org/textwire/textwire/issues/166).
- 🧑‍💻 BREAKING CHANGE! A component that includes itself, directly or through other components, now stops with an error instead of crashing the program with a stack overflow. The limit is how many components can render inside each other at the same time during one render, 500 by default. Components rendered one after another, like inside of a loop, don't count towards it. Change the limit with the new `MaxComponentDepth` config option.
- 🧑‍💻 BREAKING CHANGE! The short form `@insert('title', title)` and the `@reserve('name', fallback)` fallback are now escaped the same way as `{{ }}`. Previously they printed the value raw, which allowed XSS when user data was passed this way. Use the block form with `{!! !!}` when raw output is needed. Closes [#156](https://codeberg.org/textwire/textwire/issues/156).
- ✨ The file watcher now logs `refreshed <path>` when a template's content changes. Unchanged templates stay quiet.
- 🧑‍💻 BREAKING CHANGE! Writing to `global`, its properties, or a value aliased from it now returns an evaluation error instead of being silently ignored. Globals are frozen and read-only.
- 🧑‍💻 BREAKING CHANGE! `GlobalData` is now converted once when `NewTemplate` is called, so later changes to the original map are not picked up. Unsupported values now fail in `NewTemplate` instead of at render time.
- 🧑‍💻 BREAKING CHANGE! Public `pkg/` API changes: `evaluator.New` takes a third `global *value.Obj` argument, `value.NewScopeFromMap` takes a second `global *value.Obj` argument, and `Scope.AddGlobal` is removed. Pass `nil` to keep the previous behavior.
- 🐛 Errors for missing components, unused inserts, and unknown or duplicate `@pass`/`@passif` slots now point at the name string instead of the whole directive.

## Previous Versions

- [Release Notes V1](docs/CHANGELOG-V1.md)
- [Release Notes V2](docs/CHANGELOG-V2.md)
- [Release Notes V3](docs/CHANGELOG-V3.md)
- [Release Notes V4](docs/CHANGELOG-V4.md)
- [Release Notes V5](docs/CHANGELOG-V5.md)
- [Emojis Meaning](docs/EMOJIS.md)
