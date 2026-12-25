# Roadmap

What Neru intends to work on next, and in what order. What works today is in the
[Capability Matrix](../reference/platform-support.md#capability-matrix), and
what is missing under [Known Gaps](../reference/platform-support.md#known-gaps).

## Where things stand

macOS, Linux and Windows are all stable since Neru 2
([Platform status](../reference/platform-support.md#platform-status)), so the
roadmap has no platform feature list.

## Near term

1. **Bugs on any platform.** A bug on Linux or Windows comes before any new
   capability, as one on macOS does. Both have fewer users than macOS, so please
   report what you find there.
2. **Reliability over features.** Startup, config reload and mode transitions
   fail loudly and recover cleanly. Regressions here are fixed before anything
   else ships.
3. **More automated checks.** Anything that could break without an error gets
   a test.

## Open direction

Ideas with maintainer interest and no schedule. Each has an issue, and none is a
promise. A new idea starts as a Discussion
([Contributing](../../CONTRIBUTING.md#feature-requests)).

- **React to a real mouse click inside a mode**
  ([#1417](https://github.com/y3owk1n/neru/issues/1417)).
- **Subgrid preview** in recursive grid, the boundary counterpart of
  `sub_key_preview` ([#1116](https://github.com/y3owk1n/neru/issues/1116)).

## Helping out

Where contributions help most is in
[CONTRIBUTING.md](../../CONTRIBUTING.md#where-help-is-most-useful).
