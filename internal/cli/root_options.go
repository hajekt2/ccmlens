package cli

import "time"

type rootOptions struct {
	configFile string
	profile    string
	output     string
	json       bool
	timeout    time.Duration
	logLevel   string
}
