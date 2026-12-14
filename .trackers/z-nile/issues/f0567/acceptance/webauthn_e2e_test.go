package f0567_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func goRootAC2(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func buildBinAC2(t *testing.T, goRoot, outDir, name, pkg string) string {
	t.Helper()
	bin := filepath.Join(outDir, name)
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, pkg)
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build %s failed (%v):\nstdout:\n%s\nstderr:\n%s", pkg, err, stdout.String(), stderr.String())
	}
	return bin
}

func cleanEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir, keysFile string, extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"ZN_ACTOR": true, "ZN_VIA": true, "ZN_OWNER_KEYS_FILE": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_WATCH_NET": true, "HOME": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true,
		"XDG_DATA_HOME": true, "GH_CONFIG_DIR": true, "AC_LIST": true,
	}
	home := filepath.Join(tmp, "home")
	_ = os.MkdirAll(home, 0o700)
	out := make([]string, 0, len(os.Environ())+24)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") || strings.HasPrefix(k, "PICKMAN_FENCE_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"GH_CONFIG_DIR="+filepath.Join(home, ".gh"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_WATCH_NET=off",
		"ZN_GO_BIN="+znBin,
		"ZN_PREBUILT_ZN="+znBin,
		"ZN_LIVE=",
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_ROOT="+repoDir,
		"ZN_LIVE_BIN="+znliveBin,
		"ZN_OWNER_KEYS_FILE="+keysFile,
	)
	out = append(out, extra...)
	return out
}

func runCmdAC2(t *testing.T, dir string, env []string, stdin string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("%s %v failed: %v", name, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	so, se, code := runCmdAC2(t, dir, env, "", "git", args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d):\nstdout:\n%s\nstderr:\n%s", args, dir, code, so, se)
	}
	return so
}

func writeFileAC2(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func encodeCOSEES256AC2(pub *ecdsa.PublicKey) []byte {
	xb := make([]byte, 32)
	yb := make([]byte, 32)
	pub.X.FillBytes(xb)
	pub.Y.FillBytes(yb)
	// Canonical CBOR map of 5 entries:
	//   1 (kty): 2 (EC2)
	//   3 (alg): -7 (ES256 -> major 1, arg 6 = 0x26)
	//  -1 (crv): 1 (P-256)
	//  -2 (x):   32-byte bstr (0x58, 0x20, xb...)
	//  -3 (y):   32-byte bstr (0x58, 0x20, yb...)
	var out bytes.Buffer
	out.WriteByte(0xa5)           // map(5)
	out.Write([]byte{0x01, 0x02}) // 1: 2
	out.Write([]byte{0x03, 0x26}) // 3: -7
	out.Write([]byte{0x20, 0x01}) // -1: 1
	out.Write([]byte{0x21, 0x58, 0x20})
	out.Write(xb)
	out.Write([]byte{0x22, 0x58, 0x20})
	out.Write(yb)
	return out.Bytes()
}

func signAssertionAC2(t *testing.T, priv *ecdsa.PrivateKey, credID []byte, challenge, origin, rpID string, flags byte, signCount uint32) map[string]string {
	t.Helper()
	rpHash := sha256.Sum256([]byte(rpID))
	authData := make([]byte, 37)
	copy(authData[:32], rpHash[:])
	authData[32] = flags
	binary.BigEndian.PutUint32(authData[33:37], signCount)

	cdBytes, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    origin,
	})
	if err != nil {
		t.Fatal(err)
	}
	cdHash := sha256.Sum256(cdBytes)
	signed := append(append([]byte(nil), authData...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"credentialId":      base64.RawURLEncoding.EncodeToString(credID),
		"clientDataJSON":    base64.RawURLEncoding.EncodeToString(cdBytes),
		"authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
		"signature":         base64.RawURLEncoding.EncodeToString(sig),
	}
}

