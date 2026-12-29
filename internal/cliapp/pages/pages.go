package pages

import "github.com/rivo/tview"

// All returns every page in the same order as the desktop WebView sidebar.
func All(host Host, logView *tview.TextView) []*Page {
	return []*Page{
		Dashboard(host),
		Proxies(host),
		SubscriptionProfiles(host),
		Rules(host),
		Routing(host),
		DNS(host),
		Evolution(host),
		Logs(host, logView),
		Connections(host),
		Settings(host),
		About(host),
	}
}
