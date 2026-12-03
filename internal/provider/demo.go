package provider

import (
	"fmt"
	"strings"
	"time"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/giturl"
)

type demoFilePatch struct {
	path   string
	status FileStatus
	patch  string
}

type demoRawCommit struct {
	sha       string
	author    string
	email     string
	offset    time.Duration
	message   string
	isMerge   bool
	isRebase  bool
	coAuthors []string
	files     []demoFilePatch
}

// LoadDemo loads the default "main" branch of the built-in multi-author demo repository.
func LoadDemo() (*Repository, error) {
	return LoadDemoBranch("main")
}

// LoadDemoBranch loads a specific branch ("main", "feat/spring-v2", or "fix/cursor-drag")
// of the built-in demo repository.
func LoadDemoBranch(branch string) (*Repository, error) {
	if branch == "" {
		branch = "main"
	}
	baseTime := time.Date(2026, 11, 28, 9, 15, 0, 0, time.UTC)

	rawCommits := []demoRawCommit{
		{
			sha:     "a10f92c81b74e2d390f4412c",
			author:  "Elena Vance",
			email:   "elena@novakit.dev",
			offset:  0,
			message: "feat(core): initialize spring physics integrator",
			files: []demoFilePatch{
				{
					path:   "core/spring.go",
					status: StatusAdded,
					patch: `@@ -0,0 +1,22 @@
+package core
+
+import "math"
+
+// Spring models critically damped Apple-style motion.
+type Spring struct {
+	Stiffness float64
+	Damping   float64
+	Mass      float64
+}
+
+func DefaultSpring() Spring {
+	return Spring{Stiffness: 280, Damping: 26, Mass: 1.0}
+}
+
+func (s Spring) Step(pos, vel, target, dt float64) (float64, float64) {
+	force := -s.Stiffness * (pos - target)
+	drag := -s.Damping * vel
+	acc := (force + drag) / math.Max(s.Mass, 0.01)
+	vel += acc * dt
+	pos += vel * dt
+	return pos, vel
+}`,
				},
				{
					path:   "README.md",
					status: StatusAdded,
					patch: `@@ -0,0 +1,9 @@
+# NovaKit Motion
+
+A lightweight declarative spring & timeline engine written in Go.
+
+## Packages
+
+- core/spring.go: Critically damped spring physics
+- core/timeline.go: Keyframe scrubber and easing curves
+- styles/glass.css: Translucent surface tokens`,
				},
			},
		},
		{
			sha:     "b24d81e53c90a1b47e21d903",
			author:  "Marcus Chen",
			email:   "marcus@novakit.dev",
			offset:  8 * time.Minute, // Close in time -> concurrent overlap with Elena!
			message: "feat(styles): add frosted glass surface tokens",
			files: []demoFilePatch{
				{
					path:   "styles/tokens.css",
					status: StatusAdded,
					patch: `@@ -0,0 +1,14 @@
+:root {
+  --surface-glass: rgba(255, 255, 255, 0.72);
+  --surface-border: rgba(0, 0, 0, 0.08);
+  --accent-blue: #007aff;
+  --accent-green: #34c759;
+  --radius-lg: 14px;
+}
+
+@media (prefers-color-scheme: dark) {
+  :root {
+    --surface-glass: rgba(28, 28, 30, 0.78);
+    --surface-border: rgba(255, 255, 255, 0.12);
+  }
+}`,
				},
				{
					path:   "styles/glass.css",
					status: StatusAdded,
					patch: `@@ -0,0 +1,11 @@
+.glass-panel {
+  background: var(--surface-glass);
+  backdrop-filter: blur(20px) saturate(180%);
+  border: 1px solid var(--surface-border);
+  border-radius: var(--radius-lg);
+}
+
+.glass-pill {
+  border-radius: 9999px;
+  transition: transform 180ms ease;
+}`,
				},
			},
		},
		{
			sha:     "c39e14a72f51d8e94b002c11",
			author:  "Sora Takahashi",
			email:   "sora@novakit.dev",
			offset:  55 * time.Minute,
			message: "feat(timeline): implement frame-accurate keyframe scrubber",
			files: []demoFilePatch{
				{
					path:   "core/timeline.go",
					status: StatusAdded,
					patch: `@@ -0,0 +1,24 @@
+package core
+
+// Keyframe binds a normalized timestamp to a target value.
+type Keyframe struct {
+	Time  float64
+	Value float64
+}
+
+// Timeline interpolates values across sorted keyframes.
+type Timeline struct {
+	Frames []Keyframe
+}
+
+func (t *Timeline) Evaluate(progress float64) float64 {
+	if len(t.Frames) == 0 {
+		return 0
+	}
+	if progress <= t.Frames[0].Time {
+		return t.Frames[0].Value
+	}
+	last := t.Frames[len(t.Frames)-1]
+	if progress >= last.Time {
+		return last.Value
+	}
+	return last.Value
+}`,
				},
				{
					path:   "config/manifest.json",
					status: StatusAdded,
					patch: `@@ -0,0 +1,9 @@
+{
+  "name": "novakit",
+  "version": "0.1.0",
+  "fps": 60,
+  "features": {
+    "springPhysics": true,
+    "gpuCompositing": true
+  }
+}`,
				},
			},
		},
		{
			sha:     "d48a77f103c4e5b68a19d344",
			author:  "Elena Vance",
			email:   "elena@novakit.dev",
			offset:  110 * time.Minute,
			message: "fix(timeline): interpolate between adjacent keyframes smoothly",
			files: []demoFilePatch{
				{
					path:   "core/timeline.go",
					status: StatusModified,
					patch: `@@ -18,7 +18,16 @@
 	if progress <= t.Frames[0].Time {
 		return t.Frames[0].Value
 	}
-	last := t.Frames[len(t.Frames)-1]
-	if progress >= last.Time {
-		return last.Value
+	for i := 1; i < len(t.Frames); i++ {
+		prev, next := t.Frames[i-1], t.Frames[i]
+		if progress <= next.Time {
+			span := next.Time - prev.Time
+			if span <= 0 {
+				return next.Value
+			}
+			local := (progress - prev.Time) / span
+			return prev.Value + (next.Value-prev.Value)*local
+		}
 	}
+	last := t.Frames[len(t.Frames)-1]
 	return last.Value
 }`,
				},
			},
		},
		{
			sha:     "e51b32d998a47c1230fe8201",
			author:  "Liam Brooks",
			email:   "liam@novakit.dev",
			offset:  118 * time.Minute, // Concurrent with Elena's timeline edit!
			message: "feat(cmd): add interactive simulation runner",
			files: []demoFilePatch{
				{
					path:   "cmd/demo/main.go",
					status: StatusAdded,
					patch: `@@ -0,0 +1,19 @@
+package main
+
+import (
+	"fmt"
+	"novakit/core"
+)
+
+func main() {
+	spring := core.DefaultSpring()
+	pos, vel := 0.0, 0.0
+	target := 120.0
+	for frame := 0; frame < 10; frame++ {
+		pos, vel = spring.Step(pos, vel, target, 1.0/60.0)
+		fmt.Printf("frame=%d pos=%.2f\n", frame, pos)
+	}
+}`,
				},
			},
		},
		{
			sha:       "f62c09b8421d9e405a61b778",
			author:    "Marcus Chen",
			email:     "marcus@novakit.dev",
			offset:    185 * time.Minute,
			isMerge:   true,
			coAuthors: []string{"Elena Vance"},
			message:   "Merge pull request #14 from novakit/feat-snappy-spring\n\nCo-authored-by: Elena Vance <elena@novakit.dev>",
			files: []demoFilePatch{
				{
					path:   "core/spring.go",
					status: StatusModified,
					patch: `@@ -14,7 +14,15 @@
 	return Spring{Stiffness: 280, Damping: 26, Mass: 1.0}
 }
 
+func SnappySpring() Spring {
+	return Spring{Stiffness: 420, Damping: 32, Mass: 0.9}
+}
+
 func (s Spring) Step(pos, vel, target, dt float64) (float64, float64) {
+	if dt > 0.05 {
+		dt = 0.05
+	}
 	force := -s.Stiffness * (pos - target)
 	drag := -s.Damping * vel
 	acc := (force + drag) / math.Max(s.Mass, 0.01)`,
				},
				{
					path:   "styles/tokens.css",
					status: StatusModified,
					patch: `@@ -4,6 +4,7 @@
   --accent-blue: #007aff;
   --accent-green: #34c759;
+  --accent-purple: #af52de;
   --radius-lg: 14px;
 }`,
				},
			},
		},
		{
			sha:     "073d41e6502a8f31c9d84412",
			author:  "Sora Takahashi",
			email:   "sora@novakit.dev",
			offset:  245 * time.Minute,
			message: "feat(render): add cursor trail compositor",
			files: []demoFilePatch{
				{
					path:   "core/render.go",
					status: StatusAdded,
					patch: `@@ -0,0 +1,20 @@
+package core
+
+// CursorPoint captures a smoothed editor caret coordinate.
+type CursorPoint struct {
+	X     float64
+	Y     float64
+	Label string
+	Color string
+}
+
+// LegacyStep performs simple linear cursor blending.
+func LegacyStep(x, y, tx, ty float64) (float64, float64) {
+	nx := x + (tx-x)*0.2
+	ny := y + (ty-y)*0.2
+	return nx, ny
+}
+
+func Blend(current, target, alpha float64) float64 {
+	return current + (target-current)*alpha
+}`,
				},
				{
					path:   "styles/glass.css",
					status: StatusModified,
					patch: `@@ -8,4 +8,10 @@
 .glass-pill {
   border-radius: 9999px;
   transition: transform 180ms ease;
+}
+
+.cursor-badge {
+  box-shadow: 0 4px 14px rgba(0, 122, 255, 0.28);
+  font-weight: 600;
 }`,
				},
			},
		},
		{
			sha:      "184e55a2193b7c08e2f19034",
			author:   "Liam Brooks",
			email:    "liam@novakit.dev",
			offset:   290 * time.Minute,
			isRebase: true,
			message:  "refactor(render): rebase & replace LegacyStep with spring-damped CursorTrail",
			files: []demoFilePatch{
				{
					path:   "core/render.go",
					status: StatusModified,
					patch: `@@ -11,10 +11,13 @@
-// LegacyStep performs simple linear cursor blending.
-func LegacyStep(x, y, tx, ty float64) (float64, float64) {
-	nx := x + (tx-x)*0.2
-	ny := y + (ty-y)*0.2
-	return nx, ny
-}
-
+// CursorTrail tracks spring-eased coordinates across frames.
+type CursorTrail struct {
+	Point   CursorPoint
+	SpringX float64
+	SpringY float64
+}
+
+func (ct *CursorTrail) Advance(tx, ty, alpha float64) {
+	ct.Point.X = Blend(ct.Point.X, tx, alpha)
+	ct.Point.Y = Blend(ct.Point.Y, ty, alpha)
+}
+
 func Blend(current, target, alpha float64) float64 {
 	return current + (target-current)*alpha
 }`,
				},
				{
					path:   "docs/architecture.md",
					status: StatusAdded,
					patch: `@@ -0,0 +1,13 @@
+# NovaKit Architecture
+
+## 1. Physics Loop
+Each cursor runs an independent critically damped spring at 60 FPS.
+
+## 2. Timeline Scrubbing
+Commit diffs compile into atomic cursor operations indexed by progress.
+
+## 3. Design Tokens
+All surfaces inherit frosted glass variables from styles/tokens.css.`,
				},
			},
		},
		{
			sha:       "295f66b3284c6d19f3a28145",
			author:    "Elena Vance",
			email:     "elena@novakit.dev",
			offset:    340 * time.Minute,
			isMerge:   true,
			coAuthors: []string{"Liam Brooks"},
			message:   "Merge branch 'docs-and-runner' into main\n\nCo-authored-by: Liam Brooks <liam@novakit.dev>",
			files: []demoFilePatch{
				{
					path:   "cmd/demo/main.go",
					status: StatusModified,
					patch: `@@ -6,13 +6,14 @@
 )
 
 func main() {
-	spring := core.DefaultSpring()
+	spring := core.SnappySpring()
 	pos, vel := 0.0, 0.0
 	target := 120.0
-	for frame := 0; frame < 10; frame++ {
+	for frame := 0; frame < 16; frame++ {
 		pos, vel = spring.Step(pos, vel, target, 1.0/60.0)
-		fmt.Printf("frame=%d pos=%.2f\n", frame, pos)
+		delta := target - pos
+		fmt.Printf("frame=%02d pos=%.2f remaining=%.2f\n", frame, pos, delta)
 	}
 }`,
				},
				{
					path:   "README.md",
					status: StatusModified,
					patch: `@@ -6,4 +6,6 @@
 
 - core/spring.go: Critically damped spring physics
 - core/timeline.go: Keyframe scrubber and easing curves
+- core/render.go: Smooth cursor trail compositor
 - styles/glass.css: Translucent surface tokens
+- docs/architecture.md: System design overview`,
				},
			},
		},
	}

	// Branch-specific extra commits when inspecting feature/fix branches.
	switch branch {
	case "feat/spring-v2":
		rawCommits = append(rawCommits,
			demoRawCommit{
				sha:     "3a7b88c4192e0d12a77c4509",
				author:  "Marcus Chen",
				email:   "marcus@novakit.dev",
				offset:  390 * time.Minute,
				message: "feat(spring-v2): add BouncySpring preset for playful popovers",
				files: []demoFilePatch{
					{
						path:   "core/spring.go",
						status: StatusModified,
						patch: `@@ -17,6 +17,10 @@
 func SnappySpring() Spring {
 	return Spring{Stiffness: 420, Damping: 32, Mass: 0.9}
 }
+
+func BouncySpring() Spring {
+	return Spring{Stiffness: 340, Damping: 18, Mass: 1.0}
+}
 
 func (s Spring) Step(pos, vel, target, dt float64) (float64, float64) {`,
					},
				},
			},
			demoRawCommit{
				sha:     "4c9d11f7203a9b88e12098ab",
				author:  "Sora Takahashi",
				email:   "sora@novakit.dev",
				offset:  396 * time.Minute, // Concurrent with Marcus!
				message: "feat(manifest): enable v2 spring presets",
				files: []demoFilePatch{
					{
						path:   "config/manifest.json",
						status: StatusModified,
						patch: `@@ -1,9 +1,10 @@
 {
   "name": "novakit",
-  "version": "0.1.0",
-  "fps": 60,
+  "version": "2.0.0-beta",
+  "fps": 120,
   "features": {
     "springPhysics": true,
-    "gpuCompositing": true
+    "gpuCompositing": true,
+    "bouncyPresets": true
   }
 }`,
					},
				},
			},
		)
	case "fix/cursor-drag":
		rawCommits = append(rawCommits,
			demoRawCommit{
				sha:     "5e1a44d8290b7c3312ff9012",
				author:  "Elena Vance",
				email:   "elena@novakit.dev",
				offset:  405 * time.Minute,
				message: "fix(render): clamp alpha inside Blend to prevent overshoot",
				files: []demoFilePatch{
					{
						path:   "core/render.go",
						status: StatusModified,
						patch: `@@ -23,5 +23,11 @@
 }
 
 func Blend(current, target, alpha float64) float64 {
+	if alpha < 0 {
+		alpha = 0
+	}
+	if alpha > 1 {
+		alpha = 1
+	}
 	return current + (target-current)*alpha
 }`,
					},
				},
			},
		)
	}

	commits := make([]Commit, 0, len(rawCommits))
	files := make(map[string]string)

	for _, rc := range rawCommits {
		c := Commit{
			SHA:         rc.sha,
			ShortSHA:    rc.sha[:7],
			Message:     rc.message,
			Author:      rc.author,
			AuthorEmail: rc.email,
			Date:        baseTime.Add(rc.offset),
			IsMerge:     rc.isMerge,
			IsRebase:    rc.isRebase,
			CoAuthors:   rc.coAuthors,
		}
		for _, rf := range rc.files {
			ext, cat := ClassifyFile(rf.path)
			adds, dels := countDiffLines(rf.patch)
			before := files[rf.path]
			after, err := diff.ApplyPatch(before, rf.patch)
			if err != nil {
				return nil, fmt.Errorf("demo patch %s on %s: %w", rc.sha[:7], rf.path, err)
			}
			if rf.status == StatusDeleted {
				delete(files, rf.path)
			} else {
				files[rf.path] = after
			}

			c.Files = append(c.Files, FileChange{
				Path:      rf.path,
				Status:    rf.status,
				Additions: adds,
				Deletions: dels,
				Patch:     rf.patch,
				Extension: ext,
				Category:  cat,
			})
		}
		commits = append(commits, c)
	}

	allFiles := make([]string, 0, len(files))
	sizes := make(map[string]int, len(files))
	for p, content := range files {
		allFiles = append(allFiles, p)
		sizes[p] = len(content)
	}

	return &Repository{
		Ref: giturl.RepoRef{
			Host:     "github.com",
			Provider: giturl.ProviderGitHub,
			Owner:    "apple-style",
			Repo:     "novakit",
			Branch:   branch,
		},
		Name:          "apple-style/novakit",
		Description:   "Declarative spring physics, cursor compositor, and frosted glass UI tokens (Built-in Demo)",
		DefaultBranch: branch,
		Branches:      []string{"main", "feat/spring-v2", "fix/cursor-drag"},
		Language:      "Go",
		Stars:         4280,
		IsDemo:        true,
		LatestSHA:     commits[len(commits)-1].SHA,
		Tree:          BuildTree(allFiles, sizes),
		AllFiles:      allFiles,
		Commits:       commits,
		InitialFiles:  map[string]string{},
		FinalFiles:    files,
	}, nil
}

func countDiffLines(patch string) (adds, dels int) {
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			adds++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			dels++
		}
	}
	return adds, dels
}
