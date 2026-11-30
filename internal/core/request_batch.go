package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// checkedRequestEntries rejects stale/duplicate entries before any batch writes.
func (p *Project) checkedRequestEntries(entries []*RequestEntry) error {
	if p == nil || len(entries) == 0 {
		return configErrorf("no requests selected")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e == nil || e.Request == nil || p.Requests[e.Request.ID] != e || seen[e.Request.ID] {
			return configErrorf("invalid or duplicate request selection")
		}
		seen[e.Request.ID] = true
		_, digest, err := p.Store.Read(e.RelPath)
		if err != nil {
			return err
		}
		if e.BaselineDigest != "" && digest != e.BaselineDigest {
			return &ConflictError{Path: e.RelPath, Baseline: e.BaselineDigest, Disk: digest}
		}
	}
	return nil
}

// MoveRequests moves the whole selection or none; entry pointers and IDs stay stable.
func (p *Project) MoveRequests(entries []*RequestEntry, targetCollection string) error {
	if err := p.checkedRequestEntries(entries); err != nil {
		return err
	}
	target, err := sanitizeCollectionRel(targetCollection)
	if err != nil {
		return err
	}
	if !p.HasCollection(target) {
		return configErrorf("target folder %q does not exist", target)
	}
	cs := p.Store.NewChangeSet()
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = filepath.ToSlash(filepath.Join(collectionsDirOf(target), filepath.Base(e.RelPath)))
		if paths[i] != e.RelPath {
			cs.Move(e.RelPath, paths[i], e.BaselineDigest, nil)
		}
	}
	if _, err := cs.Apply(); err != nil {
		return err
	}
	for i, e := range entries {
		e.RelPath = paths[i]
		e.CollectionVars = p.collectionVarsFor(e.RelPath, p.colByDir)
	}
	p.rebuildTree()
	return nil
}

// DuplicateRequests copies saved requests beside their sources with fresh IDs.
// Reserve both identities and paths within this batch, not just against disk.
func (p *Project) DuplicateRequests(entries []*RequestEntry) ([]*RequestEntry, error) {
	if err := p.checkedRequestEntries(entries); err != nil {
		return nil, err
	}
	shadow := *p
	shadow.Requests = make(map[string]*RequestEntry, len(p.Requests)+len(entries))
	for id, e := range p.Requests {
		shadow.Requests[id] = e
	}
	paths := map[string]bool{}
	cs := p.Store.NewChangeSet()
	var copies []*RequestEntry
	for _, e := range entries {
		folder := filepath.ToSlash(filepath.Dir(e.RelPath))
		collection := ""
		if folder != "collections" {
			collection = strings.TrimPrefix(folder, "collections/")
		}
		req := *e.Request
		req.Name += " copy"
		id, rel := uniqueRequestIdentity(&shadow, collection, req.Name, "", e.Request.ID)
		rel = reserveRequestPath(p, rel, paths)
		req.ID = id
		data, err := p.EncodeRequest(&req)
		if err != nil {
			return nil, err
		}
		var independent Request
		if err := decodeStrict(data, &independent); err != nil {
			return nil, err
		}
		copied := &RequestEntry{Request: &independent, RelPath: rel, BaselineDigest: Digest(data), CollectionVars: p.collectionVarsFor(rel, p.colByDir)}
		shadow.Requests[id] = copied
		copies = append(copies, copied)
		cs.Create(rel, data)
	}
	if _, err := cs.Apply(); err != nil {
		return nil, err
	}
	for _, e := range copies {
		p.Requests[e.Request.ID] = e
		p.Order = append(p.Order, e.Request.ID)
	}
	p.rebuildTree()
	return copies, nil
}

func reserveRequestPath(p *Project, rel string, reserved map[string]bool) string {
	base := rel[:len(rel)-len(".request.yaml")]
	candidate := rel
	for i := 2; reserved[candidate] || p.Store.Exists(candidate); i++ {
		candidate = fmt.Sprintf("%s-%d.request.yaml", base, i)
	}
	reserved[candidate] = true
	return candidate
}

// RequestDeletion is a grouped, conflict-checked undo snapshot. Restore never
// overwrites a file created at a deleted path while the undo toast was open.
type RequestDeletion struct {
	project  *Project
	entries  []*RequestEntry
	contents [][]byte
	order    []string
}

func (p *Project) DeleteRequests(entries []*RequestEntry) (*RequestDeletion, error) {
	if err := p.checkedRequestEntries(entries); err != nil {
		return nil, err
	}
	d := &RequestDeletion{project: p, entries: slices.Clone(entries), order: slices.Clone(p.Order)}
	cs := p.Store.NewChangeSet()
	for _, e := range entries {
		content, _, err := p.Store.Read(e.RelPath)
		if err != nil {
			return nil, err
		}
		d.contents = append(d.contents, content)
		cs.Delete(e.RelPath, e.BaselineDigest)
	}
	if _, err := cs.Apply(); err != nil {
		return nil, err
	}
	for _, e := range entries {
		p.forgetRequest(e)
	}
	p.rebuildTree()
	return d, nil
}

func (d *RequestDeletion) Restore() error {
	p := d.project
	cs := p.Store.NewChangeSet()
	for i, e := range d.entries {
		if p.Requests[e.Request.ID] != nil {
			return configErrorf("request id %q already exists", e.Request.ID)
		}
		cs.Create(e.RelPath, d.contents[i])
	}
	if _, err := cs.Apply(); err != nil {
		return err
	}
	for i, e := range d.entries {
		e.BaselineDigest = Digest(d.contents[i])
		e.CollectionVars = p.collectionVarsFor(e.RelPath, p.colByDir)
		p.Requests[e.Request.ID] = e
	}
	order := make([]string, 0, len(p.Requests))
	for _, id := range d.order {
		if p.Requests[id] != nil {
			order = append(order, id)
		}
	}
	for _, id := range p.Order {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	p.Order = order
	p.rebuildTree()
	return nil
}
