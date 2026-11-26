package activity

import (
	"math"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func parseBusBoolean(wire []byte) (value, known bool) {
	if len(wire) > policy.Internet().ActivityOutputBytes {
		return false, false
	}
	switch strings.TrimSpace(string(wire)) {
	case "v b true":
		return true, true
	case "v b false":
		return false, true
	default:
		return false, false
	}
}

func parseDarwinPower(wire []byte) (battery, known bool) {
	if len(wire) > policy.Internet().ActivityOutputBytes {
		return false, false
	}
	first, _, _ := strings.Cut(string(wire), "\n")
	switch strings.TrimSpace(first) {
	case "Now drawing from 'AC Power'":
		return false, true
	case "Now drawing from 'Battery Power'", "Now drawing from 'UPS Power'":
		return true, true
	default:
		return false, false
	}
}

func parseDarwinIdle(wire []byte) (idle, known bool) {
	if len(wire) > policy.Internet().ActivityOutputBytes {
		return false, false
	}
	for line := range strings.SplitSeq(string(wire), "\n") {
		line = strings.TrimLeft(line, " |\t")
		raw, found := strings.CutPrefix(line, "\"HIDIdleTime\" = ")
		if !found {
			continue
		}
		if known {
			return false, false
		}
		raw = strings.TrimSpace(raw)
		nanos, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || strconv.FormatUint(nanos, 10) != raw {
			return false, false
		}
		idleMillis := policy.Internet().ActivityIdleMillis
		if idleMillis <= 0 || idleMillis > math.MaxInt64/1000000 {
			return false, false
		}
		known, idle = true, nanos >= uint64(idleMillis)*1000000
	}
	return idle, known
}
