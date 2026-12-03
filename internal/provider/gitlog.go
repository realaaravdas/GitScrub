package provider

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/giturl"
)

// ParseGitLogPatch parses standard `git log -p` (or `git log -n N -p`) output into a
// fully playable Repository with zero network/API calls.
func ParseGitLogPatch(repoName, raw string) (*Repository, error) {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")

	var parsed []Commit
	var curCommit *Commit
	var curFile *FileChange
	var patchBuf strings.Builder
	var msgLines []string
	inDiff := false
	inHunk := false

	flushFile := func() {
		if curCommit != nil && curFile != nil {
			p := patchBuf.String()
			if len(p) > 64*1024 {
				p = ""
			}
			curFile.Patch = p
			adds, dels := countDiffLines(p)
			curFile.Additions = adds
			curFile.Deletions = dels
			ext, cat := ClassifyFile(curFile.Path)
			curFile.Extension = ext
			curFile.Category = cat
			curCommit.Files = append(curCommit.Files, *curFile)
			curFile = nil
			patchBuf.Reset()
			inHunk = false
		}
	}

	flushCommit := func() {
		flushFile()
		if curCommit != nil {
			msg := strings.TrimSpace(strings.Join(msgLines, "\n"))
			curCommit.Message = msg
			coAuthors, isRebase := ParseCommitTrailers(msg)
			curCommit.CoAuthors = coAuthors
			curCommit.IsRebase = isRebase
			if !curCommit.IsMerge && strings.HasPrefix(strings.ToLower(msg), "merge ") {
				curCommit.IsMerge = true
			}
			parsed = append(parsed, *curCommit)
			curCommit = nil
			msgLines = nil
			inDiff = false
		}
	}

	for _, line := range lines {
		if sha, ok := parseCommitHeaderLine(line); ok {
			flushCommit()
			short := sha
			if len(short) > 7 {
				short = short[:7]
			}
			curCommit = &Commit{
				SHA:      sha,
				ShortSHA: short,
			}
			continue
		}
		if curCommit == nil {
			continue
		}

		if strings.HasPrefix(line, "diff --git ") {
			flushFile()
			inDiff = true
			inHunk = false
			oldP, newP := parseDiffGitPaths(line)
			curFile = &FileChange{
				Path:     newP,
				PrevPath: oldP,
				Status:   StatusModified,
			}
			continue
		}

		if !inDiff {
			if strings.HasPrefix(line, "Merge:") {
				rest := strings.TrimSpace(strings.TrimPrefix(line, "Merge:"))
				curCommit.ParentSHAs = strings.Fields(rest)
				if len(curCommit.ParentSHAs) > 1 {
					curCommit.IsMerge = true
				}
			} else if strings.HasPrefix(line, "Author:") {
				name, email := parseAuthorLine(strings.TrimPrefix(line, "Author:"))
				curCommit.Author = name
				curCommit.AuthorEmail = email
			} else if strings.HasPrefix(line, "Date:") {
				curCommit.Date = parseGitDate(strings.TrimPrefix(line, "Date:"))
			} else if strings.HasPrefix(line, "    ") {
				msgLines = append(msgLines, strings.TrimPrefix(line, "    "))
			}
			continue
		}

		// Inside diff section for curFile
		if curFile == nil {
			continue
		}
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			patchBuf.WriteString(line)
			patchBuf.WriteByte('\n')
			continue
		}
		if !inHunk {
			if strings.HasPrefix(line, "new file mode ") {
				curFile.Status = StatusAdded
			} else if strings.HasPrefix(line, "deleted file mode ") {
				curFile.Status = StatusDeleted
			} else if strings.HasPrefix(line, "rename from ") {
				curFile.Status = StatusRenamed
				curFile.PrevPath = strings.TrimSpace(strings.TrimPrefix(line, "rename from "))
			} else if strings.HasPrefix(line, "rename to ") {
				curFile.Status = StatusRenamed
				curFile.Path = strings.TrimSpace(strings.TrimPrefix(line, "rename to "))
			} else if strings.HasPrefix(line, "+++ b/") {
				p := strings.TrimSpace(strings.TrimPrefix(line, "+++ b/"))
				if p != "" && p != "/dev/null" {
					curFile.Path = p
				}
			} else if strings.HasPrefix(line, "--- a/") {
				p := strings.TrimSpace(strings.TrimPrefix(line, "--- a/"))
				if p != "" && p != "/dev/null" && curFile.Path == "" {
					curFile.Path = p
				}
			}
			continue
		}

		// Inside hunk body
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") || strings.HasPrefix(line, `\ No newline`) {
			if line == "" {
				// Treat blank line inside hunk as blank context line
				patchBuf.WriteString(" \n")
			} else {
				patchBuf.WriteString(line)
				patchBuf.WriteByte('\n')
			}
		} else {
			inHunk = false
		}
	}
	flushCommit()

	if len(parsed) == 0 {
		return nil, fmt.Errorf("no git commits found in file; generate one with: git log -n 20 -p > history.patch")
	}

	// Reverse newest->oldest into chronological oldest->newest.
	commits := make([]Commit, 0, len(parsed))
	for i := len(parsed) - 1; i >= 0; i-- {
		commits = append(commits, parsed[i])
	}

	// Build InitialFiles and FinalFiles across chronological commits.
	initialFiles := make(map[string]string)
	working := make(map[string]string)
	seenFile := make(map[string]bool)
	deletedFiles := make(map[string]bool)

	for _, c := range commits {
		for _, fc := range c.Files {
			if fc.Path == "" {
				continue
			}
			if !seenFile[fc.Path] {
				seenFile[fc.Path] = true
				if fc.Status != StatusAdded && fc.Patch != "" {
					if synthBefore, err := diff.ReversePatch("", fc.Patch); err == nil {
						initialFiles[fc.Path] = synthBefore
						working[fc.Path] = synthBefore
					}
				}
			}
			if fc.Patch != "" {
				before := working[fc.Path]
				if after, err := diff.ApplyPatch(before, fc.Patch); err == nil {
					if fc.Status == StatusDeleted {
						delete(working, fc.Path)
						deletedFiles[fc.Path] = true
					} else {
						working[fc.Path] = after
						delete(deletedFiles, fc.Path)
					}
				}
			} else if fc.Status == StatusDeleted {
				delete(working, fc.Path)
				deletedFiles[fc.Path] = true
			} else if _, ok := working[fc.Path]; !ok {
				working[fc.Path] = ""
				delete(deletedFiles, fc.Path)
			}
		}
	}

	allFiles := make([]string, 0, len(seenFile))
	sizes := make(map[string]int, len(seenFile))
	for p := range seenFile {
		if deletedFiles[p] {
			continue
		}
		allFiles = append(allFiles, p)
		sz := len(working[p])
		if sz == 0 {
			sz = 1
		}
		sizes[p] = sz
	}

	cleanName := strings.TrimSpace(repoName)
	if cleanName == "" {
		cleanName = "local-patch"
	} else {
		cleanName = strings.TrimSuffix(filepath.Base(cleanName), filepath.Ext(cleanName))
	}

	return &Repository{
		Ref: giturl.RepoRef{
			Host:     "local",
			Provider: giturl.ProviderGitHub,
			Owner:    "offline",
			Repo:     cleanName,
			Branch:   "local",
		},
		Name:          cleanName,
		Description:   fmt.Sprintf("Loaded offline from git log patch (%d commits, 0 API calls)", len(commits)),
		DefaultBranch: "local",
		Branches:      []string{"local"},
		LatestSHA:     commits[len(commits)-1].SHA,
		Tree:          BuildTree(allFiles, sizes),
		AllFiles:      allFiles,
		Commits:       commits,
		InitialFiles:  initialFiles,
		FinalFiles:    working,
	}, nil
}

