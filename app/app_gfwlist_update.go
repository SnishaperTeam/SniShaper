package app

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"snishaper/pkg/sysproxy"
)

const (
	defaultGFWListURL  = "https://raw.githubusercontent.com/Loyalsoldier/v2ray-rules-dat/release/gfw.txt"
	fallbackGFWListURL = "https://raw.githubusercontent.com/gfwlist/gfwlist/master/gfwlist.txt"
	gfwListCacheFile   = "gfwlist_cache.txt"
	gfwListMinDomains  = 100
	gfwListRefreshAge  = 7 * 24 * time.Hour
)

func gfwListCachePath(rulesPath string) string {
	return filepath.Join(filepath.Dir(rulesPath), gfwListCacheFile)
}

// RefreshGFWList downloads a fresh domain list from the configured mirrors or
// public alternatives, stores it next to the rules config and reloads the
// running proxy so auto-routing picks it up immediately.
func (a *App) RefreshGFWList() (int, error) {
	a.appendLog("[gfwlist] manual update requested")
	return a.updateGFWList()
}

func (a *App) updateGFWList() (int, error) {
	if a == nil {
		return 0, fmt.Errorf("app is nil")
	}
	candidates := a.gfwListFetchCandidates()
	if len(candidates) == 0 {
		return 0, fmt.Errorf("no GFWList source available")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		body    []byte
		domains []string
		source  string
		err     error
	}
	results := make(chan outcome, len(candidates))
	var wg sync.WaitGroup
	for _, c := range candidates {
		wg.Add(1)
		go func(c rulesFetchCandidate) {
			defer wg.Done()
			body, domains, err := fetchGFWList(ctx, c.client, c.url)
			select {
			case <-ctx.Done():
			case results <- outcome{body: body, domains: domains, source: c.label, err: err}:
			}
		}(c)
	}
	go func() { wg.Wait(); close(results) }()

	var lastErr error
	for r := range results {
		if r.err != nil {
			lastErr = r.err
			continue
		}
		cancel()
		cachePath := gfwListCachePath(a.rulesPath)
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
			return 0, err
		}
		var sb strings.Builder
		for _, domain := range r.domains {
			sb.WriteString(domain)
			sb.WriteByte('\n')
		}
		tmp := cachePath + ".tmp"
		if err := os.WriteFile(tmp, []byte(sb.String()), 0o644); err != nil {
			return 0, err
		}
		if err := os.Rename(tmp, cachePath); err != nil {
			_ = os.Remove(tmp)
			return 0, err
		}
		if a.ruleManager != nil && a.proxyServer != nil {
			a.ruleManager.InitAutoRouter(a.proxyServer.GetDoHResolver())
		}
		if a.core != nil {
			a.core.ReloadIfRunning()
		}
		a.appendLog(fmt.Sprintf("[gfwlist] updated from %s: %d domains", r.source, len(r.domains)))
		return len(r.domains), nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("all GFWList sources failed")
	}
	a.appendLog("[gfwlist] update failed: " + lastErr.Error())
	return 0, lastErr
}

func (a *App) refreshGFWListIfNeeded() {
	if a == nil || a.rulesPath == "" {
		return
	}
	cachePath := gfwListCachePath(a.rulesPath)
	if info, err := os.Stat(cachePath); err == nil && time.Since(info.ModTime()) < gfwListRefreshAge {
		return
	}
	if _, err := a.updateGFWList(); err != nil {
		a.appendLog("[gfwlist] auto update failed, keeping existing cache: " + err.Error())
	}
}

func (a *App) gfwListFetchCandidates() []rulesFetchCandidate {
	direct := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			Proxy:           sysproxy.UpstreamProxyFunc(),
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
	seen := map[string]bool{}
	var out []rulesFetchCandidate
	add := func(label, target string) {
		if target == "" || seen[target] {
			return
		}
		seen[target] = true
		out = append(out, rulesFetchCandidate{label: label, url: target, client: direct})
	}
	for _, e := range a.downloadSourceEntries(sourcePurposeRaw) {
		add(e.label+" gfw", e.prefix+defaultGFWListURL)
		add(e.label+" gfwlist", e.prefix+fallbackGFWListURL)
	}
	add("jsdelivr", "https://cdn.jsdelivr.net/gh/Loyalsoldier/v2ray-rules-dat@release/gfw.txt")
	add("fastly.jsdelivr", "https://fastly.jsdelivr.net/gh/Loyalsoldier/v2ray-rules-dat@release/gfw.txt")
	add("gcore.jsdelivr", "https://gcore.jsdelivr.net/gh/Loyalsoldier/v2ray-rules-dat@release/gfw.txt")
	add("direct gfw", defaultGFWListURL)
	add("direct gfwlist", fallbackGFWListURL)
	return out
}

func fetchGFWList(ctx context.Context, client *http.Client, target string) ([]byte, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("http status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, nil, err
	}
	domains := parseGFWListPayload(body)
	if len(domains) < gfwListMinDomains {
		return nil, nil, fmt.Errorf("GFWList payload too small (%d domains)", len(domains))
	}
	return body, domains, nil
}

// parseGFWListPayload accepts both plain one-domain-per-line lists (such as
// Loyalsoldier's gfw.txt) and the base64 GFWList format used by
// gfwlist/gfwlist's gfwlist.txt.
func parseGFWListPayload(body []byte) []string {
	if domains := parseGFWDomains(body); len(domains) >= gfwListMinDomains {
		return domains
	}
	raw := strings.TrimSpace(string(body))
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(strings.Join(strings.Fields(raw), ""))
		if err != nil {
			return nil
		}
	}
	return parseGFWDomains(decoded)
}

func parseGFWDomains(data []byte) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		host := normalizeGFWDomain(raw)
		if host == "" || seen[host] {
			return
		}
		seen[host] = true
		out = append(out, host)
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") ||
			strings.HasPrefix(line, "[") || strings.HasPrefix(line, "Source:") || strings.HasPrefix(line, "---") {
			continue
		}
		line = strings.TrimPrefix(line, "@@")
		if strings.HasPrefix(line, "||") {
			line = strings.TrimPrefix(line, "||")
			if idx := strings.IndexAny(line, "^/|*"); idx >= 0 {
				line = line[:idx]
			}
			add(line)
			continue
		}
		if strings.HasPrefix(line, ".") {
			line = strings.TrimPrefix(line, ".")
			if idx := strings.IndexAny(line, "^/|*"); idx >= 0 {
				line = line[:idx]
			}
			add(line)
			continue
		}
		if strings.Contains(line, "://") {
			if idx := strings.Index(line, "://"); idx >= 0 {
				rest := line[idx+3:]
				if slash := strings.IndexAny(rest, "/?#"); slash >= 0 {
					rest = rest[:slash]
				}
				if at := strings.LastIndex(rest, "@"); at >= 0 {
					rest = rest[at+1:]
				}
				if colon := strings.LastIndex(rest, ":"); colon >= 0 {
					rest = rest[:colon]
				}
				add(rest)
			}
			continue
		}
		// Skip regex/pattern entries from gfwlist.
		if strings.ContainsAny(line, "/*[]()?\\") {
			continue
		}
		add(line)
	}
	sort.Strings(out)
	return out
}

func normalizeGFWDomain(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimPrefix(host, ".")
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t/\\:@?*[]()^|") {
		return ""
	}
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.Contains(host, "..") {
		return ""
	}
	return host
}