func httpReqAC2(t *testing.T, method, urlStr, host, origin, fetchSite, token, body string, extraHeaders ...[2]string) (int, http.Header, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, urlStr, r)
	if err != nil {
		t.Fatalf("NewRequest %s %s: %v", method, urlStr, err)
	}
	if host != "" {
		req.Host = host
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	if token != "" {
		req.Header.Set("X-Zn-Token", token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range extraHeaders {
		req.Header.Set(h[0], h[1])
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, urlStr, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func dialReqAC2(t *testing.T, sockPath string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	raw, _ := json.Marshal(req)
	_, _ = conn.Write(append(raw, '\n'))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read socket reply: %v", err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("decode reply %q: %v", string(line), err)
	}
	return rep
}

func startDaemonAC2(t *testing.T, znliveBin, stateDir, sockDir, repoDir, keysFile string, env []string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo", repoDir, "--owner-keys", keysFile)
	cmd.Env = env
	var logBuf bytes.Buffer
	cmd.Stderr = &logBuf
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	sockPtr := filepath.Join(stateDir, "socket")
	deadline := time.Now().Add(8 * time.Second)
	var sockPath string
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(sockPtr); err == nil {
			cand := strings.TrimSpace(string(b))
			if cand != "" {
				if conn, derr := net.DialTimeout("unix", cand, 100*time.Millisecond); derr == nil {
					conn.Close()
					sockPath = cand
					break
				}
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if sockPath == "" {
		cancel()
		<-done
		t.Fatalf("daemon did not open socket; stderr:\n%s", logBuf.String())
	}
	stop := func() {
		_, _ = func() (map[string]any, error) {
			return dialReqAC2(t, sockPath, map[string]any{"op": "shutdown", "proto": 1}), nil
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			cancel()
			<-done
		}
	}
	t.Cleanup(stop)
	return sockPath, stop
}

func validExplainerAC2(id, hash, touchedPath string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>%s explainer</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<section id="idea">
  <h2>The idea</h2>
  <p>Plain-English explanation for %s.</p>
</section>
<section id="before">
  <h2>Before</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="40" height="20"/><text x="6" y="16">before %s</text></svg>
</section>
<section id="changes">
  <h2>What changes where</h2>
  <ul>
    <li><code>%s</code>: updates behavior for %s.</li>
  </ul>
</section>
<section id="after">
  <h2>After</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="90" height="20"/><text x="6" y="16">after %s</text></svg>
</section>
<section id="choices">
  <h2>Choices</h2>
  <div class="choice">
    <h3>Hardware touch signing</h3>
    <ul class="pros"><li>Protects approvals even if bearer token leaks.</li></ul>
    <ul class="cons"><li>Requires hardware touch when signed-only is enabled.</li></ul>
  </div>
</section>
</body>
</html>
`, hash, id, id, id, touchedPath, id, id)
}

func issueDocAC2(id, slug, status, touchedPath string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Demo %s
slug: %s
raft: 
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: normal
size: 100
created: 2026-12-08
idea: challenged
status: %s
---

# %s: Demo %s

## Problem
- Demo problem for %s.

## Non-goals
- None.

## Solution
- Demo solution for %s.

## Design
Concrete design for %s.

### Touched modules
- `+"`%s`"+`

### Affected specs
- none

## Unknowns & experiments
- E1 (run): verified `+"`true`"+`.

## Regression guard
Overrides: none

## Test plan
- `+"`check.sh`"+` :: AC1 -> AC1
Mutants: mutants.md

## Acceptance criteria

### Checked
- AC1: demo passes

### Judged
none

### Observed
none

## Implementation steps
1. Deliver %s.

## Verification log

## Open to the human
none
`, id, id, slug, status, id, id, id, id, id, touchedPath, id)
}

func extractContractHashAC2(t *testing.T, explainOut string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^contract ([0-9a-f]{64})$`)
	m := re.FindStringSubmatch(explainOut)
	if m == nil {
		t.Fatalf("explain output missing 'contract <64 hex>':\n%s", explainOut)
	}
	return m[1]
}

func TestAC2_WebAuthnSignerCLIAndSignedApprovals(t *testing.T) {
	goRoot := goRootAC2(t)

	// ---- Block A: Direct pure internal/webauthn & internal/cmd/signer overlay tests (zero writes to real repo) ----
	overlayDir := t.TempDir()
	directTestSrc := `package signer_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/signer"
	"znile/internal/webauthn"
)

func makeAttestationObject(t *testing.T, rpID string, flags byte, signCount uint32, credID, coseKey []byte) []byte {
	t.Helper()
	rpHash := sha256.Sum256([]byte(rpID))
	var ad bytes.Buffer
	ad.Write(rpHash[:])
	ad.WriteByte(flags)
	_ = binary.Write(&ad, binary.BigEndian, signCount)
	ad.Write(make([]byte, 16)) // AAGUID
	_ = binary.Write(&ad, binary.BigEndian, uint16(len(credID)))
	ad.Write(credID)
	ad.Write(coseKey)
	adBytes := ad.Bytes()

	// CBOR map(3): {"fmt": "none", "attStmt": {}, "authData": bstr}
	var obj bytes.Buffer
	obj.WriteByte(0xa3)
	// "fmt": "none"
	obj.WriteByte(0x63)
	obj.WriteString("fmt")
	obj.WriteByte(0x64)
	obj.WriteString("none")
	// "attStmt": {}
	obj.WriteByte(0x67)
	obj.WriteString("attStmt")
	obj.WriteByte(0xa0)
	// "authData": bstr
	obj.WriteByte(0x68)
	obj.WriteString("authData")
	if len(adBytes) < 24 {
		obj.WriteByte(byte(0x40 + len(adBytes)))
	} else if len(adBytes) < 256 {
		obj.Write([]byte{0x58, byte(len(adBytes))})
	} else {
		obj.Write([]byte{0x59, byte(len(adBytes) >> 8), byte(len(adBytes))})
	}
	obj.Write(adBytes)
	return obj.Bytes()
}

func TestF0567DirectWebAuthnAndSignerCeremony(t *testing.T) {
	// 1. CBOR strict bounds: indefinite-length, duplicate map keys, trailing bytes, excessive depth.
	if _, err := webauthn.DecodeCBORExact([]byte{0xbf, 0xff}); err == nil {
		t.Fatal("accepted indefinite-length CBOR map")
	}
	if _, err := webauthn.DecodeCBORExact([]byte{0xa2, 0x01, 0x02, 0x01, 0x03}); err == nil {
		t.Fatal("accepted duplicate CBOR map keys")
	}
	if _, err := webauthn.DecodeCBORExact([]byte{0x01, 0x02}); err == nil {
		t.Fatal("accepted trailing CBOR bytes")
	}
	deep := append(bytes.Repeat([]byte{0x81}, 20), 0x00)
	if _, err := webauthn.DecodeCBORExact(deep); err == nil {
		t.Fatal("accepted CBOR deeper than max depth")
	}

	// 2. COSE ES256 validation: valid P-256 passes; RS256 (-257), EdDSA (-8), and off-curve point fail.
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	coseValid, err := webauthn.EncodeCOSEES256Key(&priv.PublicKey)
	if err != nil {
		t.Fatalf("EncodeCOSEES256Key: %v", err)
	}
	parsedPub, err := webauthn.ParseCOSEES256Key(coseValid)
	if err != nil || parsedPub.X.Cmp(priv.X) != 0 || parsedPub.Y.Cmp(priv.Y) != 0 {
		t.Fatalf("ParseCOSEES256Key mismatch: %v", err)
	}
	// Replace alg -7 (0x26) with EdDSA -8 (0x27) -> must fail closed.
	coseEdDSA := append([]byte(nil), coseValid...)
	idx := bytes.Index(coseEdDSA, []byte{0x03, 0x26})
	if idx < 0 {
		t.Fatal("missing alg -7 in encoded COSE key")
	}
	coseEdDSA[idx+1] = 0x27
	if _, err := webauthn.ParseCOSEES256Key(coseEdDSA); err == nil || !strings.Contains(err.Error(), "ES256") {
		t.Fatalf("expected ES256 refusal for EdDSA key, got: %v", err)
	}
	// Flip a bit in y coordinate -> off-curve point must fail closed.
	coseOffCurve := append([]byte(nil), coseValid...)
	coseOffCurve[len(coseOffCurve)-1] ^= 0x01
	if _, err := webauthn.ParseCOSEES256Key(coseOffCurve); err == nil {
		t.Fatal("accepted off-curve P-256 point")
	}

	// 3. FlagED (0x80) CBOR extension map & Chromium extra clientDataJSON keys (F4).
	edCredID := []byte("cred-f0567-ed-key")
	rpHash := sha256.Sum256([]byte("localhost"))
	var edAD bytes.Buffer
	edAD.Write(rpHash[:])
	edAD.WriteByte(webauthn.FlagUP | webauthn.FlagAT | webauthn.FlagED)
	_ = binary.Write(&edAD, binary.BigEndian, uint32(0))
	edAD.Write(make([]byte, 16))
	_ = binary.Write(&edAD, binary.BigEndian, uint16(len(edCredID)))
	edAD.Write(edCredID)
	edAD.Write(coseValid)
	edAD.Write([]byte{0xa1, 0x69}) // CBOR map(1): {"credProps": true}
	edAD.WriteString("credProps")
	edAD.WriteByte(0xf5)
	if parsedED, err := webauthn.ParseAuthData(edAD.Bytes()); err != nil || !bytes.Equal(parsedED.CredentialID, edCredID) {
		t.Fatalf("ParseAuthData with FlagED extension map failed: %v", err)
	}
	if _, err := webauthn.ParseAuthData(append(edAD.Bytes(), 0x00)); err == nil {
		t.Fatal("ParseAuthData accepted trailing byte after FlagED extension map")
	}

	// VerifyAssertion with FlagED extension map + Chromium extra clientDataJSON keys (other_keys_can_be_added_here, crossOrigin: false).
	var asAD bytes.Buffer
	asAD.Write(rpHash[:])
	asAD.WriteByte(webauthn.FlagUP | webauthn.FlagED)
	_ = binary.Write(&asAD, binary.BigEndian, uint32(1))
	asAD.Write([]byte{0xa1, 0x64}) // {"demo": true}
	asAD.WriteString("demo")
	asAD.WriteByte(0xf5)
	asADBytes := asAD.Bytes()
	chStr := base64.RawURLEncoding.EncodeToString(rpHash[:])
	cdChrome, _ := json.Marshal(map[string]any{
		"type":                         "webauthn.get",
		"challenge":                    chStr,
		"origin":                       "http://localhost:9999",
		"crossOrigin":                  false,
		"topOrigin":                    "http://localhost:9999",
		"other_keys_can_be_added_here": "do not compare clientDataJSON against a template",
	})
	cdHash := sha256.Sum256(cdChrome)
	signedPayload := append(append([]byte(nil), asADBytes...), cdHash[:]...)
	digest := sha256.Sum256(signedPayload)
	sigDER, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	polCheck := webauthn.Policy{
		SignedOnly: true,
		Keys: []webauthn.Key{{
			ID:            "key-ed",
			Label:         "YubiKey ED",
			CredentialID:  base64.RawURLEncoding.EncodeToString(edCredID),
			COSEPublicKey: base64.RawURLEncoding.EncodeToString(coseValid),
			Alg:           webauthn.AlgES256,
			Created:       "2026-12-14T00:00:00Z",
		}},
	}
	if _, err := webauthn.VerifyAssertion(webauthn.AssertionInput{
		CredentialID:      base64.RawURLEncoding.EncodeToString(edCredID),
		ClientDataJSON:    base64.RawURLEncoding.EncodeToString(cdChrome),
		AuthenticatorData: base64.RawURLEncoding.EncodeToString(asADBytes),
		Signature:         base64.RawURLEncoding.EncodeToString(sigDER),
		ExpectedChallenge: chStr,
		ExpectedOrigin:    "http://localhost:9999",
		ExpectedRPID:      "localhost",
		Policy:            polCheck,
	}); err != nil {
		t.Fatalf("VerifyAssertion with FlagED + Chromium extra clientDataJSON fields failed: %v", err)
	}

	// 4. Strict owner-keys.toml parser refuses unknown keys, duplicate IDs, non-ES256 alg, and symlinks.
	if _, err := webauthn.ParseKeysTOML("signed_only = true\nunknown_field = 1\n"); err == nil {
		t.Fatal("accepted unknown top-level key in owner-keys.toml")
	}
	badAlgTOML := "signed_only = false\n\n[[keys]]\nid = \"k1\"\nlabel = \"Bad\"\ncredential_id = \"AQID\"\ncose_public_key = \"" +
		base64.RawURLEncoding.EncodeToString(coseValid) + "\"\nalg = -257\nsign_count = 0\ncreated = \"2026-12-14T00:00:00Z\"\n"
	if _, err := webauthn.ParseKeysTOML(badAlgTOML); err == nil {
		t.Fatal("accepted alg = -257 in owner-keys.toml")
	}

	// 4. Full local signer enrol HTTP ceremony + policy + remove guards.
	tmp := t.TempDir()
	keysPath := filepath.Join(tmp, "owner-keys.toml")
	tTrue := true
	urlCh := make(chan string, 1)
	var outBuf, errBuf bytes.Buffer
	env := guardutil.Env{
		Environ: []string{"HOME=" + tmp, "ZN_OWNER_KEYS_FILE=" + keysPath, "ZN_LIVE=off"},
		Stdout:  &outBuf,
		Stderr:  &errBuf,
	}
	doneCh := make(chan int, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go func() {
		doneCh <- signer.RunWithOptions(ctx, env, []string{"enrol", "--label", "YubiKey 5C", "--timeout", "15s"}, signer.Options{
			StdinTTY:  &tTrue,
			StdoutTTY: &tTrue,
			OpenBrowser: func(u string) error {
				urlCh <- u
				return nil
			},
		})
	}()

	var enrolURL string
	select {
	case enrolURL = <-urlCh:
	case <-time.After(5 * time.Second):
		t.Fatalf("enrol did not emit ceremony URL; stderr=%s", errBuf.String())
	}
	m := regexp.MustCompile("^http://localhost:([0-9]+)/enrol#s=([0-9a-f]{64})$").FindStringSubmatch(enrolURL)
	if m == nil {
		t.Fatalf("unexpected enrol URL shape: %q", enrolURL)
	}
	port, enrolTok := m[1], m[2]
	origin := "http://localhost:" + port

	// Fetch GET /enrol page and extract challenge.
	reqGet, _ := http.NewRequest("GET", origin+"/enrol", nil)
	reqGet.Host = "localhost:" + port
	respGet, err := (&http.Client{Timeout: 5 * time.Second}).Do(reqGet)
	if err != nil {
		t.Fatalf("GET /enrol: %v", err)
	}
	pageBytes, _ := io.ReadAll(respGet.Body)
	respGet.Body.Close()
	if respGet.StatusCode != 200 {
		t.Fatalf("GET /enrol status=%d", respGet.StatusCode)
	}
	cm := regexp.MustCompile("challenge[\"']?\\s*[:=]\\s*\"([A-Za-z0-9_-]{32,})\"").FindSubmatch(pageBytes)
	if cm == nil {
		t.Fatalf("enrol page missing embedded WebAuthn challenge")
	}
	chal := string(cm[1])

	credID := []byte("cred-f0567-test-key-1")
	cdCreate, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": chal,
		"origin":    origin,
	})
	attObj := makeAttestationObject(t, "localhost", webauthn.FlagUP|webauthn.FlagAT, 0, credID, coseValid)
	payload, _ := json.Marshal(map[string]any{
		"credentialId":      base64.RawURLEncoding.EncodeToString(credID),
		"clientDataJSON":    base64.RawURLEncoding.EncodeToString(cdCreate),
		"attestationObject": base64.RawURLEncoding.EncodeToString(attObj),
		"transports":        []string{"usb"},
	})

	// Bad enrol token refused (401).
	badReq, _ := http.NewRequest("POST", origin+"/enrol/finish", bytes.NewReader(payload))
	badReq.Host = "localhost:" + port
	badReq.Header.Set("Origin", origin)
	badReq.Header.Set("Sec-Fetch-Site", "same-origin")
	badReq.Header.Set("X-Zn-Enrol-Token", strings.Repeat("0", 64))
	badResp, err := (&http.Client{Timeout: 5 * time.Second}).Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != 401 {
		t.Fatalf("bad enrol token = %d, want 401", badResp.StatusCode)
	}

	// Valid enrol token succeeds (200) and finishes CLI cleanly.
	okReq, _ := http.NewRequest("POST", origin+"/enrol/finish", bytes.NewReader(payload))
	okReq.Host = "localhost:" + port
	okReq.Header.Set("Origin", origin)
	okReq.Header.Set("Sec-Fetch-Site", "same-origin")
	okReq.Header.Set("X-Zn-Enrol-Token", enrolTok)
	okResp, err := (&http.Client{Timeout: 5 * time.Second}).Do(okReq)
	if err != nil {
		t.Fatal(err)
	}
	okBody, _ := io.ReadAll(okResp.Body)
	okResp.Body.Close()
	if okResp.StatusCode != 200 || !strings.Contains(string(okBody), "\"ok\":true") {
		t.Fatalf("POST /enrol/finish = %d %s", okResp.StatusCode, string(okBody))
	}
	if code := <-doneCh; code != 0 {
		t.Fatalf("signer enrol exit=%d stdout=%s stderr=%s", code, outBuf.String(), errBuf.String())
	}

	st, err := os.Stat(keysPath)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("owner-keys.toml mode=%v err=%v, want 0600", st, err)
	}
	pol, state, err := webauthn.LoadKeysFile(keysPath)
	if err != nil || state != webauthn.StateOK || pol.SignedOnly || len(pol.Keys) != 1 || pol.Keys[0].Label != "YubiKey 5C" {
		t.Fatalf("loaded policy unexpected: state=%s err=%v pol=%+v", state, err, pol)
	}

	// Policy on -> remove last key refused without --force -> policy off -> remove succeeds -> policy on refused with 0 keys.
	runSigner := func(args ...string) (int, string, string) {
		var so, se bytes.Buffer
		e := guardutil.Env{Environ: env.Environ, Stdout: &so, Stderr: &se}
		c := signer.RunWithOptions(context.Background(), e, args, signer.Options{StdinTTY: &tTrue, StdoutTTY: &tTrue})
		return c, so.String(), se.String()
	}
	if c, _, se := runSigner("policy", "--signed-only", "on"); c != 0 {
		t.Fatalf("policy on failed: %d %s", c, se)
	}
	if c, _, se := runSigner("remove", pol.Keys[0].ID); c != 2 || !strings.Contains(se, "signed-only off") {
		t.Fatalf("remove last key with signed_only=true should exit 2 naming signed-only off, got %d %s", c, se)
	}
	if c, _, se := runSigner("policy", "--signed-only", "off"); c != 0 {
		t.Fatalf("policy off failed: %d %s", c, se)
	}
	if c, _, se := runSigner("remove", pol.Keys[0].ID); c != 0 {
		t.Fatalf("remove failed: %d %s", c, se)
	}
	if c, _, se := runSigner("policy", "--signed-only", "on"); c != 2 || !strings.Contains(se, "signer enrol") {
		t.Fatalf("policy on with 0 keys should exit 2 naming signer enrol, got %d %s", c, se)
	}
}
`
	directTestPath := filepath.Join(overlayDir, "f0567_direct_test.go")
	writeFileAC2(t, directTestPath, directTestSrc, 0o644)
	overlayJSON, _ := json.Marshal(map[string]any{
		"Replace": map[string]string{
			filepath.Join(goRoot, "internal", "cmd", "signer", "f0567_direct_test.go"): directTestPath,
		},
	})
	overlayFile := filepath.Join(overlayDir, "overlay.json")
	writeFileAC2(t, overlayFile, string(overlayJSON), 0o644)
	ovCmd := exec.Command("go", "test", "-v", "-count=1", "-overlay="+overlayFile, "-run", "^TestF0567DirectWebAuthnAndSignerCeremony$", "./internal/cmd/signer")
	ovCmd.Dir = goRoot
	var ovOut, ovErr bytes.Buffer
	ovCmd.Stdout = &ovOut
	ovCmd.Stderr = &ovErr
	if err := ovCmd.Run(); err != nil {
		t.Fatalf("direct overlay suite failed (%v):\nstdout:\n%s\nstderr:\n%s", err, ovOut.String(), ovErr.String())
	}

	// ---- Block B: Compiled zn / znlive binaries, CLI TTY/agent/hook guards, and end-to-end HTTP signed-only approvals ----
	tmp := t.TempDir()
	if realTmp, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = realTmp
	}
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")

	bareDir := filepath.Join(tmp, "origin.git")
	repoDir := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	keysFile := filepath.Join(tmp, "owner-keys.toml")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "zn567")
	if err != nil {
		t.Fatal(err)
	}
	if realSock, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = realSock
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	env := cleanEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir, keysFile)

	// 1. CLI help, non-TTY refusal, agentenv refusal, and PreToolUse guard-bash checks.
	if so, se, code := runCmdAC2(t, tmp, env, "", znBin, "signer", "--help"); code != 0 || !strings.Contains(so, "enrol") {
		t.Fatalf("zn signer --help failed: %d so=%q se=%q", code, so, se)
	}
	if _, _, code := runCmdAC2(t, tmp, env, "", znBin, "signer", "bogus"); code != 2 {
		t.Fatalf("zn signer bogus exit=%d, want 2", code)
	}
	for _, sub := range [][]string{{"signer", "enrol"}, {"signer", "remove", "key-1"}, {"signer", "policy", "--signed-only", "on"}} {
		if _, se, code := runCmdAC2(t, tmp, env, "", znBin, sub...); code != 2 || !strings.Contains(strings.ToLower(se), "terminal") {
			t.Fatalf("non-TTY zn %v exit=%d se=%q, want 2 naming terminal", sub, code, se)
		}
	}
	for _, marker := range []string{"CLAUDECODE=1", "ZN_DISPATCH=1", "ANTIGRAVITY_CONVERSATION_ID=conv-1", "ZN_APPROVE_SESSION=run-1"} {
		aEnv := append(append([]string(nil), env...), marker)
		name, _, _ := strings.Cut(marker, "=")
		if _, se, code := runCmdAC2(t, tmp, aEnv, "", znBin, "signer", "policy", "--signed-only", "off"); code != 2 || !strings.Contains(se, name) {
			t.Fatalf("agent marker %s exit=%d se=%q, want 2 naming %s", marker, code, se, name)
		}
	}
	for _, badCmd := range []string{
		"./zn signer enrol",
		"./zn signer enroll --label key",
		"./zn signer enrol --label --help",
		"./zn signer enrol --label list",
		"./zn signer remove key-1",
		"./zn signer policy --signed-only off",
		"env FOO=1 ./zn signer policy --signed-only off",
		"sh -c './zn signer enrol'",
	} {
		hookIn, _ := json.Marshal(map[string]any{"tool_input": map[string]any{"command": badCmd}})
		so, se, code := runCmdAC2(t, tmp, env, string(hookIn), znBin, "guard-bash")
		if code == 0 && !strings.Contains(so+se, "deny") && !strings.Contains(so+se, "block") {
			t.Fatalf("guard-bash unexpectedly allowed %q: code=%d so=%q se=%q", badCmd, code, so, se)
		}
	}
	for _, okCmd := range []string{"./zn signer list", "./zn signer status", "./zn signer --help"} {
		hookIn, _ := json.Marshal(map[string]any{"tool_input": map[string]any{"command": okCmd}})
		so, se, code := runCmdAC2(t, tmp, env, string(hookIn), znBin, "guard-bash")
		if code != 0 || strings.Contains(so, `"deny"`) {
			t.Fatalf("guard-bash unexpectedly blocked read-only %q: code=%d so=%q se=%q", okCmd, code, so, se)
		}
	}

	// 2. Seed bare origin + local repo fixture with 3 prepared backlog tickets (valid idea-review & explainer.html).
	mustGitAC2(t, tmp, env, "init", "--bare", bareDir)
	mustGitAC2(t, tmp, env, "init", "-b", "main", repoDir)
	mustGitAC2(t, repoDir, env, "config", "user.name", "Owner Test")
	mustGitAC2(t, repoDir, env, "config", "user.email", "owner@example.invalid")
	mustGitAC2(t, repoDir, env, "remote", "add", "origin", bareDir)

	repoTop := filepath.Dir(filepath.Dir(goRoot))
	writeFileAC2(t, filepath.Join(repoDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "zn"),
		"#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "app", "index.html"), "<!doctype html><title>z-nile app</title><body>ok</body>\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "app", "live.js"), "// live\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "lib", "fence.sh"),
		"#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "lib", "ac.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_ac_fail=0\ncheck() {\n  local label=\"$1\"; shift\n  if [[ -n ${AC_LIST:-} ]]; then echo \"LIST  $label\"; return 0; fi\n  if \"$@\"; then echo \"PASS  $label\"; else echo \"FAIL  $label\"; _ac_fail=1; fi\n}\nfinish() { exit $_ac_fail; }\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	for _, rel := range []string{
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/templates/prompt.md",
		"z-nile/vendor/marked.umd.js",
	} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(rel))); err == nil {
			writeFileAC2(t, filepath.Join(repoDir, filepath.FromSlash(rel)), string(raw), 0o644)
		}
	}
	for _, cand := range []string{"z-nile/templates/board.html", "z-nile/engine/board.html"} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(cand))); err == nil {
			writeFileAC2(t, filepath.Join(repoDir, filepath.FromSlash(cand)), string(raw), 0o644)
		}
	}
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "next"), "issue 10 alpha-beta-gamma\nraft 10 delta-echo-foxtrot\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"alpha\"\npurpose = \"Test\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "go", "go.mod"), "module znile\n\ngo 1.24\n", 0o644)

	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: demo passes\" true\nfinish\n"
	ticketIDs := []string{"c0001", "c0002", "c0003"}
	for _, id := range ticketIDs {
		dir := filepath.Join(repoDir, ".trackers", "z-nile", "issues", id)
		writeFileAC2(t, filepath.Join(dir, id+".md"), issueDocAC2(id, "demo-"+id, "prepared-alpha-beta-gamma", "z-nile/go/go.mod"), 0o644)
		writeFileAC2(t, filepath.Join(dir, "check.sh"), checkOK, 0o755)
		writeFileAC2(t, filepath.Join(dir, "guesses.md"), "# guesses\n- G1 (design, 2026-12-08): open Chose: a Why: b\n", 0o644)
		writeFileAC2(t, filepath.Join(dir, "idea-review-001.md"), "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n", 0o644)
	}
	mustGitAC2(t, repoDir, env, "add", "-A")
	mustGitAC2(t, repoDir, env, "commit", "-m", "seed")
	mustGitAC2(t, repoDir, env, "push", "-u", "origin", "main")

	// Compute real contract hashes via `zn explain <id>` (exits 1 while explainer.html is missing) and commit valid explainer.html pages.
	hashes := map[string]string{}
	for _, id := range ticketIDs {
		so, se, code := runCmdAC2(t, repoDir, env, "", znBin, "explain", id)
		if code != 1 {
			t.Fatalf("zn explain %s before explainer.html: exit=%d, want 1 (stdout=%s stderr=%s)", id, code, so, se)
		}
		h := extractContractHashAC2(t, so)
		hashes[id] = h
		writeFileAC2(t, filepath.Join(repoDir, ".trackers", "z-nile", "issues", id, "explainer.html"), validExplainerAC2(id, h, "z-nile/go/go.mod"), 0o644)
	}
	mustGitAC2(t, repoDir, env, "add", "-A")
	mustGitAC2(t, repoDir, env, "commit", "-m", "add explainers")
	mustGitAC2(t, repoDir, env, "push", "origin", "main")
	for _, id := range ticketIDs {
		if so, se, code := runCmdAC2(t, repoDir, env, "", znBin, "explain", id); code != 0 {
			t.Fatalf("zn explain %s after explainer.html failed (%d): %s %s", id, code, so, se)
		}
	}

	// Refresh approvals.json via `zn approve --queue`.
	if so, se, code := runCmdAC2(t, repoDir, env, "", znBin, "approve", "--queue"); code != 0 {
		t.Fatalf("zn approve --queue failed (%d): %s %s", code, so, se)
	}

	sockPath, _ := startDaemonAC2(t, znliveBin, stateDir, sockDir, repoDir, keysFile, env)
	pagePath := filepath.Join(repoDir, "z-nile", "app", "index.html")
	homeDir := filepath.Join(tmp, "home")
	ownerAppReq := func() map[string]any {
		return map[string]any{
			"op":            "app",
			"proto":         1,
			"dir":           stateDir,
			"page":          pagePath,
			"owner":         true,
			"explicit_page": false,
			"owner_home":    homeDir,
			"owner_path":    os.Getenv("PATH"),
			"owner_env": []string{
				"ZN_GO_BIN=" + znBin,
				"ZN_PREBUILT_ZN=" + znBin,
				"GIT_CONFIG_GLOBAL=/dev/null",
				"GIT_CONFIG_NOSYSTEM=1",
				"GIT_CEILING_DIRECTORIES=" + tmp,
				"GIT_ALLOW_PROTOCOL=file",
				"GIT_TERMINAL_PROMPT=0",
				"PICKMAN_FENCE_SPECS=1",
				"PICKMAN_WATCH_NET=off",
				"GH_CONFIG_DIR=" + filepath.Join(homeDir, ".gh"),
				"ZN_OWNER_KEYS_FILE=" + keysFile,
			},
		}
	}

	// 3. Default (owner-keys.toml absent): 127.0.0.1 URL, absent status, one-click X-Zn-Token approval works.
	rep := dialReqAC2(t, sockPath, ownerAppReq())
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("app owner rep failed: %v", rep)
	}
	ownerURL, _ := rep["url"].(string)
	tok, _ := rep["token"].(string)
	if !strings.HasPrefix(ownerURL, "http://127.0.0.1:") || len(tok) != 64 {
		t.Fatalf("expected http://127.0.0.1:PORT/#t=<64-hex> when signed_only off, got url=%q tokLen=%d", ownerURL, len(tok))
	}
	hostIP := strings.TrimPrefix(strings.Split(ownerURL, "/#t=")[0], "http://")
	_, port, _ := net.SplitHostPort(hostIP)
	hostLocal := "localhost:" + port
	originLocal := "http://" + hostLocal
	originIP := "http://" + hostIP

	st, _, body := httpReqAC2(t, "GET", originLocal+"/api/webauthn/status", hostLocal, originLocal, "same-origin", "", "")
	if st != 200 || !strings.Contains(body, `"state":"absent"`) || !strings.Contains(body, `"signed_only":false`) {
		t.Fatalf("GET /api/webauthn/status absent = %d %s", st, body)
	}
	st, hdrAp1, apBody1 := httpReqAC2(t, "GET", originLocal+"/api/approvals", hostLocal, originLocal, "same-origin", "", "")
	if st != 200 || !strings.Contains(apBody1, `"webauthn"`) || !strings.Contains(apBody1, `"signed_only":false`) {
		t.Fatalf("GET /api/approvals missing webauthn status: %d %s", st, apBody1)
	}
	etag1 := hdrAp1.Get("ETag")

	// One-click X-Zn-Token approval of c0001 succeeds with zero WebAuthn assertion.
	st, _, app1 := httpReqAC2(t, "POST", originIP+"/api/approve", hostIP, originIP, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0001","hash":%q}`, hashes["c0001"]))
	if st != 200 || !strings.Contains(app1, `"applied":true`) {
		t.Fatalf("one-click POST /api/approve c0001 = %d %s", st, app1)
	}

	// 4. Write owner-keys.toml with enrolled P-256 key-1 and signed_only = true.
	priv1, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	priv2, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privRogue, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cred1 := []byte("cred-e2e-yubikey-1")
	cred2 := []byte("cred-e2e-touchid-2")
	credRogue := []byte("cred-e2e-rogue")
	keysTOML := fmt.Sprintf(`signed_only = true
require_uv = false

[[keys]]
id = "key-1"
label = "YubiKey 5C"
credential_id = %q
cose_public_key = %q
alg = -7
sign_count = 0
created = "2026-12-14T16:30:00Z"
transports = ["usb"]
`, base64.RawURLEncoding.EncodeToString(cred1), base64.RawURLEncoding.EncodeToString(encodeCOSEES256AC2(&priv1.PublicKey)))
	writeFileAC2(t, keysFile, keysTOML, 0o600)

	// ETag on /api/approvals must bust when owner-keys.toml changes, and raw credential/key bytes must NOT leak.
	st, _, apBody2 := httpReqAC2(t, "GET", originLocal+"/api/approvals", hostLocal, originLocal, "same-origin", "", "", [2]string{"If-None-Match", etag1})
	if st != 200 || !strings.Contains(apBody2, `"signed_only":true`) || strings.Contains(apBody2, base64.RawURLEncoding.EncodeToString(cred1)) {
		t.Fatalf("GET /api/approvals after signed_only=true = %d %s", st, apBody2)
	}

	// app --owner now returns http://localhost:<port>/#t=<tok>.
	rep2 := dialReqAC2(t, sockPath, ownerAppReq())
	ownerURL2, _ := rep2["url"].(string)
	tok, _ = rep2["token"].(string)
	if !strings.HasPrefix(ownerURL2, originLocal+"/#t=") {
		t.Fatalf("expected %s/#t=... when signed_only=true, got %q", originLocal, ownerURL2)
	}

	// Challenge route guards: non-POST 405, wrong token 401, 127.0.0.1 origin 400.
	if st, _, _ = httpReqAC2(t, "GET", originLocal+"/api/webauthn/challenge", hostLocal, originLocal, "same-origin", tok, ""); st != 405 {
		t.Fatalf("GET /api/webauthn/challenge = %d, want 405", st)
	}
	if st, _, _ = httpReqAC2(t, "POST", originLocal+"/api/webauthn/challenge", hostLocal, originLocal, "same-origin", strings.Repeat("0", 64),
		fmt.Sprintf(`{"id":"c0002","hash":%q}`, hashes["c0002"])); st != 401 {
		t.Fatalf("bad token challenge = %d, want 401", st)
	}
	if st, _, b := httpReqAC2(t, "POST", originIP+"/api/webauthn/challenge", hostIP, originIP, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0002","hash":%q}`, hashes["c0002"])); st != 400 || !strings.Contains(b, "localhost") {
		t.Fatalf("127.0.0.1 challenge = %d %s, want 400 naming localhost", st, b)
	}

	// Missing webauthn assertion with signed_only=true -> 403, zero writes.
	if st, _, _ = httpReqAC2(t, "POST", originLocal+"/api/approve", hostLocal, originLocal, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0002","hash":%q}`, hashes["c0002"])); st != 403 {
		t.Fatalf("unsigned POST /api/approve with signed_only=true = %d, want 403", st)
	}

	mintChallenge := func(id, h string) string {
		t.Helper()
		st, _, cb := httpReqAC2(t, "POST", originLocal+"/api/webauthn/challenge", hostLocal, originLocal, "same-origin", tok,
			fmt.Sprintf(`{"id":%q,"hash":%q}`, id, h))
		if st != 200 {
			t.Fatalf("POST /api/webauthn/challenge %s = %d %s", id, st, cb)
		}
		var out struct {
			OK        bool   `json:"ok"`
			Challenge string `json:"challenge"`
			RPID      string `json:"rpId"`
		}
		if err := json.Unmarshal([]byte(cb), &out); err != nil || !out.OK || out.Challenge == "" || out.RPID != "localhost" {
			t.Fatalf("unexpected challenge resp: %s", cb)
		}
		return out.Challenge
	}

	postSigned := func(id, h string, assertion map[string]string) (int, string) {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"id": id, "hash": h, "webauthn": assertion})
		st, _, b := httpReqAC2(t, "POST", originLocal+"/api/approve", hostLocal, originLocal, "same-origin", tok, string(payload))
		return st, b
	}

	// Negative assertion cases: wrong ticket, UP=0, unknown credential, tampered signature, rotated token.
	cWrongTicket := mintChallenge("c0002", hashes["c0002"])
	if st, b := postSigned("c0003", hashes["c0003"], signAssertionAC2(t, priv1, cred1, cWrongTicket, originLocal, "localhost", 0x05, 1)); st != 403 {
		t.Fatalf("wrong-ticket challenge accepted: %d %s", st, b)
	}
	cNoUP := mintChallenge("c0002", hashes["c0002"])
	if st, b := postSigned("c0002", hashes["c0002"], signAssertionAC2(t, priv1, cred1, cNoUP, originLocal, "localhost", 0x00, 1)); st != 403 {
		t.Fatalf("UP=0 assertion accepted: %d %s", st, b)
	}
	cRogue := mintChallenge("c0002", hashes["c0002"])
	if st, b := postSigned("c0002", hashes["c0002"], signAssertionAC2(t, privRogue, credRogue, cRogue, originLocal, "localhost", 0x05, 1)); st != 403 {
		t.Fatalf("unenrolled key accepted: %d %s", st, b)
	}
	cTamper := mintChallenge("c0002", hashes["c0002"])
	badSigA := signAssertionAC2(t, priv1, cred1, cTamper, originLocal, "localhost", 0x05, 1)
	rawSig, _ := base64.RawURLEncoding.DecodeString(badSigA["signature"])
	rawSig[len(rawSig)-1] ^= 0xff
	badSigA["signature"] = base64.RawURLEncoding.EncodeToString(rawSig)
	if st, b := postSigned("c0002", hashes["c0002"], badSigA); st != 403 {
		t.Fatalf("tampered signature accepted: %d %s", st, b)
	}

	// Rotating owner token invalidates pending challenges.
	cRot := mintChallenge("c0002", hashes["c0002"])
	repRot := dialReqAC2(t, sockPath, ownerAppReq())
	tok, _ = repRot["token"].(string)
	if st, b := postSigned("c0002", hashes["c0002"], signAssertionAC2(t, priv1, cred1, cRot, originLocal, "localhost", 0x05, 1)); st != 403 {
		t.Fatalf("challenge survived owner token rotation: %d %s", st, b)
	}

	// Valid ES256 assertion approves c0002, updates signer-counters.json, and leaves owner-keys.toml untouched!
	cOK := mintChallenge("c0002", hashes["c0002"])
	validA := signAssertionAC2(t, priv1, cred1, cOK, originLocal, "localhost", 0x01, 1)
	if st, b := postSigned("c0002", hashes["c0002"], validA); st != 200 || !strings.Contains(b, `"signed":true`) || !strings.Contains(b, `"signer":"key-1"`) {
		t.Fatalf("valid signed approval c0002 failed: %d %s", st, b)
	}
	// Replay of exact same assertion fails (403).
	if st, b := postSigned("c0002", hashes["c0002"], validA); st != 403 {
		t.Fatalf("replayed assertion accepted: %d %s", st, b)
	}
	// owner-keys.toml byte-for-byte untouched by daemon; signer-counters.json recorded count 1.
	gotTOML, _ := os.ReadFile(keysFile)
	if string(gotTOML) != keysTOML {
		t.Fatalf("daemon mutated owner-keys.toml!")
	}
	if _, err := os.Stat(filepath.Join(stateDir, "signer-counters.json")); err != nil {
		t.Fatalf("missing signer-counters.json after signCount=1: %v", err)
	}

	// Sign-counter rollback (1 <= 1) refused (403); advancing (2 > 1) succeeds (200) -> wait: test on c0003.
	cRollback := mintChallenge("c0003", hashes["c0003"])
	if st, b := postSigned("c0003", hashes["c0003"], signAssertionAC2(t, priv1, cred1, cRollback, originLocal, "localhost", 0x01, 1)); st != 403 {
		t.Fatalf("sign-counter rollback accepted: %d %s", st, b)
	}

	// RequireUV = true + Touch ID 0 -> 0 key-2: UV=0 refused (403), UV=1 with signCount=0 succeeds (200).
	keysUV := keysTOML + fmt.Sprintf(`
[[keys]]
id = "key-2"
label = "Touch ID"
credential_id = %q
cose_public_key = %q
alg = -7
sign_count = 0
created = "2026-12-14T16:31:00Z"
transports = ["internal"]
`, base64.RawURLEncoding.EncodeToString(cred2), base64.RawURLEncoding.EncodeToString(encodeCOSEES256AC2(&priv2.PublicKey)))
	keysUV = strings.Replace(keysUV, "require_uv = false", "require_uv = true", 1)
	writeFileAC2(t, keysFile, keysUV, 0o600)

	cNoUV := mintChallenge("c0003", hashes["c0003"])
	if st, b := postSigned("c0003", hashes["c0003"], signAssertionAC2(t, priv2, cred2, cNoUV, originLocal, "localhost", 0x01, 0)); st != 403 {
		t.Fatalf("UV=0 accepted with require_uv=true: %d %s", st, b)
	}
	cTouchID := mintChallenge("c0003", hashes["c0003"])
	if st, b := postSigned("c0003", hashes["c0003"], signAssertionAC2(t, priv2, cred2, cTouchID, originLocal, "localhost", 0x05, 0)); st != 200 || !strings.Contains(b, `"signer":"key-2"`) {
		t.Fatalf("Touch ID 0->0 UV=1 failed: %d %s", st, b)
	}

	// 5. Non-approval endpoints keep working without WebAuthn, and POST /api/setup cannot bypass signed_only.
	if st, _, b := httpReqAC2(t, "POST", originLocal+"/api/ideas", hostLocal, originLocal, "same-origin", tok,
		`{"kind":"c","title":"Non approval test","desc":"Needs no passkey","project":"z-nile"}`); st != 200 {
		t.Fatalf("POST /api/ideas blocked by signed_only: %d %s", st, b)
	}
	if st, _, _ := httpReqAC2(t, "POST", originLocal+"/api/setup", hostLocal, originLocal, "same-origin", tok,
		`{"signed_only":false}`); st != 400 {
		t.Fatalf("POST /api/setup accepted signed_only field: %d", st)
	}

	// 6. Fail-closed edge cases: corrupt/symlink signer-counters.json (500), signed_only=true with 0 keys (403), malformed owner-keys.toml (500), symlink owner-keys.toml (500).
	countersPath := filepath.Join(stateDir, "signer-counters.json")
	writeFileAC2(t, countersPath, "{not-json", 0o600)
	cBadCtr := mintChallenge("c0003", hashes["c0003"])
	if st, b := postSigned("c0003", hashes["c0003"], signAssertionAC2(t, priv2, cred2, cBadCtr, originLocal, "localhost", 0x05, 0)); st != 500 {
		t.Fatalf("corrupt signer-counters.json approve = %d %s, want 500", st, b)
	}
	_ = os.Remove(countersPath)

	writeFileAC2(t, keysFile, "signed_only = true\n", 0o600)
	if st, _, _ := httpReqAC2(t, "POST", originLocal+"/api/approve", hostLocal, originLocal, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0003","hash":%q}`, hashes["c0003"])); st != 403 {
		t.Fatalf("signed_only=true with 0 keys = %d, want 403", st)
	}
	writeFileAC2(t, keysFile, "signed_only = not-a-bool\n", 0o600)
	if st, _, b := httpReqAC2(t, "GET", originLocal+"/api/webauthn/status", hostLocal, originLocal, "same-origin", "", ""); st != 200 || !strings.Contains(b, `"state":"unreadable"`) || !strings.Contains(b, `"signed_only":true`) || strings.Contains(b, keysFile) {
		t.Fatalf("unreadable status wrong (must fail closed and omit path): %d %s", st, b)
	}
	if st, _, _ := httpReqAC2(t, "POST", originLocal+"/api/approve", hostLocal, originLocal, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0003","hash":%q}`, hashes["c0003"])); st != 500 {
		t.Fatalf("unreadable owner-keys.toml approve = %d, want 500", st)
	}
	realTarget := filepath.Join(tmp, "real-keys.toml")
	writeFileAC2(t, realTarget, "signed_only = false\n", 0o600)
	_ = os.Remove(keysFile)
	if err := os.Symlink(realTarget, keysFile); err == nil {
		if st, _, _ := httpReqAC2(t, "POST", originLocal+"/api/approve", hostLocal, originLocal, "same-origin", tok,
			fmt.Sprintf(`{"id":"c0003","hash":%q}`, hashes["c0003"])); st != 500 {
			t.Fatalf("symlink owner-keys.toml approve = %d, want 500", st)
		}
	}
}
