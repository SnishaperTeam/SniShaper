package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SnishaperTeam/snishaper-core/evolution"
	"github.com/SnishaperTeam/snishaper-core/proxy"
)

// ensureEvolutionTester lazily creates the evolution tester on first use.
// The field is not initialized in NewApp because the tester depends on the
// proxy server's DoH resolver and the rule manager's auto router.
// 加锁防止连续触发时重复创建 tester（第二个实例的任务事件将无人接收）。
func (a *App) ensureEvolutionTester() *evolution.Tester {
	a.evolutionTesterMu.Lock()
	defer a.evolutionTesterMu.Unlock()
	if a.evolutionTester == nil {
		a.evolutionTester = evolution.NewTester(
			a.ruleManager,
			a.proxyServer,
			a.proxyServer.GetDoHResolver(),
			a.ruleManager.GetAutoRouter(),
			func(msg string) {
				a.appendLog(msg)
			},
		)
	}
	return a.evolutionTester
}

// ResolveEvolutionIPs 解析域名列表的 IP（复用代理的 DoH 解析器），返回去重后的
// IP 列表。enableIPv6 为 false 时仅返回 IPv4 候选，与测试时的过滤行为一致。
// 单个域名解析失败时跳过并记录日志；全部失败时返回错误。
func (a *App) ResolveEvolutionIPs(domains []string, enableIPv6 bool) ([]string, error) {
	a.appendLog(fmt.Sprintf("[Evolution] 查询 IP: %d 个域名", len(domains)))

	resolver := a.proxyServer.GetDoHResolver()
	seen := make(map[string]struct{})
	ips := make([]string, 0)
	for _, domain := range domains {
		domain = strings.TrimSpace(domain)
		if domain == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		resolved, err := resolver.ResolveIPAddrs(ctx, domain)
		cancel()
		if err != nil {
			a.appendLog("[Evolution] 解析 " + domain + " 失败: " + err.Error())
			continue
		}
		for _, ip := range resolved {
			if !enableIPv6 && ip.To4() == nil {
				continue
			}
			s := ip.String()
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			ips = append(ips, s)
		}
	}

	if len(ips) == 0 {
		return nil, fmt.Errorf("未解析到任何 IP")
	}
	a.appendLog(fmt.Sprintf("[Evolution] 查询到 %d 个 IP", len(ips)))
	return ips, nil
}

// StartEvolutionTest 启动进化模式测试任务，并在后台轮询任务状态，
// 通过 evolution:progress / evolution:complete 事件向前端推送进度与结果。
// candidateIPs 非空时测试跳过 DNS 解析，直接探测这些候选 IP。
// domainFrontingSNIs 非空时覆盖默认的域前置 SNI 候选列表。
func (a *App) StartEvolutionTest(domains []string, enableIPv6 bool, candidateIPs []string, domainFrontingSNIs []string) (map[string]interface{}, error) {
	a.appendLog("[Evolution] 开始进化模式测试")

	config := evolution.DefaultTestConfig()
	config.EnableIPv6 = enableIPv6
	for _, raw := range candidateIPs {
		if s := strings.TrimSpace(raw); s != "" {
			config.CandidateIPs = append(config.CandidateIPs, s)
		}
	}
	var snis []string
	for _, raw := range domainFrontingSNIs {
		if s := strings.TrimSpace(raw); s != "" {
			snis = append(snis, s)
		}
	}
	if len(snis) > 0 {
		config.DomainFrontingSNIs = snis
		a.appendLog(fmt.Sprintf("[Evolution] 自定义域前置 SNI: %d 个", len(snis)))
	}
	if len(config.CandidateIPs) > 0 {
		a.appendLog(fmt.Sprintf("[Evolution] 使用手动指定 IP 列表: %d 个", len(config.CandidateIPs)))
	}

	tester := a.ensureEvolutionTester()
	task, err := tester.StartTest(domains, config)
	if err != nil {
		a.appendLog("[Evolution] 启动测试失败: " + err.Error())
		return nil, err
	}

	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		for {
			<-ticker.C
			currentTask := tester.Snapshot()
			if currentTask == nil || currentTask.Status != evolution.StatusRunning {
				break
			}

			a.invokeAsync(func() {
				if a.hasUI() {
					a.emitEvent("evolution:progress", map[string]interface{}{
						"progress":   currentTask.Progress,
						"total":      currentTask.Total,
						"status":     string(currentTask.Status),
						"results":    tester.GetAllResults(),
						"temp_rules": tester.GetTempRules(),
					})
				}
			})
		}

		finalTask := tester.Snapshot()
		if finalTask != nil {
			a.invokeAsync(func() {
				if a.hasUI() {
					a.emitEvent("evolution:complete", map[string]interface{}{
						"id":         finalTask.ID,
						"status":     string(finalTask.Status),
						"progress":   finalTask.Progress,
						"total":      finalTask.Total,
						"results":    tester.GetAllResults(),
						"temp_rules": tester.GetTempRules(),
					})
				}
			})
		}
	}()

	return map[string]interface{}{
		"id":     task.ID,
		"status": string(task.Status),
		"total":  task.Total,
	}, nil
}

