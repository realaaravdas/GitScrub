package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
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

	var progMu sync.Mutex
	curProg := LoadProgress{Stage: "Repo", StageIndex: 1, Detail: "Connecting to GitHub API...", Total: 1}
	emit := func() {
		if onProgress != nil {
			progMu.Lock()
			snap := curProg
			progMu.Unlock()
			onProgress(snap)
		}
	}
	setStage := func(idx int, stage, detail string, done, total int) {
		progMu.Lock()
		curProg.StageIndex = idx
		curProg.Stage = stage
		curProg.Detail = detail
		curProg.Done = done
		curProg.Total = total
		progMu.Unlock()
		emit()
	}

	client := &http.Client{Timeout: 20 * time.Second}
	rawClient := &http.Client{Timeout: 8 * time.Second}
	apiBase := fmt.Sprintf("https://api.github.com/repos/%s/%s", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo))

	setStage(1, "Repo", "Resolving "+ref.DisplayName()+" metadata…", 0, 1)
	var meta ghRepoResp
	if err := fetchJSONWithBytes(ctx, client, apiBase, token, &meta, func(n int64) {
		progMu.Lock()
		curProg.BytesLoaded += n
		progMu.Unlock()
	}); err != nil {
		return nil, err
	}

	branch := ref.Branch
	if branch == "" {
		branch = meta.DefaultBranch
		if branch == "" {
			branch = "main"
		}
	}

	setStage(2, "Commits", fmt.Sprintf("Fetching last %d commits on %s…", maxCommits, branch), 0, 2)
	commitsURL := fmt.Sprintf("%s/commits?sha=%s&per_page=%d", apiBase, url.QueryEscape(branch), maxCommits)
	var listItems []ghCommitListItem
	if err := fetchJSONWithBytes(ctx, client, commitsURL, token, &listItems, func(n int64) {
		progMu.Lock()
		curProg.BytesLoaded += n
		progMu.Unlock()
	}); err != nil {
		return nil, err
	}
	if len(listItems) == 0 {
		return nil, fmt.Errorf("no commits found on branch %q", branch)
	}

	latestSHA := listItems[0].SHA

	progMu.Lock()
	curProg.CommitsLoaded = len(listItems)
	progMu.Unlock()
	setStage(2, "Commits", fmt.Sprintf("Indexing file tree at %s…", latestSHA[:7]), 1, 2)

	treeURL := fmt.Sprintf("%s/git/trees/%s?recursive=1", apiBase, url.PathEscape(latestSHA))
	var treeResp ghTreeResp
	if err := fetchJSONWithBytes(ctx, client, treeURL, token, &treeResp, func(n int64) {
		progMu.Lock()
		curProg.BytesLoaded += n
		progMu.Unlock()
	}); err != nil {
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

	progMu.Lock()
	curProg.FilesFound = len(allFiles)
	progMu.Unlock()

	// Fetch branch list concurrently only if we have ample quota or a token (non-fatal).
	branches := []string{branch}
	var branchesMu sync.Mutex
	var branchWg sync.WaitGroup
	if strings.TrimSpace(token) != "" || lastRemainingQuota(treeURL) >= 10 {
		branchWg.Add(1)
		go func() {
			defer branchWg.Done()
			bCtx, bCancel := context.WithTimeout(ctx, 5*time.Second)
			defer bCancel()
			var ghBranches []ghBranchResp
			if err := fetchJSONWithBytes(bCtx, rawClient, fmt.Sprintf("%s/branches?per_page=30", apiBase), token, &ghBranches, nil); err == nil && len(ghBranches) > 0 {
				out := make([]string, 0, len(ghBranches)+1)
				seen := make(map[string]bool)
				out = append(out, branch)
				seen[branch] = true
				for _, b := range ghBranches {
					if b.Name != "" && !seen[b.Name] {
						seen[b.Name] = true
						out = append(out, b.Name)
					}
				}
				branchesMu.Lock()
				branches = out
				branchesMu.Unlock()
			}
		}()
	}

	// Fetch individual commit patches concurrently (6 workers).
	setStage(3, "Diffs", fmt.Sprintf("Fetching %d commit diffs…", len(listItems)), 0, len(listItems))
	details := make([]ghCommitDetail, len(listItems))
	var firstErr error
	var errMu sync.Mutex
	var doneCount int

	jobs := make(chan int, len(listItems))
	for i := range listItems {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := 6
	if len(listItems) < workers {
		workers = len(listItems)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				sha := listItems[idx].SHA
				var d ghCommitDetail
				err := fetchJSONWithBytes(ctx, client, fmt.Sprintf("%s/commits/%s", apiBase, sha), token, &d, func(n int64) {
					progMu.Lock()
					curProg.BytesLoaded += n
					progMu.Unlock()
				})
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					continue
				}
				details[idx] = d

				progMu.Lock()
				doneCount++
				cur := doneCount
				progMu.Unlock()
				setStage(3, "Diffs", fmt.Sprintf("Parsed commit %d/%d · %s", cur, len(listItems), sha[:7]), cur, len(listItems))
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Wait()
	branchWg.Wait()

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}

	// GitHub returns commits newest -> oldest; reverse to oldest -> newest for chronological replay.
	commits := make([]Commit, 0, len(details))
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
		}
		commits = append(commits, c)
	}

	// Only fetch HEAD raw snapshots for modified/renamed patched files (skip newly-added/binary files),
	// capped at 40 files and bounded by a hard 12-second phase timeout so loading can never hang.
	snapshotList := SelectSnapshotCandidates(commits, sizes, 40)
	finalFiles := make(map[string]string, len(snapshotList))
	var ffMu sync.Mutex

	if len(snapshotList) > 0 {
		progMu.Lock()
		curProg.SnapshotsTotal = len(snapshotList)
		curProg.SnapshotsDone = 0
		progMu.Unlock()
		setStage(4, "Snapshots", fmt.Sprintf("Fetching 0/%d modified file snapshots…", len(snapshotList)), 0, len(snapshotList))

		snapCtx, snapCancel := context.WithTimeout(ctx, 12*time.Second)
		rawJobs := make(chan string, len(snapshotList))
		for _, p := range snapshotList {
			rawJobs <- p
		}
		close(rawJobs)

		snapWorkers := 10
		if len(snapshotList) < snapWorkers {
			snapWorkers = len(snapshotList)
		}
		var snapDone int
		var rawWg sync.WaitGroup
		for w := 0; w < snapWorkers; w++ {
			rawWg.Add(1)
			go func() {
				defer rawWg.Done()
				for p := range rawJobs {
					if snapCtx.Err() != nil {
						return
					}
					content, err := fetchGitHubRawWithClient(snapCtx, rawClient, ref, latestSHA, p)
					if err == nil {
						ffMu.Lock()
						finalFiles[p] = content
						ffMu.Unlock()
					}
					progMu.Lock()
					snapDone++
					curDone := snapDone
					curProg.SnapshotsDone = curDone
					if err == nil {
						curProg.BytesLoaded += int64(len(content))
					}
					progMu.Unlock()
					setStage(4, "Snapshots", fmt.Sprintf("Snapshot %d/%d · %s", curDone, len(snapshotList), filepath.Base(p)), curDone, len(snapshotList))
					time.Sleep(time.Millisecond)
				}
			}()
		}
		rawWg.Wait()
		snapCancel()
	} else {
		setStage(4, "Snapshots", "All changes self-contained in diffs (0 fetches needed)", 1, 1)
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	setStage(5, "Timeline", "Reconstructing file states & compiling cursors…", 0, 1)
	time.Sleep(time.Millisecond)
	initialFiles := reconstructInitialFiles(commits, finalFiles)
	setStage(5, "Timeline", "Launching workspace…", 1, 1)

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
	return fetchGitHubRawWithClient(ctx, &http.Client{Timeout: 10 * time.Second}, ref, sha, filePath)
}

