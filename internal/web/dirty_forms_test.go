package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestSaveFormsRequireDirtyState guards the panel-wide rule: a "save" button
// starts muted/disabled and is highlighted only when the form has changes.
func TestSaveFormsRequireDirtyState(t *testing.T) {
	files, err := fs.Glob(templatesFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	formRe := regexp.MustCompile(`(?s)<form\b[^>]*>.*?</form>`)
	labels := []string{
		`"common.save"`,
		`"exit.apply"`,
		`"settings.tls_save"`,
		`"backups.password_save"`,
		`"settings.change_password"`,
	}
	for _, name := range files {
		raw, err := fs.ReadFile(templatesFS, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range formRe.FindAllString(string(raw), -1) {
			isSave := false
			for _, label := range labels {
				if strings.Contains(block, label) {
					isSave = true
					break
				}
			}
			if !isSave {
				continue
			}
			tagEnd := strings.Index(block, ">")
			tag := block[:tagEnd+1]
			if !strings.Contains(tag, "data-dirty-form") {
				t.Errorf("%s: save form is missing data-dirty-form: %s", name, tag)
			}
			if !strings.Contains(block, "data-dirty-submit") {
				t.Errorf("%s: save form is missing data-dirty-submit", name)
			}
		}
	}
}
