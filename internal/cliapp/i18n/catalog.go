package i18n

import "strings"

var groupTranslations = map[string][2]string{
	"服务状态":  {"Service status", "Состояние службы"},
	"代理":    {"Proxy", "Прокси"},
	"TUN":   {"TUN", "TUN"},
	"证书":    {"Certificates", "Сертификаты"},
	"规则与配置": {"Rules & config", "Правила и настройки"},
	"订阅":    {"Subscriptions", "Подписки"},
	"更新":    {"Updates", "Обновления"},
	"其他":    {"Other", "Другое"},
}

var usageTokens = map[string]string{
	"[端口]":       "[port]",
	"[名称]":       "[name]",
	"[名称|ID]":    "[name|id]",
	"[序号|名称]":    "[index|name]",
	"[序号|名称|路径]": "[index|name|path]",
	"[前缀]":       "[prefix]",
	"<模式>":       "<mode>",
	"<端口>":       "<port>",
	"<地址>":       "<url>",
	"<名称>":       "<name>",
	"<名称|ID>":    "<name|id>",
	"<组>":        "<group>",
	"<节点>":       "<node>",
	"<文件名>":      "<file>",
	"<序号|名称>":    "<index|name>",
	"<序号|名称|路径>": "<index|name|path>",
}

var descTranslations = map[string][2]string{
	"查看服务 / 代理 / 系统代理 / TUN 状态":      {"Show service / proxy / system proxy / TUN status", "Показать статус службы, прокси и TUN"},
	"查看上下行流量统计":                      {"Show upload and download traffic stats", "Показать статистику трафика"},
	"检测 IPv6 可用性":                    {"Check IPv6 availability", "Проверить доступность IPv6"},
	"输出诊断信息（版本/端口/系统代理/TUN/路径，JSON）": {"Print diagnostics (version, port, proxy, TUN, paths) as JSON", "Вывести диагностику в JSON"},
	"端到端自检：服务、监听端口、经代理请求、系统代理与 TUN":  {"End-to-end self-check (service, port, proxy request, system proxy, TUN)", "Самопроверка (служба, порт, прокси, системный прокси, TUN)"},
	"打印最近 N 行日志（默认 100）":             {"Print the last N log lines (default 100)", "Вывести последние N строк журнала"},
	"清空内存日志缓冲":                       {"Clear in-memory log buffer", "Очистить буфер журнала"},
	"删除历史日志文件（保留当前）":                 {"Delete old log files (keep current)", "Удалить старые файлы журнала"},
	"列出历史日志文件":                       {"List saved log files", "Список файлов журнала"},
	"查看某个日志文件的内容":                    {"Show contents of a log file", "Показать содержимое файла журнала"},
	"查看 / 切换核心日志捕获":                  {"View / toggle core log capture", "Показать / переключить захват журнала"},
	"启动 / 停止代理（HTTP + SOCKS5）":       {"Start / stop proxy (HTTP + SOCKS5)", "Запустить / остановить прокси"},
	"开启 / 关闭系统代理":                    {"Enable / disable system proxy", "Включить / выключить системный прокси"},
	"查看 / 切换代理模式（需服务在运行）":            {"View / switch proxy mode (service required)", "Показать / сменить режим прокси"},
	"查看 / 修改 HTTP 监听端口":              {"View / change HTTP listen port", "Показать / изменить порт HTTP"},
	"查看端口被哪个进程占用":                    {"Show process occupying the port", "Показать процесс, занявший порт"},
	"结束占用端口的进程":                      {"Kill the process occupying the port", "Завершить процесс на порту"},
	"查看混合端口说明（SOCKS5 与 HTTP 共用端口）":   {"Show mixed-port info (shared SOCKS5 and HTTP)", "Сведения о смешанном порте"},
	"迁移模式与迁移服务器":                     {"Connection migration mode and server", "Режим и сервер миграции"},
	"启动 TUN（先关闭本程序设置的系统代理）":          {"Start TUN (disables system proxy set by this app first)", "Запустить TUN"},
	"停止 TUN（恢复之前关闭的系统代理）":            {"Stop TUN (restores previously disabled system proxy)", "Остановить TUN"},
	"查看 TUN 状态":                      {"Show TUN status", "Статус TUN"},
	"查看 / 修改 TUN 配置（enabled / mtu / dns_hijack / auto_route / strict_route / interface_name）": {"View / modify TUN config (enabled, mtu, dns_hijack, auto_route, strict_route, interface_name)", "Показать / изменить настройки TUN"},
	"列出本机网卡（标注物理/虚拟、默认路由、自动选择结果）":                                                             {"List local interfaces (physical, virtual, default route, auto-selected)", "Список сетевых интерфейсов"},
	"查看根证书安装状态":                      {"Check root CA installation status", "Статус корневого сертификата"},
	"安装根证书到系统信任库（需要管理员 / root）":      {"Install root CA into system trust store (admin/root)", "Установить корневой сертификат"},
	"卸载已安装的根证书":                      {"Uninstall the installed root CA", "Удалить корневой сертификат"},
	"列出系统中本程序安装的根证书":                 {"List root CAs installed by this app", "Список сертификатов приложения"},
	"输出 CA 证书 PEM 内容":                {"Print CA certificate PEM content", "Вывести PEM сертификата CA"},
	"导出 CA 证书到 ca.crt":               {"Export CA certificate to ca.crt", "Экспортировать CA в ca.crt"},
	"显示 CA 证书文件路径":                   {"Show CA certificate file path", "Путь к файлу сертификата CA"},
	"重新生成根证书（之后需重新安装）":               {"Regenerate root CA (reinstall afterwards)", "Пересоздать корневой сертификат"},
	"读取 settings.json（不带 key 时整体输出）": {"Read settings.json (prints whole file without key)", "Прочитать settings.json"},
	"修改 settings.json":               {"Modify settings.json", "Изменить settings.json"},
	"导出规则与设置（缺省输出到标准输出）":             {"Export rules and settings (stdout by default)", "Экспортировать правила и настройки"},
	"导入规则与设置":                        {"Import rules and settings", "Импортировать правила и настройки"},
	"站点组规则（add / update 接受 JSON）":    {"Site group rules (add / update accept JSON)", "Правила групп сайтов"},
	"上游配置（add / update 接受 JSON）":     {"Upstream config (add / update accept JSON)", "Настройки апстримов"},
	"DNS 节点": {"DNS nodes", "DNS-узлы"},
	"ECH 配置（fetch 从域名拉取新配置）": {"ECH profiles (fetch retrieves from domain)", "Профили ECH"},
	"NAT64 配置":           {"NAT64 profiles", "Настройки NAT64"},
	"Cloudflare IP 池与配置": {"Cloudflare IP pool and config", "Пул IP Cloudflare"},
	"规则进化测试（start 会等到测试结束）": {"Rule evolution tests (start waits until done)", "Тесты эволюции правил"},
	"自动路由配置":                 {"Automatic routing config", "Настройки авто-маршрутизации"},
	"查看订阅列表（当前生效项标 *）":       {"List subscriptions (active marked with *)", "Список подписок (* активная)"},
	"导入 Clash 订阅（名称缺省从地址推断）": {"Import Clash subscription (name inferred from URL)", "Импортировать подписку Clash"},
	"删除订阅": {"Delete a subscription", "Удалить подписку"},
	"更新订阅（不带参数则更新当前订阅）":                   {"Update subscription (updates current by default)", "Обновить подписку"},
	"启用订阅并加载其规则":                          {"Activate subscription and load its rules", "Применить подписку"},
	"查看当前订阅与各组选中的节点":                      {"Show active subscription and selected group nodes", "Показать текущую подписку"},
	"列出订阅的代理组与节点":                         {"List subscription groups and nodes", "Список групп и узлов"},
	"为某个代理组选择节点":                          {"Select a node for a proxy group", "Выбрать узел для группы"},
	"逐个测试订阅节点的连通性":                        {"Test subscription nodes one by one", "Проверить узлы подписки"},
	"检查新版本并列出可用资产":                        {"Check for new version and list assets", "Проверить обновления"},
	"下载更新（缺省选当前平台适配的资产）":                  {"Download update (picks asset for current platform)", "Скачать обновление"},
	"安装更新（进程可能被替换并重启）":                    {"Install update (process may restart)", "Установить обновление"},
	"查看 / 切换更新通道":                         {"View / switch update channel", "Канал обновлений"},
	"查看 / 切换下载源与自定义前缀":                    {"View / switch download source", "Источник загрузки"},
	"测试各下载源延迟":                            {"Measure download source latency", "Измерить задержку источников"},
	"进入交互面板":                              {"Open the interactive panel", "Открыть интерактивную панель"},
	"后台启动 / 停止常驻服务（--autoproxy 启动后自动开代理）": {"Start / stop background service in background", "Запустить / остановить фоновую службу"},
	"命令行服务的开机自启（独立条目，不影响桌面端）":             {"CLI service autostart (separate from desktop)", "Автозапуск службы CLI"},
	"打印版本号":                               {"Print version", "Показать версию"},
	"显示本目录":                               {"Show this command catalogue", "Показать этот каталог"},
}

func (c *Catalog) CatalogGroup(title string) string {
	if c.lang == "zh" {
		return CleanDisplay(title)
	}
	if v, ok := groupTranslations[title]; ok {
		if c.lang == "en" {
			return CleanDisplay(v[0])
		}
		return CleanDisplay(v[1])
	}
	return CleanDisplay(title)
}

func (c *Catalog) CatalogUsage(usage string) string {
	if c.lang == "zh" {
		return CleanDisplay(usage)
	}
	for k, v := range usageTokens {
		usage = strings.ReplaceAll(usage, k, v)
	}
	return CleanDisplay(usage)
}

func (c *Catalog) CatalogDesc(desc string) string {
	if c.lang == "zh" {
		return CleanDisplay(desc)
	}
	if v, ok := descTranslations[desc]; ok {
		if c.lang == "en" {
			return CleanDisplay(v[0])
		}
		return CleanDisplay(v[1])
	}
	return CleanDisplay(desc)
}
