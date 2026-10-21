package gitrun

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"barista/internal/output"
)

const maxCommitList = 20

func remoteRefs(ctx context.Context, dir string) (map[string]string, error) {
	out, err := run(ctx, dir, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			refs[fields[0]] = fields[1]
		}
	}
	return refs, nil
}

func diffRemoteRefs(before, after map[string]string) []output.RefUpdate {
	updates := []output.RefUpdate{}
	for ref, newOID := range after {
		display := strings.TrimPrefix(ref, "refs/remotes/")
		oldOID, ok := before[ref]
		switch {
		case !ok:
			updates = append(updates, output.RefUpdate{Ref: display, Kind: output.RefNew, New: newOID})
		case oldOID != newOID:
			updates = append(updates, output.RefUpdate{Ref: display, Kind: output.RefUpdated, Old: oldOID, New: newOID})
		}
	}
	for ref, oldOID := range before {
		if _, ok := after[ref]; !ok {
			display := strings.TrimPrefix(ref, "refs/remotes/")
			updates = append(updates, output.RefUpdate{Ref: display, Kind: output.RefDeleted, Old: oldOID})
		}
	}
	sort.Slice(updates, func(i, j int) bool { return updates[i].Ref < updates[j].Ref })
	return updates
}

func headOID(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func countCommits(ctx context.Context, dir, oldOID, newOID string) (int, error) {
	out, err := run(ctx, dir, "rev-list", "--count", oldOID+".."+newOID)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

func commitSubjects(ctx context.Context, dir, oldOID, newOID string) ([]string, error) {
	out, err := run(ctx, dir, "log", "--format=%h %s", "--max-count="+strconv.Itoa(maxCommitList), oldOID+".."+newOID)
	if err != nil {
		return nil, err
	}
	list := []string{}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			list = append(list, line)
		}
	}
	return list, nil
}
