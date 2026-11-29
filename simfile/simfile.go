package simfile

import (
	"bytes"
	"fmt"
)

const (
	RowsPerBeat    = 48
	RowsPerMeasure = 192
)

type NoteType int

const (
	NoteStepOrHold NoteType = iota
	NoteMine
	NoteRoll
	NoteLift
	NoteFake
)

type Note struct {
	Row    int
	EndRow int
	Col    int
	Player int
	Type   NoteType
}

type BpmChange struct {
	Row int
	Bpm float64
}

type Stop struct {
	Row     int
	Seconds float64
}

type Delay struct {
	Row     int
	Seconds float64
}

type Warp struct {
	Row     int
	NumRows int
}

type Tempo struct {
	Offset float64
	Bpms   []BpmChange
	Stops  []Stop
	Delays []Delay
	Warps  []Warp
}

type Chart struct {
	Style      string
	Artist     string
	Difficulty string
	Meter      int
	NumCols    int
	Notes      []Note
	Tempo      *Tempo
}

type SimFile struct {
	Dir        string
	File       string
	Title      string
	TitleTr    string
	Artist     string
	ArtistTr   string
	Music      string
	Background string
	Tempo      *Tempo
	Charts     []*Chart
}

func scanEntries(data []byte, atEOF bool) (advance int, token []byte, err error) {
	i := 0

	// 1. Skip everything before the starting '#'
	for i < len(data) {
		if data[i] == '#' {
			break
		}
		if data[i] == '/' && i+1 < len(data) && data[i+1] == '/' {
			nl := bytes.IndexByte(data[i:], '\n')
			if nl == -1 {
				if atEOF {
					return len(data), nil, nil
				}
				return 0, nil, nil
			}
			i += nl + 1
			continue
		}
		i++
	}

	if i >= len(data) {
		if atEOF {
			return len(data), nil, nil
		}
		if len(data) > 0 && data[len(data)-1] == '/' {
			return len(data) - 1, nil, nil
		}
		return len(data), nil, nil
	}

	start := i
	i++ // Step past '#'

	var out []byte

	// 2. Scan until ';' while filtering out comments and newlines
	for i < len(data) {
		if data[i] == '/' && i+1 < len(data) && data[i+1] == '/' {
			nl := bytes.IndexByte(data[i:], '\n')
			if nl == -1 {
				if atEOF {
					return len(data), nil, fmt.Errorf("unterminated entry starting with #")
				}
				return start, nil, nil
			}
			i += nl + 1
			continue
		}

		if data[i] == '/' && i+1 == len(data) && !atEOF {
			return start, nil, nil
		}

		if data[i] == ';' {
			return i + 1, out, nil
		}

		// Skip Unix (\n) and Windows (\r) line breaks
		if data[i] == '\n' || data[i] == '\r' {
			i++
			continue
		}

		out = append(out, data[i])
		i++
	}

	if atEOF {
		return len(data), nil, fmt.Errorf("unterminated entry at EOF")
	}

	return start, nil, nil
}
