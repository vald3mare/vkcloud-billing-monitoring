package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloud-manager/internal/billing"
)

func TestBillingAPI(t *testing.T) {
	tests := []struct {
		name, body, bearer, errorText string
		status                        int
	}{
		{"empty report", `{"items":[]}`, "", "", 200},
		{"exact string values", `{"items":[{"pid":"mcs123","usage_day":"2026-12-01","resource_id":"vm","resource_type":"compute","parameter_code":"cpu","resource_unit":"hour","resource_price":"0.0010","money":"9007199254740993.00000000001","bonus":"0.1200","value":"1e-8","labels":{"name":"vm"}}]}`, "", "", 200},
		{"exact numeric values", `{"items":[{"pid":"mcs123","usage_day":"2026-12-01","resource_id":"vm","resource_type":"compute","parameter_code":"cpu","resource_unit":"hour","resource_price":0.0010,"money":9007199254740993.00000000001,"bonus":0.1200,"value":1e-8,"labels":{"name":"vm"}}]}`, "", "", 200},
		{"bearer", `{"items":[]}`, "billing-only", "", 200},
		{"forbidden", `{"error":"forbidden"}`, "", "HTTP 403", 403},
		{"upstream error", `{"error":"internal"}`, "", "HTTP 500", 500},
		{"missing items", `{}`, "", "missing items", 200},
		{"wrong PID", `{"items":[{"pid":"mcs999","usage_day":"2026-12-01","money":"1","bonus":"0"}]}`, "", "unexpected Billing API item", 200},
		{"missing bonus", `{"items":[{"pid":"mcs123","usage_day":"2026-12-01","money":"1"}]}`, "", "unexpected Billing API item", 200},
		{"invalid amount", `{"items":[{"pid":"mcs123","usage_day":"2026-12-01","money":"bad","bonus":"0"}]}`, "", "invalid decimal", 200},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/billing/public/v1/projects/mcs123/reports/lite-granular" {
					t.Errorf("unexpected billing request: %s %s", r.Method, r.URL.Path)
				}
				p := r.URL.Query()
				if p.Get("date_from") != "2026-12-01" || p.Get("date_to") != "2026-12-31" || p.Get("timezone") != "Europe/Moscow" {
					t.Errorf("unexpected billing query: %v", p)
				}
				if tc.bearer != "" {
					if r.Header.Get("Authorization") != "Bearer "+tc.bearer || r.Header.Get("X-Auth-Token") != "" {
						t.Error("expected separate bearer token")
					}
				} else if r.Header.Get("X-Auth-Token") != "keystone-token" {
					t.Error("expected cached Keystone token")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			client.cred.BillingBearerToken = tc.bearer
			charges, err := client.Charges(context.Background(), "mcs123", billing.Period{
				DateFrom: "2026-12-01", DateTo: "2026-12-31", Timezone: "Europe/Moscow",
			})
			if tc.errorText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorText) || charges != nil {
					t.Fatalf("expected %q, got %+v: %v", tc.errorText, charges, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "exact string values" || tc.name == "exact numeric values" {
				if len(charges) != 1 {
					t.Fatalf("wrong charges: %+v", charges)
				}
				charge := charges[0]
				if charge.Money != "9007199254740993.00000000001" || charge.Bonus != "0.1200" ||
					charge.Value == nil || *charge.Value != "0.00000001" || charge.Detail.Price != "0.0010" ||
					charge.Detail.ParameterCode != "cpu" || charge.Detail.ResourceID != "vm" || charge.Labels["name"] != "vm" {
					t.Fatalf("wrong decoded charge: %+v", charge)
				}
			} else if len(charges) != 0 {
				t.Fatalf("expected no charges, got %+v", charges)
			}
		})
	}
}

func TestSeparateBillingCredentials(t *testing.T) {
	client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("configuring a billing client contacted VK Cloud")
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Setenv("VK_BILLING_OS_USERNAME", "billing-user")
	t.Setenv("VK_BILLING_OS_PASSWORD", "")
	if _, err := client.ForBilling(); err == nil {
		t.Fatal("accepted incomplete credentials")
	}
	t.Setenv("VK_BILLING_OS_PASSWORD", "billing-password")
	t.Setenv("VK_BILLING_OS_USER_DOMAIN_ID", "billing-domain")
	t.Setenv("VK_BILLING_OS_USER_DOMAIN_NAME", "")
	separate, err := client.ForBilling()
	if err != nil {
		t.Fatal(err)
	}
	if separate == client || separate.cred.Username != "billing-user" || separate.cred.UserDomainID != "billing-domain" ||
		separate.cred.ProjectID != client.cred.ProjectID || client.cred.Username != "local" {
		t.Fatal("billing credentials were not separated from inventory credentials")
	}
}

