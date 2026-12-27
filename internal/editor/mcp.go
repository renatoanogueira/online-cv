package editor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/renatoanogueira/online-cv/internal/content"
)

// MCP serves Claude over stdio (JSON-RPC, one message per line) with the same
// rules as the screen. There is no commit or publish tool.
func MCP(dir string, in io.Reader, out io.Writer) error {
	env := Env{Dir: dir}
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 64<<10), limit)
	enc := json.NewEncoder(out)
	for lines.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				ProtocolVersion string          `json:"protocolVersion"`
				Name            string          `json:"name"`
				Arguments       json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		response := map[string]any{"jsonrpc": "2.0"}
		if err := json.Unmarshal(lines.Bytes(), &m); err != nil {
			response["id"], response["error"] = nil, map[string]any{"code": -32700, "message": "invalid JSON"}
		} else if m.ID == nil {
			continue // notification: no answer
		} else {
			response["id"] = m.ID
			switch m.Method {
			case "initialize":
				version := m.Params.ProtocolVersion
				if version == "" {
					version = "2025-06-18"
				}
				response["result"] = map[string]any{
					"protocolVersion": version,
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "resume", "version": "1"},
					"instructions":    instructions(env),
				}
			case "ping":
				response["result"] = map[string]any{}
			case "tools/list":
				response["result"] = map[string]any{"tools": env.tools()}
			case "tools/call":
				text, err := call(env, m.Params.Name, m.Params.Arguments)
				if err != nil {
					text = err.Error()
				}
				response["result"] = map[string]any{
					"content": []any{map[string]any{"type": "text", "text": text}},
					"isError": err != nil,
				}
			default:
				response["error"] = map[string]any{"code": -32601, "message": "unknown method"}
			}
		}
		if err := enc.Encode(response); err != nil {
			return err
		}
	}
	return lines.Err()
}

var sections = []string{"links", "skills", "experience", "certifications", "education", "languages"}

func tool(name, description string, required []string, fields map[string]any) map[string]any {
	if fields == nil {
		fields = map[string]any{}
	}
	return map[string]any{"name": name, "description": description, "inputSchema": map[string]any{
		"type": "object", "properties": fields, "required": append([]string{}, required...), "additionalProperties": false,
	}}
}

var (
	sectionField  = map[string]any{"type": "string", "enum": sections}
	idField       = map[string]any{"type": "string"}
	languageField = map[string]any{"type": "string", "enum": content.Codes, "description": "Defaults to en."}
)

var baseTools = []any{
	tool("read_resume", "Reads the whole résumé, with the languages side by side and the id of each block. The phone number only comes when it is published; otherwise, phone.on_file says whether there is one.", nil, nil),
	tool("save_block", "Changes the block with the given id, or creates a new block when the id is empty or absent. Only the fields sent change; inside a translatable field, only the languages sent, and a language's list is replaced as a whole. A new block needs every required field in every language. The shape of each section is in block. Change only what the owner asked and do not invent facts.",
		[]string{"section", "block"}, map[string]any{"section": sectionField, "block": blockSchema()}),
	tool("remove_block", "Removes a block, in all languages.", []string{"section", "id"},
		map[string]any{"section": sectionField, "id": idField}),
	tool("move_block", "Changes the position of a block (1 is the first). Jobs go from most recent to oldest.", []string{"section", "id", "position"},
		map[string]any{"section": sectionField, "id": idField, "position": map[string]any{"type": "integer", "minimum": 1}}),
	tool("save_fields", "Changes the fields outside blocks. Only what is sent changes.", []string{"fields"},
		map[string]any{"fields": fieldsSchema()}),
}

