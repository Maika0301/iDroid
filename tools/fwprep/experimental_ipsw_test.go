// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blacktop/go-plist"
)

func TestExperimentalPhoneIPSW(t *testing.T) {
	for _, tc := range []struct { version, build, model, board, system string; ok bool }{
		{"18.0", "22A3354", phoneDevice, "d27ap", "system.dmg", true},
		{"26.0", "23A341", phoneDevice, "d27ap", "system.dmg.aea", true},
		{"27.0", "24A123", phoneDevice, "d27ap", "system.dmg.aea", true},
		{"27.2.1", "24B156", phoneDevice, "d27ap", "system.dmg.aea", false},
		{"18.0", "24A123", phoneDevice, "d27ap", "system.dmg", false},
		{"18.0", "22A3354", "iPhone15,2", "d27ap", "system.dmg", false},
		{"18.0", "22A3354", phoneDevice, "d28ap", "system.dmg", false},
		{"18.0", "22A3354", phoneDevice, "d27ap", "../system.dmg", false},
	} {
		t.Run(tc.version+"/"+tc.build+"/"+tc.model+"/"+tc.board+"/"+tc.system, func(t *testing.T) {
			member := func(p string) map[string]any { return map[string]any{"Info": map[string]any{"Path":p}} }
			m := map[string]any{
				"ProductVersion":tc.version, "ProductBuildVersion":tc.build,
				"SupportedProductTypes":[]string{tc.model},
				"BuildIdentities":[]any{map[string]any{
					"Info":map[string]any{"DeviceClass":tc.board},
					"Manifest":map[string]any{"OS":member(tc.system), "Cryptex1,SystemOS":member("cryptex.dmg"),
						"DeviceTree":member(deviceTreeDir+deviceTree)},
				}},
			}
			raw, err := plist.Marshal(m, plist.BinaryFormat)
			if err != nil { t.Fatal(err) }
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			for name, data := range map[string][]byte{"BuildManifest.plist":raw, tc.system:[]byte("abc"), "cryptex.dmg":[]byte("abc"), deviceTreeDir+deviceTree:[]byte("abc")} {
				f, err := w.CreateHeader(&zip.FileHeader{Name:name, Method:zip.Store})
				if err != nil { t.Fatal(err) }
				if _, err := f.Write(data); err != nil { t.Fatal(err) }
			}
			if err := w.Close(); err != nil { t.Fatal(err) }
			fw, _, v, err := parseExperimentalPhoneIPSW(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			if (err == nil) != tc.ok { t.Fatalf("unexpected result: %v", err) }
			if tc.ok && (v.Version != tc.version || fw.systemImage != tc.system) { t.Fatal("wrong profile") }
		})
	}
}

func TestExperimentalCacheProfileDiagnostic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "dyld_shared_cache_arm64e")
	v := &legacyVersion{"18.0", "22A3354"}
	if err := v.checkCacheProfile(dir); err == nil {
		t.Fatal("missing cache accepted")
	}
	header := make([]byte, 0x68)
	copy(header, "dyld_v1")
	copy(header[0x58:], []byte{0x12, 0x34})
	if err := os.WriteFile(p, header, 0600); err != nil {
		t.Fatal(err)
	}
	err := v.checkCacheProfile(dir)
	if err == nil || !strings.Contains(err.Error(), "18.0 (22A3354)") ||
		!strings.Contains(err.Error(), "12340000000000000000000000000000") {
		t.Fatalf("unexpected diagnostic: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, header) {
		t.Fatal("cache changed during diagnosis")
	}
}

func TestIOS181CacheProfile(t *testing.T) {
	dir := t.TempDir()
	header := make([]byte, 0x68)
	copy(header, "dyld_v1  arm64e")
	id, err := hex.DecodeString(ios181CacheUUID)
	if err != nil { t.Fatal(err) }
	copy(header[0x58:], id)
	if err := os.WriteFile(filepath.Join(dir, "dyld_shared_cache_arm64e"), header, 0600); err != nil {
		t.Fatal(err)
	}
	v := &legacyVersion{"18.1", "22B83"}
	if err := v.checkCacheProfile(dir); err != nil { t.Fatal(err) }
	for _, other := range []legacyVersion{{"18.0", "22A3354"}, {"18.1", "22B84"}} {
		if err := other.checkCacheProfile(dir); err == nil { t.Fatal("wrong build accepted") }
	}
	old := activePatches
	defer func() {
		activePatches = old
		replaced.Lock()
		replaced.uuid, replaced.words = "", map[uint64]uint32{}
		replaced.Unlock()
	}()
	selectCodePatches(dir)
	if len(activePatches) != 2 || activePatches[0].addr != ios181CodePatches[0].addr {
		t.Fatal("wrong cache patch selection")
	}
	// Synthetic mapped cache checks both writes and restoration metadata.
	const mapAddr = 0x184913000
	const mapOff = 0x1000
	const mapSize = 0xA0000
	const tbl = 0x100
	b := make([]byte, mapOff+mapSize)
	copy(b, header)
	le.PutUint32(b[0x10:], tbl)
	le.PutUint32(b[0x14:], 1)
	le.PutUint64(b[tbl:], mapAddr)
	le.PutUint64(b[tbl+8:], mapSize)
	le.PutUint64(b[tbl+16:], mapOff)
	for _, p := range activePatches {
		off := mapOff + p.addr - mapAddr
		for i, w := range p.expect { le.PutUint32(b[off+uint64(i*4):], w) }
	}
	bad := append([]byte(nil), b...)
	off := mapOff + activePatches[1].addr - mapAddr
	le.PutUint32(bad[off:], 0)
	before := append([]byte(nil), bad...)
	if _, err := applyCodePatches(bad); err == nil || !bytes.Equal(bad, before) {
		t.Fatal("unexpected cache mutation on mismatch")
	}
	if n, err := applyCodePatches(b); err != nil || n != 2 { t.Fatalf("patch count %d: %v", n, err) }
	for _, p := range activePatches {
		for i, w := range p.words {
			if le.Uint32(b[mapOff+p.addr-mapAddr+uint64(i*4):]) != w { t.Fatal("wrong patch") }
		}
	}
	if err := saveReplaced(dir); err != nil { t.Fatal(err) }
	if err := saveAppsRestore(dir); err != nil { t.Fatal(err) }
	got, err := os.ReadFile(filepath.Join(dir, restoreFile))
	if err != nil || !strings.HasPrefix(string(got), "uuid "+ios181CacheUUID+"\n") { t.Fatal("restore metadata missing") }
}
