package simfile

import (
	"math"
	"sort"
)

type TimingEvent struct {
	Row     int
	Time    float64
	RowTime float64
	EndTime float64
	Spr     float64
}

type mergedSeg struct {
	row     int
	kind    int // 0=BPM, 1=DELAY, 2=STOP, 3=WARP
	valF64  float64
	numRows int
}

func secPerRow(bpm float64) float64 {
	if bpm == 0 {
		return 0
	}
	return 60.0 / (bpm * float64(RowsPerBeat))
}

func BuildTimingEvents(t *Tempo) []TimingEvent {
	var items []mergedSeg
	for _, b := range t.Bpms {
		items = append(items, mergedSeg{row: b.Row, kind: 0, valF64: b.Bpm})
	}
	for _, s := range t.Stops {
		items = append(items, mergedSeg{row: s.Row, kind: 2, valF64: s.Seconds})
	}
	for _, d := range t.Delays {
		items = append(items, mergedSeg{row: d.Row, kind: 1, valF64: d.Seconds})
	}
	for _, w := range t.Warps {
		items = append(items, mergedSeg{row: w.Row, kind: 3, numRows: w.NumRows})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].row != items[j].row {
			return items[i].row < items[j].row
		}
		return items[i].kind < items[j].kind
	})

	var events []TimingEvent
	time := -t.Offset
	row := 0
	spr := 1.0
	idx := 0

	for idx < len(items) {
		warp := 0
		stop := 0.0
		delay := 0.0

		for {
			seg := items[idx]
			switch seg.kind {
			case 0:
				spr = secPerRow(seg.valF64)
			case 1:
				delay += seg.valF64
			case 2:
				stop += seg.valF64
			case 3:
				warp += seg.numRows
			}
			idx++
			if idx >= len(items) || items[idx].row >= row {
				break
			}
		}

		rowTime := time + delay
		endTime := rowTime + stop
		events = append(events, TimingEvent{
			Row:     row,
			Time:    time,
			RowTime: rowTime,
			EndTime: endTime,
			Spr:     spr,
		})

		if endTime < time || spr < 0 || warp > 0 {
			endTime, row, idx = handleWarp(&events, items, idx, warp)
			spr = events[len(events)-1].Spr
		}

		if idx >= len(items) {
			break
		}

		time = endTime + float64(items[idx].row-row)*spr
		row = items[idx].row
	}

	if len(events) == 0 {
		events = append(events, TimingEvent{
			Row: 0, Time: 0, RowTime: 0, EndTime: 0,
			Spr: 1.0 / float64(RowsPerBeat),
		})
	}

	return events
}

func handleWarp(events *[]TimingEvent, items []mergedSeg, idx int, warpRows int) (float64, int, int) {
	entry := &(*events)[len(*events)-1]
	spr := entry.Spr
	time := entry.EndTime
	targetTime := entry.Time

	entry.RowTime = math.Max(targetTime, entry.RowTime)
	targetTime = entry.RowTime
	entry.EndTime = math.Max(targetTime, entry.EndTime)
	targetTime = entry.EndTime
	entry.Spr = 0.0

	prevRow := entry.Row
	for idx < len(items) {
		row := items[idx].row
		rowsPassed := row - prevRow
		if rowsPassed <= warpRows {
			warpRows -= rowsPassed
		} else {
			rowsPassed -= warpRows
			time += float64(rowsPassed) * spr
			warpRows = 0
		}

		if spr > 0 && time > targetTime && warpRows == 0 {
			warpEndRow := int(float64(row) - math.Round((time-targetTime)/spr))
			if warpEndRow <= entry.Row {
				entry.EndTime = time
				entry.Spr = spr
			} else if warpEndRow < row {
				*events = append(*events, TimingEvent{
					Row: warpEndRow, Time: targetTime, RowTime: targetTime, EndTime: targetTime, Spr: spr,
				})
			}
			return time, row, idx
		}

		for {
			seg := items[idx]
			switch seg.kind {
			case 0:
				spr = secPerRow(seg.valF64)
			case 1:
				time += seg.valF64
			case 2:
				time += seg.valF64
			case 3:
				warpRows += seg.numRows
			}
			idx++
			if idx >= len(items) || items[idx].row >= row {
				break
			}
		}

		if spr > 0 && time > targetTime && warpRows == 0 {
			if row <= entry.Row {
				entry.EndTime = time
				entry.Spr = spr
			} else {
				*events = append(*events, TimingEvent{
					Row: row, Time: targetTime, RowTime: targetTime, EndTime: time, Spr: spr,
				})
			}
			return time, row, idx
		}

		prevRow = row
	}

	spr = math.Abs(spr)
	row := prevRow + warpRows
	if time < targetTime && spr > 0 {
		row += int(math.Round((targetTime - time) / spr))
	}
	*events = append(*events, TimingEvent{
		Row: row, Time: targetTime, RowTime: targetTime, EndTime: targetTime, Spr: spr,
	})
	return targetTime, row, idx
}

func RowToTime(events []TimingEvent, row int) float64 {
	lo, hi := 0, len(events)-1
	for lo < hi {
		mid := (lo + hi + 1) >> 1
		if events[mid].Row <= row {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	ev := events[lo]
	if row > ev.Row {
		return ev.EndTime + float64(row-ev.Row)*ev.Spr
	}
	return ev.RowTime
}
