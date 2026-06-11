package chunker

import "strings"

// Chunk is one output piece with its sequential index.
type Chunk struct {
	Index int
	Text  string
}

// Options configures chunk sizing (measured in runes).
type Options struct {
	MaxSize int // max chunk size
	Overlap int // overlap between window-split pieces
}

// Chunker splits text on structural boundaries before falling back to a
// size-bounded sliding window. Fenced code blocks are never split.
type Chunker struct {
	opts Options
}

func New(o Options) *Chunker {
	if o.MaxSize <= 0 {
		o.MaxSize = 512
	}
	if o.Overlap < 0 || o.Overlap >= o.MaxSize {
		o.Overlap = 0
	}
	return &Chunker{opts: o}
}

type seg struct {
	text   string
	code   bool
	header bool
}

// segment breaks text into structural segments: fenced code (atomic),
// markdown header+body, and blank-line-separated paragraphs.
func segment(text string) []seg {
	lines := strings.Split(text, "\n")
	var segs []seg
	var para []string

	flushPara := func() {
		if len(para) > 0 {
			s := strings.Join(para, "\n")
			if strings.TrimSpace(s) != "" {
				segs = append(segs, seg{text: s})
			}
			para = nil
		}
	}

	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(trimmed, "```"):
			flushPara()
			code := []string{line}
			i++
			for i < len(lines) {
				code = append(code, lines[i])
				closed := strings.HasPrefix(strings.TrimSpace(lines[i]), "```")
				i++
				if closed {
					break
				}
			}
			segs = append(segs, seg{text: strings.Join(code, "\n"), code: true})

		case trimmed == "":
			flushPara()
			i++

		case strings.HasPrefix(trimmed, "#"):
			flushPara()
			hdr := line
			i++
			var body []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") {
					break
				}
				body = append(body, lines[i])
				i++
			}
			if len(body) > 0 {
				hdr += "\n" + strings.Join(body, "\n")
			}
			segs = append(segs, seg{text: hdr, header: true})

		default:
			para = append(para, line)
			i++
		}
	}
	flushPara()
	return segs
}

// Chunk produces the final chunk list.
func (c *Chunker) Chunk(text string) []Chunk {
	segs := segment(text)
	var chunks []Chunk
	var buf string

	flush := func() {
		if strings.TrimSpace(buf) != "" {
			chunks = append(chunks, Chunk{Text: buf})
		}
		buf = ""
	}

	for _, sg := range segs {
		runeLen := len([]rune(sg.text))

		switch {
		case sg.code:
			// keep whole, even if it exceeds MaxSize
			flush()
			chunks = append(chunks, Chunk{Text: sg.text})

		case sg.header:
			flush()
			buf = sg.text

		case runeLen > c.opts.MaxSize:
			flush()
			for _, piece := range windowSplit([]rune(sg.text), c.opts.MaxSize, c.opts.Overlap) {
				chunks = append(chunks, Chunk{Text: piece})
			}

		default:
			if buf == "" {
				buf = sg.text
			} else if len([]rune(buf))+2+runeLen <= c.opts.MaxSize {
				buf = buf + "\n\n" + sg.text
			} else {
				flush()
				buf = sg.text
			}
		}
	}
	flush()

	for i := range chunks {
		chunks[i].Index = i
	}
	return chunks
}

// windowSplit slices r into overlapping windows of at most maxSize runes,
// advancing by (maxSize - overlap) each step.
func windowSplit(r []rune, maxSize, overlap int) []string {
	step := maxSize - overlap
	if step < 1 {
		step = maxSize
	}
	var out []string
	for start := 0; start < len(r); start += step {
		end := start + maxSize
		if end > len(r) {
			end = len(r)
		}
		out = append(out, string(r[start:end]))
		if end == len(r) {
			break
		}
	}
	return out
}
