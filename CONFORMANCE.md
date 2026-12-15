# PHP Conformance Suite (Go Follower)

`laravel-go-vobject` verifies parity against the 100 shared PHP oracle fixtures generated from `sabre/vobject` `5.0.0` by the fixture owner, [`bowerbird-si/laravel-rust-vobject`](https://github.com/bowerbird-si/laravel-rust-vobject).

## Running the Go conformance suite

```sh
go test -v -run TestConformance .
```

`conformance_test.go` executes every case across all 8 groups (`mimedir`, `jcal_jcard`, `xcal_xcard`, `validate`, `vcard_convert`, `datetime_tz`, `recur`, `generators_splitters_itip`) and runs `TestConformanceManifestIntegrity` to assert exact case count (100), zero duplicate IDs, 1:1 case-to-fixture alignment, and 100% coverage of every `covered` ability in `parity.toml`.

## Syncing and verifying shared fixtures

Never edit files under `testdata/conformance/` directly. To refresh or verify the synced copy against the pinned commit in `parity.toml`:

```sh
./scripts/kit parity sync
./scripts/kit parity check
./scripts/kit parity validate
```

To add or regenerate PHP oracle fixtures, update the fixture owner repository (`bowerbird-si/laravel-rust-vobject`) using its `scripts/kit parity regenerate` workflow and then advance `[fixtures] source` in `parity.toml`.
