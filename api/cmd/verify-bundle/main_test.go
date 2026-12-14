package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"chaintax/api/internal/bundle"
)

const fixture = "../../internal/bundle/testdata/real_bundle.json"

const (
	// realGateway signed the anchors of the fixture; otherKey did not.
	realGateway = "ad1sdX3pk2Nke8frtqNnjVofpJhqrW2iZcMMZyph6dw"
	otherKey    = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
)

func noFetcher() (bundle.Fetcher, error) { return nil, errors.New("no rpc in tests") }

func runVerify(t *testing.T, args ...string) (int, bundle.Report, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, noFetcher)
	var report bundle.Report
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("stdout is not a report: %s", stdout.String())
		}
	}
	return code, report, stderr.String()
}

func writeEdited(t *testing.T, edit func(string) string) string {
	t.Helper()
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bundle.json")
	if err := os.WriteFile(path, []byte(edit(string(content))), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifiedBundle(t *testing.T) {
	code, report, _ := runVerify(t, "-gateway", realGateway, fixture)
	if code != exitVerified || len(report.Results) != 1 || report.Results[0].Status != bundle.StatusVerified || report.Results[0].TransferSignature == "" {
		t.Fatalf("exit = %d, report = %+v", code, report)
	}
}

func TestTamperedBundleExitsOne(t *testing.T) {
	path := writeEdited(t, func(s string) string {
		edited := regexp.MustCompile(`"verdict":\s*"APPROVE"`).ReplaceAllString(s, `"verdict": "BLOCK"`)
		if edited == s {
			t.Fatal("the fixture has no approved verdict to edit")
		}
		return edited
	})
	code, report, _ := runVerify(t, "-gateway", realGateway, path)
	if code != exitDoesNotVerify || report.Results[0].Reason != bundle.ReasonHashMismatch || report.Results[0].DecisionID == "" {
		t.Fatalf("exit = %d, report = %+v", code, report)
	}
}

func TestUnverifiableBundleExitsTwo(t *testing.T) {
	cases := map[string][]string{
		"usage":          nil,
		"missing file":   {"-gateway", realGateway, filepath.Join(t.TempDir(), "missing.json")},
		"malformed":      {"-gateway", realGateway, writeEdited(t, func(string) string { return "not json" })},
		"unknown format": {"-gateway", realGateway, writeEdited(t, func(s string) string { return strings.Replace(s, "cb-evidence/1", "cb-evidence/2", 1) })},
		"online, no rpc": {"-online", "-gateway", realGateway, fixture},
		"no operations": {"-gateway", realGateway, writeEdited(t, func(string) string {
			return `{"format":"cb-evidence/1","exported_at":"","gateway_pubkey":"","operations":[],"skipped":[]}`
		})},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if code, _, _ := runVerify(t, args...); code != exitUnverifiable {
				t.Fatalf("exit = %d, want %d", code, exitUnverifiable)
			}
		})
	}
}

func TestTheTrustedKeyCanComeFromTheEnvironment(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", realGateway)
	if code, report, _ := runVerify(t, fixture); code != exitVerified || report.Results[0].Status != bundle.StatusVerified {
		t.Fatalf("exit = %d, report = %+v", code, report)
	}
}

func TestTheFlagWinsOverTheEnvironment(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", realGateway)
	code, report, _ := runVerify(t, "-gateway", otherKey, fixture)
	if code != exitDoesNotVerify || report.Results[0].Reason != bundle.ReasonUntrustedSigner {
		t.Fatalf("exit = %d, report = %+v", code, report)
	}
}

func TestWithoutATrustedKeyNothingIsVerified(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", "")
	code, report, _ := runVerify(t, fixture)
	if code != exitUnverifiable || report.Results[0].Status == bundle.StatusVerified || report.Results[0].Reason != bundle.ReasonNoTrustedGateway {
		t.Fatalf("exit = %d, report = %+v", code, report)
	}
}

func TestTheWorstOutcomeOfTheFileDecidesTheExit(t *testing.T) {
	cases := map[string]struct {
		statuses []string
		want     int
	}{
		"all verified":             {[]string{bundle.StatusVerified, bundle.StatusVerified}, exitVerified},
		"one unverifiable":         {[]string{bundle.StatusVerified, bundle.StatusUnverifiable}, exitUnverifiable},
		"one that does not verify": {[]string{bundle.StatusUnverifiable, bundle.StatusDoesNotVerify, bundle.StatusVerified}, exitDoesNotVerify},
		"none":                     {nil, exitUnverifiable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			report := bundle.Report{Results: []bundle.Result{}}
			for _, status := range tc.statuses {
				report.Results = append(report.Results, bundle.Result{Status: status})
			}
			if got := exitCode(report); got != tc.want {
				t.Fatalf("exit = %d, want %d", got, tc.want)
			}
		})
	}
}
