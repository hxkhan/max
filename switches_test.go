package max_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// Every Disable* field of Config is a switch, so that the command-line flags, NoOptConfig
// and the test matrix cover it, and DefaultConfig leaves every one off.
func TestSwitchesCoverConfig(t *testing.T) {
	listed := map[string]bool{}
	for _, s := range max.Switches() {
		var cfg max.Config
		*s.Field(&cfg) = true
		v := reflect.ValueOf(cfg)
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).Kind() == reflect.Bool && v.Field(i).Bool() {
				name := v.Type().Field(i).Name
				if listed[name] {
					t.Errorf("%s sets %s, which another switch sets too", s.Flag, name)
				}
				listed[name] = true
			}
		}
		def := max.DefaultConfig()
		if *s.Field(&def) {
			t.Errorf("DefaultConfig sets %s", s.Flag)
		}
	}
	for i, typ := 0, reflect.TypeOf(max.Config{}); i < typ.NumField(); i++ {
		if f := typ.Field(i); strings.HasPrefix(f.Name, "Disable") && !listed[f.Name] {
			t.Errorf("Config.%s is not in max.Switches", f.Name)
		}
	}
}

// docs/cli.md documents every flag.
func TestCLIDocsListEverySwitch(t *testing.T) {
	doc, err := os.ReadFile("docs/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range max.Switches() {
		if !strings.Contains(string(doc), "`-"+s.Flag+"`") {
			t.Errorf("docs/cli.md does not document -%s", s.Flag)
		}
	}
}

func TestDisableFromEnv(t *testing.T) {
	t.Setenv("MAX_DISABLE", "no-sib, no-regalloc")
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	eng.Close()
	t.Setenv("MAX_DISABLE", "no-such-switch")
	if _, err := max.NewEngine(); err == nil || !strings.Contains(err.Error(), "no-such-switch") {
		t.Errorf("NewEngine with an unknown switch: %v", err)
	}
}