// strict refuses an unknown field: a wrong name is not silently lost.
func strict(data []byte, target any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

type arguments struct {
	Section  string          `json:"section"`
	ID       string          `json:"id"`
	Position int             `json:"position"`
	Block    json.RawMessage `json:"block"`
	Fields   json.RawMessage `json:"fields"`
	Version  string          `json:"version"`
	Name     string          `json:"name"`
	Language string          `json:"language"`
	Source   string          `json:"source"`
	Format   string          `json:"format"`
}

// Env says where the files are. History and Queue only exist on the server;
// without them there is no undo or publish tool.
type Env struct {
	Dir, History, Queue string
}

func (e Env) record(author string) Record { return Record{Dir: e.History, Author: author} }

func (e Env) tools() []any {
	list := slices.Clone(baseTools)
	sources, description := []string{"saved"}, "The full résumé as running text, in the order a recruiter reads it, in one language. Use it to check content, order and dates. It does not show page breaks or spacing."
	if e.Queue != "" {
		sources = append(sources, "published")
		description += " source: saved (default) or published (what is online), to compare and find regressions."
		list = append(list, tool("view_pdf_text", "The text extracted from the full PDFs that are online, with pages separated: it shows what a recruitment system reads, including glued words and where pages break. The extractor joins a word broken at a line-end hyphen (e-commerce may come out as ecommerce): that is not an error in the résumé. It only exists after a publication.", nil,
			map[string]any{"language": languageField, "format": map[string]any{"type": "string", "enum": []string{"ats", "visual"}, "description": "Defaults to ats (for recruitment systems)."}}))
	}
	list = append(list, tool("view_text", description, nil,
		map[string]any{"language": languageField, "source": map[string]any{"type": "string", "enum": sources}}))
	if e.History != "" {
		list = append(list,
			tool("history", "Lists the kept versions of the résumé, newest first.", nil, nil),
			tool("restore", "Takes the content back to a version in the history (does not publish).", []string{"name"},
				map[string]any{"name": map[string]any{"type": "string"}}))
	}
	if e.Queue != "" {
		list = append(list,
			tool("view_changes", "Shows what changed compared with what is published, and the version to pass to publish.", nil, nil),
			tool("publish", "Puts the saved content online. Use only when the owner asks, after showing them the result of view_changes; pass the version that came from there.", []string{"version"},
				map[string]any{"version": map[string]any{"type": "string"}}),
			tool("publish_status", "Says whether the publication is queued, building, online or failed.", nil, nil))
	}
	return list
}

// asJSON is the text of answers that are data.
func asJSON(v any) (string, error) {
	data, err := json.MarshalIndent(v, "", " ")
	return string(data), err
}

// publishing serves the tools that do not touch blocks.
func publishing(env Env, name string, a arguments) (string, bool, error) {
	switch {
	case name == "view_text":
		text, err := viewText(env, a)
		return text, true, err
	case name == "view_pdf_text" && env.Queue != "":
		text, err := viewPDFText(env.Queue, a)
		return text, true, err
	case name == "history" && env.History != "":
		list, err := History(env.History)
		if err != nil {
			return "", true, err
		}
		text, err := asJSON(list[:min(30, len(list))])
		return text, true, err
	case name == "restore" && env.History != "":
		if err := Restore(env.Dir, a.Name, env.record("claude")); err != nil {
			return "", true, err
		}
		return "version restored in the content (nothing was published)", true, nil
	case name == "view_changes" && env.Queue != "":
		version, list, err := Changes(env.Dir, env.Queue)
		if err != nil {
			return "", true, err
		}
		if err := hidePhone(env, list); err != nil {
			return "", true, err
		}
		text, err := asJSON(map[string]any{"version": version, "changes": list})
		return text, true, err
	case name == "publish" && env.Queue != "":
		if err := Publish(env.Dir, env.Queue, a.Version, "claude"); err != nil {
			return "", true, err
		}
		return "publication request queued; check with publish_status", true, nil
	case name == "publish_status" && env.Queue != "":
		s, err := ReadStatus(env.Queue)
		if err != nil {
			return "", true, err
		}
		text, err := asJSON(s)
		return text, true, err
	}
	return "", false, nil
}

func call(env Env, name string, raw json.RawMessage) (string, error) {
	dir := env.Dir
	var a arguments
	if len(raw) > 0 {
		if err := strict(raw, &a); err != nil {
			return "", err
		}
	}
	if text, served, err := publishing(env, name, a); served {
		return text, err
	}
	version, err := Version(dir)
	if err != nil {
		return "", err
	}
	d, codes, err := Read(dir)
	if err != nil {
		return "", err
	}
	switch name {
	case "read_resume":
		data, err := json.MarshalIndent(map[string]any{"languages": codes, "document": forReading(d)}, "", " ")
		return string(data), err
	case "save_fields":
		c := struct {
			Name     *string `json:"name"`
			Email    *string `json:"email"`
			Updated  *string `json:"updated"`
			Title    Text    `json:"title"`
			Location Text    `json:"location"`
			Profile  Text    `json:"profile"`
			// filled with the current one: a partial send does not erase the rest
			Phone *content.Phone `json:"phone"`
		}{}
		// the maps come filled: the send only swaps the languages it brings
		c.Title, c.Location, c.Profile = copyText(d.Title), copyText(d.Location), copyText(d.Profile)
		phone := d.Phone
		c.Phone = &phone
		if err := strict(a.Fields, &c); err != nil {
			return "", err
		}
		if c.Phone != nil {
			d.Phone = *c.Phone
		}
		for target, value := range map[*string]*string{&d.Name: c.Name, &d.Email: c.Email, &d.Updated: c.Updated} {
			if value != nil {
				*target = *value
			}
		}
		d.Title, d.Location, d.Profile = c.Title, c.Location, c.Profile
	case "save_block", "remove_block", "move_block":
		if !slices.Contains(sections, a.Section) {
			return "", fmt.Errorf("section must be one of %v", sections)
		}
		if err := inSection(&d, name, a); err != nil {
			return "", err
		}
	default:
		return "", errors.New("unknown tool")
	}
	warnings, err := SaveWith(dir, d, version, env.record("claude"))
	if err != nil {
		return "", err
	}
	text := "saved (nothing was published)"
	if after, err := Version(dir); err == nil && after == version {
		text = "nothing changed: the values were already these"
	}
	for _, warning := range warnings {
		text += "\ncheck the translation: " + warning
	}
	return text, nil
}

func copyText(t Text) Text {
	c := Text{}
	for k, v := range t {
		c[k] = v
	}
	return c
}

func inSection(d *Document, operation string, a arguments) error {
	switch a.Section {
	case "links":
		return change(&d.Links, operation, a, func(x *content.Link) string { return x.ID }, nil)
	case "skills":
		return change(&d.Skills, operation, a, func(x *Skill) string { return x.ID }, nil)
	case "experience":
		return change(&d.Experience, operation, a, func(x *Job) string { return x.ID }, placeOf)
	case "certifications":
		return change(&d.Certifications, operation, a, func(x *Certification) string { return x.ID }, nil)
	case "education":
		return change(&d.Education, operation, a, func(x *Education) string { return x.ID }, nil)
	default:
		return change(&d.Languages, operation, a, func(x *Language) string { return x.ID }, nil)
	}
}

// placeOf is where a new job goes: before the first one that ended earlier.
func placeOf(list []Job, fresh Job) int {
	for i := range list {
		if inOrder([]Job{fresh, list[i]}) == nil {
			return i
		}
	}
	return len(list)
}

func change[T any](list *[]T, operation string, a arguments, id func(*T) string, where func([]T, T) int) error {
	wanted := a.ID
	if operation == "save_block" {
		var only struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(a.Block, &only); err != nil {
			return errors.New("block must be an object")
		}
		wanted = only.ID
	}
	i := slices.IndexFunc(*list, func(x T) bool { return wanted != "" && id(&x) == wanted })
	if i < 0 && (operation != "save_block" || wanted != "") {
		return fmt.Errorf("there is no block %q in %s", wanted, a.Section)
	}
	if operation == "move_block" && a.Position < 1 {
		return errors.New("position is required, starting at 1")
	}
	switch operation {
	case "save_block":
		var x T
		if i >= 0 {
			x = (*list)[i]
		}
		if err := strict(a.Block, &x); err != nil {
			return err
		}
		switch {
		case i >= 0:
			(*list)[i] = x
		case where != nil:
			*list = slices.Insert(*list, where(*list, x), x)
		default:
			*list = append(*list, x)
		}
	case "remove_block":
		*list = slices.Delete(*list, i, i+1)
	case "move_block":
		x := (*list)[i]
		*list = slices.Delete(*list, i, i+1)
		*list = slices.Insert(*list, max(0, min(a.Position-1, len(*list))), x)
	}
	return nil
}
