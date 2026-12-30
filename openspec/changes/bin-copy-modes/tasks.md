## 1. Copy modes

- [ ] 1.1 `CopyMode` and its parser in `pkg/dbwrappers`; `BINConfig.Copy` instead of `OpenInPlace`
- [ ] 1.2 `lifecycle`: open in place or wait for the copy by mode, pending copy with retry, no seed first
- [ ] 1.3 `dbsource.Start` runs `beforePass` at the start of every pass, also with nothing to watch
- [ ] 1.4 A failed copy leaves no partial file

## 2. Configuration

- [ ] 2.1 `databaseSources.<name>.copy`, valid on `bin` only; remove `localCopy`

## 3. Tests and documentation

- [ ] 3.1 Package tests: each mode, `path`, bundled file, failed copy and retry, Close during the copy
- [ ] 3.2 Compose route and Pester cases for the three modes
- [ ] 3.3 `docs/configuration.md` and `docs/databases.md`
