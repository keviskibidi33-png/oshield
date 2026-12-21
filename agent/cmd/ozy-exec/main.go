package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/ozyshield/ozyshield-agent/internal/executor"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

const (
	defaultAllowlistPath  = "/etc/ozyshield/allowlist.yaml"
	defaultTrustedKeysDir = "/etc/ozyshield/trusted_devices.d"
	defaultNonceStorePath = "/var/lib/ozyshield/nonces.json"
)

func main() {
	var signed envelope.SignedEnvelope
	if err := json.NewDecoder(os.Stdin).Decode(&signed); err != nil {
		fmt.Fprintf(os.Stderr, "invalid envelope input: %v\n", err)
		os.Exit(2)
	}

	ex := executor.NewExecutor(defaultAllowlistPath, defaultTrustedKeysDir, defaultNonceStorePath)
	res, err := ex.Execute(context.Background(), signed)
	_ = json.NewEncoder(os.Stdout).Encode(res)
	if err != nil {
		fmt.Fprintf(os.Stderr, "execution failed: %v\n", err)
		os.Exit(1)
	}
}
