package vkcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

func TestCloudAPI(t *testing.T) {
	var authentications, starts, stops atomic.Int32
	var reject atomic.Bool
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("POST /identity/v3/auth/tokens", func(w http.ResponseWriter, r *http.Request) {
		authentications.Add(1)
		var body struct {
			Auth struct {
				Scope struct {
					Project struct {
						ID string `json:"id"`
					} `json:"project"`
				} `json:"scope"`
			} `json:"auth"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Auth.Scope.Project.ID != "project" {
			t.Error("incorrect Keystone request")
		}
		w.Header().Set("X-Subject-Token", "token")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"token":{"expires_at":%q,"catalog":[{"type":"compute","endpoints":[{"interface":"public","region":"other","url":"https://wrong.example/v2.1"},{"interface":"public","region":"region","url":%q}]}]}}`, time.Now().Add(time.Hour).Format(time.RFC3339), server.URL+"/compute/v2.1")
	})
	mux.HandleFunc("GET /compute/v2.1/servers/vm", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "token" {
			t.Error("missing Nova token")
		}
		if reject.Swap(false) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"server":{"id":"vm","name":"test","status":"SHUTOFF","OS-EXT-STS:task_state":null}}`)
	})
	mux.HandleFunc("POST /compute/v2.1/servers/vm/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "token" {
			t.Error("missing Nova token")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if v, ok := body["os-start"]; ok && v == nil {
			starts.Add(1)
		} else if v, ok := body["os-stop"]; ok && v == nil {
			stops.Add(1)
		} else {
			t.Error("unexpected action body")
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /monitoring/query/v2/project/query_range", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query()
		if r.Header.Get("X-Auth-Token") != "token" || p.Get("namespace") != "default" || p.Get("query") != `cpu_usage_user{vm_uuid="vm"}` || p.Get("start") == "" || p.Get("end") == "" || p.Get("step") != "1m0s" {
			t.Error("unexpected monitoring request")
		}
		fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"vm_uuid":"vm"},"values":[[1710430800,"10.5"],[1710430860,"NaN"]]}]}}`)
	})
	server = httptest.NewTLSServer(mux)
	defer server.Close()
	c, err := NewClient(server.Client(), Credentials{AuthURL: server.URL + "/identity/v3", Username: "user", Password: "secret", UserDomainName: "Default", ProjectID: "project", Region: "region", MonitoringURL: server.URL + "/monitoring/query/v2"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	vm, err := c.Get(ctx, "vm")
	if err != nil || vm.Status != instance.StatusShutoff {
		t.Fatalf("get VM: %+v %v", vm, err)
	}
	if err := c.Start(ctx, "vm"); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(ctx, "vm"); err != nil {
		t.Fatal(err)
	}
	end := time.Now()
	series, err := c.QueryRange(ctx, monitoring.RangeQuery{Query: monitoring.Query{Namespace: "default", Expression: `cpu_usage_user{vm_uuid="vm"}`}, Start: end.Add(-time.Hour), End: end, Step: time.Minute})
	if err != nil || len(series) != 1 || len(series[0].Values) != 2 || series[0].Values[1].Value != "NaN" {
		t.Fatalf("query metrics: %+v %v", series, err)
	}
	if authentications.Load() != 1 || starts.Load() != 1 || stops.Load() != 1 {
		t.Fatal("unexpected requests or token was not reused")
	}
	reject.Store(true)
	if _, err := c.Get(ctx, "vm"); err == nil {
		t.Fatal("expected unauthorized error")
	}
	if _, err := c.Get(ctx, "vm"); err != nil {
		t.Fatal(err)
	}
	if authentications.Load() != 2 {
		t.Fatal("401 did not invalidate token")
	}
}
