# Contributing Guidelines

Thank you for contributing to Launch Maestro! Please follow these guidelines.

## Code of Conduct

- Be respectful and inclusive
- Focus on constructive feedback
- No harassment or discrimination

## Getting Started

1. Fork the repository
2. Create a feature branch: `git checkout -b feature/my-feature`
3. Make your changes
4. Run all checks: `make test lint vet fmt`
5. Submit a Pull Request

## Pull Request Requirements

### Before Submitting
- [ ] All tests pass (`make test`)
- [ ] Linter passes (`make lint`)
- [ ] Code formatted (`make fmt`)
- [ ] Go vet passes (`make vet`)
- [ ] New code has tests
- [ ] Documentation updated if needed
- [ ] Commits are atomic and descriptive

### PR Title Format
```
<type>(<scope>): <description>

Types: feat, fix, docs, style, refactor, test, chore
Scope: config, launcher, logger, cmd, build, deps
```

Examples:
- `feat(config): add support for command retries`
- `fix(launcher): handle context cancellation during detach`
- `docs: update AGENTS.md with testing guidelines`

### Commit Messages
Follow Conventional Commits:
```
type(scope): subject

body (optional)

footer (optional)
```

## Code Review Process

1. Author submits PR
2. Automated checks run (GitHub Actions)
3. Maintainer reviews code
4. Address feedback
5. Squash and merge

## Branch Strategy

- `main` - Stable, production-ready
- Feature branches from `main`
- Hotfix branches from `main` for urgent fixes

## Reporting Issues

Use GitHub Issues with:
- Clear title
- Steps to reproduce
- Expected vs actual behavior
- Environment (Go version, OS)
- Config example if applicable

## Security

Report security vulnerabilities privately via email to maintainers. Do not open public issues for security bugs.

## License

By contributing, you agree your contributions will be licensed under the GNU General Public License v3.0.
