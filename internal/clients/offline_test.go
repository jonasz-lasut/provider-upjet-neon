// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	neonprovider "github.com/neondatabase/terraform-provider-neon/provider"
)

const (
	// neonAPIHost is the host the Neon SDK sends every request to. It has no
	// setting for another one.
	neonAPIHost = "console.neon.tech"

	exampleProject   = "neon_project"
	exampleProjectID = "example-project-00000000"
)

// realDefaultTransport is the default transport of net/http, kept so a test
// can put it back after EnableOfflineHTTPTransport.
var realDefaultTransport = http.DefaultTransport

// egress records the requests that leave the process. See proxyRecorder.
var egress *proxyRecorder

// proxyRecorder is an HTTP proxy that records every request routed through it
// and forwards none of them.
//
// The Neon API host is fixed, so a test can't point the provider at a local
// server. http.DefaultTransport honours HTTPS_PROXY though, so a proxy that
// records and refuses is a tripwire on the network boundary of the process: a
// request can't reach Neon without being recorded here first.
type proxyRecorder struct {
	url string

	mu   sync.Mutex
	seen []string
}

func (p *proxyRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.seen = append(p.seen, r.Method+" "+r.Host)
	p.mu.Unlock()
	http.Error(w, "blocked by the egress tripwire", http.StatusBadGateway)
}

func (p *proxyRecorder) records() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

func (p *proxyRecorder) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seen = nil
}

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	lc := &net.ListenConfig{}
	l, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot listen for the egress tripwire: %v\n", err)
		return 1
	}
	defer l.Close() //nolint:errcheck // the process is exiting

	egress = &proxyRecorder{url: "http://" + l.Addr().String()}
	srv := &http.Server{Handler: egress, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(l)   //nolint:errcheck // Serve always returns a non-nil error
	defer srv.Close() //nolint:errcheck // the process is exiting

	// net/http reads the proxy environment once per process, so it is set
	// before any test makes a request and outlives every one of them.
	os.Setenv("HTTP_PROXY", egress.url)  //nolint:errcheck // set before the tests run
	os.Setenv("HTTPS_PROXY", egress.url) //nolint:errcheck // set before the tests run
	os.Setenv("NO_PROXY", "")            //nolint:errcheck // set before the tests run

	return m.Run()
}

func TestOfflineTerraformSetupBuilder(t *testing.T) {
	// The setup reads neither the cluster nor the resource: both are nil.
	setup, err := OfflineTerraformSetupBuilder(nil)(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("OfflineTerraformSetupBuilder(...): %v", err)
	}
	want := map[string]any{keyAPIKey: offlineAPIKey}
	if diff := cmp.Diff(want, map[string]any(setup.Configuration)); diff != "" {
		t.Errorf("OfflineTerraformSetupBuilder(...): -want, +got:\n%s", diff)
	}
}

// projectReader is the real Neon provider, configured the way the offline
// setup configures it, together with a request to read a project from the API.
func projectReader(t *testing.T) (tfprotov6.ProviderServer, *tfprotov6.ReadResourceRequest) {
	t.Helper()
	t.Setenv("NEON_API_KEY", "")

	ctx := context.Background()
	server := providerserver.NewProtocol6(neonprovider.New("test")())()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema(): %v", err)
	}
	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{
		TerraformVersion: "1.11.0",
		Config:           dynamicValue(t, schemas.Provider.ValueType(), map[string]any{keyAPIKey: offlineAPIKey}),
	})
	if err != nil {
		t.Fatalf("ConfigureProvider(): %v", err)
	}
	if detail := errorDetails(configured.Diagnostics); detail != "" {
		t.Fatalf("ConfigureProvider(): %s", detail)
	}
	return server, &tfprotov6.ReadResourceRequest{
		TypeName:     exampleProject,
		CurrentState: dynamicValue(t, schemas.ResourceSchemas[exampleProject].ValueType(), map[string]any{"id": exampleProjectID}),
	}
}

func dynamicValue(t *testing.T, typ tftypes.Type, content map[string]any) *tfprotov6.DynamicValue {
	t.Helper()
	encoded, err := json.Marshal(content)
	if err != nil {
		t.Fatalf("cannot encode %v: %v", content, err)
	}
	value, err := tftypes.ValueFromJSONWithOpts(encoded, typ, tftypes.ValueFromJSONOpts{}) //nolint:staticcheck // the conversion upjet uses
	if err != nil {
		t.Fatalf("the upstream schema rejects %s: %v", encoded, err)
	}
	dynamic, err := tfprotov6.NewDynamicValue(typ, value)
	if err != nil {
		t.Fatalf("cannot encode a value: %v", err)
	}
	return &dynamic
}

func errorDetails(diagnostics []*tfprotov6.Diagnostic) string {
	var details []string
	for _, d := range diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			details = append(details, d.Summary+": "+d.Detail)
		}
	}
	return strings.Join(details, "\n")
}

// TestOfflineHTTPTransport reads a project through the real Neon provider.
// With the default transport of net/http the request leaves the process and
// the tripwire records it. After EnableOfflineHTTPTransport a provider
// configured the same way sends nothing.
func TestOfflineHTTPTransport(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(func() { http.DefaultTransport = realDefaultTransport })

	http.DefaultTransport = realDefaultTransport
	egress.reset()
	online, read := projectReader(t)
	if _, err := online.ReadResource(ctx, read); err != nil {
		t.Fatalf("ReadResource() online: %v", err)
	}
	if !strings.Contains(strings.Join(egress.records(), "\n"), neonAPIHost) {
		t.Fatalf("ReadResource() online: the tripwire recorded %v and no request to %s, so this test can't tell a blocked request from one that is never made", egress.records(), neonAPIHost)
	}

	EnableOfflineHTTPTransport()
	egress.reset()
	offline, read := projectReader(t)
	response, err := offline.ReadResource(ctx, read)
	if err != nil {
		t.Fatalf("ReadResource() offline: %v", err)
	}
	if diff := cmp.Diff([]string(nil), egress.records()); diff != "" {
		t.Errorf("ReadResource() offline: requests that left the process, -want +got:\n%s", diff)
	}
	// The Terraform provider wraps the lines of the error it reports.
	detail := strings.Join(strings.Fields(errorDetails(response.Diagnostics)), " ")
	if blocked := "the offline diff server blocked an outbound request"; !strings.Contains(detail, blocked) {
		t.Errorf("ReadResource() offline: want an error containing %q, got %q", blocked, detail)
	}
}
