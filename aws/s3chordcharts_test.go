package aws

import (
	"reflect"
	"testing"
)

func TestPlanChordCharts(t *testing.T) {
	chart := func(url, body string) ChordChartJSONObject {
		return ChordChartJSONObject{URLVal: url, Body: body}
	}
	existing := []ChordChartJSONObject{chart("same", "1"), chart("changed", "1"), chart("gone", "1")}
	items := []ChordChartJSONObject{chart("same", "1"), chart("changed", "2"), chart("new", "1")}
	got := planChordCharts(existing, items)
	want := ChordChartSyncResult{
		Added: []string{"new"}, Updated: []string{"changed"},
		Unchanged: []string{"same"}, Deleted: []string{"gone"},
	}
	if !reflect.DeepEqual(got.ChordChartSyncResult, want) {
		t.Errorf("got %+v, want %+v", got.ChordChartSyncResult, want)
	}
	if len(got.puts) != 2 {
		t.Errorf("want 2 puts, got %d", len(got.puts))
	}
}
