package vm

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/howlcipher/howlframe/internal/capability"
)

func TestSchemeScopedFetchDelegation(t *testing.T) {
	const authority = "example.test:8443"
	const httpsGrant = capability.FetchGrantPrefix + "https://" + authority
	const httpGrant = capability.FetchGrantPrefix + "http://" + authority
	const legacyGrant = capability.FetchGrantPrefix + authority
	const target = "https://" + authority + "/data"
	const fetch = `(fetch "` + target + `" "GET")`

	for _, path := range []struct {
		name, opcode, source string
		parent               capability.Capability
	}{
		{"spawn", "SPAWN", `(cli_app (spawn (grants %q) (lambda () ` + fetch + `)))`, capability.Process},
		{"spawn_agent", "SPAWN_AGENT", `(cli_app (spawn_agent "child" (grants %q) (task "work" ` + fetch + `)))`, capability.Process},
		{"route", "HTTP_ROUTE", `(http_server 0 (route "/" (grants %q) (lambda (req) (res 200 "text/plain" (bytes_to_string ` + fetch + `)))))`, capability.Network},
	} {
		for _, tc := range []struct {
			name, parent, requested string
			allowed                 bool
		}{
			{"scoped parent exact child", httpsGrant, httpsGrant, true},
			{"scoped parent legacy child", httpsGrant, legacyGrant, false},
			{"scoped parent opposite scheme child", httpsGrant, httpGrant, false},
			{"legacy parent scoped child", legacyGrant, httpsGrant, false},
		} {
			t.Run(path.name+"/"+tc.name, func(t *testing.T) {
				dispatches := make(chan string, 1)
				defer capability.SetFetchTransportForTest(receiptRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					dispatches <- req.URL.String()
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("authorized"))}, nil
				}))()

				_, prog := parseAndCompile(t, fmt.Sprintf(path.source, tc.requested))
				caps := []capability.Capability{path.parent, capability.Capability(tc.parent)}
				var out, errOut safeBuffer
				if path.name == "route" && tc.allowed {
					// Register the real VM route but stop before it listens on a port.
					env := NewBcEnv(nil)
					machine := &BCVM{prog: prog, env: env, Limits: DefaultLimits, AllowedCaps: caps, Out: &out, ErrOut: &errOut}
					route := prog.Main[1]
					machine.run(prog.Main[:2+int(route.IntOperand)], env)
					response := httptest.NewRecorder()
					env.vars["__http_mux"].(*http.ServeMux).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
					if response.Code != http.StatusOK || response.Body.String() != "authorized" {
						t.Fatalf("route response = %d %q; stderr = %s", response.Code, response.Body.String(), errOut.String())
					}
				} else {
					if path.name == "route" {
						// Even a regression that permits the grant must never start a listener.
						route := prog.Main[1]
						prog.Main = prog.Main[:2+int(route.IntOperand)]
					}
					evidence := RunBytecodeWithEvidence(prog, nil, DefaultExecutionPolicy(), caps, nil, &out, &errOut, 0)
					if tc.allowed {
						if evidence.RuntimeFailure != nil || evidence.ExitCode != 0 || errOut.String() != "" {
							t.Fatalf("delegation unexpectedly failed: %+v; stderr = %s", evidence.RuntimeFailure, errOut.String())
						}
					} else if evidence.RuntimeFailure == nil || evidence.RuntimeFailure.Code != "CAPABILITY_DENIED" || evidence.RuntimeFailure.Opcode != path.opcode {
						t.Fatalf("expected denial at %s before child execution: %+v", path.opcode, evidence.RuntimeFailure)
					}
				}

				if tc.allowed {
					select {
					case got := <-dispatches:
						if got != target {
							t.Fatalf("dispatched %q, want %q", got, target)
						}
					case <-time.After(2 * time.Second):
						t.Fatal("authorized child never dispatched fetch")
					}
				} else {
					// The VM rejects widening before scheduling the spawn or registering
					// the route. No child can reach a transport after this failure.
					select {
					case got := <-dispatches:
						t.Fatalf("denied child dispatched %q", got)
					default:
					}
				}
			})
		}
	}
}
