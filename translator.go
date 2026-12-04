package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Provider     string `json:"provider"`      // "deepl", "openai", "google"
	APIKey       string `json:"api_key"`       // DeepL or OpenAI-compatible API key
	APIURL       string `json:"api_url"`       // Optional custom endpoint (for OpenAI-compatible / DeepL)
	Model        string `json:"model"`         // Model name for "openai" provider
	TargetLang   string `json:"target_lang"`   // e.g. RU, EN-US, UK, DE, PL, ES, FR
	FallbackLang string `json:"fallback_lang"` // Auto-swap language when source == target
	Hotkey       string `json:"hotkey"`        // e.g. Ctrl+Alt+T
	AutoCopy     bool   `json:"auto_copy"`
}

type LangOption struct {
	Code  string
	Label string
	DeepL bool
}

var AllLanguages = []LangOption{
	{"RU", "RU — Russian", true},
	{"EN-US", "EN-US — English (US)", true},
	{"EN-GB", "EN-GB — English (UK)", true},
	{"UK", "UK — Ukrainian", true},
	{"BE", "BE — Belarusian", false},
	{"KK", "KK — Kazakh", false},
	{"UZ", "UZ — Uzbek", false},
	{"AZ", "AZ — Azerbaijani", false},
	{"KA", "KA — Georgian", false},
	{"HY", "HY — Armenian", false},
	{"DE", "DE — German", true},
	{"FR", "FR — French", true},
	{"ES", "ES — Spanish", true},
	{"IT", "IT — Italian", true},
	{"PL", "PL — Polish", true},
	{"PT-PT", "PT-PT — Portuguese", true},
	{"PT-BR", "PT-BR — Portuguese (BR)", true},
	{"NL", "NL — Dutch", true},
	{"CS", "CS — Czech", true},
	{"SK", "SK — Slovak", true},
	{"BG", "BG — Bulgarian", true},
	{"RO", "RO — Romanian", true},
	{"HU", "HU — Hungarian", true},
	{"EL", "EL — Greek", true},
	{"TR", "TR — Turkish", true},
	{"AR", "AR — Arabic", true},
	{"HE", "HE — Hebrew", false},
	{"FA", "FA — Persian", false},
	{"HI", "HI — Hindi", false},
	{"UR", "UR — Urdu", false},
	{"BN", "BN — Bengali", false},
	{"ZH-HANS", "ZH-HANS — Chinese (Simplified)", true},
	{"ZH-HANT", "ZH-HANT — Chinese (Traditional)", true},
	{"JA", "JA — Japanese", true},
	{"KO", "KO — Korean", true},
	{"VI", "VI — Vietnamese", false},
	{"TH", "TH — Thai", false},
	{"ID", "ID — Indonesian", true},
	{"MS", "MS — Malay", false},
	{"TL", "TL — Filipino", false},
	{"SV", "SV — Swedish", true},
	{"DA", "DA — Danish", true},
	{"FI", "FI — Finnish", true},
	{"NB", "NB — Norwegian", true},
	{"IS", "IS — Icelandic", false},
	{"ET", "ET — Estonian", true},
	{"LV", "LV — Latvian", true},
	{"LT", "LT — Lithuanian", true},
	{"SL", "SL — Slovenian", true},
	{"HR", "HR — Croatian", false},
	{"SR", "SR — Serbian", false},
	{"BS", "BS — Bosnian", false},
	{"MK", "MK — Macedonian", false},
	{"SQ", "SQ — Albanian", false},
	{"CA", "CA — Catalan", false},
	{"GL", "GL — Galician", false},
	{"EU", "EU — Basque", false},
	{"GA", "GA — Irish", false},
	{"CY", "CY — Welsh", false},
	{"MT", "MT — Maltese", false},
	{"AF", "AF — Afrikaans", false},
	{"SW", "SW — Swahili", false},
	{"AM", "AM — Amharic", false},
	{"TA", "TA — Tamil", false},
	{"TE", "TE — Telugu", false},
	{"MR", "MR — Marathi", false},
	{"PA", "PA — Punjabi", false},
	{"GU", "GU — Gujarati", false},
	{"KN", "KN — Kannada", false},
	{"ML", "ML — Malayalam", false},
	{"NE", "NE — Nepali", false},
	{"SI", "SI — Sinhala", false},
	{"MY", "MY — Burmese", false},
	{"KM", "KM — Khmer", false},
	{"LO", "LO — Lao", false},
	{"MN", "MN — Mongolian", false},
	{"KY", "KY — Kyrgyz", false},
	{"TG", "TG — Tajik", false},
	{"TK", "TK — Turkmen", false},
	{"TT", "TT — Tatar", false},
	{"LA", "LA — Latin", false},
	{"EO", "EO — Esperanto", false},
}