func TestNovaInventoryPages(t *testing.T) {
	for _, badLink := range []string{"", "https://invalid.example/nova/servers/detail?marker=first", "?limit=100"} {
		t.Run(badLink, func(t *testing.T) {
			client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/nova/servers/detail" ||
					r.Header.Get("X-Auth-Token") != "keystone-token" || r.URL.Query().Has("all_tenants") {
					t.Errorf("unexpected Nova request: %s %s", r.Method, r.URL)
				}
				if r.URL.Query().Get("marker") == "first" {
					fmt.Fprint(w, `{"servers":[{"id":"second","name":"management"}]}`)
					return
				}
				link := badLink
				if link == "" {
					link = "?limit=100&marker=first"
				}
				fmt.Fprintf(w, `{"servers":[{"id":"first","name":"worker"}],"servers_links":[{"rel":"next","href":%q}]}`, link)
			}))
			vms, err := client.ListVMs(context.Background())
			if badLink != "" {
				if err == nil {
					t.Fatalf("accepted unsafe or looping pagination URL %q", badLink)
				}
			} else if err != nil || len(vms) != 2 || vms[1].Name != "management" {
				t.Fatalf("unexpected VM list: %+v, %v", vms, err)
			}
		})
	}
}

func TestResourceOwnershipInventory(t *testing.T) {
	client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-Auth-Token") != "keystone-token" {
			t.Errorf("unexpected inventory request: %s %s", r.Method, r.URL)
		}
		switch r.URL.Path {
		case "/cinder/volumes/attached":
			fmt.Fprint(w, `{"volume":{"id":"attached","attachments":[{"server_id":"worker","attached_at":"2026-12-03T19:30:34.000000"}]}}`)
		case "/cinder/volumes/shared":
			fmt.Fprint(w, `{"volume":{"id":"shared","multiattach":true,"attachments":[{"server_id":"worker","attached_at":"2026-12-03T19:30:34.000000"}]}}`)
		case "/cinder/volumes/forbidden":
			w.WriteHeader(http.StatusForbidden)
		case "/cinder/snapshots/snapshot":
			fmt.Fprint(w, `{"snapshot":{"id":"snapshot","volume_id":"attached","created_at":"2026-12-05T05:30:00.000000"}}`)
		case "/network/v2.0/floatingips":
			if r.URL.Query().Get("floating_ip_address") != "192.0.2.1" {
				t.Error("wrong IP filter")
			}
			fmt.Fprint(w, `{"floatingips":[{"id":"ip","floating_ip_address":"192.0.2.1","port_id":"port","updated_at":"2026-12-01T00:00:00Z"}]}`)
		case "/network/v2.0/ports/port":
			fmt.Fprint(w, `{"port":{"id":"port","device_id":"worker","device_owner":"compute:nova","updated_at":"2026-12-02T00:00:00Z"}}`)
		default:
			t.Errorf("unexpected inventory path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	links, err := client.ResourceLinks(context.Background(), []billing.Charge{
		{Detail: billing.ChargeDetail{ResourceType: "volume", ResourceID: "attached"}},
		{Detail: billing.ChargeDetail{ResourceType: "volume", ResourceID: "shared"}},
		{Detail: billing.ChargeDetail{ResourceType: "volume", ResourceID: "forbidden"}},
		{Detail: billing.ChargeDetail{ResourceType: "ip_external", ResourceID: "192.0.2.1"}},
		{Detail: billing.ChargeDetail{ResourceType: "snapshot", ResourceID: "snapshot"}},
	})
	if err != nil || len(links) != 3 || links[0].VMID != "worker" || links[1].VMID != "worker" ||
		links[1].Since.Format(time.RFC3339) != "2026-12-02T00:00:00Z" || links[2].VMID != "worker" ||
		links[2].Since.Format(time.RFC3339) != "2026-12-05T05:30:00Z" {
		t.Fatalf("unexpected resource links: %+v, %v", links, err)
	}
}

func mockBillingClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(server.Client(), Credentials{
		AuthURL: server.URL + "/v3", Username: "local", Password: "local",
		UserDomainName: "Default", ProjectID: "openstack-project",
	})
	if err != nil {
		t.Fatal(err)
	}
	client.billingURL = server.URL + "/billing/public/v1"
	client.auth = session{
		token: "keystone-token", expires: time.Now().Add(time.Hour), computeURL: server.URL + "/nova",
		volumeURL: server.URL + "/cinder", networkURL: server.URL + "/network",
	}
	return client
}
