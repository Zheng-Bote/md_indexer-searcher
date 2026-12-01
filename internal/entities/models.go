// SPDX-License-Identifier: Apache-2.0

package entities

import "time"

type Document struct {
	ID               string
	Path             string
	Title            string
	Content          string
	Hash             string
	ModifiedAt       time.Time
	IndexedAt        time.Time
	Sections         []Section
	Links            []Link
	Tags             []string
	Metadata         map[string]interface{}
	IsEntity         bool
	EntityType       string
	EntityName       string
	EntityProperties map[string]string
	EntityRelations  []EntityRelation
	// Markdown is the original file content, served by the document viewer.
	Markdown string `json:"-"`
	// HasMarkdown reports whether the stored index row already contains Markdown (set by GetDocumentByPath).
	HasMarkdown bool `json:"-"`
}
type Section struct {
	ID         string
	DocumentID string
	Heading    string
	Level      int
	Content    string
}
type Link struct {
	SourceDocID string
	TargetDocID string
}
type SearchResult struct {
	DocumentID string          `json:"document_id"`
	Path       string          `json:"path"`
	Title      string          `json:"title"`
	Snippet    string          `json:"snippet"`
	Rank       float64         `json:"rank"`
	Source     *DocumentSource `json:"source,omitempty"`
}

// DocumentView is an indexed document with its original Markdown and resolved outgoing wikilinks.
type DocumentView struct {
	ID       string          `json:"id"`
	Path     string          `json:"path"`
	Title    string          `json:"title"`
	Markdown string          `json:"markdown"`
	Links    []ResolvedLink  `json:"links"`
	Source   *DocumentSource `json:"source,omitempty"`
}

// DocumentSource is the original file (PDF, EPUB, ...) or URL a Markdown document was converted from,
// declared by its `source` frontmatter attribute.
type DocumentSource struct {
	// Raw is the frontmatter value as written.
	Raw string `json:"raw"`
	// Name is the file name (or the URL) shown to the user.
	Name string `json:"name"`
	// Path is the absolute local path, resolved relative to the Markdown file's folder.
	Path string `json:"path,omitempty"`
	// URL is set instead of Path for http(s) sources.
	URL string `json:"url,omitempty"`
	// Exists reports whether Path is an existing regular file; always true for URLs.
	Exists bool `json:"exists"`
	// Openable reports whether a client may hand the source to the OS default application.
	Openable bool `json:"openable"`
}

// ResolvedLink maps a normalized wikilink target to the document it resolves to in the current vault.
type ResolvedLink struct {
	Target string `json:"target"`
	Path   string `json:"path"`
}

type Entity struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Name       string            `json:"name"`
	Properties map[string]string `json:"properties"`
}

type EntityRelation struct {
	SourceID string `json:"source_id"`
	TargetID string `json:"target_id"`
	Type     string `json:"type"`
}

type GraphNode struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type GraphEdge struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Relation string `json:"relation"`
}

// VaultStats summarizes the indexed content and vector embedding coverage of a vault.
// FolderCount is a vault folder and the number of documents below it (all levels).
type FolderCount struct {
	// Path is relative to the vault, with '/' separators.
	Path      string `json:"path"`
	Documents int    `json:"documents"`
}

// TagCount is a tag and the number of documents carrying it.
type TagCount struct {
	Name      string `json:"name"`
	Documents int    `json:"documents"`
}

type VaultStats struct {
	Documents        int    `json:"documents"`
	Sections         int    `json:"sections"`
	Entities         int    `json:"entities"`
	Links            int    `json:"links"`
	EmbeddedSections int    `json:"embedded_sections"`
	EmbeddingModel   string `json:"embedding_model,omitempty"`
}