func filterLanguages(provider, query string) []LangOption {
	onlyDeepL := provider == "" || strings.EqualFold(strings.TrimSpace(provider), "deepl")
	q := strings.ToLower(strings.TrimSpace(query))
	var prefix, rest []LangOption
	for _, l := range AllLanguages {
		if onlyDeepL && !l.DeepL {
			continue
		}
		if q == "" {
			prefix = append(prefix, l)
			continue
		}
		if strings.HasPrefix(strings.ToLower(l.Code), q) {
			prefix = append(prefix, l)
		} else if strings.Contains(strings.ToLower(l.Label), q) {
			rest = append(rest, l)
		}
	}
	return append(prefix, rest...)
}

func defaultConfig() Config {
	return Config{
		Provider:     "deepl",
		APIKey:       "",
		APIURL:       "",
		Model:        "gpt-4o-mini",
		TargetLang:   "RU",
		FallbackLang: "EN-US",
		Hotkey:       "Ctrl+Alt+T",
		AutoCopy:     false,
	}
}

func configPath() string {
	exe, err := os.Executable()
	if err == nil {
		local := filepath.Join(filepath.Dir(exe), "config.json")
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(cfgDir, "tolk", "config.json")
}

const configHeaderComment = `# Tolk config. Set "hotkey" to "none" or "" to disable the global shortcut.`

func saveConfig(path string, cfg Config) error {
	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0o755)
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	payload := append([]byte(configHeaderComment+"\n"), raw...)
	payload = append(payload, '\n')
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return os.WriteFile(path, payload, 0o600)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

// stripConfigComments removes UTF-8 BOM and full-line # or // comments from config.json.
func stripConfigComments(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, "\n"))
}

func isAllZeroBytes(data []byte) bool {
	for _, b := range data {
		if b != 0 {
			return false
		}
	}
	return true
}

// isHotkeyDisabled reports whether the configured hotkey disables global registration.
func isHotkeyDisabled(spec string) bool {
	s := strings.TrimSpace(strings.ToLower(spec))
	return s == "" || s == "none" || s == "off" || s == "disabled"
}

func loadConfigFromPath(path string) (Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			_ = saveConfig(path, cfg)
		} else {
			return cfg, err
		}
	} else if len(data) == 0 || isAllZeroBytes(data) {
		// Recover cleanly if a sudden reboot left an empty or zero-filled file.
		_ = saveConfig(path, cfg)
	} else if err := json.Unmarshal(stripConfigComments(data), &cfg); err != nil {
		return cfg, err
	}
	if cfg.Provider == "" {
		cfg.Provider = "deepl"
	}
	if cfg.APIKey == "" {
		if envKey := os.Getenv("DEEPL_API_KEY"); envKey != "" {
			cfg.APIKey = envKey
		} else if envKey := os.Getenv("OPENAI_API_KEY"); envKey != "" && cfg.Provider == "openai" {
			cfg.APIKey = envKey
		}
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}
	if cfg.TargetLang == "" {
		cfg.TargetLang = "RU"
	}
	if cfg.FallbackLang == "" {
		cfg.FallbackLang = "EN-US"
	}
	return cfg, nil
}

