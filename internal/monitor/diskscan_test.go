package monitor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"droidscope/internal/types"
)

// sizedFile creates a file of exactly size bytes. Extending an empty file is
// instant, so the tests can build a twenty megabyte installer without writing
// twenty megabytes: only the reported size matters here.
func sizedFile(t *testing.T, path string, size int64) {
	t.Helper()
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := file.Truncate(size); err != nil {
		file.Close()
		t.Fatalf("truncate %s to %d: %v", path, size, err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func TestScanDiskAggregatesTree(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "alpha", "a.txt"), 1000)
	sizedFile(t, filepath.Join(root, "alpha", "nested", "b.txt"), 2000)
	sizedFile(t, filepath.Join(root, "beta", "c.txt"), 4000)
	sizedFile(t, filepath.Join(root, "top.txt"), 500)

	now := time.Unix(1700000000, 0)
	scan := scanDisk(root, time.Minute, 10000, now)

	if scan.Error != "" {
		t.Fatalf("unexpected error: %s", scan.Error)
	}
	if scan.Root != root {
		t.Fatalf("root is %q, want %q", scan.Root, root)
	}
	if scan.At != now.Unix() {
		t.Fatalf("at is %d, want %d", scan.At, now.Unix())
	}
	if scan.TotalBytes != 7500 {
		t.Fatalf("total is %d bytes, want 7500", scan.TotalBytes)
	}
	if scan.Files != 4 {
		t.Fatalf("files is %d, want 4", scan.Files)
	}
	if scan.Dirs != 3 {
		t.Fatalf("dirs is %d, want 3", scan.Dirs)
	}
	if scan.Truncated {
		t.Fatal("a small tree must not be truncated")
	}

	want := []struct {
		name  string
		size  int64
		isDir bool
		share float64
	}{
		{"beta", 4000, true, 53.3},
		{"alpha", 3000, true, 40},
		{"top.txt", 500, false, 6.7},
	}
	if len(scan.Entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(scan.Entries), len(want), scan.Entries)
	}
	for index, expected := range want {
		entry := scan.Entries[index]
		if entry.Name != expected.name || entry.Size != expected.size ||
			entry.IsDir != expected.isDir || entry.Share != expected.share {
			t.Fatalf("entry %d is %+v, want %+v", index, entry, expected)
		}
		if entry.Path != filepath.Join(root, entry.Name) {
			t.Fatalf("entry %q has path %q", entry.Name, entry.Path)
		}
	}
}

func TestScanDiskLargeFiles(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "below.bin"), diskLargeFileMinSize-1)
	sizedFile(t, filepath.Join(root, "limit.bin"), diskLargeFileMinSize)
	sizedFile(t, filepath.Join(root, "above.bin"), 5<<20)
	sizedFile(t, filepath.Join(root, "big.bin"), 6<<20)

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	names := make([]string, 0, len(scan.LargeFiles))
	for _, file := range scan.LargeFiles {
		names = append(names, file.Name)
	}
	want := []string{"big.bin", "above.bin", "limit.bin"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("large files are %v, want %v (4 MB is the threshold, 3 MB is not)", names, want)
	}
	for _, file := range scan.LargeFiles {
		if file.Size < diskLargeFileMinSize {
			t.Fatalf("%s is listed at %d bytes, below the threshold", file.Name, file.Size)
		}
		if file.ModTime <= 0 {
			t.Fatalf("%s has no modification time", file.Name)
		}
		if file.Path != filepath.Join(root, file.Name) {
			t.Fatalf("%s has path %q", file.Name, file.Path)
		}
	}
}

