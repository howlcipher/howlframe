# Application API test isolation

Task: `howlframe:app_test_port_conflict`, plan 5. Original base `fa8a8254`; current runtime prerequisite base `efba22a3`.

## Findings

The original task server used port 8091 across independent scenarios. Deleting the remaining lifecycle task did not reset the next ID counter, and stress accepted at least 100 records because concurrency had already populated the shared store. Status used port 8090 and a fixed startup delay. The state coupling is a source inspection finding. The port conflict is reproduced at runtime: when the port in an application's source is already held, the unmodified server exits with `address already in use`. `CompileWithOccupiedPort` keeps that reproduction in both suites.

## Earlier overlay implementation

The shared test helper overlays only the VM's serving call in the child Go build. It binds IPv4 loopback port zero once, reports the allocated address and serves on that listener. The original application source, compiled bytecode, VM source and production defaults are retained. The overlay explicitly checks that its replacement site is unique. Its maintenance cost is coupling to the VM serving call. A closed reservation followed by rebinding would introduce a port race. A production listener API would broaden the scope.

Task scenarios create fresh subprocesses, including each validation case, capability success and standalone bytecode. Existing lifecycle and concurrent requests retain their intended shared state within each scenario. Status uses an explicit environment fixture and bounded HTTP readiness polling. Process exit is broadcast by closing a channel, so startup failure and cleanup can both observe completion. Readiness waits up to two minutes to allow for an uncached build, while an exited server is reported at once.

The conflict reproduction does not use 8090 or 8091. An earlier version held those ports from `TestMain` and retried when another process owned them. Review found that the reproduction could then bind the port itself if the owner released it between retries. No test can guarantee ownership of a machine-wide fixed port, so the dependency was removed. Each `configured_port_occupied` subtest now binds loopback port zero, keeps that listener open, and compiles a temporary copy of the application source with its port literal set to the owned port. That bytecode must fail to bind without the overlay and must serve with it. The helper rejects source that does not contain exactly one literal `http_server` port. Neither suite binds 8090 or 8091: the remaining runs of the original bytecode without the overlay are capability denials, which fail before listening.

## Test impact assessment

Existing lifecycle, validation, capability denial, standalone bytecode, concurrency and stress assertions remain relevant. The shared state cleanup and permissive stress count were obsolete. Fresh-state checks, sequential stress IDs, exact stress counts, successful concurrent response status and an overlapping two-server state isolation scenario strengthen the existing integration tier. Concurrent ID uniqueness remains outside the contract because the application counter is not atomic. `internal/testutil/app_server_test.go` covers overlay drift (no serving call, or more than one), port replacement (exactly one literal port required) and early server exit followed by cleanup. Full regression is reserved for the coordinator.

## Runtime listener prerequisite follow-up

The independent architecture review required the overlay to be replaced because it bypassed the ordinary runner. The listener prerequisite in `efba22a3` provides `run --listen-host 127.0.0.1 --ephemeral-http-listener`. The test helper now runs the ordinary artifact through that CLI, validates the reported stdout address and port before sending a readiness request, and keeps stderr separate for startup diagnostics. The occupied-port control runs the same CLI without the ephemeral option and holds the conflicting port open through the successful ephemeral run. No application or runtime source changes are required.

The overlay drift unit test is obsolete because the compiler overlay has been removed. Runtime listener behavior is protected by `TestEphemeralHTTPListener` and its related rejection and bind-failure tests, and the application suites exercise the normal runner with the real option. The helper tests retain literal port replacement and early exit cleanup, and cover malformed or unexpected listener addresses. The historical overlay verification below applies to the earlier implementation only.

The initial runtime prerequisite follow-up reproduced the obsolete overlay error with `TestStartAppServerReportsEarlyExit`, then passed `GOFLAGS=-buildvcs=false GOMAXPROCS=2 HOWL_FORBID_LOCAL_INFERENCE=1 go test ./apps/task_api ./apps/status_api ./internal/testutil -count=3` on the revised helper and tests. Task API took 24.989 s, status API 5.347 s, and testutil 0.918 s. The full regression remains the coordinator's responsibility.

The existing application suites used Unix process groups at the original base. The shared helper and its tests, along with both application integration suites, now declare that platform scope with `//go:build unix`. This keeps the helper's use of `syscall.Setpgid` and `syscall.Kill` out of non-Unix package builds while retaining bounded process-group cleanup on supported hosts.

Final host verification passed `GOFLAGS=-buildvcs=false GOMAXPROCS=2 HOWL_FORBID_LOCAL_INFERENCE=1 go test ./apps/task_api ./apps/status_api ./internal/testutil -count=3` (task API 23.988 s, status API 4.617 s, testutil 0.913 s). The Windows package selection excludes both helper files. `GOOS=windows GOARCH=amd64 GOFLAGS=-buildvcs=false GOMAXPROCS=2 go build ./...` still fails on `syscall.Flock`, `LOCK_EX` and `LOCK_UN` in `internal/testutil/fetch_fixture.go`, which also uses these symbols at the original base `fa8a8254`. The new helper no longer contributes any cross-build errors.

## Earlier overlay verification

The first implementation sandbox denied socket creation, so occupied-port acceptance was left open there. It was completed in the review rework, where local sockets were available. These commands passed on the earlier overlay implementation:

* `go test ./apps/task_api ./apps/status_api -count=3`
* `go test -count=10 -shuffle=on ./apps/task_api`
* `go test -count=10 -shuffle=on ./apps/status_api`
* `go test -v -race -count=1 ./internal/testutil`

`go vet` and `gofmt -l` reported nothing for the three packages. The full `go test ./...` regression was not run here.
