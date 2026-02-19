package components

import (
	"fmt"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// SegTypeLabel returns a display label for a segment type.
func SegTypeLabel(t protocol.SegmentType) string {
	switch t {
	case protocol.SegDescend:
		return "DESCEND"
	case protocol.SegStop:
		return "STOP"
	case protocol.SegAscend:
		return "ASCEND"
	case protocol.SegSwitch:
		return "SWITCH"
	default:
		return "???"
	}
}

// SegDepthStr formats a segment's depth for display.
func SegDepthStr(seg protocol.PlanSegment) string {
	switch seg.Type {
	case protocol.SegDescend, protocol.SegAscend:
		return fmt.Sprintf("→%2.0fm", seg.DepthM)
	default:
		return fmt.Sprintf("%3.0fm", seg.DepthM)
	}
}

// FmtMMSS formats a duration in minutes as MM:SS.
func FmtMMSS(durMin float64) string {
	totalSec := int(durMin * 60)
	m := totalSec / 60
	s := totalSec % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

// SegDurStr formats a segment's duration for display.
func SegDurStr(seg protocol.PlanSegment) string {
	if seg.DurMin == 0 {
		return "  -- "
	}
	return FmtMMSS(seg.DurMin)
}
