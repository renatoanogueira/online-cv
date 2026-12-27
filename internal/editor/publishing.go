package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/renatoanogueira/online-cv/internal/site"
)

// Publishing goes through a folder (the queue), because whoever builds has no
// network:
//
//	queue/request/     request.json and, in content/, the reviewed version
//	queue/building/    the same, while the generator works
//	queue/published/   the content that is online
//	queue/texts.json   the text of the full PDFs that are online
//	queue/status.json  how the last publication went

// States of a publication.
const (
	stateNever    = "never"
	stateQueued   = "queued"
	stateBuilding = "building"
	stateOnline   = "online"
	stateFailed   = "failed"
)

// Status is what the screen and Claude show about publishing.
type Status struct {
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Author  string `json:"author,omitempty"`
	When    string `json:"when,omitempty"`
	Error   string `json:"error,omitempty"`
	Warning string `json:"warning,omitempty"` // published, but something is missing
}

type request struct {
	Version string `json:"version"`
	Author  string `json:"author"`
}

// request.json stays outside content/, which is what the privacy check scans:
// the version hash may look like a phone number
const (
	requestFile = "request.json"
	contentDir  = "content"
	statusFile  = "status.json"
)

// ReadStatus says where the publication stands.
func ReadStatus(queue string) (Status, error) {
	for _, step := range []struct{ dir, state string }{{"request", stateQueued}, {"building", stateBuilding}} {
		if a, err := readRequest(filepath.Join(queue, step.dir)); err == nil {
			return Status{State: step.state, Version: a.Version, Author: a.Author}, nil
		}
	}
	data, err := os.ReadFile(filepath.Join(queue, statusFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Status{State: stateNever}, nil
	} else if err != nil {
		return Status{}, err
	}
	var s Status
	return s, json.Unmarshal(data, &s)
}

func readRequest(dir string) (request, error) {
	var a request
	data, err := os.ReadFile(filepath.Join(dir, requestFile))
	if err != nil {
		return a, err
	}
	return a, json.Unmarshal(data, &a)
}

// Changes says what will be different if published now, and the version that
// refers to: it is the one Publish asks for.
func Changes(dir, queue string) (string, []Change, error) {
	version, err := Version(dir)
	if err != nil {
		return "", nil, err
	}
	after, _, err := Read(dir)
	if err != nil {
		return "", nil, err
	}
	var before Document
	published := filepath.Join(queue, "published")
	if _, err := os.Stat(published); err == nil {
		if before, _, err = Read(published); err != nil {
			return "", nil, err
		}
	}
	list, err := changes(before, after)
	return version, list, err
}

// Publish queues the reviewed version. It refuses if the content changed after
// it was seen.
func Publish(dir, queue, version, author string) error {
	unlock, err := lock(dir)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := Version(dir)
	if err != nil {
		return err
	}
	if version != current {
		return ErrChanged
	}
	s, err := ReadStatus(queue)
	if err != nil {
		return err
	}
	if s.State == stateQueued || s.State == stateBuilding {
		return errors.New("a publication is already in progress")
	}
	tmp := filepath.Join(queue, ".new-request")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := copyContent(dir, filepath.Join(tmp, contentDir)); err != nil {
		return err
	}
	data, err := json.Marshal(request{Version: version, Author: author})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, requestFile), data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(queue, "request"))
}

// extractTexts is replaced in tests, to simulate the failure.
var extractTexts = keepTexts

// HandleQueue builds what is in the queue. With no request it does nothing. A
// build failure goes into the status, and what is online does not change.
func HandleQueue(queue, target string) error {
	building := filepath.Join(queue, "building")
	// a leftover of an interrupted generator is redone
	if _, err := os.Stat(building); errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(filepath.Join(queue, "request"), building); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
	}
	a, err := readRequest(building)
	if err != nil {
		return errors.Join(err, os.RemoveAll(building))
	}
	s := Status{State: stateOnline, Version: a.Version, Author: a.Author}
	source := filepath.Join(building, contentDir)
	failure := site.Build(source, target)
	if failure == nil {
		if err := keepPublished(source, filepath.Join(queue, "published")); err != nil {
			failure = fmt.Errorf("the new site is online, but what was published could not be recorded: %w", err)
			// the kept text is from the previous version
			if err := os.Remove(filepath.Join(queue, textsName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				failure = errors.Join(failure, err)
			}
		}
	}
	// without the text the publication counts anyway: only the review lacks it
	var noTexts error
	if failure == nil {
		if noTexts = extractTexts(queue, a.Version, source, target); noTexts != nil {
			s.Warning = "published, but without the PDF text for review: " + noTexts.Error()
		}
	}
	if failure != nil {
		s.State, s.Error = stateFailed, failure.Error()
	}
	s.When = time.Now().UTC().Format(time.RFC3339)
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := filepath.Join(queue, ".new-status")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	// status first: while "building" exists, it is the one that counts
	if err := os.Rename(tmp, filepath.Join(queue, statusFile)); err != nil {
		return err
	}
	if err := os.RemoveAll(building); err != nil {
		return err
	}
	if failure != nil {
		return fmt.Errorf("publication failed: %w", failure)
	}
	if noTexts != nil {
		return fmt.Errorf("published, but without the PDF text for review: %w", noTexts)
	}
	return nil
}

// keepPublished swaps the copy of what is online, without a long gap without it.
func keepPublished(source, published string) error {
	fresh := published + ".new"
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	if err := copyContent(source, fresh); err != nil {
		return err
	}
	if err := os.RemoveAll(published); err != nil {
		return err
	}
	return os.Rename(fresh, published)
}
