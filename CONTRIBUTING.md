# Contributing

Thanks for your interest in improving cgroupinfo!

* Open an issue first for larger changes so the approach can be discussed.
* Every new field needs a test with a synthetic cgroup tree built by
  `writeTree`; never copy files from a real machine into the tests.
* JSON field names are stable: scripts depend on them.

```sh
gofmt -l .
go vet ./...
go test -race ./...
golangci-lint run
```

Write descriptive commit messages in the imperative mood and add an entry to
the `Unreleased` section of `CHANGELOG.md` for user-visible changes.