func fetchGitHubRawWithClient(ctx context.Context, client *http.Client, ref giturl.RepoRef, sha, filePath string) (string, error) {
	escapedPath := escapePathSegments(filePath)
	rawURL := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s",
		url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), url.PathEscape(sha), escapedPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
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

var (
	quotaMu        sync.Mutex
	ghQuotaLeft    = -1
	ghQuotaResetAt time.Time
)

func lastRemainingQuota(_ string) int {
	quotaMu.Lock()
	defer quotaMu.Unlock()
	if ghQuotaLeft < 0 {
		return 60
	}
	return ghQuotaLeft
}

func recordRateLimitHeaders(h http.Header) {
	remStr := h.Get("X-RateLimit-Remaining")
	resetStr := h.Get("X-RateLimit-Reset")
	if remStr == "" && resetStr == "" {
		return
	}
	quotaMu.Lock()
	defer quotaMu.Unlock()
	if remStr != "" {
		if n, err := strconv.Atoi(remStr); err == nil {
			ghQuotaLeft = n
		}
	}
	if resetStr != "" {
		if ts, err := strconv.ParseInt(resetStr, 10, 64); err == nil && ts > 0 {
			ghQuotaResetAt = time.Unix(ts, 0)
		}
	}
}

func formatQuotaResetHint() string {
	quotaMu.Lock()
	resetAt := ghQuotaResetAt
	quotaMu.Unlock()
	if resetAt.IsZero() {
		return ""
	}
	rem := time.Until(resetAt)
	if rem <= 0 {
		return " (resets shortly)"
	}
	if rem < time.Minute {
		return fmt.Sprintf(" (resets in %ds)", int(rem.Seconds()))
	}
	return fmt.Sprintf(" (resets in %dm)", int(rem.Minutes())+1)
}

func fetchJSONWithBytes(ctx context.Context, client *http.Client, targetURL, token string, out any, onBytes func(int64)) error {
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
	recordRateLimitHeaders(resp.Header)

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("repository or branch not found (404). Make sure the repository is public")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("GitHub API rate limit reached (HTTP %d)%s. Drop a `git log -p` patch below, or add a free Personal Access Token", resp.StatusCode, formatQuotaResetHint())
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("GitHub token rejected (401). Check your Personal Access Token in Options")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if onBytes != nil {
		onBytes(int64(len(raw)))
	}
	return json.Unmarshal(raw, out)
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
		if i%4 == 0 {
			time.Sleep(time.Millisecond)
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
