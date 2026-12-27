# Contributing to Armrest

This guide is for humans and AI agents. AI agents must also follow [[AGENTS]] (`AGENTS.md`).

## Tools of the project

- [Jujutsu (jj)](https://jj-vcs.github.io/jj/), colocated with git. Use `jj` commands, not git commands that change the repo.
- [sisyphus](https://github.com/runewake2/sisyphus) manages the issues in `issues/` and checks them (`sisyphus lint`).

```sh
go install github.com/runewake2/sisyphus/cmd/sisyphus@latest
```

## The design log

- **The vision**, [[vision]], says what Armrest must do and why. It is the source of truth.
- **Design documents** in `design/`: [[architecture-options]], [[devices]], [[activities]], [[clients]], [[ui]], [[protocol]].
- **Open questions** in [[design-questions]], each with an id and a proposed answer. A human closes a question with a reply such as "Q3 yes".
- **Decision records** in `design/decisions/<component>/`.
- **Issues** in `issues/`.

When the answer to a design question is not clear, write two or more drafts that each optimize for one goal. Compare them in one document with a table and a recommendation, as [[architecture-options]] does.

## Decisions

Record each design or technical decision as its own file:

```
design/decisions/<component>/<NNNN>-<short-title>.md
```

Components: `repo`, `architecture`, and one for each device or client when needed. `<NNNN>` is the next free number in that directory.

```markdown
# <NNNN>: <Title>

- Status: Accepted | Proposed | Superseded by [[<NNNN>-<short-title>]]
- Date: YYYY-MM-DD
- Issue: [[<issue>]]

## Context
## Decision
## Alternatives considered
## Consequences
```

An agent writes a decision as `Proposed`. A human accepts it. Do not rewrite an accepted decision: write a new one that supersedes it.

## Links between documents

The repo is also an [Obsidian](https://obsidian.md/) vault. Link to Markdown files of the repo with wikilinks: `[[devices#NVIDIA Shield]]`, `[[<issue-name>]]`. Use normal Markdown links only for external URLs. Run `sisyphus links <file>` on each Markdown file that you change.

## Writing style

Write in Simplified Technical English: short sentences, one idea per sentence, the active voice, and simple common words. Draw diagrams as [Mermaid](https://mermaid.js.org/) blocks. The repo can become public: do not write private details in it, such as addresses, host names, tokens, or names of people.

## Version control

Base your work on `main`. Change descriptions follow the [Tailscale commit message style](https://github.com/tailscale/tailscale/blob/main/docs/commit-messages.md):

```
design: compare the paths to the Xbox

IR is local and fast. The cloud API is slow.

Updates #design-phase
```

- **Subject:** the primary directory, a colon, and a lowercase imperative verb. No trailing period.
- **Trailers:** `Fixes #<issue-name>` for the change that completes an issue, `Updates #<issue-name>` for others.

## Checks

`sh scripts/check.sh` is the one check of the repo. It runs gofmt, `go vet`, `go test`, and `sisyphus lint`.
