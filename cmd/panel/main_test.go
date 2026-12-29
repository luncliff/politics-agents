package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/parquet-go/parquet-go"
)

func TestLocalSample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.parquet")
	type record struct {
		Age      int64  `parquet:"age"`
		Province string `parquet:"province"`
		District string `parquet:"district"`
		Sex      string `parquet:"sex"`
		Family   string `parquet:"family_type"`
		Persona  string `parquet:"persona"`
	}
	var rows []record
	for _, age := range []int64{18, 21, 22, 29, 60} {
		rows = append(rows, record{age, "경기도", "성남시 분당구", "F", "1인", "버스로 출근한다."})
	}
	rows = append(rows, record{Age: 43, Province: "서울", District: "중구"})
	if err := parquet.WriteFile(path, rows); err != nil {
		t.Fatal(err)
	}
	draw := func() []card {
		cards, err := sample([]string{path}, "경기도성남시분당구", 2, 42)
		if err != nil {
			t.Fatal(err)
		}
		return cards
	}
	got := draw()
	if !reflect.DeepEqual(got, draw()) || len(got) != 2 || min(got[0].Age, got[1].Age) < 19 || min(got[0].Age, got[1].Age) > 29 || max(got[0].Age, got[1].Age) != 60 {
		t.Fatalf("unexpected sample: %+v", got)
	}
	for _, c := range got {
		if c.Family != "1인" || c.Persona != "버스로 출근한다." {
			t.Fatal("missing family or persona from dataset")
		}
	}
}
