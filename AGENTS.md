# AGENTS.md

Rules for AI agents that work in Armrest.

**First, read [[CONTRIBUTING]] (`CONTRIBUTING.md`) completely.** All of it applies to you. This file adds the rules that apply only to agents. If this file and `CONTRIBUTING.md` do not agree, follow this file.

## What to do

Armrest is in the design phase ([[0001-design-before-code]]). [[vision]] is the source of truth for what Armrest must do. The open questions are in [[design-questions]]. When an issue and [[vision]] do not agree, stop and ask a human.

**Speed and honesty come first.** A press must act in less than 100 ms on the home network ([[vision#Latency budget]]). The remote must never show a state that it did not observe: a state that Armrest only assumes looks different from an observed state.

## Code host and main

- Do not push, and do not open pull requests, unless a human asks you to.
- Do not move `main` unless a human asks you to.

## Issues

Track all work in `issues/` with sisyphus:

```sh
sisyphus list --ready --state open
sisyphus claims
sisyphus show <name>
sisyphus start <name> --owner <you> --bookmark <bookmark>
sisyphus edit <name> notes "<date>: <text>" --append
sisyphus run-checks <name>
sisyphus close <name> -m "<what was done>"
```

- If `start` fails because another owner has the issue, select another issue. Do not use `--take` unless a human tells you to.
- Never run `sisyphus edit <name>` without a section: it opens an editor and waits.
- Before you close an issue, run `sisyphus run-checks <name>`.
- When you need a human, write the question in [[design-questions]] or in the Questions section of the issue, with a proposed answer, and run `sisyphus wait <name> human "<ids>: <question>"`.
- When you close an issue, compact its Notes to the decisions, the changes of direction, and the input of humans.

## Workspaces and bookmarks

1. Work in your own jj workspace:

   ```sh
   mkdir -p "$HOME/workspaces/armrest"
   jj workspace add "$HOME/workspaces/armrest/armrest-<workspace-name>" --name <workspace-name> -r main
   ```

2. Name your bookmark `samw/ai/<workspace-name>`, on the head change of your work.
3. Keep one linear line of changes, based on `main`. When `main` moves, rebase.
4. Remove your workspace when the work is complete.

## Agent checklist

- [ ] Working inside your own workspace
- [ ] Every device path has a measured latency, or an issue to measure it
- [ ] Assumed states look different from observed states
- [ ] `sh scripts/check.sh` passes
- [ ] No push and no change on the code host, unless a human asked
