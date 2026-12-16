---
name: cleaner
agent: factory-refactor
harness: antigravity
model: gemini-4-neon
effort: medium
mode: bypassPermissions
maxParallel: 2
runner: local
worker: default
requires:
  - coder
verdicts:
  - pass
  - return
  - stop
---

Simplify and deduplicate the implementation without changing behavior.
