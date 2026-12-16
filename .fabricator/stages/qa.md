---
name: qa
agent: factory-verify
harness: antigravity
model: gemini-4-hydrogen
effort: medium
mode: bypassPermissions
maxParallel: 5
runner: local
worker: default
requires:
  - architect
verdicts:
  - pass
  - return
  - stop
---

Run the full verification suite and exercise user-visible flows end to end.
