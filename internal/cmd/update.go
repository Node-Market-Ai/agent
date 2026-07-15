package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/nodemarket/agent/internal/ui"
)

const Version = "2.1.0"
const repoOwner = "Node-Market-Ai"
const repoName = "agent"
const repoURL = "https://api.github.com/repos/" + repoOwner + "/" + repoName + "/releases/latest"

type GitHubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
}

func CheckForUpdates(silent bool) {
	req, err := http.NewRequest("GET", repoURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return
	}

	latest := strings.TrimPrefix(release.TagName, "v")
	if latest == "" || latest == Version {
		return
	}

	if compareVersions(latest, Version) > 0 {
		if !silent {
			fmt.Printf("%s Доступна новая версия: %s → %s\n%s\n",
				ui.S("⚠", ui.Yellow), Version, latest, release.HTMLURL)
		}
	}
}

func compareVersions(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	maxLen := len(as)
	if len(bs) > maxLen {
		maxLen = len(bs)
	}
	for i := 0; i < maxLen; i++ {
		var av, bv int
		if i < len(as) {
			fmt.Sscanf(as[i], "%d", &av)
		}
		if i < len(bs) {
			fmt.Sscanf(bs[i], "%d", &bv)
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}
