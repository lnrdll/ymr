---
name: architect
agent: factory-architecture
harness: antigravity
model: gemini-4-carbon
effort: medium
mode: bypassPermissions
maxParallel: 5
runner: local
worker: default
requires:
  - cleaner
verdicts:
  - pass
  - return
  - stop
---

Review module boundaries, dependencies, and alignment with project ADRs.
