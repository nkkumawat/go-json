package fastjson

import (
	"bytes"
	"io"
)

// An Encoder writes JSON values to an output stream. It reuses its internal
// buffer between calls, so a long-lived Encoder does not allocate per value.
// An Encoder is not safe for concurrent use.
type Encoder struct {
	w              io.Writer
	opts           Options
	prefix, indent string
	buf, ibuf      []byte
	err            error
}

// NewEncoder returns a new encoder that writes to w.
func NewEncoder(w io.Writer) *Encoder { return &Encoder{w: w} }

// SetEscapeHTML specifies whether <, > and & are escaped (default true).
func (enc *Encoder) SetEscapeHTML(on bool) { enc.opts.NoEscapeHTML = !on }

// SetSortMapKeys specifies whether map keys are sorted (default true).
func (enc *Encoder) SetSortMapKeys(on bool) { enc.opts.UnsortedMapKeys = !on }

// SetIndent instructs the encoder to format each value as if by Indent.
func (enc *Encoder) SetIndent(prefix, indent string) { enc.prefix, enc.indent = prefix, indent }

// Encode writes the JSON encoding of v to the stream, followed by a newline.
func (enc *Encoder) Encode(v any) error {
	if enc.err != nil {
		return enc.err
	}
	b, err := enc.opts.AppendMarshal(enc.buf[:0], v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	enc.buf = b
	if enc.prefix != "" || enc.indent != "" {
		if b, err = AppendIndent(enc.ibuf[:0], b, enc.prefix, enc.indent); err != nil {
			return err
		}
		enc.ibuf = b
	}
	if _, err = enc.w.Write(b); err != nil {
		enc.err = err
	}
	if cap(enc.buf) > maxPooledBuf {
		enc.buf = nil
	}
	if cap(enc.ibuf) > maxPooledBuf {
		enc.ibuf = nil
	}
	return err
}

// A Decoder reads and decodes JSON values from an input stream (for example
// newline-delimited JSON). A Decoder is not safe for concurrent use.
//
// The Token API of encoding/json is not provided.
type Decoder struct {
	r     io.Reader
	opts  Options
	buf   []byte
	scanp int   // start of unread data in buf
	base  int64 // stream offset of buf[0]
	err   error
	eof   bool

	// Incremental framing state: finding where a value ends costs
	// O(bytes read) no matter how the reader chunks its data.
	fpos   int // next byte to examine
	fstate uint8
	fdepth int
	finStr bool
	fesc   bool
}

const (
	frameStart  uint8 = iota // skipping leading whitespace
	frameNested              // inside an object or array
	frameString              // inside a top-level string
	frameScalar              // inside a top-level number or literal
)

// NewDecoder returns a new decoder that reads from r.
func NewDecoder(r io.Reader) *Decoder { return &Decoder{r: r} }

// UseNumber causes numbers to be decoded into interface values as Number.
func (dec *Decoder) UseNumber() { dec.opts.UseNumber = true }

// DisallowUnknownFields causes Decode to fail on unknown object keys.
func (dec *Decoder) DisallowUnknownFields() { dec.opts.DisallowUnknownFields = true }

// Buffered returns a reader of the data remaining in the Decoder's buffer.
func (dec *Decoder) Buffered() io.Reader { return bytes.NewReader(dec.buf[dec.scanp:]) }

// InputOffset returns the input stream byte offset of the current decoder
// position.
func (dec *Decoder) InputOffset() int64 { return dec.base + int64(dec.scanp) }

// Decode reads the next JSON-encoded value from its input and stores it in
// the value pointed to by v. It returns io.EOF when the stream is exhausted.
func (dec *Decoder) Decode(v any) error {
	if dec.err != nil {
		return dec.err
	}
	start, end, err := dec.frame()
	if err != nil {
		dec.err = err
		return err
	}
	data := dec.buf[start:end]
	dec.scanp = end
	dec.resetFrame()
	o := dec.opts
	o.ZeroCopy = false // the buffer is reused
	err = o.Unmarshal(data, v)
	if _, ok := err.(*SyntaxError); ok {
		dec.err = err
	}
	return err
}

func (dec *Decoder) resetFrame() {
	dec.fpos, dec.fstate, dec.fdepth, dec.finStr, dec.fesc = dec.scanp, frameStart, 0, false, false
}

// frame locates the next complete value in the buffer, reading as needed.
func (dec *Decoder) frame() (start, end int, err error) {
	for {
		if end, ok := dec.scanFrame(); ok {
			return skipWS(dec.buf[:end], dec.scanp), end, nil
		}
		if dec.eof {
			if dec.fstate == frameStart {
				return 0, 0, io.EOF
			}
			if dec.fstate == frameScalar {
				// A top-level number or literal ends at EOF.
				return skipWS(dec.buf, dec.scanp), len(dec.buf), nil
			}
			return 0, 0, io.ErrUnexpectedEOF
		}
		if err := dec.fill(); err != nil {
			return 0, 0, err
		}
	}
}

// scanFrame advances the framing state machine over unexamined bytes.
func (dec *Decoder) scanFrame() (end int, ok bool) {
	buf := dec.buf
	i := dec.fpos
	for i < len(buf) {
		c := buf[i]
		switch dec.fstate {
		case frameStart:
			switch {
			case c <= ' ' && isSpace(c):
			case c == '{' || c == '[':
				dec.fstate, dec.fdepth = frameNested, 1
			case c == '"':
				dec.fstate = frameString
			default:
				dec.fstate = frameScalar
			}
			i++
		case frameNested:
			if dec.finStr {
				j := nextSpecial(buf, i)
				if j >= len(buf) {
					i = j
					continue
				}
				switch buf[j] {
				case '"':
					dec.finStr = false
					i = j + 1
				case '\\':
					if j+1 >= len(buf) {
						// Escape split across reads: resume at the backslash.
						dec.fpos = j
						return 0, false
					}
					i = j + 2
				default:
					i = j + 1 // control character: the decoder will report it
				}
				continue
			}
			switch c {
			case '"':
				dec.finStr = true
			case '{', '[':
				dec.fdepth++
			case '}', ']':
				dec.fdepth--
				if dec.fdepth == 0 {
					dec.fpos = i + 1
					return i + 1, true
				}
			}
			i++
		case frameString:
			j := nextSpecial(buf, i)
			if j >= len(buf) {
				i = j
				continue
			}
			switch buf[j] {
			case '"':
				dec.fpos = j + 1
				return j + 1, true
			case '\\':
				if j+1 >= len(buf) {
					dec.fpos = j
					return 0, false
				}
				i = j + 2
			default:
				i = j + 1
			}
		case frameScalar:
			if c <= ' ' && isSpace(c) || c == ',' || c == ']' || c == '}' || c == '{' || c == '[' || c == '"' || c == ':' {
				dec.fpos = i
				return i, true
			}
			i++
		}
	}
	dec.fpos = i
	return 0, false
}

// fill reads more data into the buffer.
func (dec *Decoder) fill() error {
	if dec.scanp > 0 && (dec.scanp == len(dec.buf) || len(dec.buf) == cap(dec.buf)) {
		// Slide unread data to the front.
		n := copy(dec.buf, dec.buf[dec.scanp:])
		dec.base += int64(dec.scanp)
		dec.fpos -= dec.scanp
		dec.scanp = 0
		dec.buf = dec.buf[:n]
	}
	if len(dec.buf) == cap(dec.buf) {
		newCap := 2 * cap(dec.buf)
		if newCap < 4096 {
			newCap = 4096
		}
		nb := make([]byte, len(dec.buf), newCap)
		copy(nb, dec.buf)
		dec.buf = nb
	}
	for tries := 0; ; tries++ {
		n, err := dec.r.Read(dec.buf[len(dec.buf):cap(dec.buf)])
		dec.buf = dec.buf[:len(dec.buf)+n]
		if err == io.EOF {
			dec.eof = true
			return nil
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if tries >= 100 {
			return io.ErrNoProgress
		}
	}
}
