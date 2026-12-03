package selfupdate

// Stage is one of the steps Install goes through. They run in the order of the
// constants below.
type Stage string

// The values a Stage takes.
const (
	// StageDownload fetches the release archive and its checksums.
	StageDownload Stage = "download"
	// StageVerify checks the archive against the checksums.
	StageVerify Stage = "verify"
	// StageInstall unpacks the binary, tries it and puts it in place.
	StageInstall Stage = "install"
)

// Progress reports where an Install has got to. Each stage is reported when it
// starts and again, with Done set, when it succeeds; a stage that fails is not
// reported again. StageDownload is also reported as bytes arrive.
type Progress struct {
	Stage Stage
	Done  bool
	// Archive is the name of the release archive.
	Archive string
	// Received counts the bytes of the archive downloaded so far.
	Received int64
	// Total is the size of the archive, or 0 when the server does not say.
	Total int64
	// Checksum is the SHA-256 of the archive, set when StageVerify is done.
	Checksum string
}

// byteCounter is a writer that only counts what is written to it, reporting
// the running total each time.
type byteCounter struct {
	received, total int64
	report          func(received, total int64)
}

// Write implements io.Writer.
func (c *byteCounter) Write(p []byte) (int, error) {
	c.received += int64(len(p))
	c.report(c.received, c.total)
	return len(p), nil
}
