package flywheel

import (
	"fmt"
	"path"
)

// DoctorToolroomWarnings is the Tool room drift check of `flywheel doctor` (rule
// R4): one warning per install whose tree no longer matches the hash it was
// installed at, whether it was edited (drifted) or removed (missing). It reads
// ToolStatus of dir, so a repo with no tool events or no ledger gives nil.
func DoctorToolroomWarnings(dir string) []string {
	items, err := ToolStatus(dir)
	if err != nil {
		return []string{fmt.Sprintf("toolroom: status not read: %v", err)}
	}
	var out []string
	for _, item := range items {
		for _, inst := range item.Installs {
			if !inst.Drift {
				continue
			}
			base := path.Base(inst.Dest)
			if inst.Current == "" {
				out = append(out, fmt.Sprintf(
					"toolroom: %s is missing: installed %s; reinstall it with flywheel toolroom install %s --as %s",
					inst.Dest, toolShort(inst.SHA256), item.Key, base))
				continue
			}
			out = append(out, fmt.Sprintf(
				"toolroom: %s drifted: installed %s, now %s; reinstall it with flywheel toolroom install %s --as %s --replace, or vet and approve the edited tree",
				inst.Dest, toolShort(inst.SHA256), toolShort(inst.Current), item.Key, base))
		}
	}
	return out
}
