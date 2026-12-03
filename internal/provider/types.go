package provider

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/realaaravdas/GitScrub/internal/giturl"
)

// FileStatus represents how a file changed in a commit.
type FileStatus string

const (
	StatusAdded    FileStatus = "added"
	StatusModified FileStatus = "modified"
	StatusDeleted  FileStatus = "deleted"
	StatusRenamed  FileStatus = "renamed"
)

// FileCategory classifies a file for DevTools-style waterfall color coding.
type FileCategory string

const (
	CatCode   FileCategory = "code"
	CatStyle  FileCategory = "style"
	CatConfig FileCategory = "config"
	CatDocs   FileCategory = "docs"
	CatOther  FileCategory = "other"
)

// FileChange describes a single file modification inside a commit.
type FileChange struct {
	Path      string
	PrevPath  string
	Status    FileStatus
	Additions int
	Deletions int
	Patch     string
	Extension string
	Category  FileCategory
}

// Commit represents a single git commit in chronological order.
type Commit struct {
	SHA         string
	ShortSHA    string
	Message     string
	Author      string
	AuthorEmail string
	Date        time.Time
	ParentSHAs  []string
	IsMerge     bool
	IsRebase    bool
	CoAuthors   []string
	Files       []FileChange
}

// TreeNode represents a file or directory in the repository browser.
type TreeNode struct {
	Name     string
	Path     string
	IsDir    bool
	Size     int
	Children []*TreeNode
}

// Repository holds all loaded metadata, tree, commits, and initial/final file snapshots.
type Repository struct {
	Ref           giturl.RepoRef
	Name          string
	Description   string
	DefaultBranch string
	Branches      []string
	Language      string
	Stars         int
	IsDemo        bool
	LatestSHA     string
	Tree          *TreeNode
	AllFiles      []string
	Commits       []Commit          // Oldest -> Newest
	InitialFiles  map[string]string // File contents before Commits[0]
	FinalFiles    map[string]string // File contents at LatestSHA
}

// LoadProgress reports repository fetch progress and telemetry to the UI.
type LoadProgress struct {
	Stage          string
	StageIndex     int // 1=Repo, 2=Commits, 3=Diffs, 4=Snapshots, 5=Timeline
	Detail         string
	Done           int
	Total          int
	FilesFound     int
	CommitsLoaded  int
	SnapshotsDone  int
	SnapshotsTotal int
	BytesLoaded    int64
}

// ProgressFunc is an optional callback invoked during repository loading.
type ProgressFunc func(LoadProgress)

// SelectSnapshotCandidates picks the minimal set of files that actually need raw HEAD
// snapshots for reverse-patch reconstruction (modified/renamed files with patches that
// exist at HEAD and are under 256 KB), sorted smallest-first and capped at limit.
func SelectSnapshotCandidates(commits []Commit, sizes map[string]int, limit int) []string {
	if limit <= 0 {
		limit = 40
	}
	firstStatus := make(map[string]FileStatus)
	hasPatch := make(map[string]bool)

	for _, c := range commits {
		for _, fc := range c.Files {
			if _, seen := firstStatus[fc.Path]; !seen {
				firstStatus[fc.Path] = fc.Status
			}
			if fc.Patch != "" {
				hasPatch[fc.Path] = true
			}
		}
	}

	var candidates []string
	for p, st := range firstStatus {
		if st == StatusAdded || !hasPatch[p] {
			continue
		}
		sz, ok := sizes[p]
		if !ok || sz <= 0 || sz >= 256*1024 {
			continue
		}
		candidates = append(candidates, p)
	}

	sort.Slice(candidates, func(i, j int) bool {
		si, sj := sizes[candidates[i]], sizes[candidates[j]]
		if si != sj {
			return si < sj
		}
		return candidates[i] < candidates[j]
	})

	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}

// ClassifyFile returns the extension and DevTools waterfall category for a path.
func ClassifyFile(path string) (string, FileCategory) {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.ToLower(filepath.Base(path))
	switch ext {
	case ".css", ".scss", ".less", ".sass":
		return ext, CatStyle
	case ".json", ".yaml", ".yml", ".toml", ".ini", ".env", ".lock", ".mod", ".sum":
		return ext, CatConfig
	case ".md", ".markdown", ".txt", ".rst":
		return ext, CatDocs
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".py", ".rs", ".swift", ".c", ".cpp", ".h", ".java", ".rb", ".html", ".sh", ".sql":
		return ext, CatCode
	default:
		switch base {
		case "readme", "license", "changelog":
			return ext, CatDocs
		case "dockerfile", "makefile", ".gitignore":
			return ext, CatConfig
		}
		return ext, CatOther
	}
}

// BuildTree constructs a sorted (directories first, alphabetical) TreeNode hierarchy from file paths.
func BuildTree(paths []string, sizes map[string]int) *TreeNode {
	root := &TreeNode{Name: "", Path: "", IsDir: true}
	dirMap := map[string]*TreeNode{"": root}

	for _, rawPath := range paths {
		p := strings.Trim(rawPath, "/")
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		curPath := ""
		parent := root
		for i, part := range parts {
			if curPath == "" {
				curPath = part
			} else {
				curPath = curPath + "/" + part
			}
			isLast := i == len(parts)-1
			if isLast {
				node := &TreeNode{
					Name:  part,
					Path:  curPath,
					IsDir: false,
					Size:  sizes[p],
				}
				parent.Children = append(parent.Children, node)
			} else {
				dir, ok := dirMap[curPath]
				if !ok {
					dir = &TreeNode{
						Name:  part,
						Path:  curPath,
						IsDir: true,
					}
					dirMap[curPath] = dir
					parent.Children = append(parent.Children, dir)
				}
				parent = dir
			}
		}
	}

	sortTree(root)
	return root
}

func sortTree(node *TreeNode) {
	if !node.IsDir {
		return
	}
	sort.Slice(node.Children, func(i, j int) bool {
		a, b := node.Children[i], node.Children[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	for _, ch := range node.Children {
		sortTree(ch)
	}
}

// FirstLine returns the first line of a commit message.
func FirstLine(msg string) string {
	msg = strings.TrimSpace(msg)
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		return strings.TrimSpace(msg[:idx])
	}
	return msg
}

// ParseCommitTrailers extracts Co-authored-by names and detects rebase/cherry-pick hints from a commit message.
func ParseCommitTrailers(msg string) (coAuthors []string, isRebase bool) {
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "rebase") || strings.Contains(lower, "cherry-pick") {
		isRebase = true
	}
	seen := make(map[string]bool)
	for _, line := range strings.Split(msg, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trim), "co-authored-by:") {
			rest := strings.TrimSpace(trim[len("co-authored-by:"):])
			if lt := strings.IndexByte(rest, '<'); lt > 0 {
				rest = strings.TrimSpace(rest[:lt])
			}
			if rest != "" && !seen[rest] {
				seen[rest] = true
				coAuthors = append(coAuthors, rest)
			}
		}
	}
	return coAuthors, isRebase
}
