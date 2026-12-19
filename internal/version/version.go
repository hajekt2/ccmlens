package version

import (
	"runtime"
	"sort"
)

type Info struct {
	Version string   `json:"version"`
	Commit  string   `json:"commit"`
	BuiltAt string   `json:"built_at"`
	Go      string   `json:"go"`
	OS      string   `json:"os"`
	Arch    string   `json:"arch"`
	Drivers []string `json:"drivers"`
}

func (i Info) Complete() Info {
	if i.Version == "" {
		i.Version = "dev"
	}
	if i.Commit == "" {
		i.Commit = "none"
	}
	if i.BuiltAt == "" {
		i.BuiltAt = "unknown"
	}
	if i.Go == "" {
		i.Go = runtime.Version()
	}
	if i.OS == "" {
		i.OS = runtime.GOOS
	}
	if i.Arch == "" {
		i.Arch = runtime.GOARCH
	}
	if i.Drivers == nil {
		i.Drivers = []string{}
	} else {
		i.Drivers = append([]string(nil), i.Drivers...)
		sort.Strings(i.Drivers)
	}
	return i
}
