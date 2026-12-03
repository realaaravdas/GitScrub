package provider

import (
	"fmt"
	"strings"
	"time"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/giturl"
)

// LoadDemo returns a rich, multi-author demo repository so users can immediately
// explore file browsing, real-time flying cursor replay, and the DevTools waterfall.
func LoadDemo() (*Repository, error) {
	baseTime := time.Date(2026, 11, 28, 9, 15, 0, 0, time.UTC)

	type rawCommit struct {
		sha     string
		author  string
		email   string
		offset  time.Duration
		message string
		files   []struct {
			path    string
			status  FileStatus
			patch   string
		}
	}

	rawCommits := []rawCommit{
		{
			sha:     "a10f92c81b74e2d390f4412c",
			author:  "Elena Vance",
			email:   "elena@novakit.dev",
			offset:  0,
			message: "feat(core): initialize spring physics integrator",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			offset:  42 * time.Minute,
			message: "feat(styles): add frosted glass surface tokens",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			offset:  95 * time.Minute,
			message: "feat(timeline): implement frame-accurate keyframe scrubber",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			offset:  160 * time.Minute,
			message: "fix(timeline): interpolate between adjacent keyframes smoothly",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			offset:  220 * time.Minute,
			message: "feat(cmd): add interactive simulation runner",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			sha:     "f62c09b8421d9e405a61b778",
			author:  "Marcus Chen",
			email:   "marcus@novakit.dev",
			offset:  290 * time.Minute,
			message: "perf(spring): clamp unstable timesteps and add Snappy preset",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
			offset:  345 * time.Minute,
			message: "feat(render): add cursor trail compositor",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
				{
					path:   "core/render.go",
					status: StatusAdded,
					patch: `@@ -0,0 +1,18 @@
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
+// Blend eases a cursor toward its target using exponential decay.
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
			sha:     "184e55a2193b7c08e2f19034",
			author:  "Liam Brooks",
			email:   "liam@novakit.dev",
			offset:  410 * time.Minute,
			message: "docs: document spring presets and waterfall timeline",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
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
		{
			sha:     "295f66b3284c6d19f3a28145",
			author:  "Elena Vance",
			email:   "elena@novakit.dev",
			offset:  465 * time.Minute,
			message: "refactor(cmd): switch demo runner to SnappySpring and log delta",
			files: []struct {
				path   string
				status FileStatus
				patch  string
			}{
				{
					path:   "cmd/demo/main.go",
					status: StatusModified,
					patch: `@@ -7,13 +7,14 @@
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
					path:   "config/manifest.json",
					status: StatusModified,
					patch: `@@ -1,9 +1,10 @@
 {
   "name": "novakit",
-  "version": "0.1.0",
-  "fps": 60,
+  "version": "0.2.0",
+  "fps": 120,
   "features": {
     "springPhysics": true,
-    "gpuCompositing": true
+    "gpuCompositing": true,
+    "multiCursor": true
   }
 }`,
				},
			},
		},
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
			Branch:   "main",
		},
		Name:          "apple-style/novakit",
		Description:   "Declarative spring physics, cursor compositor, and frosted glass UI tokens (Built-in Demo)",
		DefaultBranch: "main",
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
