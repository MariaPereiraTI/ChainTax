package secretscan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// maxFileBytes skips files that are not source, such as a dump.
const maxFileBytes = 16 << 20

// Report is the outcome of ScanRepository.
type Report struct {
	// Files and Commits count what was read.
	Files, Commits int
	Findings       []Finding
}

// ScanRepository scans the files of the working tree (tracked, and untracked
// that are not ignored) and every commit reachable from any ref, including
// lines that were later removed. dir is any folder inside the repository.
func (s *Scanner) ScanRepository(ctx context.Context, dir string) (Report, error) {
	root, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Report{}, err
	}
	root = bytes.TrimSpace(root)

	var report Report
	list, err := git(ctx, string(root), "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return Report{}, err
	}
	for _, name := range strings.Split(string(list), "\x00") {
		if name == "" {
			continue
		}
		findings, scanned, err := s.scanFile(filepath.Join(string(root), name), name)
		if err != nil {
			return Report{}, err
		}
		if scanned {
			report.Files++
		}
		report.Findings = append(report.Findings, findings...)
	}

	count, err := git(ctx, string(root), "rev-list", "--all", "--count")
	if err != nil {
		return Report{}, err
	}
	report.Commits, _ = strconv.Atoi(strings.TrimSpace(string(count)))

	findings, err := s.scanLog(ctx, string(root))
	if err != nil {
		return Report{}, err
	}
	report.Findings = append(report.Findings, findings...)
	return report, nil
}

// scanFile reads one file; scanned is false for files that are skipped.
func (s *Scanner) scanFile(path, name string) (findings []Finding, scanned bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil // deleted in the working tree
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return nil, false, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()

	head := make([]byte, binarySniffBytes)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if LooksBinary(head[:n]) {
		return nil, false, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, false, err
	}
	findings, err = s.Scan(name, file)
	return findings, true, err
}

func (s *Scanner) scanLog(ctx context.Context, root string) ([]Finding, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "log", "--all", "-p", "--no-color", "--no-ext-diff", "--no-textconv")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	findings, scanErr := s.ScanHistory(stdout)
	// Drain so git can exit when the scan stopped early.
	_, _ = io.Copy(io.Discard, stdout)
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git log: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return findings, scanErr
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
