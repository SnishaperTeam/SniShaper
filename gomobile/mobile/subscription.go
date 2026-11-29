package mobile

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SnishaperTeam/snishaper-core/subscription"
)

// Subscription support mirrors the desktop app.App binding surface (see
// ../../app/app_subscription.go). The JSON shapes are byte-compatible with the
// desktop bindings so the shared frontend needs no platform branch here.

const (
	subscriptionNodeTestTimeout = 5 * time.Second
	subscriptionServiceTimeout  = 5 * time.Second
	subscriptionNodeTestURL     = "https://www.gstatic.com/generate_204"
)

// subscriptionInfo is the frontend-facing shape of a subscription (identical
// to the desktop app.SubscriptionInfo JSON).
type subscriptionInfo struct {
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	URL        string                 `json:"url"`
	Builtin    bool                   `json:"builtin"`
	Active     bool                   `json:"active"`
	UpdatedAt  int64                  `json:"updated_at"`
	Upload     int64                  `json:"upload"`
	Download   int64                  `json:"download"`
	Total      int64                  `json:"total"`
	Left       int64                  `json:"left"`
	ExpireTime int64                  `json:"expire_time"`
	NodeCount  int                    `json:"node_count"`
	RuleCount  int                    `json:"rule_count"`
	Groups     []subscription.Group   `json:"groups"`
	Nodes      []subscriptionNodeInfo `json:"nodes"`
	Selection  map[string]string      `json:"selection"`
	Error      string                 `json:"error"`
}

type subscriptionNodeInfo struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Server       string            `json:"server"`
	Port         int               `json:"port"`
	ServerName   string            `json:"server_name,omitempty"`
	UDP          bool              `json:"udp"`
	Options      map[string]string `json:"options,omitempty"`
	Supported    bool              `json:"supported"`
	UDPSupported bool              `json:"udp_supported"`
}

func toSubscriptionInfo(entry *subscription.Entry, activeID string) subscriptionInfo {
	info := subscriptionInfo{
		ID:         entry.ID,
		Name:       entry.Name,
		URL:        entry.URL,
		Builtin:    entry.Builtin,
		Active:     entry.ID == activeID,
		UpdatedAt:  entry.UpdatedAt,
		Upload:     entry.UserInfo.Upload,
		Download:   entry.UserInfo.Download,
		Total:      entry.UserInfo.Total,
		Left:       entry.UserInfo.Left(),
		ExpireTime: entry.UserInfo.ExpireTime,
		NodeCount:  entry.NodeCount,
		RuleCount:  entry.RuleCount,
		Groups:     entry.Groups,
		Nodes:      toSubscriptionNodeInfos(entry.Nodes),
		Selection:  entry.Selection,
		Error:      entry.Error,
	}
	if info.Groups == nil {
		info.Groups = []subscription.Group{}
	}
	if info.Nodes == nil {
		info.Nodes = []subscriptionNodeInfo{}
	}
	if info.Selection == nil {
		info.Selection = map[string]string{}
	}
	return info
}

func toSubscriptionNodeInfos(nodes []subscription.Node) []subscriptionNodeInfo {
	out := make([]subscriptionNodeInfo, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, subscriptionNodeInfo{
			Name:         n.Name,
			Type:         n.Type,
			Server:       n.Server,
			Port:         n.Port,
			ServerName:   n.ServerName,
			UDP:          n.UDP,
			Options:      n.Options,
			Supported:    n.Supported(),
			UDPSupported: n.UDPSupported(),
		})
	}
	return out
}

// syncFetchProxy points subscription downloads at the running local proxy so
// subscription domains that are unreachable directly still update; direct
// stays as the fallback inside the store's fetch.
func (a *App) syncFetchProxy() {
	store := a.rules.GetSubscriptionStore()
	if store == nil {
		return
	}
	if a.IsProxyRunning() && isNumericPort(a.rules.GetListenPort()) {
		store.SetFetchProxy(fmt.Sprintf("http://127.0.0.1:%s", strings.TrimSpace(a.rules.GetListenPort())))
	} else {
		store.SetFetchProxy("")
	}
}

// GetSubscriptionsJSON returns all subscriptions including the built-in one.
func (a *App) GetSubscriptionsJSON() (out string) {
	defer recoverString(&out)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return "[]"
	}
	store := rm.GetSubscriptionStore()
	if store == nil {
		return "[]"
	}
	activeID := store.ActiveID()
	entries := store.List()
	infos := make([]subscriptionInfo, 0, len(entries))
	for _, e := range entries {
		infos = append(infos, toSubscriptionInfo(e, activeID))
	}
	return marshalJSON(infos)
}

