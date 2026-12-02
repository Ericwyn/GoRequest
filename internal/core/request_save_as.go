package core

import "strings"

// SaveRequestAs writes an independent editor snapshot without touching the source.
// A create-only changeset protects existing files, including concurrent creates.
func (p *Project) SaveRequestAs(snapshot *Request, collection, name string) (*RequestEntry, error) {
	if snapshot == nil || strings.TrimSpace(name) == "" {
		return nil, configErrorf("request name is required")
	}
	collection, err := sanitizeCollectionRel(collection)
	if err != nil {
		return nil, err
	}
	req := *snapshot
	req.Name = strings.TrimSpace(name)
	id, rel := uniqueRequestIdentity(p, collection, req.Name, "", snapshot.ID)
	req.ID = id
	data, err := p.EncodeRequest(&req)
	if err != nil {
		return nil, err
	}
	var independent Request
	if err := decodeStrict(data, &independent); err != nil {
		return nil, err
	}
	cs := p.Store.NewChangeSet()
	cs.Create(rel, data)
	if _, err := cs.Apply(); err != nil {
		return nil, err
	}
	entry := &RequestEntry{Request: &independent, RelPath: rel, BaselineDigest: Digest(data), CollectionVars: p.collectionVarsFor(rel, p.colByDir)}
	p.Requests[id] = entry
	p.Order = append(p.Order, id)
	p.rebuildTree()
	return entry, nil
}
