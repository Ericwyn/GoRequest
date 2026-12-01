package update

import "testing"

func TestGoToUpdateSourceIsCurrentFork(t *testing.T) {
	if RepoOwner != "Ericwyn" || RepoName != "goto" || DefaultAPIBase != "https://api.github.com/repos/Ericwyn/goto/releases" || ReleasesPage != "https://github.com/Ericwyn/goto/releases" {
		t.Fatal("updater must not offer releases from the original project")
	}
}
