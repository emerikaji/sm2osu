package osu

import (
	"archive/zip"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/emerikaji/sm2osu/simfile"
)

type exportTP struct {
	time float64
	spr  float64
}

func SaveSimfile(sim *simfile.SimFile) error {

	baseName := sanitizeFilename(strings.TrimSuffix(sim.File, filepath.Ext(sim.File)))
	if baseName == "" {
		baseName = "beatmap"
	}

	oszPath := filepath.Join(sim.Dir, baseName+".osz")
	outFile, err := os.Create(oszPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)

	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	copyAsset := func(relName string) {
		if relName == "" {
			return
		}
		srcPath := filepath.Join(sim.Dir, relName)
		f, err := os.Open(srcPath)
		if err != nil {
			return
		}
		defer f.Close()

		// Use forward slashes inside the zip archive
		zipName := filepath.ToSlash(relName)
		if w, err := zw.Create(zipName); err == nil {
			_, _ = io.Copy(w, f)
		}
	}

	if len(sim.Charts) == 0 {
		content := buildChartOsu(sim, nil)
		if err := writeEntry(baseName+".osu", []byte(content)); err != nil {
			return err
		}
	} else {
		dupCounters := make(map[string]int)
		for _, chart := range sim.Charts {
			diffName := chart.Difficulty
			if diffName == "" {
				diffName = "Normal"
			}
			dupCounters[diffName]++
			suffix := diffName
			if dupCounters[diffName] > 1 {
				suffix = fmt.Sprintf("%s %d", diffName, dupCounters[diffName])
			}
			osuName := fmt.Sprintf("%s [%s].osu", baseName, sanitizeFilename(suffix))
			content := buildChartOsu(sim, chart)
			if err := writeEntry(osuName, []byte(content)); err != nil {
				return err
			}
		}
	}

	// Bundle audio & background image into the .osz
	copyAsset(sim.Music)
	if sim.Background != "" && !strings.EqualFold(sim.Background, sim.Music) {
		copyAsset(sim.Background)
	}

	if err := zw.Close(); err != nil {
		return err
	}

	fmt.Printf("Packaged: %s\n", oszPath)
	return nil
}

func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_",
		"/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
	)
	return strings.TrimSpace(replacer.Replace(name))
}

