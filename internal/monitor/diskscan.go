package monitor

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"droidscope/internal/types"
)

// A scan runs while the interface waits, so it stops early rather than freeze
// the window on a huge or slow tree. Eight seconds and two hundred thousand
// entries cover an ordinary folder many times over.
const (
	diskScanBudget     = 8 * time.Second
	diskScanMaxEntries = 200000

	// The suggestion pass is a second, smaller walk over the folders that
	// usually fill a drive, so it keeps its own budget: those folders are the
	// slow ones and the folder the user picked is usually not.
	diskSuggestionBudget = 3 * time.Second

	// Only files a user would point at and call "that one big thing" are listed.
	diskLargeFileLimit   = 50
	diskLargeFileMinSize = 4 << 20

	// A setup package below this size is not worth mentioning.
	diskInstallerMinSize = 20 << 20
)

// suggestionRoot is one well-known folder to measure together with the label
// the interface shows for it.
type suggestionRoot struct {
	kind string
	path string
}

// ScanDisk scans root and returns the aggregated tree. It never modifies or
// deletes anything.
func ScanDisk(root string) types.DiskScan {
	return scanDisk(root, diskScanBudget, diskScanMaxEntries, time.Now())
}

// scanDisk is the testable core: budget, maxEntries and now are injectable.
// A non-positive budget or entry limit truncates the scan immediately; the
// root is still examined so a missing folder is reported either way.
func scanDisk(root string, budget time.Duration, maxEntries int, now time.Time) types.DiskScan {
	started := time.Now()
	cleaned := filepath.Clean(root)

	// Lstat, not Stat: the root itself may be a junction and the caller's
	// choice of starting point is honoured, but nothing below it is followed.
	info, err := os.Lstat(cleaned)
	if err != nil {
		return failedDiskScan(cleaned, now, started, err)
	}
	if !info.IsDir() {
		return failedDiskScan(cleaned, now, started,
			fmt.Errorf("%s is not a folder", cleaned))
	}

	walk := &diskWalk{
		root:       cleaned,
		deadline:   started.Add(budget),
		maxEntries: maxEntries,
		large:      make([]types.DiskFile, 0, diskLargeFileLimit),
	}
	filepath.WalkDir(cleaned, walk.visit)

	if walk.rootErr != nil {
		return failedDiskScan(cleaned, now, started, walk.rootErr)
	}

	scan := walk.result(now)

	// Suggestions are measured after the walk so a truncated tree still reports
	// them; they are informational, never acted upon.
	suggestions, suggestionSkips := measureSuggestions(defaultSuggestionRoots(), diskSuggestionBudget)
	scan.Suggestions = suggestions
	scan.Skipped += suggestionSkips
	// The caller waited for both passes, so the reported duration covers both.
	scan.DurationMs = time.Since(started).Milliseconds()
	return scan
}

func failedDiskScan(root string, at time.Time, started time.Time, err error) types.DiskScan {
	return types.DiskScan{
		Root:        root,
		At:          at.Unix(),
		Entries:     make([]types.DiskEntry, 0),
		LargeFiles:  make([]types.DiskFile, 0),
		Suggestions: make([]types.DiskSuggestion, 0),
		DurationMs:  time.Since(started).Milliseconds(),
		Error:       err.Error(),
	}
}

// diskWalk carries the running totals of one walk. The callback stays a method
// over plain fields so the aggregation is readable and the tree is visited once.
type diskWalk struct {
	root       string
	deadline   time.Time
	maxEntries int

	visited int
	// skipped counts entries that were deliberately not measured: locked
	// folders and files, links and the excluded stores below.
	skipped   int
	truncated bool
	rootErr   error

	total int64
	files int
	dirs  int

	// entries holds one row per immediate child, mutated in place while its
	// subtree is measured; current is the child the walk is inside of.
	entries []*types.DiskEntry
	current *types.DiskEntry

	large []types.DiskFile
}

