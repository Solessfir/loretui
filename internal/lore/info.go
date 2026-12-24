package lore

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FileInfo is what `lore file info` knows about one file.
type FileInfo struct {
	Size      int64 `json:"size"`      // in the current revision
	LocalSize int64 `json:"localSize"` // on disk
	Added     bool  `json:"flagAdded"`
	Deleted   bool  `json:"flagDeleted"`
}

// RepositoryInfo describes the repository on its server.
type RepositoryInfo struct {
	RemoteURL     string `json:"remoteUrl"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	DefaultBranch string `json:"defaultBranchName"`
	Creator       string `json:"creator"`
	Created       int64  `json:"created"` // epoch milliseconds
}

// RevisionFile is one file changed by a revision.
type RevisionFile struct {
	Status byte
	Path   string
	Size   int64
}

// decodeEvents runs a command and decodes the data of every event named tag.
func decodeEvents[T any](r Runner, tag string, args ...string) ([]T, error) {
	res, err := runChecked(r, args...)
	if err != nil {
		return nil, err
	}
	events, err := parseEvents(res.Stdout)
	if err != nil {
		return nil, fmt.Errorf("lore %s: %w", strings.Join(args, " "), err)
	}
	var found []T
	for _, e := range events {
		if e.TagName != tag {
			continue
		}
		var data T
		if err := json.Unmarshal(e.Data, &data); err != nil {
			return nil, fmt.Errorf("parsing %s event: %w", tag, err)
		}
		found = append(found, data)
	}
	return found, nil
}

func first[T any](found []T, err error, what string) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(found) == 0 {
		return zero, fmt.Errorf("lore reported no %s", what)
	}
	return found[0], nil
}

func GetFileInfo(r Runner, path string) (FileInfo, error) {
	found, err := decodeEvents[FileInfo](r, "fileInfo", "file", "info", "--", path)
	return first(found, err, "file info")
}

func GetRepositoryInfo(r Runner) (RepositoryInfo, error) {
	found, err := decodeEvents[RepositoryInfo](r, "repositoryData", "repository", "info")
	return first(found, err, "repository info")
}

// Version returns the CLI's version line, or "" when it cannot be read.
func Version(r Runner) string {
	res, err := r.Run("--version")
	if err != nil || res.ExitCode != 0 {
		return ""
	}
	return strings.TrimSpace(res.Stdout)
}

// RevisionFiles lists the files a revision changed. Unlike DiffRevision it also
// works for the first revision, which has no parent to diff against.
func RevisionFiles(r Runner, revision string) ([]RevisionFile, error) {
	type delta struct {
		Path   string `json:"path"`
		Size   int64  `json:"size"`
		Action string `json:"action"`
		Modify bool   `json:"flagModify"`
		File   bool   `json:"flagFile"`
	}
	found, err := decodeEvents[delta](r, "revisionInfoDelta", "revision", "info", revision, "--delta")
	if err != nil {
		return nil, err
	}
	var files []RevisionFile
	for _, d := range found {
		if d.File {
			files = append(files, RevisionFile{Status: fileActionDisplayByte(d.Action, d.Modify), Path: d.Path, Size: d.Size})
		}
	}
	return files, nil
}
