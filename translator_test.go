package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDeepLEndpointSelection(t *testing.T) {
	if got := deeplEndpoint("abc123:fx", ""); got != "https://api-free.deepl.com/v2/translate" {
		t.Fatalf("expected free endpoint, got %s", got)
	}
	if got := deeplEndpoint("abc123-pro", ""); got != "https://api.deepl.com/v2/translate" {
		t.Fatalf("expected pro endpoint, got %s", got)
	}
	if got := deeplEndpoint("abc", "https://custom.example/v2/translate"); got != "https://custom.example/v2/translate" {
		t.Fatalf("expected custom endpoint, got %s", got)
	}
}

func TestTranslateAutoSwap(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req translateReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.TargetLang == "RU" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"translations": []map[string]string{
					{"detected_source_language": "RU", "text": "Привет"},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"translations": []map[string]string{
				{"detected_source_language": "RU", "text": "Hello"},
			},
		})
	}))
	defer srv.Close()

	res, err := translateDeepLWithSwap(srv.URL, "test:fx", "Привет", "RU", "EN-US")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" || res.TargetLang != "EN-US" || calls != 2 {
		t.Fatalf("unexpected auto-swap result: %+v (calls=%d)", res, calls)
	}
}

func TestTranslateOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "Привет мир"}},
			},
		})
	}))
	defer srv.Close()

	res, err := translateOpenAI(srv.URL, "sk-test", "gpt-4o-mini", "Hello world", "RU")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Привет мир" {
		t.Fatalf("unexpected openai result: %+v", res)
	}
}

func TestFilterLanguages(t *testing.T) {
	if got := filterLanguages("deepl", ""); len(got) != 33 {
		t.Fatalf("expected 33 languages for deepl, got %d", len(got))
	}
	if got := filterLanguages("google", ""); len(got) != 82 {
		t.Fatalf("expected 82 languages for google, got %d", len(got))
	}
	if got := filterLanguages("deepl", "ger"); len(got) != 1 || got[0].Code != "DE" {
		t.Fatalf("expected DE for 'ger', got %+v", got)
	}
	if got := filterLanguages("google", "ja"); len(got) == 0 || got[0].Code != "JA" {
		t.Fatalf("expected JA first for 'ja', got %+v", got)
	}
	seen := make(map[string]bool, len(AllLanguages))
	prevName := ""
	for _, l := range AllLanguages {
		if seen[l.Code] {
			t.Fatalf("duplicate language code: %s", l.Code)
		}
		seen[l.Code] = true
		parts := strings.SplitN(l.Label, " — ", 2)
		if len(parts) != 2 || parts[0] != l.Code || parts[1] == "" {
			t.Fatalf("unexpected label format for %+v", l)
		}
		name := strings.ToLower(parts[1])
		if prevName > name {
			t.Fatalf("languages out of alphabetical order: %q before %q", prevName, name)
		}
		prevName = name
	}
}

func TestTranslateLibreAndLingva(t *testing.T) {
	libreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"translatedText":   "Hallo",
			"detectedLanguage": map[string]string{"language": "en"},
		})
	}))
	defer libreSrv.Close()
	res, err := translateLibre(libreSrv.URL, "", "Hello", "DE")
	if err != nil || res.Text != "Hallo" || res.TargetLang != "DE" {
		t.Fatalf("unexpected libre result: %+v, err=%v", res, err)
	}

	lingvaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"translation": "Bonjour",
			"info":        map[string]string{"detectedSource": "en"},
		})
	}))
	defer lingvaSrv.Close()
	res2, err := translateLingva(lingvaSrv.URL, "Hello", "FR")
	if err != nil || res2.Text != "Bonjour" || res2.TargetLang != "FR" {
		t.Fatalf("unexpected lingva result: %+v, err=%v", res2, err)
	}
}

