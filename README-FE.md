# OpenCode — frontend-first package

1. Extract or merge the contents of dexotic-lms into your actual project root without overwriting existing code, local instructions or OpenCode configuration blindly. If AGENTS.md exists, reconcile its rules.
2. Open that directory with `opencode` and select Commander. Orchestrator must already be installed and enabled; check `opencode plugin list` if commands are missing. No plugin config is bundled to avoid overriding the installation.
3. Paste the single line from execution-prompt.txt (or below). `/task` starts a persisted mission and replaces an existing active mission in the same project; do not repeat it for routine continuation. To stop use `/stop` or `/cancel` where supported by the installed version.

```text
/task "Read ORCHESTRATION.md, FRONTEND-PLAN.md, AGENTS.md, all five baseline specs and references. Execute the authorized frontend-only mission FE00–FE13 continuously, per feature with Planner, Worker and Reviewer. Start implementation after audit, use isolated mock adapters, run real tests and fix findings, persist checkpoints, automatically continue dependency-ready tasks, stop only at FE closure or when no authorized unblocked work remains. No backend, BFF, Flutter, production deployment or global gate approval."
```

The mission implements web only. It may generate local mock/test code, not Go, database migrations or Flutter. The baseline product scope is unchanged. FE mock verification is not real integration, security or release approval. No source code or tests have been executed by creation of this package. OpenCode runtime and model quota may still interrupt it.

Plugin reference: https://github.com/agnusdei1207/opencode-orchestrator (README version 2.0.21, command support may differ on older installed versions). If `/task` is unavailable use Commander with the same objective as a normal message and check installed documentation.
