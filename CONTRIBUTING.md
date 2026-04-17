# Contributing

Contributions are welcome — bug reports, feature ideas, and pull requests.

## Getting started

```sh
git clone https://github.com/matzalazar/radar
cd radar
make build
make test
```

## Submitting changes

1. Open an issue before starting non-trivial work.
2. Fork the repo and create a branch from `main`.
3. Add tests for any new behavior.
4. Run `make vet` and `make test` before pushing.
5. Open a pull request with a clear description of what and why.

## Guidelines

- Keep PRs focused — one concern per PR.
- Follow the existing code style (standard Go conventions).
- Commit messages should follow the `type: description` convention (`feat:`, `fix:`, `docs:`, etc.).