func TestUIASelectionSafe(t *testing.T) {
	// Smoke test: must not panic or crash when querying UI Automation & foreground process.
	_, _ = checkUIASelection(point{X: 100, Y: 100})
	_ = inspectUIASelection(point{X: 100, Y: 100}, "firefox.exe")
	_ = foregroundProcessName()

	if !isNonTextControlType(50014, "firefox.exe") || !isNonTextControlType(50000, "chrome.exe") {
		t.Fatalf("expected scrollbar and button to be non-text controls")
	}
	if !isNonTextControlType(50007, "explorer.exe") || isNonTextControlType(50007, "firefox.exe") {
		t.Fatalf("expected explorer ListItem to be ignored only in explorer.exe")
	}
	if isNonTextControlType(50030, "firefox.exe") || isNonTextControlType(50004, "firefox.exe") {
		t.Fatalf("expected Document and Edit to allow selection badge")
	}

	if shouldShowSelectionBadge(true, false, uiaSelectionInfo{}, uiaSelectionInfo{}) {
		t.Fatalf("expected drag without I-beam or UIA text to NOT show badge")
	}
	if !shouldShowSelectionBadge(true, true, uiaSelectionInfo{Supported: true}, uiaSelectionInfo{Supported: true}) {
		t.Fatalf("expected drag with I-beam to show badge even when UIA selection is empty")
	}
	if !shouldShowSelectionBadge(true, false, uiaSelectionInfo{DirectTextHit: true, TextLikeTarget: true}, uiaSelectionInfo{}) {
		t.Fatalf("expected drag starting/ending on Edit/Text element to show badge even without I-beam")
	}
	if shouldShowSelectionBadge(true, false, uiaSelectionInfo{TextLikeTarget: true, DirectTextHit: false}, uiaSelectionInfo{}) {
		t.Fatalf("expected drag on empty Document background without I-beam or selection to suppress badge")
	}
	if !shouldShowSelectionBadge(true, false, uiaSelectionInfo{HasText: true, Supported: true}, uiaSelectionInfo{}) {
		t.Fatalf("expected UIA-confirmed selection to show badge regardless of cursor")
	}
	if shouldShowSelectionBadge(true, true, uiaSelectionInfo{NonTextControl: true}, uiaSelectionInfo{}) {
		t.Fatalf("expected non-text control to suppress badge")
	}
	if shouldShowSelectionBadge(false, false, uiaSelectionInfo{TextLikeTarget: true}, uiaSelectionInfo{TextLikeTarget: true}) {
		t.Fatalf("expected double-click without I-beam or UIA text to suppress badge")
	}
	if !shouldShowSelectionBadge(false, true, uiaSelectionInfo{TextLikeTarget: true}, uiaSelectionInfo{TextLikeTarget: true}) {
		t.Fatalf("expected double-click with I-beam on text-like target to show badge")
	}
	if !shouldShowSelectionBadge(false, true, uiaSelectionInfo{ControlType: 50032}, uiaSelectionInfo{}) {
		t.Fatalf("expected double-click with I-beam on browser Window element (Firefox) to show badge")
	}
	if shouldShowSelectionBadge(false, false, uiaSelectionInfo{ControlType: 50032}, uiaSelectionInfo{}) {
		t.Fatalf("expected double-click without I-beam on Window element to suppress badge")
	}
	if shouldShowSelectionBadge(false, true, uiaSelectionInfo{NonTextControl: true}, uiaSelectionInfo{}) {
		t.Fatalf("expected double-click on non-text control to suppress badge even with I-beam")
	}
}

func TestPopupLayoutResize(t *testing.T) {
	def := computePopupLayout(defaultPopupW, defaultPopupH)
	if def.BtnGo.Left != 170 || def.BtnLang.Left != 226 || def.BtnReplace.Left != 364 || def.BtnCopy.Left != 454 {
		t.Fatalf("unexpected default button layout: %+v", def)
	}
	if def.Edit.Right-def.Edit.Left != 496 || def.Edit.Bottom-def.Edit.Top != 172 {
		t.Fatalf("unexpected default edit size: %+v", def)
	}

	wide := computePopupLayout(800, 500)
	if wide.BtnCopy.Right != 784 || wide.BtnReplace.Right != 706 || wide.Edit.Right-wide.Edit.Left != 756 || wide.Edit.Bottom-wide.Edit.Top != 416 {
		t.Fatalf("unexpected resized layout: %+v", wide)
	}

	clamped := computePopupLayout(100, 50)
	if clamped.W != minPopupW || clamped.H != minPopupH {
		t.Fatalf("expected min clamp (%dx%d), got (%dx%d)", minPopupW, minPopupH, clamped.W, clamped.H)
	}
	if clamped.Header.Right <= clamped.Header.Left || clamped.BtnGo.Left <= clamped.Header.Right {
		t.Fatalf("expected non-overlapping header and Go button at min size: %+v", clamped)
	}
}

func TestConfigCommentsAndDisabledHotkey(t *testing.T) {
	for _, spec := range []string{"", "none", "None", "OFF", "disabled"} {
		if !isHotkeyDisabled(spec) {
			t.Fatalf("expected %q to disable hotkey", spec)
		}
	}
	if isHotkeyDisabled("Ctrl+Alt+T") {
		t.Fatalf("expected Ctrl+Alt+T to be enabled")
	}

	raw := []byte("\xEF\xBB\xBF# Tolk config. Set \"hotkey\" to \"none\" or \"\" to disable the global shortcut.\n{\n  \"provider\": \"google\",\n  \"hotkey\": \"\"\n}\n")
	var cfg Config
	if err := json.Unmarshal(stripConfigComments(raw), &cfg); err != nil {
		t.Fatalf("unmarshal after comment strip failed: %v", err)
	}
	if cfg.Provider != "google" || cfg.Hotkey != "" {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestConfigZeroRecoveryAndSaveComment(t *testing.T) {
	dir := t.TempDir()
	path := dir + "\\config.json"

	// Simulate zero-filled config after sudden power loss.
	if err := os.WriteFile(path, make([]byte, 180), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigFromPath(path)
	if err != nil {
		t.Fatalf("expected zero-byte config recovery, got %v", err)
	}
	if cfg.Hotkey != "Ctrl+Alt+T" {
		t.Fatalf("unexpected recovered hotkey: %q", cfg.Hotkey)
	}

	// Verify saved file keeps the English header comment and disables hotkey cleanly.
	cfg.Hotkey = "none"
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadConfigFromPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if !isHotkeyDisabled(reloaded.Hotkey) {
		t.Fatalf("expected disabled hotkey after reload, got %q", reloaded.Hotkey)
	}
	b, _ := os.ReadFile(path)
	if !bytes.HasPrefix(b, []byte(configHeaderComment)) {
		t.Fatalf("expected English header comment, got: %s", string(b))
	}
}
