package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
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

	var progMu sync.Mutex
	curProg := LoadProgress{Stage: "Repo", StageIndex: 1, Detail: "Connecting to GitLab API…", Total: 1}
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
	projectID := url.PathEscape(ref.Owner + "/" + ref.Repo)
	apiBase := fmt.Sprintf("https://%s/api/v4/projects/%s", ref.Host, projectID)

	setStage(1, "Repo", "Resolving "+ref.DisplayName()+" metadata…", 0, 1)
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

	setStage(2, "Commits", fmt.Sprintf("Fetching last %d commits on %s…", maxCommits, branch), 0, 2)
	commitsURL := fmt.Sprintf("%s/repository/commits?ref_name=%s&per_page=%d", apiBase, url.QueryEscape(branch), maxCommits)
	var glCommits []glCommitResp
	if err := fetchGitLabJSON(ctx, client, commitsURL, token, &glCommits); err != nil {
		return nil, err
	}
	if len(glCommits) == 0 {
		return nil, fmt.Errorf("no commits found on branch %q", branch)
	}
	latestSHA := glCommits[0].ID
	progMu.Lock()
	curProg.CommitsLoaded = len(glCommits)
	progMu.Unlock()

	setStage(2, "Commits", fmt.Sprintf("Indexing file tree at %s…", glCommits[0].ShortID), 1, 2)
	var allFiles []string
	sizes := make(map[string]int)
	for page := 1; page <= 6; page++ {
		treeURL := fmt.Sprintf("%s/repository/tree?ref=%s&recursive=true&per_page=100&page=%d", apiBase, url.QueryEscape(latestSHA), page)
		var glTree []glTreeItem
		if err := fetchGitLabJSON(ctx, client, treeURL, token, &glTree); err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		for _, item := range glTree {
			if item.Type == "blob" {
				if _, seen := sizes[item.Path]; !seen {
					allFiles = append(allFiles, item.Path)
					sizes[item.Path] = 1
				}
			}
		}
		if len(glTree) < 100 {
			break
		}
	}
	progMu.Lock()
	curProg.FilesFound = len(allFiles)
	progMu.Unlock()

	branches := []string{branch}
	var glBranches []glBranchResp
	if err := fetchGitLabJSON(ctx, rawClient, fmt.Sprintf("%s/repository/branches?per_page=30", apiBase), token, &glBranches); err == nil && len(glBranches) > 0 {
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

	setStage(3, "Diffs", fmt.Sprintf("Fetching %d commit diffs…", len(glCommits)), 0, len(glCommits))
	diffsByIdx := make([][]glDiffResp, len(glCommits))
	var firstErr error
	var errMu sync.Mutex
	var doneCount int

	jobs := make(chan int, len(glCommits))
	for i := range glCommits {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := 6
	if len(glCommits) < workers {
		workers = len(glCommits)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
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
				progMu.Lock()
				doneCount++
				cur := doneCount
				progMu.Unlock()
				setStage(3, "Diffs", fmt.Sprintf("Parsed commit %d/%d · %s", cur, len(glCommits), glCommits[idx].ShortID), cur, len(glCommits))
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Wait()

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}

	commits := make([]Commit, 0, len(glCommits))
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
		}
		commits = append(commits, c)
	}

	// Ensure any non-deleted file touched in the commit window is known to sizes/allFiles even if > 600 tree nodes.
	deletedAtEnd := make(map[string]bool)
	for _, c := range commits {
		for _, fc := range c.Files {
			if fc.Status == StatusDeleted {
				deletedAtEnd[fc.Path] = true
			} else {
				delete(deletedAtEnd, fc.Path)
				if _, ok := sizes[fc.Path]; !ok {
					sizes[fc.Path] = 1
					allFiles = append(allFiles, fc.Path)
				}
			}
		}
	}
	_ = deletedAtEnd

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
					content, err := FetchGitLabRawFile(snapCtx, ref, latestSHA, p)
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