// AddSubscriptionJSON downloads and registers a Clash subscription, returning
// the new entry in the desktop SubscriptionInfo shape.
func (a *App) AddSubscriptionJSON(name, rawURL string) (out string, err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return "", err
	}
	a.syncFetchProxy()
	entry, err := rm.AddSubscription(strings.TrimSpace(name), strings.TrimSpace(rawURL))
	if err != nil {
		return "", err
	}
	return marshalJSON(toSubscriptionInfo(entry, rm.GetSubscriptionStore().ActiveID())), nil
}

// UpdateSubscriptionJSON re-downloads a subscription.
func (a *App) UpdateSubscriptionJSON(id string) (out string, err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return "", err
	}
	a.syncFetchProxy()
	entry, err := rm.UpdateSubscription(strings.TrimSpace(id))
	if err != nil {
		return "", err
	}
	return marshalJSON(toSubscriptionInfo(entry, rm.GetSubscriptionStore().ActiveID())), nil
}

// DeleteSubscription removes a subscription.
func (a *App) DeleteSubscription(id string) (err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	return rm.DeleteSubscription(strings.TrimSpace(id))
}

// ActivateSubscription switches the active subscription and reloads rules.
func (a *App) ActivateSubscription(id string) (err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	if err := rm.ActivateSubscription(strings.TrimSpace(id)); err != nil {
		return err
	}
	a.appendLog("Subscription activated: " + id)
	a.pushState()
	return nil
}

// SelectSubscriptionNode stores the selected node for a subscription group.
func (a *App) SelectSubscriptionNode(subscriptionID, group, node string) (err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	return rm.SelectSubscriptionNode(strings.TrimSpace(subscriptionID), group, node)
}

// GetActiveSubscriptionID returns the active subscription id.
func (a *App) GetActiveSubscriptionID() (out string) {
	defer recoverString(&out)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return subscription.DefaultSubscriptionID
	}
	store := rm.GetSubscriptionStore()
	if store == nil {
		return subscription.DefaultSubscriptionID
	}
	return store.ActiveID()
}

// TestSubscriptionNodeByID measures the URL-test delay of one subscription
// node through the node itself (Clash Verge semantics; see the desktop
// TestSubscriptionNodeByID).
func (a *App) TestSubscriptionNodeByID(subscriptionID, nodeName string) (delay int64, err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	rm, _, engErr := a.engineLocked()
	a.opMu.Unlock()
	if engErr != nil {
		return 0, engErr
	}
	store := rm.GetSubscriptionStore()
	if store == nil {
		return 0, errors.New("subscription store is not initialized")
	}
	node, ok := store.NodeByID(strings.TrimSpace(subscriptionID), strings.TrimSpace(nodeName))
	if !ok {
		return 0, fmt.Errorf("node %q not found in subscription %q", nodeName, subscriptionID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), subscriptionNodeTestTimeout)
	defer cancel()
	measured, err := node.URLTest(ctx, subscriptionNodeTestURL)
	if err != nil {
		return 0, err
	}
	return int64(measured), nil
}

// TestServiceLatency measures how long one HTTPS service takes to answer,
// through the active subscription node, then the running local proxy, then
// directly (identical fallback chain to the desktop binding).
func (a *App) TestServiceLatency(serviceURL string) (elapsed int64, err error) {
	defer recoverError(&err)
	u, err := url.Parse(strings.TrimSpace(serviceURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return 0, errors.New("invalid service url, https:// required")
	}

	a.opMu.Lock()
	rm, srv, engErr := a.engineLocked()
	a.opMu.Unlock()
	if engErr != nil {
		return 0, engErr
	}

	clients := make([]*http.Client, 0, 3)
	if store := rm.GetSubscriptionStore(); store != nil {
		if node, ok := store.ActiveNode(); ok {
			clients = append(clients, subscription.NodeHTTPClient(node, subscriptionServiceTimeout))
		}
	}
	if srv != nil && a.IsProxyRunning() {
		proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%s", strings.TrimSpace(rm.GetListenPort())))
		if err != nil {
			return 0, err
		}
		clients = append(clients, &http.Client{
			Timeout: subscriptionServiceTimeout,
			Transport: &http.Transport{
				Proxy: http.ProxyURL(proxyURL),
			},
		})
	}
	clients = append(clients, &http.Client{
		Timeout: subscriptionServiceTimeout,
	})

	var errs []error
	for _, client := range clients {
		elapsed, err := probeSubscriptionService(client, u)
		if err == nil {
			return elapsed, nil
		}
		errs = append(errs, err)
	}
	err = errors.Join(errs...)
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return 0, fmt.Errorf("timeout: %w", err)
	}
	return 0, err
}

// probeSubscriptionService runs one GET and reports the time to the response
// headers; any HTTP answer proves the exit path works.
func probeSubscriptionService(client *http.Client, u *url.URL) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), subscriptionServiceTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return elapsed, nil
}