func loadOrCreateConfig() (Config, string, error) {
	path := configPath()
	cfg, err := loadConfigFromPath(path)
	return cfg, path, err
}

func deeplEndpoint(apiKey, customURL string) string {
	if strings.TrimSpace(customURL) != "" {
		return strings.TrimSpace(customURL)
	}
	if strings.HasSuffix(strings.TrimSpace(apiKey), ":fx") {
		return "https://api-free.deepl.com/v2/translate"
	}
	return "https://api.deepl.com/v2/translate"
}

type translateReq struct {
	Text       []string `json:"text"`
	TargetLang string   `json:"target_lang"`
}

type translateResp struct {
	Translations []struct {
		DetectedSourceLanguage string `json:"detected_source_language"`
		Text                   string `json:"text"`
	} `json:"translations"`
	Message string `json:"message"`
}

type TranslateResult struct {
	Text       string
	SourceLang string
	TargetLang string
}

func translate(cfg Config, text string) (TranslateResult, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "", "deepl":
		ep := deeplEndpoint(cfg.APIKey, cfg.APIURL)
		return translateDeepLWithSwap(ep, cfg.APIKey, text, cfg.TargetLang, cfg.FallbackLang)
	case "openai":
		ep := strings.TrimSpace(cfg.APIURL)
		if ep == "" {
			ep = "https://api.openai.com/v1/chat/completions"
		} else if strings.HasSuffix(ep, "/v1") || strings.HasSuffix(ep, "/v1/") {
			ep = strings.TrimRight(ep, "/") + "/chat/completions"
		}
		return translateOpenAI(ep, cfg.APIKey, cfg.Model, text, cfg.TargetLang)
	case "google":
		return translateGoogle(text, cfg.TargetLang, cfg.FallbackLang)
	case "libre":
		ep := strings.TrimSpace(cfg.APIURL)
		if ep == "" {
			ep = "https://libretranslate.com/translate"
		}
		return translateLibre(ep, cfg.APIKey, text, cfg.TargetLang)
	case "mymemory":
		return translateMyMemory(text, cfg.TargetLang, cfg.FallbackLang)
	case "lingva":
		ep := strings.TrimSpace(cfg.APIURL)
		if ep == "" {
			ep = "https://lingva.ml"
		}
		return translateLingva(ep, text, cfg.TargetLang)
	default:
		return TranslateResult{}, fmt.Errorf("unknown provider %q (use deepl, google, openai, libre, mymemory, or lingva)", cfg.Provider)
	}
}

func translateDeepLWithSwap(endpoint, apiKey, text, targetLang, fallbackLang string) (TranslateResult, error) {
	if strings.TrimSpace(apiKey) == "" {
		return TranslateResult{}, errors.New("API key is empty. Open config.json from tray and set api_key (or switch provider to google).")
	}
	res, err := callDeepL(endpoint, apiKey, text, targetLang)
	if err != nil {
		return TranslateResult{}, err
	}
	targetBase := strings.SplitN(strings.ToUpper(targetLang), "-", 2)[0]
	if strings.EqualFold(res.SourceLang, targetBase) && fallbackLang != "" && !strings.EqualFold(targetBase, strings.SplitN(fallbackLang, "-", 2)[0]) {
		swapped, err := callDeepL(endpoint, apiKey, text, fallbackLang)
		if err == nil {
			return swapped, nil
		}
	}
	return res, nil
}

func callDeepL(endpoint, apiKey, text, targetLang string) (TranslateResult, error) {
	payload, _ := json.Marshal(translateReq{
		Text:       []string{text},
		TargetLang: strings.ToUpper(targetLang),
	})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return TranslateResult{}, err
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+strings.TrimSpace(apiKey))
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TranslateResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranslateResult{}, err
	}
	var parsed translateResp
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode >= 400 {
		msg := parsed.Message
		if msg == "" {
			msg = fmt.Sprintf("DeepL HTTP %d", resp.StatusCode)
		}
		return TranslateResult{}, errors.New(msg)
	}
	if len(parsed.Translations) == 0 {
		return TranslateResult{}, errors.New("DeepL returned empty translations")
	}
	return TranslateResult{
		Text:       parsed.Translations[0].Text,
		SourceLang: parsed.Translations[0].DetectedSourceLanguage,
		TargetLang: strings.ToUpper(targetLang),
	}, nil
}

