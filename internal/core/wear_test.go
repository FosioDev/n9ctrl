package core

import (
	"encoding/hex"
	"testing"
)

func TestWearEvent(t *testing.T) {
	for packet, want := range map[string]string{
		"055d0800010905000000cc34": "off-head",
		"055d0800010905000000f8ec": "on-head",
		"055b0800010905000000cc34": "",
		"055d08000109050000010700": "",
		"055d08000109":             "",
	} {
		frame, err := hex.DecodeString(packet)
		if err != nil {
			t.Fatal(err)
		}
		if got := wearEvent(TargetHeadset, frame); got != want {
			t.Errorf("%s: got %q, want %q", packet, got, want)
		}
		if wearEvent(TargetDongle, frame) != "" {
			t.Fatal("accepted a dongle-side frame")
		}
	}
}
