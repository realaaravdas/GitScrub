package giturl

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Provider identifies the git hosting platform.
type Provider string

const (
	ProviderGitHub Provider = "github"
	ProviderGitLab Provider = "gitlab"
)

// RepoRef represents a parsed public git repository reference.
type RepoRef struct {
	Host     string
	Provider Provider
	Owner    string
	Repo     string
	Branch   string
}

// DisplayName returns "owner/repo".
func (r RepoRef) DisplayName() string {
	return r.Owner + "/" + r.Repo
}

// CloneURL returns the canonical HTTPS clone URL for the repository.
func (r RepoRef) CloneURL() string {
	return fmt.Sprintf("https://%s/%s/%s.git", r.Host, r.Owner, r.Repo)
}

// WebURL returns the canonical web URL for the repository.
func (r RepoRef) WebURL() string {
	if r.Branch != "" {
		if r.Provider == ProviderGitLab {
			return fmt.Sprintf("https://%s/%s/%s/-/tree/%s", r.Host, r.Owner, r.Repo, r.Branch)
		}
		return fmt.Sprintf("https://%s/%s/%s/tree/%s", r.Host, r.Owner, r.Repo, r.Branch)
	}
	return fmt.Sprintf("https://%s/%s/%s", r.Host, r.Owner, r.Repo)
}

var (
	ErrEmptyURL       = errors.New("repository URL cannot be empty")
	ErrInvalidRepoURL = errors.New("could not parse repository URL; try https://github.com/owner/repo or owner/repo")
	ErrUnsupported    = errors.New("unsupported git host; GitHub and GitLab public repositories are supported")
)

// Parse normalizes a web URL, HTTPS/SSH clone link, or "owner/repo" shorthand into a RepoRef.
func Parse(raw string) (RepoRef, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return RepoRef{}, ErrEmptyURL
	}

	// Handle SSH SCP-like syntax: git@github.com:owner/repo.git
	if strings.HasPrefix(s, "git@") {
		rest := strings.TrimPrefix(s, "git@")
		colonIdx := strings.IndexByte(rest, ':')
		if colonIdx <= 0 {
			return RepoRef{}, ErrInvalidRepoURL
		}
		host := strings.ToLower(rest[:colonIdx])
		pathPart := strings.TrimPrefix(rest[colonIdx+1:], "/")
		return parseHostAndPath(host, pathPart)
	}

	// Handle ssh://git@host/owner/repo.git
	if strings.HasPrefix(s, "ssh://") || strings.HasPrefix(s, "git://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return RepoRef{}, ErrInvalidRepoURL
		}
		return parseHostAndPath(strings.ToLower(u.Hostname()), strings.TrimPrefix(u.Path, "/"))
	}

	// Handle http:// or https:// URLs
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return RepoRef{}, ErrInvalidRepoURL
		}
		return parseHostAndPath(strings.ToLower(u.Hostname()), strings.TrimPrefix(u.Path, "/"))
	}

	// Handle host/owner/repo without scheme (e.g. github.com/owner/repo)
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "github.com/") || strings.HasPrefix(lower, "www.github.com/") ||
		strings.HasPrefix(lower, "gitlab.com/") || strings.HasPrefix(lower, "www.gitlab.com/") {
		u, err := url.Parse("https://" + s)
		if err != nil || u.Host == "" {
			return RepoRef{}, ErrInvalidRepoURL
		}
		return parseHostAndPath(strings.ToLower(u.Hostname()), strings.TrimPrefix(u.Path, "/"))
	}

	// Handle shorthand: owner/repo or owner/repo.git
	parts := splitClean(s)
	if len(parts) == 2 {
		owner := parts[0]
		repo := strings.TrimSuffix(parts[1], ".git")
		if isValidSegment(owner) && isValidSegment(repo) {
			return RepoRef{
				Host:     "github.com",
				Provider: ProviderGitHub,
				Owner:    owner,
				Repo:     repo,
			}, nil
		}
	}

	return RepoRef{}, ErrInvalidRepoURL
}

func parseHostAndPath(host, path string) (RepoRef, error) {
	host = strings.TrimPrefix(host, "www.")
	var prov Provider
	switch host {
	case "github.com":
		prov = ProviderGitHub
	case "gitlab.com":
		prov = ProviderGitLab
	default:
		if strings.Contains(host, "gitlab") {
			prov = ProviderGitLab
		} else {
			return RepoRef{}, fmt.Errorf("%w (%s)", ErrUnsupported, host)
		}
	}

	parts := splitClean(path)
	if len(parts) < 2 {
		return RepoRef{}, ErrInvalidRepoURL
	}

	var owner, repo, branch string

	if prov == ProviderGitLab {
		// GitLab supports nested groups, e.g. group/subgroup/repo/-/tree/branch
		dashIdx := -1
		for i, p := range parts {
			if p == "-" {
				dashIdx = i
				break
			}
		}
		var repoParts []string
		if dashIdx >= 2 {
			repoParts = parts[:dashIdx]
			if dashIdx+2 < len(parts) && (parts[dashIdx+1] == "tree" || parts[dashIdx+1] == "blob") {
				branch = strings.Join(parts[dashIdx+2:], "/")
			}
		} else {
			repoParts = parts
		}
		if len(repoParts) < 2 {
			return RepoRef{}, ErrInvalidRepoURL
		}
		repo = strings.TrimSuffix(repoParts[len(repoParts)-1], ".git")
		owner = strings.Join(repoParts[:len(repoParts)-1], "/")
	} else {
		owner = parts[0]
		repo = strings.TrimSuffix(parts[1], ".git")
		if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
			branch = parts[3]
			if parts[2] == "tree" && len(parts) > 4 {
				branch = strings.Join(parts[3:], "/")
			}
		}
	}

	if owner == "" || !isValidSegment(repo) {
		return RepoRef{}, ErrInvalidRepoURL
	}

	return RepoRef{
		Host:     host,
		Provider: prov,
		Owner:    owner,
		Repo:     repo,
		Branch:   branch,
	}, nil
}

func splitClean(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isValidSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return !strings.ContainsAny(s, " \t\n\r?#")
}
