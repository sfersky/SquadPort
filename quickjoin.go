package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

type launchSpec struct {
	Program string
	Args    []string
}

func joinSpec(x card, opt hubPrefs) (launchSpec, error) {
	fail := errors.New("unsupported launch")
	ip := net.ParseIP(x.IP)
	if ip.To4() == nil || !ip.IsPrivate() || ip.String() != x.IP || !validResource(x.resource) || x.Own {
		return launchSpec{}, fail
	}
	endpoint := x.endpoint()
	switch x.Kind {
	case "rdp":
		return launchSpec{"mstsc", []string{"/v:" + endpoint, "/prompt"}}, nil
	case "smb":
		return launchSpec{"explorer", []string{"\\\\" + x.IP + "\\" + x.Share}}, nil
	case "https", "http":
		return launchSpec{"url", []string{x.Kind + "://" + endpoint + "/"}}, nil
	case "minecraft":
		switch opt.Launcher {
		case "lunar":
			return launchSpec{"url", []string{"lunarclient://play?serverAddress=" + x.IP + "&serverPort=" + strconv.Itoa(x.Port)}}, nil
		case "sjmc":
			uri := "sjmcl://launch?quickPlayMultiplayer=" + url.QueryEscape(endpoint)
			if opt.Instance != "" {
				uri += "&id=" + url.QueryEscape(opt.Instance)
			}
			return launchSpec{"url", []string{uri}}, nil
		case "prism", "multi", "poly":
			if validName(opt.Instance, 100) && opt.Instance != "." && opt.Instance != ".." {
				return launchSpec{"launcher", []string{"--launch", opt.Instance, "--server", endpoint}}, nil
			}
		case "legacy":
			if opt.Version == "" || !gameVersion.MatchString(opt.Version) || strings.HasPrefix(opt.Version, "-") {
				break
			}
			args := "--quickPlayMultiplayer " + endpoint
			var major, minor int
			if _, err := fmt.Sscanf(opt.Version, "%d.%d", &major, &minor); err == nil && major == 1 && minor < 20 {
				args = "--server " + x.IP + " --port " + strconv.Itoa(x.Port)
			}
			return launchSpec{"launcher", []string{"--launch", "--version", opt.Version, "--margs", args}}, nil
		case "tl":
			return launchSpec{"launcher", nil}, nil
		}
	}
	return launchSpec{}, fail
}
