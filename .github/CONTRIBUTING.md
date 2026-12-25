# Contribution Guide

Thank you for considering contributing to Szamlazz.hu for Laravel Go! Please review the following guidelines before submitting a pull request.

For significant changes, please open an issue first so we can discuss the approach.

## Process

1. Fork the project
2. Create a new branch
3. Code, test, commit, and push
4. Open a pull request detailing your changes

## Guidelines

- Ensure the formatting and the lints pass; see [Lint](#lint).
- Send a coherent commit history, making sure each commit in your pull request is meaningful.
- You may need to [rebase](https://git-scm.com/book/en/v2/Git-Branching-Rebasing) to avoid merge conflicts.
- Please remember that we follow [SemVer](https://semver.org/). Until 1.0, a minor version may break the API.
- The guides are bilingual: change `docs/en/` and `docs/hu/` together.
- The request fixtures under `testdata/requests/` come from the PHP package's `szamlazzhu:export-request-xml` command. Never write or edit one by hand.

## Lint

Check the formatting and lint your code:

```bash
gofmt -l .
```

```bash
go vet ./...
```

```bash
go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...
```

## Tests

Run all tests. They compile the examples of the README and of the guides too:

```bash
go test -race ./...
```

The tests in `live_test.go` call the real szamlazz.hu, so they are skipped without a key. They only send requests that issue no document. Run them with the Számla Agent key of a test account when you change what the package sends or reads:

```bash
SZAMLAZZHU_LIVE_API_KEY=... go test -run TestLive -count=1 -v .
```
