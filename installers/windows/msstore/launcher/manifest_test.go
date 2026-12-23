package main

import (
	"encoding/xml"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Checks ../AppxManifest.xml.in for what PLAN.md section 5a.2 requires. makeappx validates
// it against the real schema in the MSIX workflow.
func TestAppxManifestTemplate(t *testing.T) {
	b, err := os.ReadFile("../AppxManifest.xml.in")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(string(b), "{{VERSION}}", "2026.1207.1222.0")
	var doc struct {
		XMLName  xml.Name
		Identity struct {
			Name, Publisher, Version, ProcessorArchitecture string `xml:",attr"`
		}
		Properties struct {
			PublisherDisplayName string
		}
	}
	if err := xml.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatalf("not well-formed XML: %v", err)
	}
	if doc.XMLName.Local != "Package" {
		t.Fatalf("root is %s", doc.XMLName.Local)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+\.0$`).MatchString(doc.Identity.Version) {
		t.Errorf("version %q must be four-part ending in .0", doc.Identity.Version)
	}
	if !regexp.MustCompile(`^[-.A-Za-z0-9]{3,50}$`).MatchString(doc.Identity.Name) {
		t.Errorf("Identity Name %q is not a valid package name", doc.Identity.Name)
	}
	for _, v := range []string{doc.Identity.Name, doc.Identity.Publisher, doc.Properties.PublisherDisplayName} {
		if !strings.Contains(v, "TODO") {
			t.Errorf("%q should be a clearly marked TODO placeholder until Partner Center values exist", v)
		}
	}
	for _, need := range []string{
		`<rescap:Capability Name="runFullTrust"`,
		`<Capability Name="privateNetworkClientServer"`,
		`<Capability Name="internetClient"`,
		`Category="windows.startupTask"`,
		`Executable="lomorage.exe"`,
		`uap10:RuntimeBehavior="packagedClassicApp"`,
		`uap10:TrustLevel="mediumIL"`,
		`TargetDeviceFamily Name="Windows.Desktop"`,
	} {
		if !strings.Contains(s, need) {
			t.Errorf("manifest is missing %s", need)
		}
	}
	if strings.Contains(strings.ToLower(s), "lomoupg") {
		t.Error("the Store manifest must not reference lomoupg")
	}
}
