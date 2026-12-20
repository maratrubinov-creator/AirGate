package main

// Users are added to and removed from the running Xray through its local API, so
// that nobody else gets disconnected. Xray keeps the connections of a removed user
// open, therefore revoking access from someone who is connected still restarts it.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type userSet map[string]map[string]string // inbound tag -> user id -> user as JSON

// splitUsers separates the user lists from everything else in a config.
func splitUsers(config []byte) (rest []byte, users userSet, inbounds map[string]map[string]any) {
	var c map[string]any
	if json.Unmarshal(config, &c) != nil {
		return nil, nil, nil
	}
	users, inbounds = userSet{}, map[string]map[string]any{}
	list, _ := c["inbounds"].([]any)
	for _, v := range list {
		in, _ := v.(map[string]any)
		tag, _ := in["tag"].(string)
		settings, _ := in["settings"].(map[string]any)
		all, ok := settings["users"].([]any)
		if tag == "" || !ok {
			continue
		}
		full, _ := json.Marshal(in)
		var copied map[string]any
		json.Unmarshal(full, &copied)
		users[tag], inbounds[tag] = map[string]string{}, copied
		for _, u := range all {
			user, _ := u.(map[string]any)
			id, _ := user["email"].(string)
			b, _ := json.Marshal(user)
			users[tag][id] = string(b)
		}
		settings["users"] = []any{}
	}
	rest, _ = json.Marshal(c)
	return rest, users, inbounds
}

// differing lists the users of a that are missing or different in b.
func differing(a, b userSet) map[string][]string {
	out := map[string][]string{}
	for tag, users := range a {
		for id, u := range users {
			if b[tag][id] != u {
				out[tag] = append(out[tag], id)
			}
		}
		slices.Sort(out[tag])
	}
	return out
}

func xrayAPICall(command string, args ...string) ([]byte, error) {
	return exec.Command(xrayBin(), append([]string{"api", command, "--server=" + xrayAPI}, args...)...).Output()
}

// switchUsers applies a change of users to the running Xray. False means that
// Xray has to be restarted instead.
func switchUsers(dir string, old, next []byte) bool {
	oldRest, before, _ := splitUsers(old)
	newRest, after, inbounds := splitUsers(next)
	if oldRest == nil || !bytes.Equal(oldRest, newRest) {
		return false
	}
	removed, added := differing(before, after), differing(after, before)
	revoked := false
	for _, ids := range removed {
		revoked = revoked || len(ids) > 0
	}
	if revoked {
		out, err := xrayAPICall("statsonlineiplist", "-all")
		now := map[string]online{}
		if err != nil || parseXrayOnline(out, now) != nil {
			return false
		}
		for _, ids := range removed {
			for _, id := range ids {
				if now[id].VLESS > 0 {
					return false
				}
			}
		}
	}
	// Xray exits with success even when it refused, so its count is checked.
	for tag, ids := range removed {
		if len(ids) == 0 {
			continue
		}
		out, err := xrayAPICall("rmu", append([]string{"-tag=" + tag}, ids...)...)
		if err != nil || !strings.Contains(string(out), fmt.Sprintf("Removed %d user(s)", len(ids))) {
			return false
		}
	}
	for tag, ids := range added {
		if len(ids) == 0 {
			continue
		}
		var users []json.RawMessage
		for _, id := range ids {
			users = append(users, json.RawMessage(after[tag][id]))
		}
		in := inbounds[tag]
		in["settings"].(map[string]any)["users"] = users
		b, _ := json.Marshal(m{"inbounds": []any{in}})
		file := filepath.Join(dir, "xray.users.json")
		if os.WriteFile(file, b, 0o600) != nil {
			return false
		}
		out, err := xrayAPICall("adu", file)
		os.Remove(file)
		if err != nil || !strings.Contains(string(out), fmt.Sprintf("Added %d user(s)", len(ids))) {
			return false
		}
	}
	return true
}
