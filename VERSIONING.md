# Versions, branches and compatibility

eric-rest follows [semantic versioning](https://semver.org). Within a major version every release is backwards
compatible: a setup that works with `1.0.0` keeps working with every later `1.y.z`. Anything that would break it
waits for the next major version, and every major version comes with an `UPGRADING-X.0.md` that says what to
change.

## What the promise covers

Compatible means a client, a configuration or a deployment that works today works unchanged after the update.

| Covered                                                                                                                 | Not covered                                                                                  |
|-------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------|
| The HTTP API in [`api/openapi.yaml`](api/openapi.yaml): paths, methods, parameters, request and response fields, their types and meaning, status codes, the error body | What ERiC itself decides: its validation, return codes and texts, the forms and tax years it supports |
| Options (environment variables and flags), their defaults and what they do                                              | Log message texts and the order of log records                                               |
| Log record fields (`level`, `msg`, `logger`, …)                                                                         | The Go packages; everything is `internal`, the module is not a library                       |
| Image and tarball names, tags and layout, the binary's name, the port, the user the image runs as                       | Which tax years `-slim` keeps; it moves on by documented design (`ERIC_FROM_YEAR`)            |
| Which forms a package carries                                                                                           | Behaviour that contradicted the documentation; fixing it is a bug fix                        |
| The Helm chart's name and location, its values, their defaults and what they do, the names and selector labels of what it creates | Other details of the rendered manifests, such as labels, annotations and probe timings; the examples in `deploy/` |

Allowed in a minor release: new endpoints, new optional request fields and parameters, new response fields, new
values in a response's enumeration, new options whose default keeps today's behaviour, new packages and variants,
new chart values whose default keeps today's behaviour.
Clients have to ignore response fields and values they don't know.

Breaking, so only in a major release: removing or renaming an endpoint, field, option, package or image tag;
making an optional input required; narrowing what an input accepts; changing a type, a status code, a default or
what an existing option does; moving forms out of a package.

One exception: when the tax administration requires a new ERiC and that ERiC drops something (a tax year, a
form), the update ships in the current major version anyway, because the old ERiC stops working at the same time.
Its release notes say what was dropped.

## Branches

Every major version has its own branch, and `main` is the next major version:

| Branch        | What it is                          | Gets                                                              | Releases       |
|---------------|-------------------------------------|-------------------------------------------------------------------|----------------|
| `N.x` (`1.x`) | the current major version           | features, fixes, deprecations: everything that stays compatible   | `N.y.z`        |
| `main`        | the next major version              | `N.x` merged up, plus the breaking changes and clean-ups          | `(N+1).0.0`    |
| `M.x` (older) | an earlier major version, maintained | fixes, security fixes and ERiC updates; no features               | `M.y.z`        |

A change goes to the **lowest branch it belongs on**: a fix to the oldest maintained branch that has the bug, a
feature to the current major version, a breaking change to `main`.

**Merge up.** After a pull request is merged into a version branch, that branch is merged into the next one up,
up to `main`: `1.x` → `2.x` → `main`. The merge-up is a pull request of its own (`Merge 1.x into main`), merged
with a merge commit, never squashed or rebased: the next merge-up only stays small as long as git knows what is
already up there. Conflicts are resolved in the merge-up, in favour of the higher branch's design. Nothing is
cherry-picked downwards; a fix that is needed lower is made on the lower branch and merged up.

**Support.** When `(N+1).0.0` is released, `N.x` gets fixes, security fixes and ERiC updates for another six
months, then it ends. `README.md` names the maintained branches.

## Building a change across two major versions

A change that would break something is split in two:

1. **On `N.x`, the compatible part.** Add the new way next to the old one, so both work. Deprecate the old one:
   - an endpoint, parameter or field: `deprecated: true` in `api/openapi.yaml`, and its description says what
     replaces it and that it goes in `N+1.0`;
   - an option or behaviour: it logs a `WARN` once at start-up when it is used, naming the replacement;
   - `README.md` says the same where it documents the old way.

   Add the upgrade entry `upgrading/<N+1>.0/<theme>.md` with `status: deprecated` (see below). The debrief lists
   the deprecation under `Need to know` as `action`, with what to use instead. It claims `minor`.
2. **On `main`, the clean-up.** After the merge-up, remove the old way, set the upgrade entry to `status: removed`
   and debrief the removal as `breaking`, claiming `major`.

Where there is no compatible first step (the new way can't live next to the old one), the change goes to `main`
only, with an upgrade entry that starts at `status: removed`.

## Tracking breaking changes

Every breaking change of the next major version has one file in `upgrading/<major>.0/`, named after its theme
like a debrief (`upgrading/2.0/process-response-fields.md`). One file per change keeps parallel pull requests
free of conflicts, and the folder doubles as the to-do list of clean-ups the next major version still owes.

```markdown
---
status: deprecated   # deprecated: the old way still works on N.x and main; removed: gone on main
area: api            # one of the debrief areas in RELEASING.md
---
# POST /process returns the transfer ticket as `ticket`

`transferTicket` in the answer of `POST /process` is now `ticket`.

**Before**

    {"transferTicket": "…"}

**After**

    {"ticket": "…"}

**What to do:** read `ticket`. Since 1.x both fields are in the answer, so you can switch before you upgrade.
```

The text is written for the person who upgrades: what changed, before and after, and what to do. It is part of
the pull request that introduces the deprecation or the break, like the debrief.

## Releasing a major version

`main` only ever releases `X.0.0`. Before the cut, on top of [RELEASING.md](RELEASING.md):

1. Release whatever is waiting on `N.x` (`releases/next/` there is empty) and merge it up, so `main`'s
   `releases/next/` only holds what is new in the major version.
2. No file in `upgrading/<N+1>.0/` has `status: deprecated`: either the clean-up is merged, or the entry moves to
   `upgrading/<N+2>.0/` and the old way stays for one more major version.
3. Write `UPGRADING-<N+1>.0.md` in the root from the entries: a short introduction, then one section per area with
   the entries' text. For a deprecation, name the release that brought it
   (`git tag --sort=v:refname --contains $(git log --diff-filter=A --format=%H -1 -- upgrading/<N+1>.0/<theme>.md) | head -1`), so
   readers know from which version on they can switch ahead of the upgrade. Delete `upgrading/<N+1>.0/`. Both are
   part of the cut commit.
4. The changelog section of the major version links `UPGRADING-<N+1>.0.md` under `### Upgrading`.

After the tag, create the branch of the new major version from it (`git branch N+1.x vN+1.0.0`, push it, give it
the branch rules of the other version branches) and make it the repository's default branch. `main` is now the
major version after that.
