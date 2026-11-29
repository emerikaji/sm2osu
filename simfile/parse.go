package simfile

import (
	"bufio"
	"bytes"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func ParseFile(path string) (sim *SimFile, err error) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Split(scanEntries)

	sim = &SimFile{
		Dir:   filepath.Dir(path),
		File:  filepath.Base(path),
		Tempo: &Tempo{},
	}

	var curChart *Chart
	getTempo := func() *Tempo {
		if curChart != nil {
			if curChart.Tempo == nil {
				curChart.Tempo = &Tempo{}
			}
			return curChart.Tempo
		}
		return sim.Tempo
	}

	for scanner.Scan() {
		sep := bytes.IndexRune(scanner.Bytes(), ':')
		if sep == -1 {
			continue
		}

		tag := string(bytes.TrimSpace(scanner.Bytes()[:sep]))

		switch tag {
		case "NOTEDATA":
			curChart = &Chart{}
		case "TITLE":
			sim.Title = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "TITLETRANSLIT":
			sim.TitleTr = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "ARTIST":
			sim.Artist = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "ARTISTTRANSLIT":
			sim.ArtistTr = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "MUSIC":
			sim.Music = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "BACKGROUND":
			sim.Background = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
		case "STEPSTYPE":
			if curChart != nil {
				curChart.Style = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
			}
		case "DESCRIPTION":
			if curChart != nil {
				curChart.Artist = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
			}
		case "DIFFICULTY":
			if curChart != nil {
				curChart.Difficulty = string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))
			}
		case "METER":
			if curChart != nil {
				meterString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

				if m, err := strconv.Atoi(meterString); err == nil {
					curChart.Meter = m
				}
			}
		case "OFFSET":
			offsetString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

			if v, ok := parseFloat(offsetString); ok {
				getTempo().Offset = v
			}
		case "BPMS":
			bpmsString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

			t := getTempo()
			for _, pair := range strings.Split(bpmsString, ",") {
				kv := strings.SplitN(pair, "=", 2)
				if len(kv) == 2 {
					if r, ok1 := parseBeat(kv[0]); ok1 {
						if b, ok2 := parseFloat(kv[1]); ok2 {
							t.Bpms = append(t.Bpms, BpmChange{Row: r, Bpm: b})
						}
					}
				}
			}
		case "STOPS":
			stopsString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

			t := getTempo()
			for _, pair := range strings.Split(stopsString, ",") {
				kv := strings.SplitN(pair, "=", 2)
				if len(kv) == 2 {
					if r, ok1 := parseBeat(kv[0]); ok1 {
						if s, ok2 := parseFloat(kv[1]); ok2 {
							t.Stops = append(t.Stops, Stop{Row: r, Seconds: s})
						}
					}
				}
			}
		case "DELAYS":
			delaysString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

			t := getTempo()
			for _, pair := range strings.Split(delaysString, ",") {
				kv := strings.SplitN(pair, "=", 2)
				if len(kv) == 2 {
					if r, ok1 := parseBeat(kv[0]); ok1 {
						if s, ok2 := parseFloat(kv[1]); ok2 {
							t.Delays = append(t.Delays, Delay{Row: r, Seconds: s})
						}
					}
				}
			}
		case "WARPS":
			warpsString := string(bytes.TrimSpace(scanner.Bytes()[sep+1:]))

			t := getTempo()
			for _, pair := range strings.Split(warpsString, ",") {
				kv := strings.SplitN(pair, "=", 2)
				if len(kv) == 2 {
					if r, ok1 := parseBeat(kv[0]); ok1 {
						if nr, ok2 := parseBeat(kv[1]); ok2 {
							t.Warps = append(t.Warps, Warp{Row: r, NumRows: nr})
						}
					}
				}
			}
		case "NOTES", "NOTES2":
			if curChart == nil {
				curChart = &Chart{}
			}

			parts := bytes.SplitN(scanner.Bytes()[sep+1:], []byte(":"), 6)

			var noteData []byte
			if len(parts) >= 5 {
				curChart.Style = string(bytes.TrimSpace(parts[0]))
				curChart.Artist = string(bytes.TrimSpace(parts[1]))
				curChart.Difficulty = string(bytes.TrimSpace(parts[2]))

				if m, err := strconv.Atoi(string(bytes.TrimSpace(parts[3]))); err == nil {
					curChart.Meter = m
				}

				if len(parts) == 6 {

					noteData = bytes.TrimSpace(parts[5])
				}
			} else {
				noteData = bytes.TrimSpace(parts[0])
			}

			var cleanNoteData []byte
			for _, b := range noteData {
				if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
					cleanNoteData = append(cleanNoteData, b)
				}
			}

			parseNoteData(curChart, cleanNoteData)
			sim.Charts = append(sim.Charts, curChart)
			curChart = nil
		}
	}

	return sim, scanner.Err()
}

func parseNoteData(chart *Chart, notes []byte) {

	switch chart.Style {
	case "dance-single":
		chart.NumCols = 4
	case "dance-double", "dance-couple":
		chart.NumCols = 8
	case "dance-solo":
		chart.NumCols = 6
	case "dance-threepanel":
		chart.NumCols = 3
	case "pump-single":
		chart.NumCols = 5
	case "pump-double", "pump-couple":
		chart.NumCols = 10
	case "pump-halfdouble":
		chart.NumCols = 6
	case "kb7-single":
		chart.NumCols = 7
	default:
		chart.NumCols = 4
	}

	holdIdx := make([]int, chart.NumCols)
	holdType := make([]NoteType, chart.NumCols)
	for c := range holdIdx {
		holdIdx[c] = -1
	}

	for playerIndex, playerNotes := range bytes.Split(notes, []byte{'&'}) {
		measures := bytes.Split(playerNotes, []byte{','})

		for measureIdx, measureNotes := range measures {
			if len(measureNotes) == 0 {
				continue
			}

			measureRows := len(measureNotes) / chart.NumCols
			if measureRows == 0 {
				continue
			}

			measureStartRow := measureIdx * RowsPerMeasure

			for measureRow := range measureRows {
				row := measureStartRow + int(math.Round(float64(measureRow)*float64(RowsPerMeasure)/float64(measureRows)))
				rowNotes := measureNotes[measureRow*chart.NumCols : (measureRow+1)*chart.NumCols]

				for col, note := range rowNotes {
					switch note {
					case '1':
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: NoteStepOrHold})
					case '2':
						t := NoteStepOrHold
						holdType[col] = t
						holdIdx[col] = len(chart.Notes)
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: t})
					case '4':
						t := NoteRoll
						holdType[col] = t
						holdIdx[col] = len(chart.Notes)
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: t})
					case '3':
						if i := holdIdx[col]; i >= 0 {
							chart.Notes[i].EndRow = row
							chart.Notes[i].Type = holdType[col]
							holdIdx[col] = -1
						}
					case 'M', 'm':
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: NoteMine})
					case 'L', 'l':
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: NoteLift})
					case 'F', 'f':
						chart.Notes = append(chart.Notes, Note{Row: row, EndRow: row, Col: col, Player: playerIndex, Type: NoteFake})
					}
				}
			}
		}
	}

	sort.Slice(chart.Notes, func(i, j int) bool {
		if chart.Notes[i].Row != chart.Notes[j].Row {
			return chart.Notes[i].Row < chart.Notes[j].Row
		}
		return chart.Notes[i].Col < chart.Notes[j].Col
	})
}

func parseBeat(s string) (int, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, false
	}
	return int(math.Round(v * float64(RowsPerBeat))), true
}

func parseFloat(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil
}
