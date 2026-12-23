package vkcloud

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
)

type Credentials struct {
	AuthURL            string
	Username           string
	Password           string
	UserDomainName     string
	UserDomainID       string
	ProjectID          string
	Region             string
	ComputeURL         string
	MonitoringURL      string
	BillingBearerToken string
}

type Client struct {
	http       *http.Client
	cred       Credentials
	mu         sync.Mutex
	auth       session
	billingURL string
}

func CredentialsFromEnv(monitoringURL string) Credentials {
	return Credentials{
		AuthURL:            os.Getenv("OS_AUTH_URL"),
		Username:           os.Getenv("OS_USERNAME"),
		Password:           os.Getenv("OS_PASSWORD"),
		UserDomainName:     os.Getenv("OS_USER_DOMAIN_NAME"),
		UserDomainID:       os.Getenv("OS_USER_DOMAIN_ID"),
		ProjectID:          os.Getenv("OS_PROJECT_ID"),
		Region:             os.Getenv("OS_REGION_NAME"),
		ComputeURL:         os.Getenv("OS_COMPUTE_ENDPOINT"),
		MonitoringURL:      monitoringURL,
		BillingBearerToken: os.Getenv("VK_BILLING_BEARER_TOKEN"),
	}
}

func NewClient(httpClient *http.Client, credentials Credentials) (*Client, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("HTTP client is required")
	}
	if credentials.Username == "" || credentials.Password == "" || credentials.ProjectID == "" {
		return nil, fmt.Errorf("OS_USERNAME, OS_PASSWORD and OS_PROJECT_ID are required")
	}
	if credentials.UserDomainID == "" && credentials.UserDomainName == "" {
		return nil, fmt.Errorf("OS_USER_DOMAIN_ID or OS_USER_DOMAIN_NAME is required")
	}
	if _, err := endpoint(credentials.AuthURL); err != nil {
		return nil, fmt.Errorf("OS_AUTH_URL: %w", err)
	}
	if !strings.HasSuffix(strings.TrimRight(credentials.AuthURL, "/"), "/v3") {
		return nil, fmt.Errorf("OS_AUTH_URL must be a versioned Keystone v3 URL")
	}
	for _, value := range []string{credentials.ComputeURL, credentials.MonitoringURL} {
		if value != "" {
			if _, err := endpoint(value); err != nil {
				return nil, err
			}
		}
	}
	transport := *httpClient
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{http: &transport, cred: credentials, billingURL: "https://msk.cloud.vk.ru/billing/public/v1"}, nil
}
