package main

import (
	"flag"
	"fmt"
	"os"

	"redfish-verifier/internal/client"
	"redfish-verifier/internal/config"
	"redfish-verifier/internal/csdl"
	"redfish-verifier/internal/validator"
)

func main() {
	configPath := flag.String("config", "", "Path to a JSON config file (see README). CLI flags explicitly passed on the command line always override values from the config file.")
	baseURL := flag.String("base-url", "", "Base URL of the Redfish/Swordfish service, e.g. http://localhost:8080")
	schemaDir := flag.String("schema-dir", "", "Directory containing CSDL .xml schema files (searched recursively)")
	start := flag.String("start", "/redfish/v1", "Path to start crawling from")
	username := flag.String("username", "", "Username for Session-auth login")
	password := flag.String("password", "", "Password for Session-auth login")
	token := flag.String("token", "", "Static bearer token; if set, skips login")
	authHeader := flag.String("auth-header", "Authorization", "Header used to send the token: 'Authorization' (Bearer ...) or 'X-Auth-Token'")
	insecure := flag.Bool("insecure", false, "Skip TLS certificate verification")
	verbose := flag.Bool("verbose", false, "Print every finding, not just failures/warnings")
	flag.Parse()

	// Track which flags were explicitly passed on the command line, so we
	// know which ones are allowed to override the config file.
	explicit := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	if *configPath != "" {
		cfg, err := config.Load(*configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "config error: %v\n", err)
			os.Exit(2)
		}
		if !explicit["base-url"] && cfg.BaseURL != "" {
			*baseURL = cfg.BaseURL
		}
		if !explicit["schema-dir"] && cfg.SchemaDir != "" {
			*schemaDir = cfg.SchemaDir
		}
		if !explicit["start"] && cfg.Start != "" {
			*start = cfg.Start
		}
		if !explicit["username"] && cfg.Username != "" {
			*username = cfg.Username
		}
		if !explicit["password"] && cfg.Password != "" {
			*password = cfg.Password
		}
		if !explicit["token"] && cfg.Token != "" {
			*token = cfg.Token
		}
		if !explicit["auth-header"] && cfg.AuthHeader != "" {
			*authHeader = cfg.AuthHeader
		}
		if !explicit["insecure"] && cfg.Insecure {
			*insecure = true
		}
		if !explicit["verbose"] && cfg.Verbose {
			*verbose = true
		}
	}

	if *baseURL == "" || *schemaDir == "" {
		fmt.Fprintln(os.Stderr, "usage: verifier --config config.json  |  --base-url http://host:port --schema-dir /path/to/csdl [--username U --password P | --token TOK]")
		flag.PrintDefaults()
		os.Exit(2)
	}

	fmt.Printf("Loading CSDL schemas from %s...\n", *schemaDir)
	reg, errs := csdl.Load(*schemaDir)
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "warning: %v\n", e)
	}
	fmt.Printf("Loaded %d types across %d namespaces.\n", len(reg.Types), len(reg.Namespaces))

	c := client.New(*baseURL, *insecure, *authHeader)
	if *token != "" {
		c.SetToken(*token)
	} else if *username != "" {
		fmt.Println("Logging in...")
		if err := c.Login(*username, *password); err != nil {
			fmt.Fprintf(os.Stderr, "login failed: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("Crawling from %s...\n", *start)
	cr := validator.New(reg, c, *verbose)
	result := cr.Run(*start)

	fmt.Println()
	for _, f := range result.Findings {
		if !*verbose && f.Status == validator.Pass {
			continue
		}
		fmt.Printf("[%s] %s: %s\n", f.Status, f.URI, f.Message)
	}

	pass, fail, warn := result.Summary()
	fmt.Println()
	fmt.Printf("PASS: %d  WARN: %d  FAIL: %d\n", pass, warn, fail)

	if fail > 0 {
		os.Exit(1)
	}
}
