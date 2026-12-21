package cloudsync

import (
	"sort"

	"rxssh/internal/servers"
)

// merge compares each profile (including deletions) with the last common
// version known to this device.
func merge(local, cloud servers.SyncProfiles, base baseline, resolution string) (servers.SyncProfiles, []string) {
	ids := make(map[string]bool, len(local)+len(cloud))
	for id := range local {
		ids[id] = true
	}
	for id := range cloud {
		ids[id] = true
	}
	out := make(servers.SyncProfiles, len(ids))
	var conflicts []string
	for id := range ids {
		l, hasLocal := local[id]
		c, hasCloud := cloud[id]
		ld, cd := "", ""
		if hasLocal {
			ld = digest(l)
		}
		if hasCloud {
			cd = digest(c)
		}
		common := base[id]
		switch {
		case ld == cd || cd == common:
			if hasLocal {
				out[id] = l
			}
		case ld == common:
			if hasCloud {
				out[id] = c
			}
		default:
			switch resolution {
			case "local":
				if hasLocal {
					out[id] = l
				}
			case "cloud":
				if hasCloud {
					out[id] = c
				}
			default:
				name := l.Name
				if !hasLocal {
					name = c.Name
				}
				conflicts = append(conflicts, name)
			}
		}
	}
	sort.Strings(conflicts)
	// A deleted jump host is cleared just as SQLite clears its local FK.
	for id, p := range out {
		if _, ok := out[p.Jump]; p.Jump != "" && !ok {
			p.Jump = ""
			out[id] = p
		}
	}
	return out, conflicts
}
