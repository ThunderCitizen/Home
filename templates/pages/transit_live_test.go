package pages

import (
	"reflect"
	"testing"
)

func TestSegmentAlertTextLinksTransitURL(t *testing.T) {
	got := segmentAlertText("For details visit thunderbay.ca/transit.")
	want := []alertSegment{
		{Text: "For details visit "},
		{Text: "thunderbay.ca/transit", Href: "https://thunderbay.ca/transit"},
		{Text: "."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("segmentAlertText() = %#v, want %#v", got, want)
	}
}

func TestSegmentAlertTextLeavesOtherTextAlone(t *testing.T) {
	got := segmentAlertText("For details visit example.com/transit.")
	want := []alertSegment{{Text: "For details visit example.com/transit."}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("segmentAlertText() = %#v, want %#v", got, want)
	}
}

func TestFeedNoticeText(t *testing.T) {
	gotNoTS := feedNoticeText(0)
	if gotNoTS != "Thunder Bay Transit's live feed (NextLift) isn't responding right now. Live positions will resume automatically." {
		t.Fatalf("feedNoticeText(0) = %q", gotNoTS)
	}
	gotWithTS := feedNoticeText(1765300500)
	if gotWithTS == gotNoTS {
		t.Fatalf("feedNoticeText(ts) should include timestamp, got %q", gotWithTS)
	}
}
