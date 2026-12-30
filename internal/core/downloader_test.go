package core

import "testing"

func TestPickAssetFrom(t *testing.T) {
	rel := &githubRelease{
		TagName: "v3.1.5",
		Assets: []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{
			{Name: "aria2-next-linux-x86_64.tar.gz", URL: "u1"},
			{Name: "aria2-next-windows-x86_64.exe", URL: "u2"},
		},
	}
	spec := &CoreSpec{AssetTags: []string{"windows-x86_64", ".exe"}}
	asset, err := (&Downloader{}).pickAssetFrom(rel, spec)
	if err != nil {
		t.Fatalf("pickAssetFrom 应命中: %v", err)
	}
	if asset.URL != "u2" {
		t.Errorf("应选 windows 资产, got %s", asset.URL)
	}
}

func TestVersionRe(t *testing.T) {
	cases := map[string]string{
		"aria2 version 1.37.0":          "1.37.0",
		"aria2_rust version 0.3.15":     "0.3.15",
		"aria2-next 3.1.5 (built ...)": "3.1.5",
		"no version here":               "",
	}
	for in, want := range cases {
		if got := versionRe.FindString(in); got != want {
			t.Errorf("versionRe(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMatchesAll(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want bool
	}{
		{"aria2-next-windows-x86_64.exe", []string{"windows-x86_64", ".exe"}, true},
		{"aria2_rust-standard.zip", []string{"standard.zip"}, true},
		{"linux-x86_64.tar.gz", []string{"windows-x86_64", ".exe"}, false},
		{"aria2-next.exe", []string{"windows-x86_64", ".exe"}, false},
		{"aria2_rust-macos.zip", []string{"windows-x86_64", "standard.zip"}, false},
		{"windows-x86_64-standard-other.zip", []string{"windows-x86_64", "standard.zip"}, false},
	}
	for _, c := range cases {
		if got := matchesAll(c.name, c.tags); got != c.want {
			t.Errorf("matchesAll(%q, %v) = %v, want %v", c.name, c.tags, got, c.want)
		}
	}
}
