package runtimeconfig

import (
	"testing"
	"time"
)

func TestDefaultAndValidation(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Cadences.ProcessOS != 2*time.Second || c.Cadences.JVMHeapGC != 10*time.Second || c.Cadences.JVMJITCodeCache != 20*time.Second || c.JVMProbeBudget != 750*time.Millisecond || c.Retention != 15*24*time.Hour {
		t.Fatalf("defaults=%+v", c)
	}
	for _, tc := range []struct {
		name   string
		change func(*Config)
	}{
		{"socket", func(c *Config) { c.SocketPath = "" }},
		{"database", func(c *Config) { c.DBPath = "" }},
		{"process", func(c *Config) { c.Cadences.ProcessOS = 0 }},
		{"host", func(c *Config) { c.Cadences.Host = -time.Second }},
		{"heap", func(c *Config) { c.Cadences.JVMHeapGC = 0 }},
		{"advanced", func(c *Config) { c.Cadences.JVMJITCodeCache = -time.Second }},
		{"pss", func(c *Config) { c.Cadences.LinuxPSS = 0 }},
		{"container", func(c *Config) { c.Cadences.ContainerJob = 0 }},
		{"budget", func(c *Config) { c.JVMProbeBudget = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			tc.change(&c)
			if c.Validate() == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	// Nonpositive retention has historically disabled pruning.
	c.Retention = 0
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}