func TestScanDiskLargeFileLimit(t *testing.T) {
	root := t.TempDir()
	for index := 0; index < diskLargeFileLimit+5; index++ {
		name := filepath.Join(root, "f"+twoDigits(index)+".bin")
		sizedFile(t, name, diskLargeFileMinSize+int64(index)*1024)
	}

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	if len(scan.LargeFiles) != diskLargeFileLimit {
		t.Fatalf("got %d large files, want %d", len(scan.LargeFiles), diskLargeFileLimit)
	}
	if scan.LargeFiles[0].Name != "f54.bin" {
		t.Fatalf("largest file is %q, want f54.bin", scan.LargeFiles[0].Name)
	}
	last := scan.LargeFiles[len(scan.LargeFiles)-1]
	if last.Name != "f05.bin" {
		t.Fatalf("smallest kept file is %q, want f05.bin", last.Name)
	}
}

// twoDigits keeps the generated names in the order the sizes are assigned.
func twoDigits(value int) string {
	return string(rune('0'+value/10)) + string(rune('0'+value%10))
}

func TestScanDiskTruncatesAtMaxEntries(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "a", "one.bin"), 10)
	sizedFile(t, filepath.Join(root, "a", "two.bin"), 10)
	sizedFile(t, filepath.Join(root, "b", "three.bin"), 10)
	sizedFile(t, filepath.Join(root, "c.txt"), 5)

	full := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))
	if full.Truncated {
		t.Fatal("the full scan of a four entry tree must not be truncated")
	}
	if full.TotalBytes != 35 {
		t.Fatalf("total is %d, want 35", full.TotalBytes)
	}

	// Three entries are the folder a and the two files inside it, so b and
	// c.txt are never reached.
	cut := scanDisk(root, time.Minute, 3, time.Unix(1700000000, 0))
	if !cut.Truncated {
		t.Fatal("maxEntries must set Truncated")
	}
	if cut.TotalBytes != 20 {
		t.Fatalf("the truncated scan measured %d bytes, want the first directory only (20)", cut.TotalBytes)
	}
	if cut.Files != 2 {
		t.Fatalf("the truncated scan saw %d files, want 2", cut.Files)
	}
	if cut.TotalBytes >= full.TotalBytes {
		t.Fatal("the truncated scan must measure less than the full one")
	}
}

func TestScanDiskZeroBudgetTruncatesImmediately(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "some.bin"), 4096)

	scan := scanDisk(root, 0, 10000, time.Unix(1700000000, 0))

	if !scan.Truncated {
		t.Fatal("a zero budget must report Truncated")
	}
	if scan.TotalBytes != 0 || len(scan.Entries) != 0 {
		t.Fatalf("a zero budget measured %d bytes and %d entries, want nothing",
			scan.TotalBytes, len(scan.Entries))
	}
	if scan.Entries == nil || scan.LargeFiles == nil || scan.Suggestions == nil {
		t.Fatal("the empty result must carry empty slices, not nil")
	}
}

func TestScanDiskMissingRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "not-here")

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	if scan.Error == "" {
		t.Fatal("a missing root must set Error")
	}
	if scan.TotalBytes != 0 || len(scan.Entries) != 0 || len(scan.Suggestions) != 0 {
		t.Fatalf("a missing root returned data: %+v", scan)
	}
	if scan.Entries == nil || scan.LargeFiles == nil || scan.Suggestions == nil {
		t.Fatal("the empty result must carry empty slices, not nil")
	}
	if scan.At != 1700000000 {
		t.Fatalf("at is %d, want the injected time", scan.At)
	}
}

func TestScanDiskRootMustBeAFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "file.bin")
	sizedFile(t, root, 128)

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	if scan.Error == "" {
		t.Fatal("a file as root must set Error instead of pretending it is a folder")
	}
	if scan.TotalBytes != 0 {
		t.Fatalf("total is %d, want 0", scan.TotalBytes)
	}
}

