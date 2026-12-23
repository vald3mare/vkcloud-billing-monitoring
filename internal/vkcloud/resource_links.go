package vkcloud

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"cloud-manager/internal/billing"
)

type volumeDetails struct {
	Volume struct {
		ID          string `json:"id"`
		Multiattach bool   `json:"multiattach"`
		Attachments []struct {
			ServerID   string `json:"server_id"`
			AttachedAt string `json:"attached_at"`
		} `json:"attachments"`
	} `json:"volume"`
}

type snapshotDetails struct {
	Snapshot struct {
		ID        string `json:"id"`
		VolumeID  string `json:"volume_id"`
		CreatedAt string `json:"created_at"`
	} `json:"snapshot"`
}

type floatingIP struct {
	ID        string `json:"id"`
	Address   string `json:"floating_ip_address"`
	PortID    string `json:"port_id"`
	UpdatedAt string `json:"updated_at"`
}

type portDetails struct {
	Port struct {
		ID        string `json:"id"`
		DeviceID  string `json:"device_id"`
		Owner     string `json:"device_owner"`
		UpdatedAt string `json:"updated_at"`
	} `json:"port"`
}

func (c *Client) ResourceLinks(ctx context.Context, charges []billing.Charge) ([]billing.ResourceLink, error) {
	s, err := c.authenticated(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[[2]string]bool)
	var links []billing.ResourceLink
	for _, charge := range charges {
		id := charge.Detail.ResourceID
		category := billing.Category(charge.Detail.ResourceType)
		kind := charge.Detail.ResourceType
		if category == "ip" {
			kind = "ip_external"
		}
		key := [2]string{kind, id}
		if !validResourceSegment(id) || seen[key] {
			continue
		}
		seen[key] = true
		var link *billing.ResourceLink
		switch {
		case category == "volume" && s.volumeURL != "":
			link, err = c.volumeLink(ctx, s, id)
		case kind == "snapshot" && s.volumeURL != "":
			link, err = c.snapshotLink(ctx, s, id)
		case category == "ip" && s.networkURL != "":
			link, err = c.floatingIPLink(ctx, s, id)
		}
		if err != nil {
			return nil, fmt.Errorf("read %s resource: %w", category, err)
		}
		if link != nil {
			links = append(links, *link)
		}
	}
	return links, nil
}

func (c *Client) snapshotLink(ctx context.Context, s session, id string) (*billing.ResourceLink, error) {
	base, err := endpoint(s.volumeURL)
	if err != nil {
		return nil, err
	}
	var data snapshotDetails
	found, err := c.readInventory(ctx, s.token, strings.TrimRight(base.String(), "/")+"/snapshots/"+url.PathEscape(id), &data, true)
	if !found || err != nil || !strings.EqualFold(data.Snapshot.ID, id) || !validResourceSegment(data.Snapshot.VolumeID) {
		return nil, err
	}
	created := inventoryTime(data.Snapshot.CreatedAt)
	if created.IsZero() {
		return nil, nil
	}
	volume, err := c.volumeLink(ctx, s, data.Snapshot.VolumeID)
	if volume == nil || err != nil || volume.Since.After(created) {
		return nil, err
	}
	return &billing.ResourceLink{ResourceType: "snapshot", ResourceID: id, VMID: volume.VMID, Since: created}, nil
}

func (c *Client) volumeLink(ctx context.Context, s session, id string) (*billing.ResourceLink, error) {
	base, err := endpoint(s.volumeURL)
	if err != nil {
		return nil, err
	}
	var data volumeDetails
	found, err := c.readInventory(ctx, s.token, strings.TrimRight(base.String(), "/")+"/volumes/"+url.PathEscape(id), &data, true)
	if !found || err != nil || !strings.EqualFold(data.Volume.ID, id) || data.Volume.Multiattach || len(data.Volume.Attachments) != 1 {
		return nil, err
	}
	attachment := data.Volume.Attachments[0]
	since := inventoryTime(attachment.AttachedAt)
	if since.IsZero() || attachment.ServerID == "" {
		return nil, nil
	}
	return &billing.ResourceLink{ResourceType: "volume", ResourceID: id, VMID: attachment.ServerID, Since: since}, nil
}

func (c *Client) floatingIPLink(ctx context.Context, s session, id string) (*billing.ResourceLink, error) {
	base, err := endpoint(s.networkURL)
	if err != nil {
		return nil, err
	}
	address := strings.TrimRight(base.String(), "/")
	if !strings.HasSuffix(address, "/v2.0") {
		address += "/v2.0"
	}
	ip, err := c.findFloatingIP(ctx, s, address, id)
	if err != nil || !validResourceSegment(ip.PortID) {
		return nil, err
	}
	ipSince := inventoryTime(ip.UpdatedAt)
	if ipSince.IsZero() {
		return nil, nil
	}
	var data portDetails
	found, err := c.readInventory(ctx, s.token, address+"/ports/"+url.PathEscape(ip.PortID), &data, true)
	if !found || err != nil || data.Port.ID != ip.PortID || !strings.HasPrefix(data.Port.Owner, "compute:") {
		return nil, err
	}
	portSince := inventoryTime(data.Port.UpdatedAt)
	if portSince.IsZero() || data.Port.DeviceID == "" {
		return nil, nil
	}
	return &billing.ResourceLink{
		ResourceType: "floating_ip", ResourceID: id, VMID: data.Port.DeviceID, Since: latestTime(portSince, ipSince),
	}, nil
}

func (c *Client) findFloatingIP(ctx context.Context, s session, base, id string) (floatingIP, error) {
	if ip, err := netip.ParseAddr(id); err == nil {
		params := url.Values{"floating_ip_address": {ip.String()}}
		var data struct {
			IPs   []floatingIP `json:"floatingips"`
			Links []struct {
				Rel string `json:"rel"`
			} `json:"floatingips_links"`
		}
		found, err := c.readInventory(ctx, s.token, base+"/floatingips?"+params.Encode(), &data, true)
		if !found || err != nil || len(data.IPs) != 1 {
			return floatingIP{}, err
		}
		for _, link := range data.Links {
			if link.Rel == "next" {
				return floatingIP{}, nil
			}
		}
		if actual, err := netip.ParseAddr(data.IPs[0].Address); err == nil && actual == ip {
			return data.IPs[0], nil
		}
		return floatingIP{}, nil
	}
	var data struct {
		IP floatingIP `json:"floatingip"`
	}
	found, err := c.readInventory(ctx, s.token, base+"/floatingips/"+url.PathEscape(id), &data, true)
	if !found || err != nil || !strings.EqualFold(data.IP.ID, id) {
		return floatingIP{}, err
	}
	return data.IP, nil
}

func validResourceSegment(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\%")
}

func inventoryTime(value string) time.Time {
	if stamp, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return stamp
	}
	stamp, _ := time.Parse("2006-01-02T15:04:05", value)
	return stamp
}

func latestTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
