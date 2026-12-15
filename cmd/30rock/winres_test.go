package main

import (
	"errors"
	"regexp"
	"testing"

	"golang.org/x/sys/windows"
)

// dateVersion is 30rock's version, its release's date (AGENTS.md, "The front end's code"): YYYY.M.D
// without leading zeros, and _1 to _99 for a later release on the same day, as
// srtrelay-sync-frontend's is.
var dateVersion = regexp.MustCompile(`^(\d{4})\.([1-9]|1[0-2])\.([1-9]|[12]\d|3[01])(?:_([1-9]\d?))?$`)

// TestVersion holds the version resource's four versions to the one in its ProductVersion
// string: FileVersion the same, and the fixed versions the same numbers, with the same day's
// release as the fourth, 0 for the first.
func TestVersion(t *testing.T) {
	resource, err := readVersionResource()
	if err != nil {
		t.Fatal(err)
	}
	strings := resource.Info["0409"]
	product := strings["ProductVersion"]
	if version() != product {
		t.Errorf("version() is %q, not ProductVersion %q", version(), product)
	}
	m := dateVersion.FindStringSubmatch(product)
	if m == nil {
		t.Fatalf("ProductVersion %q isn't YYYY.M.D or YYYY.M.D_N", product)
	}
	if strings["FileVersion"] != product {
		t.Errorf("FileVersion %q isn't ProductVersion %q", strings["FileVersion"], product)
	}
	release := m[4]
	if release == "" {
		release = "0"
	}
	fixed := m[1] + "." + m[2] + "." + m[3] + "." + release
	if resource.Fixed.Product != fixed || resource.Fixed.File != fixed {
		t.Errorf("fixed versions %q and %q, want %q for %q", resource.Fixed.Product, resource.Fixed.File, fixed, product)
	}
}

// TestOneCopyRuns holds a copy started while another holds runningMutex to exiting.
func TestOneCopyRuns(t *testing.T) {
	first, err := claimRunning()
	if errors.Is(err, errElsewhere) {
		t.Skip("a copy of 30rock runs on this computer")
	} else if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(first)
	if _, err := claimRunning(); !errors.Is(err, errElsewhere) {
		t.Errorf("claimed %s while it was held: %v", runningMutex, err)
	}
}