// GetEvolutionTestStatus 返回当前测试任务的状态、结果与待应用规则。
func (a *App) GetEvolutionTestStatus() map[string]interface{} {
	a.evolutionTesterMu.Lock()
	defer a.evolutionTesterMu.Unlock()
	if a.evolutionTester == nil {
		return map[string]interface{}{
			"status": "idle",
		}
	}

	task := a.evolutionTester.Snapshot()
	if task == nil {
		return map[string]interface{}{
			"status": "idle",
		}
	}

	return map[string]interface{}{
		"id":         task.ID,
		"status":     string(task.Status),
		"progress":   task.Progress,
		"total":      task.Total,
		"results":    a.evolutionTester.GetAllResults(),
		"temp_rules": a.evolutionTester.GetTempRules(),
	}
}

func (a *App) StopEvolutionTest() error {
	a.appendLog("[Evolution] 停止测试")
	a.evolutionTesterMu.Lock()
	defer a.evolutionTesterMu.Unlock()
	if a.evolutionTester != nil {
		a.evolutionTester.StopTest()
	}
	return nil
}

// ApplyEvolutionRule 把进化测试生成的临时规则转换为站点组规则并写入配置。
// 按 mode + 域名集合与现有站点组匹配：命中则原位更新（保留其 ID），否则新增。
// 临时规则保留不删，允许用户到规则页编辑坏配置后回到此处再次转换。
func (a *App) ApplyEvolutionRule(ruleID string) error {
	a.appendLog("[Evolution] 应用规则: " + ruleID)

	a.evolutionTesterMu.Lock()
	defer a.evolutionTesterMu.Unlock()
	if a.evolutionTester == nil {
		return fmt.Errorf("evolution tester not initialized")
	}

	tempRule := a.evolutionTester.GetTempRule(ruleID)
	if tempRule == nil {
		return fmt.Errorf("rule not found: %s", ruleID)
	}

	siteGroupMap := tempRule.ToSiteGroup()
	siteGroupJSON, err := json.Marshal(siteGroupMap)
	if err != nil {
		return fmt.Errorf("failed to marshal site group: %w", err)
	}

	var siteGroup proxy.SiteGroup
	if err := json.Unmarshal(siteGroupJSON, &siteGroup); err != nil {
		return fmt.Errorf("failed to unmarshal site group: %w", err)
	}

	if existing, found := a.findSiteGroupByKey(siteGroup.Mode, siteGroup.Domains); found {
		siteGroup.ID = existing.ID
		if err := a.ruleManager.UpdateSiteGroup(siteGroup); err != nil {
			return fmt.Errorf("failed to update site group: %w", err)
		}
	} else if err := a.ruleManager.AddSiteGroup(siteGroup); err != nil {
		return fmt.Errorf("failed to add site group: %w", err)
	}

	a.appendLog("[Evolution] 规则已成功应用: " + ruleID)
	return nil
}

// findSiteGroupByKey 按 mode + 域名集合（忽略顺序与大小写）查找现有站点组。
func (a *App) findSiteGroupByKey(mode string, domains []string) (proxy.SiteGroup, bool) {
	target := normalizeDomainSet(domains)
	for _, sg := range a.ruleManager.GetSiteGroups() {
		if sg.Mode != mode {
			continue
		}
		if sameDomainSet(target, normalizeDomainSet(sg.Domains)) {
			return sg, true
		}
	}
	return proxy.SiteGroup{}, false
}

func normalizeDomainSet(domains []string) map[string]struct{} {
	set := make(map[string]struct{}, len(domains))
	for _, d := range domains {
		if trimmed := strings.TrimSpace(strings.ToLower(d)); trimmed != "" {
			set[trimmed] = struct{}{}
		}
	}
	return set
}

func sameDomainSet(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for d := range a {
		if _, ok := b[d]; !ok {
			return false
		}
	}
	return true
}
