package activity

import (
	"strings"
	"testing"
)

func TestNativeQueryParsersRejectAmbiguousUnknownOrOversizedState(t *testing.T) {
	for _, test := range []struct {
		wire        string
		want, known bool
	}{{"v b true\n", true, true}, {"v b false\n", false, true}, {"true", false, false}, {"v s true", false, false}, {"v b true\nv b false", false, false}, {"v b 1", false, false}, {"", false, false}, {strings.Repeat(" ", 65537) + "v b true", false, false}} {
		got, known := parseBusBoolean([]byte(test.wire))
		if got != test.want || known != test.known {
			t.Fatal(test.wire[:min(len(test.wire), 30)], got, known)
		}
	}
	for _, test := range []struct {
		wire           string
		battery, known bool
	}{{"Now drawing from 'AC Power'\n -InternalBattery-0 90%; charging", false, true}, {"Now drawing from 'Battery Power'\n", true, true}, {"Now drawing from 'UPS Power'\n", true, true}, {"Now drawing from 'Unknown'\n", false, false}, {"failure\nNow drawing from 'AC Power'", false, false}, {"", false, false}} {
		got, known := parseDarwinPower([]byte(test.wire))
		if got != test.battery || known != test.known {
			t.Fatal(test.wire, got, known)
		}
	}
	for _, test := range []struct {
		wire        string
		idle, known bool
	}{{" | \"HIDIdleTime\" = 299999999999\n", false, true}, {" | \"HIDIdleTime\" = 300000000000\n", true, true}, {" | \"HIDIdleTime\" = 0\n", false, true}, {"\"HIDIdleTime\" = -1", false, false}, {"\"HIDIdleTime\" = 0x1", false, false}, {"\"HIDIdleTime\" = 18446744073709551616", false, false}, {"\"HIDIdleTime\" = 1\n\"HIDIdleTime\" = 2", false, false}, {"<HIDIdleTime>1</HIDIdleTime>", false, false}} {
		got, known := parseDarwinIdle([]byte(test.wire))
		if got != test.idle || known != test.known {
			t.Fatal(test.wire, got, known)
		}
	}
}

func FuzzNativeActivityOutput(f *testing.F) {
	f.Add([]byte("v b true\n"))
	f.Add([]byte("Now drawing from 'Battery Power'\n"))
	f.Add([]byte("\"HIDIdleTime\" = 300000000000\n"))
	f.Fuzz(func(t *testing.T, wire []byte) {
		_, a := parseBusBoolean(wire)
		_, b := parseDarwinPower(wire)
		_, c := parseDarwinIdle(wire)
		if len(wire) > 65536 && (a || b || c) {
			t.Fatal("oversized output supplied a known observation")
		}
	})
}
