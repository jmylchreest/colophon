package core

import "io/fs"

// AttachmentHeaders contains the explicit HTTP response overrides for one built file.
type AttachmentHeaders struct {
	ContentType        string `json:"content_type,omitempty"`
	ContentDisposition string `json:"content_disposition,omitempty"`
}

// DeliveryTree carries the metadata belonging to this publisher's routed files.
// Paths in Headers are relative to the tree, independently of its public URL.
type DeliveryTree struct {
	fs.FS
	Headers     map[string]AttachmentHeaders
	PublicPaths map[string]string
	PublicHosts map[string]string
	// Scope restricts incremental reconciliation during a partial publish.
	Scope func(string) bool
}

func Delivery(tree fs.FS) DeliveryTree {
	if d, ok := tree.(DeliveryTree); ok {
		return d
	}
	return DeliveryTree{FS: tree}
}

func (d DeliveryTree) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(d.FS, name) }
