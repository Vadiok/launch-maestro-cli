# Feature Specification: Environment Variable Default Values

**Feature Branch**: `004-fix-env-default-expansion`

**Created**: 2026-12-16

**Status**: Draft

**Input**: User description: "@.agents/to-do/BUGS.md fix BUG-4"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A default value is used when the variable is not set (Priority: P1)

An operator writes a configuration that relies on a fallback value, for example `args: ["--port", "${APP_PORT:-8080}"]`, and the `APP_PORT` variable is not present in the environment. Today the tool expands the whole expression to an empty string and reports a misleading warning that names `APP_PORT:-8080` as a variable that is not set. The operator expects the fallback value `8080` to be used instead, with no warning at all, exactly as a shell would do it.

**Why this priority**: This is the behavior the operator explicitly asked for when writing the configuration. Today the command starts with a wrong or empty value, and the diagnostic points at the wrong thing, so the operator cannot even tell which part of the expression to fix.

**Independent Test**: Load a configuration whose value contains `${MISSING:-fallback}` with the variable unset, and verify the expanded value is `fallback` and that no warning is reported.

**Acceptance Scenarios**:

1. **Given** a command whose value contains `${MISSING:-fallback}` and the variable `MISSING` is not set, **When** the operator loads the configuration, **Then** the value expands to `fallback` and no warning is reported.
2. **Given** a command whose value contains `${SET:-fallback}` and the variable `SET` is set to a non-empty value, **When** the operator loads the configuration, **Then** the value expands to the value of `SET` and no warning is reported.
3. **Given** a command whose value contains `${EMPTY:-fallback}` and the variable `EMPTY` is set to an empty value, **When** the operator loads the configuration, **Then** the value expands to `fallback` and no warning is reported.
4. **Given** a command whose value contains `${MISSING:-fallback}`, **When** the operator runs the `validate` command, **Then** the validation succeeds and reports no warning about the reference.

---

### User Story 2 - An unsupported expansion form gets an accurate diagnostic (Priority: P2)

An operator writes a configuration that uses an expansion form the tool does not support, for example `${VAR:+alternative}` or `${VAR-default}`. Today the tool reports the whole expression as a variable that is not set, even when the variable itself is set — a misleading message that sends the operator to the wrong place. The operator expects a warning that states the syntax is not supported, names the offending expression, and does not claim that a variable is missing. The run continues, so existing configurations that use such forms keep working.

**Why this priority**: The misleading message is the second half of the reported defect and it is the only feedback the operator gets. Making it accurate is what lets an operator correct the configuration without reading the source.

**Independent Test**: Load a configuration that uses an unsupported expansion form and verify that a warning is reported, that the warning names the offending expression and states that the syntax is not supported, that the warning does not present the expression as a missing variable, and that the configuration still loads.

**Acceptance Scenarios**:

1. **Given** a command whose value contains `${VAR:+alternative}` and the variable `VAR` is set, **When** the operator loads the configuration, **Then** a warning is reported that names the expression and states that the syntax is not supported, the expression expands to an empty string, and no warning claims that a variable is not set.
2. **Given** a command whose value contains `${VAR-default}` (without a colon), **When** the operator loads the configuration, **Then** the same unsupported-syntax warning is reported and the configuration still loads.
3. **Given** a command whose value contains an unsupported expansion form, **When** the operator runs the tool, **Then** the commands of the configuration are still launched.

---

### User Story 3 - A default value may refer to another variable (Priority: P3)

An operator writes a fallback that is itself derived from another variable, for example `${MISSING:-${HOST_NAME}}` or `${MISSING:-${HOST_NAME:-localhost}}`. The operator expects the inner reference to be resolved with the same precedence as any other reference — the command's own `env` map first, the environment of the process second — and expects the fallback chain to work. When the referenced variable is not needed, because the outer variable is set, the inner reference is never evaluated and produces no spurious warning.

**Why this priority**: It makes the default form genuinely useful for composed configurations, and it keeps the precedence rules of the tool consistent across all reference forms.

