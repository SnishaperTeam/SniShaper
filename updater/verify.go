//go:build windows

package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyFileSHA256(path, want string) error {
	want = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(want), "sha256:"))
	if want == "" {
		return fmt.Errorf("missing expected sha256 for %s", path)
	}
	got, err := fileSHA256Hex(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("sha256 mismatch for %s: got %s, want %s", path, got, want)
	}
	return nil
}

// copyFileVerified copies src to dst once while hashing the copied bytes, then
// compares the digest against want. Callers use dst instead of reopening src.
func copyFileVerified(src, dst, want string) error {
	want = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(want), "sha256:"))
	if want == "" {
		return fmt.Errorf("missing expected sha256 for %s", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		_ = os.Remove(dst)
		return fmt.Errorf("sha256 mismatch for %s: got %s, want %s", src, got, want)
	}
	return nil
}

func decodeEd25519PublicKey(text string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return nil, fmt.Errorf("invalid public_key (base64): %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public_key: got %d bytes, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// verifyManifestSignature checks sig over the raw manifest bytes. signmanifest
// emits a base64 signature; a raw 64-byte signature is accepted as well.
func verifyManifestSignature(publicKeyText string, manifest, sig []byte) error {
	pub, err := decodeEd25519PublicKey(publicKeyText)
	if err != nil {
		return err
	}
	// Raw signatures are exactly 64 bytes; never trim them (a signature
	// byte may itself be whitespace). Base64 text is 88 bytes.
	if len(sig) != ed25519.SignatureSize {
		decoded, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
		if decErr != nil {
			return fmt.Errorf("invalid manifest signature encoding: %w", decErr)
		}
		sig = decoded
	}
	if len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("invalid manifest signature: got %d bytes, want %d", len(sig), ed25519.SignatureSize)
	}
	if !ed25519.Verify(pub, manifest, sig) {
		return fmt.Errorf("manifest Ed25519 signature verification failed")
	}
	return nil
}

func httpReadLimited(client *http.Client, url string, limit int64) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return body, nil
}

type signedManifest struct {
	Package struct {
		SHA256 string `json:"sha256"`
	} `json:"package"`
	Installer struct {
		SHA256 string `json:"sha256"`
	} `json:"installer"`
}

func normalizeManifestDigest(d string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "sha256:")
}

func verifyManifestDigest(manifestBytes []byte, expected string) error {
	expected = normalizeManifestDigest(expected)
	if expected == "" {
		return fmt.Errorf("missing expected package sha256 for manifest binding")
	}
	var m signedManifest
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		return fmt.Errorf("parse signed manifest: %w", err)
	}
	pkg := normalizeManifestDigest(m.Package.SHA256)
	inst := normalizeManifestDigest(m.Installer.SHA256)
	if pkg == "" && inst == "" {
		return fmt.Errorf("signed manifest has no package.sha256 or installer.sha256")
	}
	if expected != pkg && expected != inst {
		return fmt.Errorf("package sha256 does not match signed manifest (got %s, manifest package %s, installer %s)", expected, pkg, inst)
	}
	return nil
}

// verifySignedManifest gates installation on the signed release manifest.
// A config without a public key fails closed unless it explicitly opts into
// unsigned development operation with allow_unsigned_manifest. When an
// expected package sha256 is supplied, the verified manifest must bind it via
// package.sha256 or installer.sha256.
func verifySignedManifest(cfg Config, l *Logger, expectedSHA ...string) error {
	if strings.TrimSpace(cfg.PublicKey) == "" {
		if !cfg.AllowUnsignedManifest {
			return fmt.Errorf("public_key is empty and allow_unsigned_manifest is not enabled: refusing to install an unsigned update")
		}
		l.Logf("WARNING: public_key is empty; manifest signature verification disabled by allow_unsigned_manifest")
		return nil
	}
	url := strings.TrimSpace(cfg.ManifestURL)
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return fmt.Errorf("manifest_url must use https when public_key is set")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	manifest, err := httpReadLimited(client, url, 8<<20)
	if err != nil {
		return fmt.Errorf("download manifest: %w", err)
	}
	sig, err := httpReadLimited(client, url+".sig", 4096)
	if err != nil {
		return fmt.Errorf("download manifest signature: %w", err)
	}
	if err := verifyManifestSignature(cfg.PublicKey, manifest, sig); err != nil {
		return err
	}
	l.Logf("manifest Ed25519 signature verified")
	if len(expectedSHA) > 0 {
		if err := verifyManifestDigest(manifest, expectedSHA[0]); err != nil {
			return err
		}
		l.Logf("manifest package digest matches verified package sha256")
	}
	return nil
}

type wintrustGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type wintrustFileInfo struct {
	CbStruct     uint32
	FilePath     uintptr
	HFile        uintptr
	KnownSubject uintptr
}

