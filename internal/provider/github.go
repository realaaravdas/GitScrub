package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/giturl"
)

type ghRepoResp struct {
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	DefaultBranch string `json:"default_branch"`
	Language      string `json:"language"`
	Stargazers    int    `json:"stargazers_count"`
}

type ghCommitListItem struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name  string    `json:"name"`
			Email string    `json:"email"`
			Date  time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

type ghCommitDetail struct {
	SHA     string `json:"sha"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name  string    `json:"name"`
			Email string    `json:"email"`
			Date  time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Files []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		Additions        int    `json:"additions"`
		Deletions        int    `json:"deletions"`
		Patch            string `json:"patch"`
	} `json:"files"`
}

type ghBranchResp struct {
	Name string `json:"name"`
}

type ghTreeResp struct {
	SHA  string `json:"sha"`
	Tree []struct {
		Path string `json:"path"`
		Type string `json:"type"`
		Size int    `json:"size"`
	} `json:"tree"`
}

// FetchGitHubRepo loads repository metadata, file tree, recent commits, and file snapshots
// directly from GitHub's CORS-enabled REST API + raw.githubusercontent.com.
func FetchGitHubRepo(ctx context.Context, ref giturl.RepoRef, maxCommits int, token string, onProgress ProgressFunc) (*Repository, error) {
	if maxCommits <= 0 {
		maxCommits = 15
	}
	if maxCommits > 40 {
		maxCommits = 40
	}

	report := func(stage, detail string, done, total int) {
		if onProgress != nil {
			onProgress(LoadProgress{Stage: stage, Detail: detail, Done: done, Total: total})
		}
	}

	client := &http.Client{Timeout: 25 * time.Second}
	apiBase := fmt.Sprintf("https://api.github.com/repos/%s/%s", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo))

	report("Metadata", "Connecting to GitHub API...", 0, 4)
	var meta ghRepoResp
	if err := fetchJSON(ctx, client, apiBase, token, &meta); err != nil {
		return nil, err
	}

	branch := ref.Branch
	if branch == "" {
		branch = meta.DefaultBranch
		if branch == "" {
			branch = "main"
		}
	}

	report("Commits", fmt.Sprintf("Fetching last %d commits on %s...", maxCommits, branch), 1, 4)
	commitsURL := fmt.Sprintf("%s/commits?sha=%s&per_page=%d", apiBase, url.QueryEscape(branch), maxCommits)
	var listItems []ghCommitListItem
	if err := fetchJSON(ctx, client, commitsURL, token, &listItems); err != nil {
		return nil, err
	}
	if len(listItems) == 0 {
		return nil, fmt.Errorf("no commits found on branch %q", branch)
	}

	latestSHA := listItems[0].SHA

	report("Tree", "Loading repository file tree...", 2, 4)
	treeURL := fmt.Sprintf("%s/git/trees/%s?recursive=1", apiBase, url.PathEscape(latestSHA))
	var treeResp ghTreeResp
	if err := fetchJSON(ctx, client, treeURL, token, &treeResp); err != nil {
		return nil, err
	}

	var allFiles []string
	sizes := make(map[string]int)
	for _, entry := range treeResp.Tree {
		if entry.Type == "blob" {
			allFiles = append(allFiles, entry.Path)
			sizes[entry.Path] = entry.Size
		}
	}

	// Fetch branch list (non-fatal if rate-limited).
	branches := []string{branch}
	var ghBranches []ghBranchResp
	if err := fetchJSON(ctx, client, fmt.Sprintf("%s/branches?per_page=30", apiBase), token, &ghBranches); err == nil && len(ghBranches) > 0 {
		branches = make([]string, 0, len(ghBranches)+1)
		seen := make(map[string]bool)
		branches = append(branches, branch)
		seen[branch] = true
		for _, b := range ghBranches {
			if b.Name != "" && !seen[b.Name] {
				seen[b.Name] = true
				branches = append(branches, b.Name)
			}
		}
	}

	// Fetch individual commit patches concurrently (capped at 4 workers).
	details := make([]ghCommitDetail, len(listItems))
	var firstErr error
	var errMu sync.Mutex
	var doneCount int
	var countMu sync.Mutex

	jobs := make(chan int, len(listItems))
	for i := range listItems {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := 4
	if len(listItems) < workers {
		workers = len(listItems)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				sha := listItems[idx].SHA
				var d ghCommitDetail
				err := fetchJSON(ctx, client, fmt.Sprintf("%s/commits/%s", apiBase, sha), token, &d)
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					continue
				}
				details[idx] = d

				countMu.Lock()
				doneCount++
				cur := doneCount
				countMu.Unlock()
				report("Diffs", fmt.Sprintf("Fetched commit %d of %d (%s)", cur, len(listItems), sha[:7]), cur, len(listItems))
			}
		}()
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	// GitHub returns commits newest -> oldest; reverse to oldest -> newest for chronological replay.
	commits := make([]Commit, 0, len(details))
	touchedFiles := make(map[string]bool)
	for i := len(details) - 1; i >= 0; i-- {
		d := details[i]
		if d.SHA == "" {
			continue
		}
		short := d.SHA
		if len(short) > 7 {
			short = short[:7]
		}
		parentSHAs := make([]string, 0, len(d.Parents))
		for _, p := range d.Parents {
			if p.SHA != "" {
				parentSHAs = append(parentSHAs, p.SHA)
			}
		}
		coAuthors, isRebase := ParseCommitTrailers(d.Commit.Message)
		isMerge := len(parentSHAs) > 1 || strings.HasPrefix(strings.ToLower(strings.TrimSpace(d.Commit.Message)), "merge ")
		c := Commit{
			SHA:         d.SHA,
			ShortSHA:    short,
			Message:     d.Commit.Message,
			Author:      d.Commit.Author.Name,
			AuthorEmail: d.Commit.Author.Email,
			Date:        d.Commit.Author.Date,
			ParentSHAs:  parentSHAs,
			IsMerge:     isMerge,
			IsRebase:    isRebase,
			CoAuthors:   coAuthors,
		}
		for _, f := range d.Files {
			ext, cat := ClassifyFile(f.Filename)
			status := normalizeStatus(f.Status)
			// Skip huge binary/no-patch files gracefully in timeline while keeping metadata
			patch := f.Patch
			if len(patch) > 64*1024 {
				patch = ""
			}
			c.Files = append(c.Files, FileChange{
				Path:      f.Filename,
				PrevPath:  f.PreviousFilename,
				Status:    status,
				Additions: f.Additions,
				Deletions: f.Deletions,
				Patch:     patch,
				Extension: ext,
				Category:  cat,
			})
			if sizes[f.Filename] > 0 && sizes[f.Filename] < 256*1024 {
				touchedFiles[f.Filename] = true
			} else if _, inTree := sizes[f.Filename]; !inTree {
				// File might have been deleted before latestSHA, still track it for replay.
				touchedFiles[f.Filename] = true
			}
		}
		commits = append(commits, c)
	}

	// Fetch final raw contents for touched files that still exist in latestSHA (zero API rate limit cost).
	finalFiles := make(map[string]string)
	var ffMu sync.Mutex
	rawJobs := make(chan string, len(touchedFiles))
	for p := range touchedFiles {
		if _, existsAtHead := sizes[p]; existsAtHead {
			rawJobs <- p
		}
	}
	close(rawJobs)

	report("Snapshots", "Downloading file snapshots for diff replay...", 0, len(touchedFiles))
	var rawWg sync.WaitGroup
	for w := 0; w < 6; w++ {
		rawWg.Add(1)
		go func() {
			defer rawWg.Done()
			for p := range rawJobs {
				content, err := FetchGitHubRawFile(ctx, ref, latestSHA, p)
				if err == nil {
					ffMu.Lock()
					finalFiles[p] = content
					ffMu.Unlock()
				}
			}
		}()
	}
	rawWg.Wait()

	// Reconstruct InitialFiles by walking backwards from FinalFiles using ReversePatch.
	initialFiles := reconstructInitialFiles(commits, finalFiles)

	ref.Branch = branch
	name := meta.FullName
	if name == "" {
		name = ref.DisplayName()
	}

	return &Repository{
		Ref:           ref,
		Name:          name,
		Description:   meta.Description,
		DefaultBranch: branch,
		Branches:      branches,
		Language:      meta.Language,
		Stars:         meta.Stargazers,
		IsDemo:        false,
		LatestSHA:     latestSHA,
		Tree:          BuildTree(allFiles, sizes),
		AllFiles:      allFiles,
		Commits:       commits,
		InitialFiles:  initialFiles,
		FinalFiles:    finalFiles,
	}, nil
}

// FetchGitHubRawFile fetches raw text content for a file at a commit SHA via raw.githubusercontent.com.
func FetchGitHubRawFile(ctx context.Context, ref giturl.RepoRef, sha, filePath string) (string, error) {
	escapedPath := escapePathSegments(filePath)
	rawURL := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s",
		url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), url.PathEscape(sha), escapedPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("raw fetch %s returned HTTP %d", filePath, resp.StatusCode)
	}
	// Limit single file preview to 512 KB for snappy browser rendering.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchJSON(ctx context.Context, client *http.Client, targetURL, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network error contacting %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("repository or branch not found (404). Make sure the repository is public")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("GitHub API rate limit reached (HTTP %d). Add an optional Personal Access Token in Settings or explore the Built-in Demo", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("GitHub token rejected (401). Check your Personal Access Token in Settings")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

func normalizeStatus(s string) FileStatus {
	switch strings.ToLower(s) {
	case "added":
		return StatusAdded
	case "removed", "deleted":
		return StatusDeleted
	case "renamed":
		return StatusRenamed
	default:
		return StatusModified
	}
}

func reconstructInitialFiles(commits []Commit, finalFiles map[string]string) map[string]string {
	cur := make(map[string]string, len(finalFiles))
	for k, v := range finalFiles {
		cur[k] = v
	}
	for i := len(commits) - 1; i >= 0; i-- {
		c := commits[i]
		for j := len(c.Files) - 1; j >= 0; j-- {
			fc := c.Files[j]
			if fc.Patch == "" {
				continue
			}
			after := cur[fc.Path]
			before, err := diff.ReversePatch(after, fc.Patch)
			if err == nil {
				if fc.Status == StatusAdded {
					delete(cur, fc.Path)
				} else {
					cur[fc.Path] = before
				}
			}
		}
	}
	return cur
}

func escapePathSegments(p string) string {
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return strings.Join(parts, "/")
}