**Independent Test**: Load a configuration whose value contains `${MISSING:-${HOST_NAME}}` with `HOST_NAME` defined in the command's `env` map, and verify the expanded value is that value; then load a configuration with the outer variable set and verify no warning is produced for the inner reference.

**Acceptance Scenarios**:

1. **Given** a command whose `env` map defines `HOST_NAME` and whose value contains `${MISSING:-${HOST_NAME}}`, **When** the operator loads the configuration, **Then** the value expands to the value of `HOST_NAME` and no warning is reported.
2. **Given** a command whose value contains `${MISSING:-${HOST_NAME:-localhost}}` and neither variable is set, **When** the operator loads the configuration, **Then** the value expands to `localhost` and no warning is reported.
3. **Given** a command whose value contains `${SET:-${UNSET_NAME}}` and `SET` is set, **When** the operator loads the configuration, **Then** the value expands to the value of `SET` and no warning is reported for `UNSET_NAME`.
4. **Given** a command whose value contains `${MISSING:-${UNSET_NAME}}` and `UNSET_NAME` is not set, **When** the operator loads the configuration, **Then** the value expands to an empty string and the missing variable `UNSET_NAME` is reported as not set, consistent with how a plain reference to an unset variable is reported.

---

### Edge Cases

- A default value that is empty (`${VAR:-}`) is valid: the reference expands to an empty string and produces no warning, because the operator supplied a fallback explicitly.
- A reference whose variable name contains a colon but no recognized modifier (for example `${VAR:}`) is treated as an unsupported form: it expands to an empty string and produces the unsupported-syntax warning.
- The required-variable form `${VAR:?message}` keeps its current behavior: the configuration fails when the variable is unset or empty, and the message is treated as literal text.
- A reference that appears inside a default value may itself use the required-variable form; the configuration then fails with the same error as a top-level required reference.
- A reference inside a default value that refers to the command's own `env` map may point at a key whose value contains further references, and the whole chain is expanded consistently.
- A value that mixes plain text, references and defaults (for example `http://${HOST:-localhost}:${PORT:-8080}/api`) expands each part independently.
- The bare form `$VAR` and the plain form `${VAR}` keep their current behavior, including the warning for a variable that is not set.
- A variable that is set but empty and is referenced without a default keeps the current behavior: it expands to an empty string and produces no warning, because only an unset variable is reported.
- A reference whose default contains a colon, for example `${ENDPOINT:-http://localhost:8080}`, keeps the colon inside the default value.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A reference of the form `${VARIABLE:-default}` MUST expand to the value of `VARIABLE` when that variable is set and its value is not empty.
- **FR-002**: A reference of the form `${VARIABLE:-default}` MUST expand to `default` when `VARIABLE` is not set or is set to an empty value.
- **FR-003**: A valid reference that carries a default value MUST NOT produce a warning about the variable not being set, whether the variable is set, unset, or empty.
- **FR-004**: The default form MUST be honored everywhere references are already expanded: the command, its arguments, its working directory, and the values of its environment map.
- **FR-005**: A default value MAY contain further references, and those references MUST be resolved with the same precedence as any other reference — the environment map of the command first, the environment of the process second.
- **FR-006**: A default value MAY contain a reference that itself carries a default value, and the fallback chain MUST be resolved to the first available value.
- **FR-007**: A default value MUST be evaluated only when it is used; a default that is not needed MUST NOT produce any warning and MUST NOT cause an error.
- **FR-008**: A reference inside a default value that points to a variable that is not set and carries no default of its own MUST expand to an empty value and MUST report that variable as not set, consistent with the reporting of a plain reference to an unset variable.
- **FR-009**: Any expansion form that is not supported MUST expand to an empty string and MUST produce a warning that states the syntax is not supported and names the offending expression.
- **FR-010**: The unsupported-syntax warning MUST NOT report the offending expression as a variable that is not set.
- **FR-011**: An unsupported expansion form MUST NOT stop the configuration from loading and MUST NOT prevent the commands from being launched.
- **FR-012**: The existing required-variable form `${VARIABLE:?message}` MUST keep failing the configuration when the variable is unset or empty, and the message MUST remain literal text.
- **FR-013**: The existing plain forms `$VARIABLE` and `${VARIABLE}` MUST keep their current behavior, including the warning that reports a variable that is not set.
- **FR-014**: The precedence between the environment map of the command and the environment of the process MUST NOT change.
- **FR-015**: The change MUST be covered by automated regression checks that fail before the change and pass after it, and it MUST NOT introduce a new runtime dependency.
- **FR-016**: The change MUST NOT alter the YAML configuration schema, the set of command-line flags, or the exported API of the public library package.
- **FR-017**: The user documentation MUST describe the default form, the supported reference forms, and the warning that is reported for an unsupported form.

