package secretscan

import (
	"strings"
	"testing"
)

// Built at run time so this file never contains a match itself.
var (
	coinGeckoKey = "CG-" + strings.Repeat("a1B2", 6)
	privateBlock = "-----BEGIN " + "OPENSSH PRIVATE KEY-----"
	githubToken  = "ghp_" + strings.Repeat("x9", 20)
	keypairArray = "[" + strings.TrimSuffix(strings.Repeat("17, ", 64), ", ") + "]"
	// A login on a real looking host, built so this file holds no URL with one.
	loginURL = "postgres://admin:" + "hunter2hunter2" + "@db.internal/app"
)

func TestScanFindsEachKindOfSecret(t *testing.T) {
	cases := []struct {
		name string
		line string
		rule string
	}{
		{"coingecko key", "COINGECKO_API_KEY=" + coinGeckoKey, "coingecko key"},
		{"private key block", privateBlock, "private key block"},
		{"github token", "token: " + githubToken, "github token"},
		{"fine grained github token", "github_pat_" + strings.Repeat("A1b2C3", 14), "github token"},
		{"key in a url", "https://mainnet.helius-rpc.com/?api-key=" + strings.Repeat("0a1b", 8), "key in a url"},
		{"key in a header url", "curl 'https://x.test/p?x_cg_pro_api_key=" + strings.Repeat("0a1b", 8) + "'", "key in a url"},
		{"alchemy path key", "https://solana-mainnet.g.alchemy.com/v2/" + strings.Repeat("Ab1_", 8), "rpc provider key"},
		{"quicknode path key", "https://small-name.solana-mainnet.quiknode.pro/" + strings.Repeat("0f", 20) + "/", "rpc provider key"},
		{"keypair file", keypairArray, "keypair"},
		{"credentials in a url", loginURL, "credentials in a url"},
	}
	scanner := New(nil)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := scanner.Scan("file.txt", strings.NewReader("before\n"+tc.line+"\nafter\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(findings) != 1 || findings[0].Rule != tc.rule || findings[0].Line != 2 || findings[0].Source != "file.txt" {
				t.Fatalf("findings = %+v, want one %q on line 2", findings, tc.rule)
			}
		})
	}
}

func TestScanIgnoresWhatIsNotASecret(t *testing.T) {
	clean := []string{
		"COINGECKO_API_KEY=",
		"COINGECKO_API_KEY=CG-your-key-here",
		"SOLANA_RPC_URL=https://api.mainnet-beta.solana.com",
		"https://pro-api.coingecko.com/api/v3",
		"?api-key=YOUR_API_KEY",
		"x-cg-pro-api-key: test-key-never-logged",
		"const testKey = \"test-key-never-logged\"",
		"[1, 2, 3, 4]",
		"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v",
		"sha512-" + strings.Repeat("Zz09+/", 20) + "==",
		"https://user@example.com/path",
		"https://user:secret@example.invalid",
		"postgres://app:password@localhost:5432/db",
		"https://user:" + "secret@example.com/x",
		"BEGIN the build",
	}
	scanner := New(nil)
	for _, line := range clean {
		findings, err := scanner.Scan("file.txt", strings.NewReader(line+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(findings) != 0 {
			t.Errorf("%q was reported as %+v", line, findings)
		}
	}
}

func TestScanFindsTheRealValuesItWasGiven(t *testing.T) {
	realKey := "k3y-from-the-env-" + strings.Repeat("7", 10)
	scanner := New([]string{realKey, "short", ""})

	findings, err := scanner.Scan("notes.md", strings.NewReader("paste: "+realKey+"\nshort is ignored\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "value from the environment" || findings[0].Line != 1 {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestFindingsNeverCarryTheSecret(t *testing.T) {
	scanner := New([]string{"literal-secret-value-123"})
	input := coinGeckoKey + "\nliteral-secret-value-123\n"
	findings, err := scanner.Scan("a.txt", strings.NewReader(input))
	if err != nil || len(findings) != 2 {
		t.Fatalf("findings = %+v, %v", findings, err)
	}
	for _, finding := range findings {
		text := finding.String()
		if strings.Contains(text, coinGeckoKey) || strings.Contains(text, "literal-secret-value") || strings.Contains(text, "a1B2") {
			t.Fatalf("a finding printed the secret: %q", text)
		}
	}
}

func TestScanHandlesVeryLongLines(t *testing.T) {
	long := strings.Repeat("x", 256<<10) + "\n" + coinGeckoKey + "\n"
	findings, err := New(nil).Scan("minified.js", strings.NewReader(long))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Line != 2 {
		t.Fatalf("findings = %+v, want the key on line 2 after the long line", findings)
	}
}

func TestScanReadsAKeyThatSitsInALongLine(t *testing.T) {
	line := strings.Repeat("y", 64<<10) + " " + coinGeckoKey + strings.Repeat("y", 10)
	findings, err := New(nil).Scan("bundle.js", strings.NewReader(line+"\n"))
	if err != nil || len(findings) != 1 {
		t.Fatalf("findings = %+v, %v", findings, err)
	}
}

func TestScanFindsAKeyAcrossTheCutOfAHugeLine(t *testing.T) {
	scanner := New(nil)
	scanner.buffer, scanner.maxLine, scanner.overlap = 32, 128, 64
	// The cut falls at byte 128; the key starts at byte 116, 12 bytes before it.
	line := strings.Repeat("a", 115) + " " + coinGeckoKey + strings.Repeat("b", 400)

	findings, err := scanner.Scan("huge.txt", strings.NewReader(line+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "coingecko key" || findings[0].Line != 1 {
		t.Fatalf("findings = %+v, want the key across the cut once", findings)
	}
}

func TestScanHistoryReportsCommitAndFile(t *testing.T) {
	log := "commit 0123456789abcdef0123456789abcdef01234567\nAuthor: A <a@b.c>\n\n    message\n\n" +
		"diff --git a/docs/notes.md b/docs/notes.md\n--- a/docs/notes.md\n+++ b/docs/notes.md\n@@ -0,0 +1 @@\n+key " + coinGeckoKey + "\n" +
		"commit fedcba9876543210fedcba9876543210fedcba98\n\n    other\n\n" +
		"diff --git a/clean.txt b/clean.txt\n+nothing here\n"

	findings, err := New(nil).ScanHistory(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Source != "commit 0123456 docs/notes.md" || findings[0].Rule != "coingecko key" {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestBinaryContentIsSkipped(t *testing.T) {
	if !LooksBinary([]byte("PK\x03\x04\x00\x00" + coinGeckoKey)) {
		t.Fatal("content with a NUL byte must be treated as binary")
	}
	if LooksBinary([]byte("plain text\nwith lines\n")) {
		t.Fatal("text is not binary")
	}
}