// lockDirectory takes the folder without sharing it, which makes the folder
// unlistable for as long as the handle is open. That is how a locked folder
// behaves for an ordinary user and it needs no privilege to set up; the test
// skips itself when the platform still allows the listing.
func lockDirectory(t *testing.T, path string) {
	t.Helper()

	pointer, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Skipf("cannot build a native path: %v", err)
	}
	handle, err := syscall.CreateFile(pointer, syscall.GENERIC_READ, 0, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Skipf("cannot lock %s: %v", path, err)
	}
	t.Cleanup(func() { syscall.CloseHandle(handle) })

	if entries, err := os.ReadDir(path); err == nil {
		t.Skipf("%s stayed listable with %d entries, permissions cannot be simulated here",
			path, len(entries))
	}
}

func TestScanDiskSkipsUnreadableDirectory(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "readable.bin"), 100)
	sizedFile(t, filepath.Join(root, "locked", "hidden.bin"), 500)
	lockDirectory(t, filepath.Join(root, "locked"))

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	if scan.Error != "" {
		t.Fatalf("a locked child must not fail the scan: %s", scan.Error)
	}
	if scan.TotalBytes != 100 {
		t.Fatalf("total is %d, want the readable file only (100)", scan.TotalBytes)
	}
	if scan.Skipped == 0 {
		t.Fatal("the locked folder must be counted as skipped")
	}
	if scan.Files != 1 {
		t.Fatalf("files is %d, want 1", scan.Files)
	}
}

func TestScanDiskUnreadableRoot(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "hidden.bin"), 200)
	lockDirectory(t, root)

	scan := scanDisk(root, time.Minute, 10000, time.Unix(1700000000, 0))

	if scan.Error == "" {
		t.Fatal("an unreadable root must set Error, not return a half empty tree")
	}
	if scan.TotalBytes != 0 || len(scan.Entries) != 0 {
		t.Fatalf("an unreadable root returned data: %+v", scan)
	}
	if scan.Entries == nil || scan.LargeFiles == nil || scan.Suggestions == nil {
		t.Fatal("the empty result must carry empty slices, not nil")
	}
}

// makeDirectoryLink creates a link for the scan to meet. A real symlink needs
// elevation or developer mode, so a junction is the fallback.
func makeDirectoryLink(t *testing.T, target, link string) {
	t.Helper()

	if err := os.Symlink(target, link); err == nil {
		t.Cleanup(func() {
			if err := os.Remove(link); err != nil {
				t.Errorf("remove the link %s before the temp folder: %v", link, err)
			}
		})
		return
	}
	output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("cannot create a directory link here: %v (%s)", err, strings.TrimSpace(string(output)))
	}
	// RemoveDirectory deletes the link itself, never the folder it points at,
	// so this runs before t.TempDir's own cleanup and keeps that cleanup from
	// walking through the loop.
	t.Cleanup(func() {
		if err := os.Remove(link); err != nil {
			t.Errorf("remove the link %s before the temp folder: %v", link, err)
		}
	})
}

func TestScanDiskDoesNotFollowLinks(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "real", "payload.bin"), 1<<20)
	sizedFile(t, filepath.Join(root, "sub", "small.txt"), 100)
	makeDirectoryLink(t, root, filepath.Join(root, "loop"))
	if err := os.Symlink(filepath.Join(root, "real", "payload.bin"), filepath.Join(root, "shadow.bin")); err != nil {
		t.Logf("no file symlink available: %v", err)
	}

	// The scan must finish even though the loop points at its own parent; a
	// followed junction would never come back.
	done := make(chan types.DiskScan, 1)
	go func() {
		done <- scanDisk(root, 30*time.Second, 100000, time.Unix(1700000000, 0))
	}()

	var scan types.DiskScan
	select {
	case scan = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("the scan did not finish: the link was followed")
	}

	if scan.Error != "" {
		t.Fatalf("unexpected error: %s", scan.Error)
	}
	if scan.TotalBytes != (1<<20)+100 {
		t.Fatalf("total is %d bytes, want the two real files (1048676)", scan.TotalBytes)
	}
	if scan.Skipped < 1 {
		t.Fatal("the link must be counted as skipped")
	}
	for _, entry := range scan.Entries {
		if entry.Name == "loop" || entry.Name == "shadow.bin" {
			t.Fatalf("%q was followed or listed: %+v", entry.Name, entry)
		}
		if entry.Size == 0 && entry.IsDir {
			t.Fatalf("directory %q is listed with no size", entry.Name)
		}
	}
}

