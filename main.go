package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
)

type configJSON struct {
	ERPNextURL       string `json:"ERPNEXT_URL"`
	ERPNextAPIKey    string `json:"ERPNEXT_API_KEY"`
	ERPNextAPISecret string `json:"ERPNEXT_API_SECRET"`
}

func main() {
	configStr := flag.String("config", "", "JSON string with ERPNext settings (overrides .env, overridden by env vars)")
	flag.Parse()

	if *configStr != "" {
		var cfg configJSON
		if err := json.Unmarshal([]byte(*configStr), &cfg); err != nil {
			log.Fatalf("Failed to parse --config JSON: %v", err)
		}
		setIfNotEnv := func(key, val string) {
			if val != "" && os.Getenv(key) == "" {
				os.Setenv(key, val)
			}
		}
		setIfNotEnv("ERPNEXT_URL", cfg.ERPNextURL)
		setIfNotEnv("ERPNEXT_API_KEY", cfg.ERPNextAPIKey)
		setIfNotEnv("ERPNEXT_API_SECRET", cfg.ERPNextAPISecret)
	}

	log.Println("Starting Oido ERPNext MCP Server v1.0.0...")
	RunMCPServer()
}