func translateOpenAI(endpoint, apiKey, model, text, targetLang string) (TranslateResult, error) {
	if strings.TrimSpace(apiKey) == "" {
		return TranslateResult{}, errors.New("OpenAI-compatible api_key is empty in config.json")
	}
	prompt := fmt.Sprintf("Translate the following text to %s. Return only the translation without explanations.", targetLang)
	payload, _ := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": prompt},
			{"role": "user", "content": text},
		},
		"temperature": 0.2,
	})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return TranslateResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TranslateResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranslateResult{}, err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode >= 400 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return TranslateResult{}, errors.New(parsed.Error.Message)
		}
		return TranslateResult{}, fmt.Errorf("API HTTP %d", resp.StatusCode)
	}
	if len(parsed.Choices) == 0 {
		return TranslateResult{}, errors.New("API returned empty choices")
	}
	return TranslateResult{
		Text:       strings.TrimSpace(parsed.Choices[0].Message.Content),
		SourceLang: "AUTO",
		TargetLang: strings.ToUpper(targetLang),
	}, nil
}

func googleLangCode(lang string) string {
	up := strings.ToUpper(strings.TrimSpace(lang))
	switch up {
	case "ZH-HANS":
		return "zh-CN"
	case "ZH-HANT":
		return "zh-TW"
	default:
		return strings.ToLower(strings.SplitN(up, "-", 2)[0])
	}
}

func translateGoogle(text, targetLang, fallbackLang string) (TranslateResult, error) {
	tl := googleLangCode(targetLang)
	res, src, err := callGoogle(text, tl)
	if err != nil {
		return TranslateResult{}, err
	}
	if strings.EqualFold(src, tl) && fallbackLang != "" {
		fb := googleLangCode(fallbackLang)
		if fb != tl {
			if swapped, _, err := callGoogle(text, fb); err == nil {
				return TranslateResult{Text: swapped, SourceLang: strings.ToUpper(src), TargetLang: strings.ToUpper(fallbackLang)}, nil
			}
		}
	}
	return TranslateResult{Text: res, SourceLang: strings.ToUpper(src), TargetLang: strings.ToUpper(targetLang)}, nil
}

func callGoogle(text, tl string) (string, string, error) {
	endpoints := []string{
		"https://clients5.google.com/translate_a/single?client=dict-chrome-ex&sl=auto&tl=" + url.QueryEscape(tl) + "&dt=t&q=" + url.QueryEscape(text),
		"https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=" + url.QueryEscape(tl) + "&dt=t&q=" + url.QueryEscape(text),
	}
	client := &http.Client{Timeout: 10 * time.Second}
	var lastErr error
	for _, u := range endpoints {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode >= 400 {
			lastErr = fmt.Errorf("Google Translate HTTP %d", resp.StatusCode)
			continue
		}
		var raw []any
		if err := json.Unmarshal(body, &raw); err != nil || len(raw) == 0 {
			lastErr = errors.New("invalid Google Translate response")
			continue
		}
		var out strings.Builder
		if sentences, ok := raw[0].([]any); ok {
			for _, s := range sentences {
				if pair, ok := s.([]any); ok && len(pair) > 0 {
					if part, ok := pair[0].(string); ok {
						out.WriteString(part)
					}
				}
			}
		}
		src := "auto"
		if len(raw) > 2 {
			if s, ok := raw[2].(string); ok && s != "" {
				src = s
			}
		}
		if out.Len() > 0 {
			return out.String(), src, nil
		}
		lastErr = errors.New("empty Google Translate response")
	}
	if lastErr == nil {
		lastErr = errors.New("Google Translate failed")
	}
	return "", "", lastErr
}