func TestCollectSuggestionsIncludesKnownFolders(t *testing.T) {
	base := t.TempDir()
	sizedFile(t, filepath.Join(base, "temp", "leftover.bin"), 3000)
	sizedFile(t, filepath.Join(base, "logs", "trace.log"), 7000)
	if err := os.MkdirAll(filepath.Join(base, "empty"), 0o755); err != nil {
		t.Fatalf("create empty folder: %v", err)
	}

	roots := []suggestionRoot{
		{kind: "temp", path: filepath.Join(base, "temp")},
		{kind: "logs", path: filepath.Join(base, "logs")},
		{kind: "cache", path: filepath.Join(base, "empty")},
		{kind: "windows-temp", path: filepath.Join(base, "missing")},
	}

	suggestions := collectSuggestions(roots, time.Minute)

	if len(suggestions) != 2 {
		t.Fatalf("got %d suggestions, want 2 (empty and missing folders are omitted): %+v",
			len(suggestions), suggestions)
	}
	if suggestions[0].Kind != "logs" || suggestions[0].Size != 7000 {
		t.Fatalf("largest suggestion is %+v, want logs at 7000", suggestions[0])
	}
	if suggestions[1].Kind != "temp" || suggestions[1].Size != 3000 {
		t.Fatalf("second suggestion is %+v, want temp at 3000", suggestions[1])
	}
	if suggestions[0].Path != filepath.Join(base, "logs") {
		t.Fatalf("suggestion path is %q", suggestions[0].Path)
	}
}

func TestCollectSuggestionsInstallersFilter(t *testing.T) {
	downloads := filepath.Join(t.TempDir(), "Downloads")
	sizedFile(t, filepath.Join(downloads, "setup.exe"), 21<<20)
	sizedFile(t, filepath.Join(downloads, "app.msi"), 22<<20)
	sizedFile(t, filepath.Join(downloads, "bundle.msix"), 23<<20)
	// Upper case extension, just over the threshold: still a setup package.
	sizedFile(t, filepath.Join(downloads, "UPDATE.EXE"), diskInstallerMinSize+1)
	// Not counted: exactly at the threshold, far below it, or not a package.
	sizedFile(t, filepath.Join(downloads, "exactly.exe"), diskInstallerMinSize)
	sizedFile(t, filepath.Join(downloads, "small.exe"), 1<<20)
	sizedFile(t, filepath.Join(downloads, "image.iso"), 25<<20)
	sizedFile(t, filepath.Join(downloads, "notes.txt"), 30<<20)

	suggestions := collectSuggestions([]suggestionRoot{
		{kind: "installers", path: downloads},
	}, time.Minute)

	if len(suggestions) != 1 {
		t.Fatalf("got %d suggestions, want 1", len(suggestions))
	}
	want := int64(21<<20) + int64(22<<20) + int64(23<<20) + (diskInstallerMinSize + 1)
	if suggestions[0].Size != want {
		t.Fatalf("installers are %d bytes, want %d: only exe/msi/msix above 20 MB count",
			suggestions[0].Size, want)
	}
	if suggestions[0].Kind != "installers" {
		t.Fatalf("kind is %q, want installers", suggestions[0].Kind)
	}
}

