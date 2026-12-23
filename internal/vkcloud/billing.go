package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"

	"cloud-manager/internal/billing"
)

type billingResponse struct {
	Items []struct {
		billing.ChargeDetail
		PID    string            `json:"pid"`
		Day    string            `json:"usage_day"`
		Value  *billing.Decimal  `json:"value"`
		Money  *billing.Decimal  `json:"money"`
		Bonus  *billing.Decimal  `json:"bonus"`
		Labels map[string]string `json:"labels"`
	} `json:"items"`
}

func (c *Client) ForBilling() (*Client, error) {
	username, password := os.Getenv("VK_BILLING_OS_USERNAME"), os.Getenv("VK_BILLING_OS_PASSWORD")
	if c.cred.BillingBearerToken != "" || (username == "" && password == "") {
		return c, nil
	}
	if username == "" || password == "" {
		return nil, fmt.Errorf("VK_BILLING_OS_USERNAME and VK_BILLING_OS_PASSWORD must be set together")
	}
	credentials := c.cred
	credentials.Username, credentials.Password = username, password
	domainID, domainName := os.Getenv("VK_BILLING_OS_USER_DOMAIN_ID"), os.Getenv("VK_BILLING_OS_USER_DOMAIN_NAME")
	if domainID != "" || domainName != "" {
		credentials.UserDomainID, credentials.UserDomainName = domainID, domainName
	}
	return NewClient(c.http, credentials)
}

func (c *Client) Charges(ctx context.Context, pid string, period billing.Period) ([]billing.Charge, error) {
	token, header := c.cred.BillingBearerToken, "Authorization"
	var keystoneToken string
	if token == "" {
		s, err := c.authenticated(ctx)
		if err != nil {
			return nil, err
		}
		keystoneToken = s.token
		header, token = "X-Auth-Token", keystoneToken
	} else {
		token = "Bearer " + token
	}
	params := url.Values{
		"date_from": {period.DateFrom},
		"date_to":   {period.DateTo},
		"timezone":  {period.Timezone},
	}
	address := c.billingURL + "/projects/" + url.PathEscape(pid) + "/reports/lite-granular?" + params.Encode()
	response, err := c.requestWithHeader(ctx, header, token, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if err := c.checkResponse(response, http.StatusOK, keystoneToken); err != nil {
		return nil, err
	}
	var data billingResponse
	if err := decode(response, &data); err != nil {
		return nil, fmt.Errorf("decode Billing API report: %w", err)
	}
	if data.Items == nil {
		return nil, fmt.Errorf("Billing API response missing items")
	}
	charges := make([]billing.Charge, 0, len(data.Items))
	for i, item := range data.Items {
		if item.PID != pid || item.Day == "" || item.Money == nil || item.Bonus == nil {
			return nil, fmt.Errorf("incomplete or unexpected Billing API item at index %d", i)
		}
		charges = append(charges, billing.Charge{
			Day: item.Day, Detail: item.ChargeDetail, Value: item.Value,
			Money: *item.Money, Bonus: *item.Bonus, Labels: item.Labels,
		})
	}
	return charges, nil
}