type wintrustData struct {
	CbStruct           uint32
	PolicyCallbackData uintptr
	SIPClientData      uintptr
	UIChoice           uint32
	RevocationChecks   uint32
	UnionChoice        uint32
	FileInfo           uintptr
	StateAction        uint32
	StateData          uintptr
	URLReference       uintptr
	ProvFlags          uint32
	UIContext          uint32
	SignatureSettings  uintptr
}

// wtdRevokeWholeChain makes WinVerifyTrust check the full certificate chain
// for revocation. WTD_REVOKE_NONE (0) would let a revoked signer pass.
const wtdRevokeWholeChain = 1

var wintrustActionGenericVerifyV2 = wintrustGUID{
	Data1: 0x00aac56b,
	Data2: 0xcd44,
	Data3: 0x11d0,
	Data4: [8]byte{0x8c, 0xc2, 0x00, 0xc0, 0x4f, 0xc2, 0x95, 0xee},
}

type cryptProviderSignerHeader struct {
	CbStruct      uint32
	SftVerifyAsOf struct{ Low, High uint32 }
	CsCertChain   uint32
	DwReserved    uint32
	PasCertChain  uintptr
}

type cryptProviderCertHeader struct {
	CbStruct uint32
	PCert    uintptr
}

func normalizeThumbprint(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer(" ", "", ":", "", "-", "")
	return r.Replace(s)
}

// signerThumbprint extracts the SHA-1 thumbprint of the verified leaf signing
// certificate from the WinVerifyTrust state data.
func pointerFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func signerThumbprint(stateData uintptr) (string, error) {
	if stateData == 0 {
		return "", fmt.Errorf("WinVerifyTrust returned no state data")
	}
	provData, _, _ := procWTHelperProvDataFromStateData.Call(stateData)
	if provData == 0 {
		return "", fmt.Errorf("WTHelperProvDataFromStateData failed")
	}
	signer, _, _ := procWTHelperGetProvSignerFromChain.Call(provData, 0, 0, 0)
	if signer == 0 {
		return "", fmt.Errorf("WTHelperGetProvSignerFromChain failed")
	}
	sg := (*cryptProviderSignerHeader)(pointerFromUintptr(signer))
	if sg.CsCertChain == 0 || sg.PasCertChain == 0 {
		return "", fmt.Errorf("signer certificate chain is empty")
	}
	entry := (*cryptProviderCertHeader)(pointerFromUintptr(sg.PasCertChain))
	if entry.PCert == 0 {
		return "", fmt.Errorf("signer leaf certificate is missing")
	}
	const certSHA1HashPropID = 3
	var size uint32
	r, _, _ := procCertGetCertContextProperty.Call(entry.PCert, certSHA1HashPropID, 0, uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 {
		return "", fmt.Errorf("CertGetCertificateContextProperty size query failed")
	}
	buf := make([]byte, size)
	r, _, _ = procCertGetCertContextProperty.Call(entry.PCert, certSHA1HashPropID, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 || int(size) > len(buf) {
		return "", fmt.Errorf("CertGetCertificateContextProperty failed")
	}
	return hex.EncodeToString(buf[:size]), nil
}

func verifyAuthenticode(path string, expectedThumbprint ...string) error {
	fp, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var fi wintrustFileInfo
	fi.CbStruct = uint32(unsafe.Sizeof(fi))
	fi.FilePath = uintptr(unsafe.Pointer(fp))
	var wd wintrustData
	wd.CbStruct = uint32(unsafe.Sizeof(wd))
	wd.UIChoice = 2
	wd.RevocationChecks = wtdRevokeWholeChain
	wd.UnionChoice = 1
	wd.FileInfo = uintptr(unsafe.Pointer(&fi))
	wd.StateAction = 1
	action := wintrustActionGenericVerifyV2
	r, _, callErr := procWinVerifyTrust.Call(0, uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&wd)))
	runtime.KeepAlive(fp)
	runtime.KeepAlive(&fi)
	closeState := func() {
		wd.StateAction = 0
		_, _, _ = procWinVerifyTrust.Call(0, uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&wd)))
	}
	if r != 0 {
		closeState()
		return fmt.Errorf("WinVerifyTrust failed for %s: 0x%08X (%v)", path, uint32(r), callErr)
	}
	var verifyErr error
	var gotThumbprint string
	if len(expectedThumbprint) > 0 && strings.TrimSpace(expectedThumbprint[0]) != "" {
		gotThumbprint, verifyErr = signerThumbprint(wd.StateData)
		if verifyErr == nil {
			want := normalizeThumbprint(expectedThumbprint[0])
			if gotThumbprint != want {
				verifyErr = fmt.Errorf("signer thumbprint mismatch for %s: got %s, want %s", path, gotThumbprint, want)
			}
		}
	}
	closeState()
	runtime.KeepAlive(&wd)
	if verifyErr != nil {
		return verifyErr
	}
	return nil
}
