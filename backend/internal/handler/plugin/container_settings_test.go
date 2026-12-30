package plugin

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseContainerOptionsLeftOut(t *testing.T) {
	got, err := parseContainerOptions(ManifestContainer{Image: "x", Env: map[string]string{"A": "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if got != (ContainerOptions{}) {
		t.Fatalf("a manifest without settings gave %+v, want none", got)
	}
}

func TestParseContainerOptionsAccepted(t *testing.T) {
	for name, tc := range map[string]struct {
		in   ManifestContainer
		want ContainerOptions
	}{
		"everything": {
			ManifestContainer{
				MemoryHigh: "128M", MemoryMax: "256M", CPUList: "cpu0,cpu1", User: "1000:1000",
				Devices: []string{"serial0", "0000:00:03.0"}, AutoRestartInterval: "30s",
			},
			ContainerOptions{
				MemoryHigh: 128 << 20, MemoryMax: 256 << 20, CPUList: "cpu0,cpu1", User: "1000:1000",
				Devices: "serial0,0000:00:03.0", AutoRestartInterval: "30s",
			},
		},
		"plain bytes":                {ManifestContainer{MemoryHigh: "1024"}, ContainerOptions{MemoryHigh: 1024}},
		"kilobytes":                  {ManifestContainer{MemoryHigh: "4k"}, ContainerOptions{MemoryHigh: 4096}},
		"lower case megabytes":       {ManifestContainer{MemoryHigh: "2m"}, ContainerOptions{MemoryHigh: 2 << 20}},
		"gigabytes":                  {ManifestContainer{MemoryHigh: "1G"}, ContainerOptions{MemoryHigh: 1 << 30}},
		"memoryMax at the floor":     {ManifestContainer{MemoryMax: "1M"}, ContainerOptions{MemoryMax: 1 << 20}},
		"high equal to max":          {ManifestContainer{MemoryHigh: "64M", MemoryMax: "64M"}, ContainerOptions{MemoryHigh: 64 << 20, MemoryMax: 64 << 20}},
		"spaces are trimmed":         {ManifestContainer{MemoryHigh: " 64M ", User: " nobody "}, ContainerOptions{MemoryHigh: 64 << 20, User: "nobody"}},
		"one core":                   {ManifestContainer{CPUList: "cpu0"}, ContainerOptions{CPUList: "cpu0"}},
		"numeric user":               {ManifestContainer{User: "1000"}, ContainerOptions{User: "1000"}},
		"user and group names":       {ManifestContainer{User: "app:app"}, ContainerOptions{User: "app:app"}},
		"user name with a hyphen":    {ManifestContainer{User: "Debian-exim"}, ContainerOptions{User: "Debian-exim"}},
		"minutes":                    {ManifestContainer{AutoRestartInterval: "5m"}, ContainerOptions{AutoRestartInterval: "5m"}},
		"hours and minutes":          {ManifestContainer{AutoRestartInterval: "1h30m"}, ContainerOptions{AutoRestartInterval: "1h30m"}},
		"a week":                     {ManifestContainer{AutoRestartInterval: "1w"}, ContainerOptions{AutoRestartInterval: "1w"}},
		"minutes and seconds":        {ManifestContainer{AutoRestartInterval: "1m30s"}, ContainerOptions{AutoRestartInterval: "1m30s"}},
		"interval with a zero digit": {ManifestContainer{AutoRestartInterval: "10s"}, ContainerOptions{AutoRestartInterval: "10s"}},
		"no devices is not a value":  {ManifestContainer{Devices: []string{}}, ContainerOptions{}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseContainerOptions(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseContainerOptionsRejected(t *testing.T) {
	for name, tc := range map[string]struct {
		in      ManifestContainer
		wantErr string // must be in the message, which names the field
	}{
		"size in words":                  {ManifestContainer{MemoryHigh: "lots"}, "memoryHigh"},
		"negative size":                  {ManifestContainer{MemoryHigh: "-1M"}, "memoryHigh"},
		"fractional size":                {ManifestContainer{MemoryHigh: "1.5G"}, "memoryHigh"},
		"size with a B":                  {ManifestContainer{MemoryMax: "256MB"}, "memoryMax"},
		"zero size":                      {ManifestContainer{MemoryHigh: "0"}, "memoryHigh"},
		"zero megabytes":                 {ManifestContainer{MemoryMax: "0M"}, "memoryMax"},
		"size overflowing as bytes":      {ManifestContainer{MemoryHigh: "99999999999999999999"}, "too large"},
		"size overflowing with a suffix": {ManifestContainer{MemoryHigh: "9223372036854775807G"}, "too large"},
		"settings placeholder":           {ManifestContainer{MemoryMax: "{{settings.memory}}"}, "memoryMax"},
		"memoryMax under 1M":             {ManifestContainer{MemoryMax: "1023k"}, "1M"},
		"high above max":                 {ManifestContainer{MemoryHigh: "512M", MemoryMax: "256M"}, "memoryHigh must not be larger than memoryMax"},
		"cores as numbers":               {ManifestContainer{CPUList: "0,1"}, "cpuList"},
		"cores as a range":               {ManifestContainer{CPUList: "cpu0-1"}, "cpuList"},
		"cores with a trailing comma":    {ManifestContainer{CPUList: "cpu0,"}, "cpuList"},
		"all cores":                      {ManifestContainer{CPUList: "all"}, "cpuList"},
		"user with a space":              {ManifestContainer{User: "root user"}, "user"},
		"user with an empty group":       {ManifestContainer{User: "1000:"}, "user"},
		"group without a user":           {ManifestContainer{User: ":1000"}, "user"},
		"user with two colons":           {ManifestContainer{User: "a:b:c"}, "user"},
		"negative user id":               {ManifestContainer{User: "-1"}, "user"},
		"user id past 32 bits":           {ManifestContainer{User: "4294967296"}, "user"},
		"user with a semicolon":          {ManifestContainer{User: "bad;name"}, "user"},
		"empty device":                   {ManifestContainer{Devices: []string{""}}, "devices"},
		"device with a space":            {ManifestContainer{Devices: []string{"serial 0"}}, "devices"},
		"two devices in one entry":       {ManifestContainer{Devices: []string{"serial0,serial1"}}, "devices"},
		"device as a host path":          {ManifestContainer{Devices: []string{"/dev/net/tun"}}, "devices"},
		"interval in seconds only":       {ManifestContainer{AutoRestartInterval: "30"}, "autoRestartInterval"},
		"zero interval":                  {ManifestContainer{AutoRestartInterval: "0s"}, "more than zero"},
		"zero interval in two units":     {ManifestContainer{AutoRestartInterval: "00m00s"}, "more than zero"},
		"milliseconds":                   {ManifestContainer{AutoRestartInterval: "5ms"}, "autoRestartInterval"},
		"units out of order":             {ManifestContainer{AutoRestartInterval: "1m1h"}, "autoRestartInterval"},
		"interval in words":              {ManifestContainer{AutoRestartInterval: "soon"}, "autoRestartInterval"},
		"interval with a space":          {ManifestContainer{AutoRestartInterval: "5 m"}, "autoRestartInterval"},
		"negative interval":              {ManifestContainer{AutoRestartInterval: "-5s"}, "autoRestartInterval"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseContainerOptions(tc.in)
			if err == nil {
				t.Fatal("want an error, got none")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not mention %q", err, tc.wantErr)
			}
		})
	}
}

func TestContainerOptionsForRouterOS(t *testing.T) {
	all := ContainerOptions{MemoryHigh: 192 << 20, MemoryMax: 256 << 20, CPUList: "cpu0", AutoRestartInterval: "10s"}
	for name, tc := range map[string]struct {
		version     string
		want        ContainerOptions
		wantDropped []string
	}{
		"7.24.5 has them all": {"7.24.5", all, nil},
		"7.23 has them all":   {"7.23", all, nil},
		"7.23beta2 lacks memory-max and restart": {"7.23beta2",
			ContainerOptions{MemoryHigh: 192 << 20, CPUList: "cpu0"}, []string{"memoryMax", "autoRestartInterval"}},
		"7.22.1 lacks memory-max and restart": {"7.22.1",
			ContainerOptions{MemoryHigh: 192 << 20, CPUList: "cpu0"}, []string{"memoryMax", "autoRestartInterval"}},
		"7.19 lacks the memory limits too": {"7.19",
			ContainerOptions{CPUList: "cpu0"}, []string{"memoryHigh", "memoryMax", "autoRestartInterval"}},
		"an unreadable version keeps everything": {"unknown", all, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, dropped := all.forRouterOS(tc.version)
			if got != tc.want || !reflect.DeepEqual(dropped, tc.wantDropped) {
				t.Fatalf("got %+v, left out %v; want %+v, left out %v", got, dropped, tc.want, tc.wantDropped)
			}
		})
	}
	if got, dropped := (ContainerOptions{}).forRouterOS("7.19"); got != (ContainerOptions{}) || dropped != nil {
		t.Fatalf("nothing to leave out gave %+v, %v", got, dropped)
	}
}

func TestContainerOptionsLimitUpdates(t *testing.T) {
	got := ContainerOptions{MemoryHigh: 192 << 20, MemoryMax: 256 << 20, CPUList: "cpu0", AutoRestartInterval: "10s"}.limitUpdates()
	want := map[string]string{
		"memory-high": "201326592", "memory-max": "268435456",
		"restart-policy": "always", "restart-interval": "10s",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := (ContainerOptions{CPUList: "cpu0", User: "1000"}).limitUpdates(); len(got) != 0 {
		t.Fatalf("a manifest without limits or restart gave %v, want nothing set", got)
	}
}