func translateLibre(endpoint, apiKey, text, targetLang string) (TranslateResult, error) {
	tl := strings.ToLower(strings.SplitN(targetLang, "-", 2)[0])
	bodyMap := map[string]string{
		"q":      text,
		"source": "auto",
		"target": tl,
		"format": "text",
	}
	if strings.TrimSpace(apiKey) != "" {
		bodyMap["api_key"] = strings.TrimSpace(apiKey)
	}
	payload, _ := json.Marshal(bodyMap)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return TranslateResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TranslateResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranslateResult{}, err
	}
	var parsed struct {
		TranslatedText   string `json:"translatedText"`
		DetectedLanguage *struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode >= 400 || parsed.Error != "" {
		msg := parsed.Error
		if msg == "" {
			msg = fmt.Sprintf("LibreTranslate HTTP %d", resp.StatusCode)
		}
		return TranslateResult{}, errors.New(msg)
	}
	src := "AUTO"
	if parsed.DetectedLanguage != nil && parsed.DetectedLanguage.Language != "" {
		src = strings.ToUpper(parsed.DetectedLanguage.Language)
	}
	return TranslateResult{Text: parsed.TranslatedText, SourceLang: src, TargetLang: strings.ToUpper(tl)}, nil
}

func translateMyMemory(text, targetLang, fallbackLang string) (TranslateResult, error) {
	tl := strings.ToLower(strings.SplitN(targetLang, "-", 2)[0])
	fb := strings.ToLower(strings.SplitN(fallbackLang, "-", 2)[0])
	if fb == "" || fb == tl {
		fb = "en"
	}
	// MyMemory requires explicit source language; pick fallback/en if target!=en else ru
	srcGuess := "en"
	if tl == "en" {
		srcGuess = "ru"
	}
	// Quick Cyrillic heuristic so Russian text translates to fallback when target=RU
	for _, r := range text {
		if r >= 0x0400 && r <= 0x04FF {
			srcGuess = "ru"
			if tl == "ru" {
				tl = fb
			}
			break
		}
	}
	u := "https://api.mymemory.translated.net/get?q=" + url.QueryEscape(text) + "&langpair=" + srcGuess + "|" + tl
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return TranslateResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranslateResult{}, err
	}
	var parsed struct {
		ResponseData struct {
			TranslatedText string `json:"translatedText"`
		} `json:"responseData"`
		ResponseStatus int    `json:"responseStatus"`
		ResponseDetails string `json:"responseDetails"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return TranslateResult{}, err
	}
	if parsed.ResponseStatus >= 400 {
		return TranslateResult{}, errors.New(parsed.ResponseDetails)
	}
	return TranslateResult{Text: parsed.ResponseData.TranslatedText, SourceLang: strings.ToUpper(srcGuess), TargetLang: strings.ToUpper(tl)}, nil
}

func translateLingva(baseURL, text, targetLang string) (TranslateResult, error) {
	tl := strings.ToLower(strings.SplitN(targetLang, "-", 2)[0])
	u := strings.TrimRight(baseURL, "/") + "/api/v1/auto/" + url.PathEscape(tl) + "/" + url.PathEscape(text)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return TranslateResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranslateResult{}, err
	}
	if resp.StatusCode >= 400 {
		return TranslateResult{}, fmt.Errorf("Lingva HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Translation string `json:"translation"`
		Info        *struct {
			DetectedSource string `json:"detectedSource"`
		} `json:"info"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return TranslateResult{}, err
	}
	src := "AUTO"
	if parsed.Info != nil && parsed.Info.DetectedSource != "" {
		src = strings.ToUpper(parsed.Info.DetectedSource)
	}
	return TranslateResult{Text: parsed.Translation, SourceLang: src, TargetLang: strings.ToUpper(tl)}, nil
}