func (w *diskWalk) visit(path string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		if path == w.root {
			// The root's own listing failed: nothing at all was measured.
			w.rootErr = walkErr
			return fs.SkipAll
		}
		w.skipped++
		if entry != nil && entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	}

	if !time.Now().Before(w.deadline) {
		w.truncated = true
		return fs.SkipAll
	}

	if path == w.root {
		return nil
	}

	if w.visited >= w.maxEntries {
		w.truncated = true
		return fs.SkipAll
	}
	w.visited++

	// Windows reports the reparse attribute of a junction, mount point or
	// symlink as ModeIrregular, and of a true symlink as ModeSymlink. Either
	// has to be skipped explicitly: WalkDir descends into anything that claims
	// to be a directory, and a junction pointing at its own parent would walk
	// forever. A skipped link never reaches Entries, so every row in the list
	// is a size the scan actually measured.
	if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		w.skipped++
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	}

	info, infoErr := entry.Info()
	if infoErr != nil {
		w.skipped++
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	}

	// These two are never measurable: one is denied without elevation, the other
	// is a backup store whose contents say nothing about the user's disk use.
	if entry.IsDir() && isExcludedDir(entry.Name()) {
		w.skipped++
		return fs.SkipDir
	}

	if filepath.Dir(path) == w.root {
		w.addEntry(&types.DiskEntry{
			Path:    path,
			Name:    entry.Name(),
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Unix(),
		})
	}

	if entry.IsDir() {
		w.dirs++
		return nil
	}

	size := info.Size()
	w.files++
	w.total += size
	if w.current != nil {
		// WalkDir is depth first, so every entry below a child belongs to that
		// child; current is the most recent child and is only replaced by a
		// sibling, never by a descendant.
		w.current.Size += size
	}
	if size >= diskLargeFileMinSize {
		w.addLargeFile(types.DiskFile{
			Path:    path,
			Name:    entry.Name(),
			Size:    size,
			ModTime: info.ModTime().Unix(),
		})
	}
	return nil
}

func (w *diskWalk) addEntry(entry *types.DiskEntry) {
	w.entries = append(w.entries, entry)
	w.current = entry
}

// addLargeFile keeps the list sorted and bounded at the same time: a candidate
// smaller than the smallest kept file is dropped without touching the slice.
func (w *diskWalk) addLargeFile(file types.DiskFile) {
	if len(w.large) == diskLargeFileLimit && file.Size < w.large[len(w.large)-1].Size {
		return
	}
	position := sort.Search(len(w.large), func(index int) bool {
		return w.large[index].Size <= file.Size
	})
	w.large = append(w.large, types.DiskFile{})
	copy(w.large[position+1:], w.large[position:])
	w.large[position] = file
	if len(w.large) > diskLargeFileLimit {
		w.large = w.large[:diskLargeFileLimit]
	}
}

func (w *diskWalk) result(at time.Time) types.DiskScan {
	entries := make([]types.DiskEntry, 0, len(w.entries))
	for _, entry := range w.entries {
		row := *entry
		if w.total > 0 {
			row.Share = round1(float64(row.Size) / float64(w.total) * 100)
		}
		entries = append(entries, row)
	}
	sort.Slice(entries, func(left, right int) bool {
		if entries[left].Size != entries[right].Size {
			return entries[left].Size > entries[right].Size
		}
		return entries[left].Name < entries[right].Name
	})

	large := make([]types.DiskFile, len(w.large))
	copy(large, w.large)
	sort.SliceStable(large, func(left, right int) bool {
		return large[left].Size > large[right].Size
	})

	return types.DiskScan{
		Root:        w.root,
		At:          at.Unix(),
		TotalBytes:  w.total,
		Files:       w.files,
		Dirs:        w.dirs,
		Entries:     entries,
		LargeFiles:  large,
		Suggestions: make([]types.DiskSuggestion, 0),
		Truncated:   w.truncated,
		Skipped:     w.skipped,
	}
}

// isExcludedDir names the folders the walk never enters. Windows keeps its
// restore points in the first one and the second one is the recycle bin, which
// is measured separately as a suggestion and is denied at this level anyway.
func isExcludedDir(name string) bool {
	return strings.EqualFold(name, "System Volume Information") ||
		strings.EqualFold(name, "$Recycle.Bin")
}