func buildChartOsu(sim *simfile.SimFile, chart *simfile.Chart) string {
	var b strings.Builder

	title := sim.TitleTr
	if title == "" {
		title = sim.Title
	}
	artist := sim.ArtistTr
	if artist == "" {
		artist = sim.Artist
	}

	creator := "Unknown"
	version := "Normal"
	numCols := 4

	od := 5.0
	hp := 5.0

	if chart != nil {
		if chart.Artist != "" {
			creator = chart.Artist
		}
		if chart.Difficulty != "" {
			version = chart.Difficulty
		}
		if chart.NumCols > 0 {
			numCols = chart.NumCols
		}
		const minMeter, maxMeter = 1.0, 15.0
		t := math.Max(0.0, math.Min(1.0, (float64(chart.Meter)-minMeter)/(maxMeter-minMeter)))
		od = math.Round(t*100.0) / 10.0
		hp = math.Round((3.0+t*5.0)*10.0) / 10.0
	}

	b.WriteString("osu file format v14\n\n")
	b.WriteString("[General]\n")
	fmt.Fprintf(&b, "AudioFilename: %s\n", filepath.ToSlash(sim.Music))
	b.WriteString("AudioLeadIn: 0\nPreviewTime: -1\nCountdown: 0\nSampleSet: Soft\n")
	b.WriteString("StackLeniency: 0.7\nMode: 0\nLetterboxInBreaks: 0\nSpecialStyle: 0\nWidescreenStoryboard: 0\n\n")

	b.WriteString("[Editor]\n")
	b.WriteString("DistanceSpacing: 0.8\nBeatDivisor: 2\nGridSize: 32\nTimelineZoom: 1\n\n")

	b.WriteString("[Metadata]\n")
	fmt.Fprintf(&b, "Title:%s\nTitleUnicode:%s\nArtist:%s\nArtistUnicode:%s\nCreator:%s\nVersion:%s\n",
		title, sim.Title, artist, sim.Artist, creator, version)
	b.WriteString("Source:\nTags:\nBeatmapID:0\nBeatmapSetID:-1\n\n")

	b.WriteString("[Difficulty]\n")
	fmt.Fprintf(&b, "HPDrainRate:%.1f\nCircleSize:%d\nOverallDifficulty:%.1f\nApproachRate:5\nSliderMultiplier:1.4\nSliderTickRate:1\n\n",
		hp, numCols, od)

	b.WriteString("[Events]\n//Background and Video events\n")
	if sim.Background != "" {
		fmt.Fprintf(&b, "0,0,\"%s\",0,0\n", filepath.ToSlash(sim.Background))
	}
	b.WriteString("//Break Periods\n//Storyboard Layer 0 (Background)\n//Storyboard Layer 1 (Fail)\n")
	b.WriteString("//Storyboard Layer 2 (Pass)\n//Storyboard Layer 3 (Foreground)\n//Storyboard Sound Samples\n")

	if chart != nil {
		tempo := sim.Tempo
		if chart.Tempo != nil && len(chart.Tempo.Bpms) > 0 {
			tempo = chart.Tempo
		}
		events := simfile.BuildTimingEvents(tempo)

		b.WriteString("\n[TimingPoints]\n")
		var tps []exportTP
		for i := range events {
			if events[i].EndTime > events[i].Time {
				var next *simfile.TimingEvent
				if i+1 < len(events) {
					next = &events[i+1]
				}
				convertStop(&tps, events[i], next, chart)
			} else {
				tps = append(tps, exportTP{time: events[i].Time, spr: events[i].Spr})
			}
		}

		for _, tp := range tps {
			msPerBeat := tp.spr * 48.0 * 1000.0
			time := tp.time
			if time < 0 && msPerBeat > 0 {
				secPerMeasure := (msPerBeat / 1000.0) * 4.0
				time = secPerMeasure - math.Mod(-time, secPerMeasure)
			}
			fmt.Fprintf(&b, "%d,%g,4,1,0,100,1,0\n", toMilliseconds(time), msPerBeat)
		}

		b.WriteString("\n[HitObjects]\n")
		colWidth := 512 / numCols
		for _, n := range chart.Notes {
			if n.Type == simfile.NoteFake {
				continue
			}
			x := n.Col*colWidth + colWidth/2
			tStart := simfile.RowToTime(events, n.Row)
			tEnd := tStart
			if n.EndRow > n.Row {
				tEnd = simfile.RowToTime(events, n.EndRow)
			}

			switch {
			case n.Type == simfile.NoteMine:
				fmt.Fprintf(&b, "%d,192,%d,1,0,0:0:2:0:\n", x, toMilliseconds(tStart))
			case n.Type == simfile.NoteRoll && tEnd > tStart:
				fmt.Fprintf(&b, "%d,192,%d,128,0,%d:0:0:3:0:\n", x, toMilliseconds(tStart), toMilliseconds(tEnd))
			case tEnd > tStart:
				fmt.Fprintf(&b, "%d,192,%d,128,0,%d:0:0:0:0:\n", x, toMilliseconds(tStart), toMilliseconds(tEnd))
			default:
				fmt.Fprintf(&b, "%d,192,%d,1,0,0:0:0:0:\n", x, toMilliseconds(tStart))
			}
		}
	}

	return b.String()
}

func findNextNoteRow(notes []simfile.Note, row int) int {
	idx := sort.Search(len(notes), func(i int) bool { return notes[i].Row >= row })
	for idx < len(notes) && notes[idx].Type != simfile.NoteStepOrHold && notes[idx].Type != simfile.NoteRoll {
		idx++
	}
	if idx < len(notes) {
		return notes[idx].Row
	}
	return math.MaxInt32
}

func convertStop(tps *[]exportTP, cur simfile.TimingEvent, next *simfile.TimingEvent, chart *simfile.Chart) {
	endRow := cur.Row + 48
	if nextNote := findNextNoteRow(chart.Notes, cur.Row+1); nextNote < endRow {
		endRow = nextNote
	}
	if next != nil && next.Row < endRow {
		endRow = next.Row
	}

	timeDiff := (cur.EndTime - cur.Time) + float64(endRow-cur.Row)*cur.Spr
	rowDiff := float64(endRow - cur.Row)
	*tps = append(*tps, exportTP{time: cur.Time, spr: timeDiff / rowDiff})
	*tps = append(*tps, exportTP{time: cur.EndTime, spr: cur.Spr})
}

func toMilliseconds(sec float64) int {
	return int(math.Floor(sec*1000.0 + 0.5))
}