func parseCommitHeaderLine(line string) (string, bool) {
	if !strings.HasPrefix(line, "commit ") {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "commit "))
	if spaceIdx := strings.IndexAny(rest, " \t("); spaceIdx > 0 {
		rest = rest[:spaceIdx]
	}
	if len(rest) < 7 || len(rest) > 64 {
		return "", false
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	return rest, true
}

func parseDiffGitPaths(line string) (oldPath, newPath string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	// Typical format: a/foo/bar b/foo/bar
	idx := strings.Index(rest, " b/")
	if idx > 0 {
		oldPath = strings.TrimPrefix(rest[:idx], "a/")
		newPath = rest[idx+3:]
		return strings.Trim(oldPath, `"`), strings.Trim(newPath, `"`)
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return strings.TrimPrefix(fields[0], "a/"), strings.TrimPrefix(fields[1], "b/")
	}
	return "", ""
}

func parseAuthorLine(raw string) (name, email string) {
	s := strings.TrimSpace(raw)
	lt := strings.LastIndexByte(s, '<')
	gt := strings.LastIndexByte(s, '>')
	if lt >= 0 && gt > lt {
		name = strings.TrimSpace(s[:lt])
		email = strings.TrimSpace(s[lt+1 : gt])
		return name, email
	}
	return s, ""
}

func parseGitDate(raw string) time.Time {
	s := strings.TrimSpace(raw)
	layouts := []string{
		"Mon Jan 2 15:04:05 2006 -0700",
		"Mon Jan _2 15:04:05 2006 -0700",
		time.RFC1123Z,
		time.RFC3339,
		"2006-01-02 15:04:05 -0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
