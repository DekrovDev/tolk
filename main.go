package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	textFlag := flag.String("text", "", "Translate a single text from CLI and exit")
	toFlag := flag.String("to", "", "Override target language (e.g. RU, EN-US, DE)")
	providerFlag := flag.String("provider", "", "Override provider (deepl, openai, google)")
	debugFlag := flag.Bool("debug", false, "Log selection and UIA diagnostics to stderr")
	flag.Parse()
	debugSelectionLog = *debugFlag

	cfg, cfgPath, err := loadOrCreateConfig()
	if err != nil {
		msg := fmt.Sprintf("Config error (%s): %v", cfgPath, err)
		fmt.Fprintln(os.Stderr, msg)
		if *textFlag == "" {
			showFatalErrorBox("Tolk", msg)
		}
		os.Exit(1)
	}

	if *textFlag != "" {
		if *toFlag != "" {
			cfg.TargetLang = *toFlag
		}
		if *providerFlag != "" {
			cfg.Provider = *providerFlag
		}
		res, err := translate(cfg, *textFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(res.Text)
		return
	}

	if err := runTrayApp(cfg, cfgPath); err != nil {
		msg := fmt.Sprintf("Startup error: %v", err)
		fmt.Fprintln(os.Stderr, msg)
		showFatalErrorBox("Tolk", msg)
		os.Exit(1)
	}
}
