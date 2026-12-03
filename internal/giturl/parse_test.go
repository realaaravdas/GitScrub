package giturl

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		want     RepoRef
		wantErr  bool
	}{
		{
			name:  "github https web url",
			input: "https://github.com/golang/go",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "golang", Repo: "go"},
		},
		{
			name:  "github https clone url",
			input: "https://github.com/octocat/Hello-World.git",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "octocat", Repo: "Hello-World"},
		},
		{
			name:  "github branch url",
			input: "https://github.com/vercel/next.js/tree/canary/docs",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "vercel", Repo: "next.js", Branch: "canary/docs"},
		},
		{
			name:  "github ssh url",
			input: "git@github.com:realaaravdas/GitScrub.git",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "realaaravdas", Repo: "GitScrub"},
		},
		{
			name:  "github without scheme",
			input: "github.com/gin-gonic/gin",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "gin-gonic", Repo: "gin"},
		},
		{
			name:  "owner/repo shorthand",
			input: "spf13/cobra",
			want:  RepoRef{Host: "github.com", Provider: ProviderGitHub, Owner: "spf13", Repo: "cobra"},
		},
		{
			name:  "gitlab https clone",
			input: "https://gitlab.com/gitlab-org/gitlab-runner.git",
			want:  RepoRef{Host: "gitlab.com", Provider: ProviderGitLab, Owner: "gitlab-org", Repo: "gitlab-runner"},
		},
		{
			name:  "gitlab ssh clone",
			input: "git@gitlab.com:group/sub/project.git",
			want:  RepoRef{Host: "gitlab.com", Provider: ProviderGitLab, Owner: "group/sub", Repo: "project"},
		},
		{
			name:  "gitlab tree url",
			input: "https://gitlab.com/inkscape/inkscape/-/tree/master",
			want:  RepoRef{Host: "gitlab.com", Provider: ProviderGitLab, Owner: "inkscape", Repo: "inkscape", Branch: "master"},
		},
		{
			name:    "empty string",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "invalid path",
			input:   "https://github.com/onlyowner",
			wantErr: true,
		},
		{
			name:    "unsupported host",
			input:   "https://example.com/a/b",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %+v", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", tc.input, got, tc.want)
			}
		})
	}
}
