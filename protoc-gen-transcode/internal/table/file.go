package table

// file.go is what a renderer returns: a file name and its bytes.

// File is one generated file.
type File struct {
	// Name is the output path, with the renderer's directory prefix applied.
	Name string

	// Content is the file's bytes.
	Content []byte
}
