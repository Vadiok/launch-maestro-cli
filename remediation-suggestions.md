## Remediation Suggestions for Top 3 Issues

Based on the Specification Analysis Report, here are concrete remediation edits for the highest-priority findings:

---

### Issue 1: FR-013 has zero associated tasks (HIGH severity — coverage gap)

**Current state**: FR-013 "The documentation MUST explain how to enable the verbose log level" has no implementing task in tasks.md.

**Remediation**: Add a new task to tasks.md under an appropriate phase.

**Suggested task addition** (could be added to Phase 7: Polish & Cross-Cutting Concerns, or Phase 4 if logging is considered foundational):

```
- [ ] T032 [P] [US4] Document how to enable the verbose log level in the operator-facing documentation; at default log level no argument values and no full command line are written, and verbose level reveals full command line optionally redacted (cites data-model.md Tracked entry (launch context) and Constitution Principle VII (env values never logged))
```

**Rationale**: This directly addresses the coverage gap for FR-013, ensures task-to-requirement traceability, and aligns with Constitution Principle VII (structured observability — env values never written to logs). The task cites the same data-model entity and constitutional principle already referenced by T017/T018.

**Alternative**: Absorb FR-013 into existing T017/T018 documentation updates, noting that "how to enable verbose level" is a documentation task separate from the log output redaction implemented in T017/T018.

---

### Issue 2: Terminology drift — "process group" vs "process tree" (MEDIUM severity)

**Current state**: The terms "process group" and "process tree" are used across plan.md, data-model.md, and tasks.md. While tasks correctly differentiate by platform (T013 Unix: "process group", T014 Windows: "process tree"), the mixed terminology across documents could benefit from consolidation.

**Remediation**: Edit the artifacts for consistent terminology.

**Suggested edits**:

**plan.md** (Section 31, Complexity Tracking — or relevant section):
- Change "Process group / process tree" to consistently use "process group" with a platform-specific footnote, OR keep both terms with explicit platform disclaimer.

**data-model.md**:
- In the "Process group / process tree" entity description, add: "On Unix, this is a process group signaled on termination. On Windows, this is a process tree walked and all descendants killed." (This is already the case — the validation rules section distinguishes Unix vs Windows.)

**tasks.md** (T013-T016):
- T013: Keep "process group on Unix" — already correct.
- T014: Keep "process tree on Windows" — already correct.
- T015: Update citation context to note platform differentiation.
- T016: Update citation context to note platform differentiation.

**Recommendation**: The per-platform differentiation in tasks.md is already correct and intentional. The "drift" is primarily in plan.md and any cross-document references. No code changes are needed — the terminology reflects actual platform differences. If consolidation is desired, add an explicit disclaimer in one location (e.g., data-model.md or plan.md) stating that "process group" and "process tree" are used interchangeably to refer to the same conceptual unit with platform-specific implementation differences.

---

### Issue 3: Duplication observations — FR-004/FR-005 and FR-012/FR-013 (LOW severity)

**Current state**: Two LOW-severity observations about closely related requirement pairs.

**FR-004/FR-005** (both LOW — closely related but distinct):
- FR-004: "Removal of a tracking entry MUST be conditional on the entry still matching the instance the stop acted on; an entry that was replaced under the same name MUST survive."
- FR-005: "Both cleanup paths of a stop — the identity inspection and the post-stop removal — MUST use the conditional removal."
- **Remediation**: No action needed. These are distinct: FR-004 states the rule/policy; FR-005 states the implementation requirement across both cleanup paths. Acknowledging their relationship is sufficient.

**FR-012/FR-013** (both LOW — related by logging theme but distinct scope):
- FR-012: "At the default log level, no argument value and no full command line may be written; the command name, working directory and detachment flag remain. The full command line MAY be available at a verbose level, optionally redacted."
- FR-013: "The documentation MUST explain how to enable the verbose log level."
- **Remediation**: No action needed. FR-012 is an output constraint; FR-013 is a documentation requirement. They serve different purposes (one constrains behavior, one documents how to configure behavior). The analysis correctly distinguished their scope.

---

### Summary of Recommended Actions

| Priority | Issue | Action | Effort |
|----------|-------|--------|--------|
| 1 (HIGH) | FR-013 task coverage | Add T032 task for verbose log level documentation, or absorb into T017/T018 | Low (1 new task or doc update) |
| 2 (MEDIUM) | Terminology drift | Add platform-disclaimer note in data-model.md or plan.md; no code changes needed | Very low (1 paragraph edit) |
| 3 (LOW) | Duplication observations | Acknowledge relationships; no consolidation needed | None (documentation) |

**Total estimated effort**: ~15 minutes for the HIGH and MEDIUM priority remediations.

---

Would you like me to apply any of these remediation edits to the actual files (tasks.md, plan.md, data-model.md), or would you prefer to handle them separately?