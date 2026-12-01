package mobile

import "testing"

func TestDownloadSourceDefaultsToSmart(t *testing.T) {
	app := newTestApp(t)

	// Fresh settings.json carries no download_source key: the default must be
	// smart, not snishaper-core's down.mxw.qzz.io fallback.
	if got := app.GetDownloadSource(); got != "smart" {
		t.Fatalf("GetDownloadSource() = %q, want smart", got)
	}

	if err := app.SetDownloadSource("gh-proxy.org"); err != nil {
		t.Fatalf("SetDownloadSource: %v", err)
	}
	if got := app.GetDownloadSource(); got != "gh-proxy.org" {
		t.Fatalf("GetDownloadSource() = %q, want gh-proxy.org", got)
	}

	// An explicitly chosen mirror stays chosen.
	if err := app.SetDownloadSource("down.mxw.qzz.io"); err != nil {
		t.Fatalf("SetDownloadSource: %v", err)
	}
	if got := app.GetDownloadSource(); got != "down.mxw.qzz.io" {
		t.Fatalf("GetDownloadSource() = %q, want down.mxw.qzz.io", got)
	}

	if err := app.SetDownloadSource("bogus"); err == nil {
		t.Fatal("SetDownloadSource must reject unknown sources")
	}

	if err := app.SetCustomDownloadSource("https://mirror.example/"); err != nil {
		t.Fatalf("SetCustomDownloadSource: %v", err)
	}
	if got := app.GetCustomDownloadSource(); got != "https://mirror.example/" {
		t.Fatalf("GetCustomDownloadSource() = %q", got)
	}
}
