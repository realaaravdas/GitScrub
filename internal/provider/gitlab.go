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

	"github.com/realaaravdas/GitScrub/internal/giturl"
)

type glProjectResp struct {
	PathWithNamespace string `json:"path_with_namespace"`
	Description       string `json:"description"`
	DefaultBranch     string `json:"default_branch"`
	StarCount         int    `json:"star_count"`
}

type glCommitResp struct {
	ID            string    `json:"id"`
	ShortID       string    `json:"short_id"`
	Title         string    `json:"title"`
	Message       string    `json:"message"`
	AuthorName    string    `json:"author_name"`
	AuthorEmail   string    `json:"author_email"`
	CommittedDate time.Time `json:"committed_date"`
	ParentIDs     []string  `json:"parent_ids"`
}

type glBranchResp struct {
	Name string `json:"name"`
}

type glDiffResp struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
	Diff        string `json:"diff"`
}

type glTreeItem struct {
	Path string `json:"path"`
	Type string `json:"type"`
}

// FetchGitLabRepo loads a public GitLab repository via GitLab's CORS-enabled REST v4 API.
func FetchGitLabRepo(ctx context.Context, ref giturl.RepoRef, maxCommits int, token string, onProgress ProgressFunc) (*Repository, error) {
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
	projectID := url.PathEscape(ref.Owner + "/" + ref.Repo)
	apiBase := fmt.Sprintf("https://%s/api/v4/projects/%s", ref.Host, projectID)

	report("Metadata", "Connecting to GitLab API...", 0, 4)
	var meta glProjectResp
	if err := fetchGitLabJSON(ctx, client, apiBase, token, &meta); err != nil {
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
	commitsURL := fmt.Sprintf("%s/repository/commits?ref_name=%s&per_page=%d", apiBase, url.QueryEscape(branch), maxCommits)
	var glCommits []glCommitResp
	if err := fetchGitLabJSON(ctx, client, commitsURL, token, &glCommits); err != nil {
		return nil, err
	}
	if len(glCommits) == 0 {
		return nil, fmt.Errorf("no commits found on branch %q", branch)
	}
	latestSHA := glCommits[0].ID

	report("Tree", "Loading repository file tree...", 2, 4)
	treeURL := fmt.Sprintf("%s/repository/tree?ref=%s&recursive=true&per_page=100", apiBase, url.QueryEscape(latestSHA))
	var glTree []glTreeItem
	if err := fetchGitLabJSON(ctx, client, treeURL, token, &glTree); err != nil {
		return nil, err
	}

	var allFiles []string
	sizes := make(map[string]int)
	for _, item := range glTree {
		if item.Type == "blob" {
			allFiles = append(allFiles, item.Path)
			sizes[item.Path] = 1
		}
	}

	branches := []string{branch}
	var glBranches []glBranchResp
	if err := fetchGitLabJSON(ctx, client, fmt.Sprintf("%s/repository/branches?per_page=30", apiBase), token, &glBranches); err == nil && len(glBranches) > 0 {
		branches = make([]string, 0, len(glBranches)+1)
		seen := make(map[string]bool)
		branches = append(branches, branch)
		seen[branch] = true
		for _, b := range glBranches {
			if b.Name != "" && !seen[b.Name] {
				seen[b.Name] = true
				branches = append(branches, b.Name)
			}
		}
	}

	diffsByIdx := make([][]glDiffResp, len(glCommits))
	var firstErr error
	var errMu sync.Mutex
	var doneCount int
	var countMu sync.Mutex

	jobs := make(chan int, len(glCommits))
	for i := range glCommits {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := 4
	if len(glCommits) < workers {
		workers = len(glCommits)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				sha := glCommits[idx].ID
				var diffs []glDiffResp
				err := fetchGitLabJSON(ctx, client, fmt.Sprintf("%s/repository/commits/%s/diff", apiBase, sha), token, &diffs)
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					continue
				}
				diffsByIdx[idx] = diffs
				countMu.Lock()
				doneCount++
				cur := doneCount
				countMu.Unlock()
				report("Diffs", fmt.Sprintf("Fetched commit %d of %d (%s)", cur, len(glCommits), glCommits[idx].ShortID), cur, len(glCommits))
			}
		}()
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	commits := make([]Commit, 0, len(glCommits))
	touchedFiles := make(map[string]bool)
	for i := len(glCommits) - 1; i >= 0; i-- {
		gc := glCommits[i]
		coAuthors, isRebase := ParseCommitTrailers(gc.Message)
		isMerge := len(gc.ParentIDs) > 1 || strings.HasPrefix(strings.ToLower(strings.TrimSpace(gc.Message)), "merge ")
		c := Commit{
			SHA:         gc.ID,
			ShortSHA:    gc.ShortID,
			Message:     gc.Message,
			Author:      gc.AuthorName,
			AuthorEmail: gc.AuthorEmail,
			Date:        gc.CommittedDate,
			ParentSHAs:  gc.ParentIDs,
			IsMerge:     isMerge,
			IsRebase:    isRebase,
			CoAuthors:   coAuthors,
		}
		for _, d := range diffsByIdx[i] {
			status := StatusModified
			if d.NewFile {
				status = StatusAdded
			} else if d.DeletedFile {
				status = StatusDeleted
			} else if d.RenamedFile {
				status = StatusRenamed
			}
			ext, cat := ClassifyFile(d.NewPath)
			adds, dels := countDiffLines(d.Diff)
			patch := d.Diff
			if len(patch) > 64*1024 {
				patch = ""
			}
			c.Files = append(c.Files, FileChange{
				Path:      d.NewPath,
				PrevPath:  d.OldPath,
				Status:    status,
				Additions: adds,
				Deletions: dels,
				Patch:     patch,
				Extension: ext,
				Category:  cat,
			})
			touchedFiles[d.NewPath] = true
		}
		commits = append(commits, c)
	}

	finalFiles := make(map[string]string)
	var ffMu sync.Mutex
	rawJobs := make(chan string, len(touchedFiles))
	for p := range touchedFiles {
		if _, ok := sizes[p]; ok {
			rawJobs <- p
		}
	}
	close(rawJobs)

	var rawWg sync.WaitGroup
	for w := 0; w < 6; w++ {
		rawWg.Add(1)
		go func() {
			defer rawWg.Done()
			for p := range rawJobs {
				content, err := FetchGitLabRawFile(ctx, ref, latestSHA, p)
				if err == nil {
					ffMu.Lock()
					finalFiles[p] = content
					ffMu.Unlock()
				}
			}
		}()
	}
	rawWg.Wait()

	initialFiles := reconstructInitialFiles(commits, finalFiles)
	ref.Branch = branch
	name := meta.PathWithNamespace
	if name == "" {
		name = ref.DisplayName()
	}

	return &Repository{
		Ref:           ref,
		Name:          name,
		Description:   meta.Description,
		DefaultBranch: branch,
		Branches:      branches,
		Stars:         meta.StarCount,
		LatestSHA:     latestSHA,
		Tree:          BuildTree(allFiles, sizes),
		AllFiles:      allFiles,
		Commits:       commits,
		InitialFiles:  initialFiles,
		FinalFiles:    finalFiles,
	}, nil
}

// FetchGitLabRawFile fetches raw text content for a file in a GitLab repository.
func FetchGitLabRawFile(ctx context.Context, ref giturl.RepoRef, sha, filePath string) (string, error) {
	projectID := url.PathEscape(ref.Owner + "/" + ref.Repo)
	encodedFile := url.PathEscape(strings.TrimPrefix(filePath, "/"))
	rawURL := fmt.Sprintf("https://%s/api/v4/projects/%s/repository/files/%s/raw?ref=%s",
		ref.Host, projectID, encodedFile, url.QueryEscape(sha))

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
		return "", fmt.Errorf("gitlab raw fetch %s returned HTTP %d", filePath, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchGitLabJSON(ctx context.Context, client *http.Client, targetURL, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) != "" {
		req.Header.Set("PRIVATE-TOKEN", strings.TrimSpace(token))
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network error contacting %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("GitLab repository or branch not found (404)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitLab API returned HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