// TestMeasureSuggestionReportsIncompleteWalk pins the rule that a folder the
// budget cut short is not reported: a partial sum would read as "barely
// anything here" when the truth is "could not look".
func TestMeasureSuggestionReportsIncompleteWalk(t *testing.T) {
	root := t.TempDir()
	sizedFile(t, filepath.Join(root, "one.bin"), 1000)
	sizedFile(t, filepath.Join(root, "two.bin"), 1000)

	// An exhausted deadline leaves no time for the children of the root.
	size, _, complete := measureSuggestion(root, false, time.Now().Add(-time.Second))
	if complete {
		t.Fatal("a folder left only partly measured must not be called complete")
	}
	if size != 0 {
		t.Fatalf("measured %d bytes with no time left, want 0", size)
	}

	size, _, complete = measureSuggestion(root, false, time.Now().Add(time.Minute))
	if !complete {
		t.Fatal("a quick scan must be complete")
	}
	if size != 2000 {
		t.Fatalf("measured %d bytes, want 2000", size)
	}

	// The same rule has to hold across the whole list, not only per folder.
	if suggestions := collectSuggestions([]suggestionRoot{
		{kind: "temp", path: root},
	}, 0); len(suggestions) != 0 {
		t.Fatalf("a zero budget reported %+v, want nothing", suggestions)
	}
}

func TestScanDiskOnEmptyFolder(t *testing.T) {
	root := t.TempDir()
	before := time.Now().Unix()

	scan := ScanDisk(root)

	if scan.Error != "" {
		t.Fatalf("unexpected error: %s", scan.Error)
	}
	if scan.TotalBytes != 0 || scan.Files != 0 || scan.Dirs != 0 {
		t.Fatalf("an empty folder reported %d bytes, %d files, %d dirs",
			scan.TotalBytes, scan.Files, scan.Dirs)
	}
	if scan.Entries == nil || scan.LargeFiles == nil || scan.Suggestions == nil {
		t.Fatal("the result must carry empty slices, not nil")
	}
	if scan.At < before || scan.At > time.Now().Unix()+1 {
		t.Fatalf("at is %d, outside the scan window that started at %d", scan.At, before)
	}
	if scan.DurationMs < 0 {
		t.Fatalf("duration is %d ms", scan.DurationMs)
	}
}

// BenchmarkScanDisk times a scan of a real folder; set DISKSCAN_ROOT to point it
// at one, otherwise a small tree is generated. It also logs what the scan saw,
// so a suspiciously small total is visible next to the timing.
func BenchmarkScanDisk(b *testing.B) {
	root := os.Getenv("DISKSCAN_ROOT")
	if root == "" {
		root = b.TempDir()
		for index := 0; index < 200; index++ {
			path := filepath.Join(root, fmt.Sprintf("d%02d", index/20), fmt.Sprintf("f%03d.bin", index))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				b.Fatalf("create tree: %v", err)
			}
			file, err := os.Create(path)
			if err != nil {
				b.Fatalf("create %s: %v", path, err)
			}
			if err := file.Truncate(int64(index) * 4096); err != nil {
				b.Fatalf("truncate %s: %v", path, err)
			}
			file.Close()
		}
	}

	b.ResetTimer()
	var scan types.DiskScan
	for index := 0; index < b.N; index++ {
		scan = ScanDisk(root)
	}
	b.StopTimer()

	b.Logf("%s: %d bytes, %d files, %d dirs, %d entries, truncated=%v, skipped=%d, %d ms, error=%q",
		scan.Root, scan.TotalBytes, scan.Files, scan.Dirs, len(scan.Entries),
		scan.Truncated, scan.Skipped, scan.DurationMs, scan.Error)
	b.Logf("top: %+v", firstEntries(scan.Entries, 3))
	b.Logf("large files: %+v", firstFiles(scan.LargeFiles, 3))
	b.Logf("suggestions: %+v", scan.Suggestions)
}

func firstEntries(entries []types.DiskEntry, limit int) []types.DiskEntry {
	if len(entries) < limit {
		return entries
	}
	return entries[:limit]
}

func firstFiles(files []types.DiskFile, limit int) []types.DiskFile {
	if len(files) < limit {
		return files
	}
	return files[:limit]
}
