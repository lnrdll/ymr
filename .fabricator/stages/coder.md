---
name: coder
agent: factory-implement
harness: antigravity
model: gemini-4-neon
effort: high
mode: bypassPermissions
maxParallel: 5
runner: local
worker: default
verdicts:
  - pass
  - stop
fastPath:
  - to: qa
    taskTypes:
      - docs
    onlyPaths:
      - "docs/**"
      - "**/*.md"
    excludePaths:
      - AGENTS.md
      - GLOSSARY.md
---

Implement the task requirements with tests and verify the changes.
