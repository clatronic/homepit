package main

import (
	"reflect"
	"testing"
)

func TestBrowserPlaces(t *testing.T) {
	// The main one at 150 %, one at 100 % to its left, one at 200 % to its right, one above it.
	all := []display{
		{X: 0, Y: 0, W: 3840, H: 2160, Main: true, Scale: 1.5},
		{X: -1920, Y: 300, W: 1920, H: 1080, Scale: 1},
		{X: 3840, Y: 0, W: 3840, H: 2160, Scale: 2},
		{X: 0, Y: -1080, W: 1920, H: 1080},
	}
	want := [][2]float64{{0, 0}, {-1920, 200}, {2560, 0}, {0, -1080}}
	if got := browserPlaces(all); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSpots(t *testing.T) {
	c := defaultSetups()[0]
	c.Left.On, c.Middle.On, c.Right.On = "a", "b", "gone"
	all := []display{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	if got := c.spots(all); !reflect.DeepEqual(got, map[string]string{"a": "Left", "b": "Middle"}) {
		t.Fatal(got)
	}
	c.Count, c.Side = 2, "right"
	if got := c.spots(all); !reflect.DeepEqual(got, map[string]string{"b": "Middle"}) {
		t.Fatal(got)
	}
}