### Key Entities *(include if feature involves data)*

- **Reference**: an expression inside a configuration value that stands for a value taken from the environment; written as `$NAME` or `${NAME}`.
- **Default value**: the fallback text attached to a reference with the `:-` marker; used when the referenced variable is unset or empty, and may itself contain references.
- **Expansion result**: the text that replaces a reference in a configuration value.
- **Environment map of the command**: the set of variables declared by a command in its configuration; it takes precedence over the environment of the process.
- **Environment of the process**: the variables inherited from the shell that runs the tool.
- **Warning**: a non-fatal message reported while a configuration is loaded; it names the command and the reference that caused it and does not stop the run.
- **Unsupported form**: a reference that uses a marker the tool does not implement; it expands to an empty value and is reported with the unsupported-syntax warning.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of configurations that use `${VARIABLE:-default}` with an unset variable expand to the default value.
- **SC-002**: 100% of configurations that use `${VARIABLE:-default}` with a variable that is set to a non-empty value expand to the value of that variable.
- **SC-003**: 100% of configurations that use `${VARIABLE:-default}` with a variable that is set to an empty value expand to the default value.
- **SC-004**: 0 warnings are reported for a reference that carries a default value, in every case of a set, unset, or empty variable.
- **SC-005**: 100% of unsupported forms produce a warning that names the expression and states that the syntax is not supported, and 0 of them are reported as a variable that is not set.
- **SC-006**: 100% of configurations that contain an unsupported form still load and still launch their commands.
- **SC-007**: 100% of references inside a default value resolve with the same precedence as top-level references — the environment map of the command before the environment of the process.
- **SC-008**: 0 warnings are produced for a default value that is not used because the referenced variable is set.
- **SC-009**: 100% of configurations that rely on the required-variable form keep failing with the same error and message as before the change.
- **SC-010**: 0 of the existing automated verification checks regress because of the change.
- **SC-011**: The new automated checks for the default form, for the unsupported-form warning, and for nested references fail before the change and pass after it.

## Assumptions

- The default form follows the common shell convention: the fallback applies when the variable is unset **or** set to an empty value, matching the behavior that the existing required-variable form already has.
- Only the `:-` default marker is supported. The single-dash form `${VARIABLE-default}`, the alternative form `${VARIABLE:+value}`, and the assignment form `${VARIABLE:=value}` remain unsupported and are reported as unsupported forms.
- The message of the required-variable form `${VARIABLE:?message}` stays literal text; references are not expanded inside that message.
- A reference inside a default value resolves against the environment map of the command first and the environment of the process second, exactly like a top-level reference, and the same cycle detection applies.
- A reference that is not set and carries no default keeps the current behavior of expanding to an empty value and being reported as a warning.
- The change is confined to how configuration values are expanded; it does not add configuration fields, command-line flags, or public API.
- The documentation for environment variables in the project README is updated in the same change, as required by the project constitution.

## Out of Scope

- The other reported defects in the bug tracker (BUG-1, BUG-2, BUG-3, BUG-5 through BUG-10) and the hardening recommendations listed alongside them.
- The single-dash default form, the alternative-value form, the assignment form, and any other shell expansion feature such as command substitution or pattern matching.
- Expanding references inside the message of the required-variable form.
- Changes to the YAML configuration schema, the command-line flags, or the exported API of the public library package.
- A new user-facing setting that switches the expansion syntax on or off.
