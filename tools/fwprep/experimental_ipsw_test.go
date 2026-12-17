// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"bytes"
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