// defaultSuggestionRoots lists the folders that commonly grow without holding
// anything the user meant to keep. Missing folders simply drop out; the two
// that usually hold the most are first so an exhausted budget loses the tail of
// the list and not the interesting part of it.
func defaultSuggestionRoots() []suggestionRoot {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = os.Getenv("windir")
	}

	roots := make([]suggestionRoot, 0, 7)
	add := func(kind, base string, parts ...string) {
		if base == "" {
			return
		}
		roots = append(roots, suggestionRoot{
			kind: kind,
			path: filepath.Join(append([]string{base}, parts...)...),
		})
	}

	add("installers", os.Getenv("USERPROFILE"), "Downloads")
	add("temp", os.TempDir())
	add("update-cache", systemRoot, "SoftwareDistribution", "Download")
	add("logs", systemRoot, "Logs")
	add("recycle-bin", systemDriveLetter()+`:\`, "$Recycle.Bin")
	add("windows-temp", systemRoot, "Temp")
	add("cache", os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "INetCache")
	return roots
}

// collectSuggestions measures each known folder and returns the ones that hold
// bytes, largest first. Folders that are absent or denied are omitted rather
// than reported as empty: a recycle bin without elevation is normal.
func collectSuggestions(roots []suggestionRoot, budget time.Duration) []types.DiskSuggestion {
	suggestions, _ := measureSuggestions(roots, budget)
	return suggestions
}

// measureSuggestions is collectSuggestions plus the number of folders and files
// it had to give up on, so a scan can fold them into its own skipped count.
func measureSuggestions(roots []suggestionRoot, budget time.Duration) ([]types.DiskSuggestion, int) {
	suggestions := make([]types.DiskSuggestion, 0, len(roots))
	skipped := 0
	deadline := time.Now().Add(budget)
	seen := make(map[string]bool, len(roots))

	for _, root := range roots {
		if root.kind == "" || root.path == "" {
			continue
		}
		path := filepath.Clean(root.path)

		// Two kinds can resolve to the same folder on a configured machine; it
		// would be reported twice and counted twice.
		key := strings.ToLower(path)
		if seen[key] {
			continue
		}
		seen[key] = true

		// The list is ordered by how much a user gains from seeing it, so an
		// exhausted budget drops the tail instead of one folder in the middle.
		if !time.Now().Before(deadline) {
			break
		}

		// A folder that is simply not installed is not a skip; one that exists
		// but cannot be opened is, because the UI can then say so.
		info, err := os.Lstat(path)
		if err != nil {
			if !os.IsNotExist(err) {
				skipped++
			}
			continue
		}
		if !info.IsDir() {
			continue
		}

		size, folderSkips, complete := measureSuggestion(path, root.kind == "installers", deadline)
		skipped += folderSkips
		if !complete {
			// A walk that ran out of time measured only part of the folder, and
			// a too-small number would read as "nothing to clean here".
			continue
		}
		if size <= 0 {
			continue
		}
		suggestions = append(suggestions, types.DiskSuggestion{
			Kind: root.kind,
			Path: path,
			Size: size,
		})
	}

	sort.Slice(suggestions, func(left, right int) bool {
		if suggestions[left].Size != suggestions[right].Size {
			return suggestions[left].Size > suggestions[right].Size
		}
		return suggestions[left].Kind < suggestions[right].Kind
	})
	return suggestions, skipped
}

// measureSuggestion adds up one folder. The installers folder is special: only
// setup packages count, so the figure means "space taken by installers" and not
// "size of Downloads". complete is false when the deadline cut the walk short,
// in which case the sum is only part of the folder.
func measureSuggestion(root string, installersOnly bool, deadline time.Time) (size int64, skipped int, complete bool) {
	complete = true

	filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			skipped++
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}
		if !time.Now().Before(deadline) {
			complete = false
			return fs.SkipAll
		}
		if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			skipped++
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if isExcludedDir(entry.Name()) {
				skipped++
				return fs.SkipDir
			}
			return nil
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			skipped++
			return nil
		}
		if installersOnly && !isInstallerPackage(entry.Name(), info.Size()) {
			return nil
		}
		size += info.Size()
		return nil
	})

	return size, skipped, complete
}

// isInstallerPackage reports whether name is a setup package a user could
// uninstall or delete once it has served its purpose.
func isInstallerPackage(name string, size int64) bool {
	if size <= diskInstallerMinSize {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".exe", ".msi", ".msix":
		return true
	}
	return false
}
