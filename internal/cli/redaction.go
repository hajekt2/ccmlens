package cli

import (
	"regexp"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/spf13/cobra"
)

var (
	credentialURLPattern = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^:/@\s]+:)([^@\s]+)(@)`)
	credentialKVPattern  = regexp.MustCompile(`(?i)(\b(?:password|passwd|pwd|token|secret|api[_-]?key|access[_-]?key|authorization)\s*[=:]\s*)(?:\{(?:}}|[^}])*\}|"(?:""|[^"])*"|'(?:''|[^'])*'|[^;\r\n]*)`)
)

// redactFailure removes credentials before an error reaches either the text or
// JSON failure channel. Exact configured DSNs are removed first because driver
// errors sometimes quote the whole value rather than one password field.
func redactFailure(executed *cobra.Command, message string) string {
	if executed != nil {
		if app, err := getApp(executed); err == nil {
			return redactConfiguredFailure(app.Config, message)
		}
	}
	return redactConfiguredFailure(config.Config{}, message)
}

func redactConfiguredFailure(cfg config.Config, message string) string {
	if cfg.ActiveProfile.DSN != "" {
		message = strings.ReplaceAll(message, cfg.ActiveProfile.DSN, "[REDACTED DSN]")
	}
	for _, profile := range cfg.Profiles {
		if profile.DSN != "" {
			message = strings.ReplaceAll(message, profile.DSN, "[REDACTED DSN]")
		}
	}
	message = credentialURLPattern.ReplaceAllString(message, `${1}[REDACTED]${3}`)
	return credentialKVPattern.ReplaceAllString(message, `${1}[REDACTED]`)
}
