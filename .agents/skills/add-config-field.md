# Skill: Add Config Field

## When to use
User asks to add a new field to the YAML configuration.

## Steps
1. Add field to `internal/config/config.go` Command struct
2. Add YAML tag with appropriate name
3. Update `validate()` if field has constraints
4. Update `setDefaults()` if field needs default value
5. Update `resolveEnvVars()` if field supports environment variables
6. Add test in `config_test.go`
7. Update `config.example.yaml` with example

## Example
User: "Add retry_count field to commands"
→ See steps above
