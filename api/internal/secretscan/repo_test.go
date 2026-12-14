package secretscan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a throwaway git repository.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.email", "test@example.com")
	r.git("config", "user.name", "Test")
	r.git("config", "commit.gpgsign", "false")
	return r
}

func (r *repo) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r *repo) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commit(message string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

func TestScanRepositoryFindsASecretThatWasRemoved(t *testing.T) {
	r := newRepo(t)
	r.write("config/.env.sample", "COINGECKO_API_KEY="+coinGeckoKey+"\n")
	r.commit("add config")
	r.write("config/.env.sample", "COINGECKO_API_KEY=\n")
	r.commit("remove the key")

	report, err := New(nil).ScanRepository(context.Background(), filepath.Join(r.dir))
	if err != nil {
		t.Fatal(err)
	}
	if report.Commits != 2 || report.Files != 1 {
		t.Fatalf("report = %+v, want 2 commits and 1 file", report)
	}
	// The commit that added the key and the one that removed it both show it.
	if len(report.Findings) != 2 {
		t.Fatalf("findings = %+v, want both commits", report.Findings)
	}
	for _, finding := range report.Findings {
		if finding.Rule != "coingecko key" || !strings.HasPrefix(finding.Source, "commit ") || !strings.HasSuffix(finding.Source, " config/.env.sample") {
			t.Fatalf("finding = %+v", finding)
		}
		if strings.Contains(finding.String(), coinGeckoKey) {
			t.Fatal("a finding must not print the key")
		}
	}
	if report.Findings[0].Source == report.Findings[1].Source {
		t.Fatalf("both findings name %q, want two different commits", report.Findings[0].Source)
	}
}

func TestScanRepositoryFindsASecretInTheWorkingTree(t *testing.T) {
	r := newRepo(t)
	r.write("README.md", "hello\n")
	r.commit("init")
	r.write("notes/new.md", "key "+coinGeckoKey+"\n") // not committed, not ignored

	report, err := New(nil).ScanRepository(context.Background(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	// Sources are git paths, which use a forward slash on every system.
	if len(report.Findings) != 1 || report.Findings[0].Source != "notes/new.md" || report.Findings[0].Line != 1 {
		t.Fatalf("findings = %+v", report.Findings)
	}
}

func TestScanRepositoryIgnoresIgnoredAndBinaryFiles(t *testing.T) {
	r := newRepo(t)
	r.write(".gitignore", ".env\n")
	r.write(".env", "COINGECKO_API_KEY="+coinGeckoKey+"\n")
	r.write("image.bin", "\x00\x01"+coinGeckoKey)
	r.commit("init")

	report, err := New(nil).ScanRepository(context.Background(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	// The binary file is in history as text (git shows "Binary files differ").
	if len(report.Findings) != 0 {
		t.Fatalf("findings = %+v, want none: .env is ignored and the binary is skipped", report.Findings)
	}
}

func TestScanRepositoryFindsTheRealValueEverywhere(t *testing.T) {
	r := newRepo(t)
	real := "k3y-from-the-env-" + strings.Repeat("7", 10)
	r.write("docs/a.md", "token: "+real+"\n")
	r.commit("docs")

	report, err := New([]string{real}).ScanRepository(context.Background(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 2 {
		t.Fatalf("findings = %+v, want the file and the commit", report.Findings)
	}
}

func TestScanRepositoryFailsOutsideARepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := New(nil).ScanRepository(context.Background(), t.TempDir()); err == nil {
		t.Fatal("scanning a folder with no repository must fail, not pass silently")
	}
}

func TestSecretPartsKeepsOnlyWhatIsSecret(t *testing.T) {
	providerKey := strings.Repeat("AbCd", 5)
	cases := []struct {
		url  string
		want []string
	}{
		{"https://api.mainnet-beta.solana.com", nil},
		{"https://mainnet.helius-rpc.com/?api-key=abcd-1234-efgh", []string{"abcd-1234-efgh"}},
		{"https://solana-mainnet.g.alchemy.com/v2/" + providerKey, []string{providerKey}},
		{"https://rpc.example.com/v2/short", nil},
		{"://bad", nil},
	}
	for _, tc := range cases {
		got := SecretParts(tc.url)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("SecretParts(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
