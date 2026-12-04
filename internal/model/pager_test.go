package model_test

import (
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

func TestNewPager(t *testing.T) {
	tests := []struct {
		name                  string
		page, perPage, total  int
		wantPage, wantOfPages int
		wantOffset            int
	}{
		{"first page", 1, 5, 12, 1, 3, 0},
		{"middle page", 2, 5, 12, 2, 3, 5},
		{"last page is partial", 3, 5, 12, 3, 3, 10},
		{"exact multiple", 2, 5, 10, 2, 2, 5},
		{"page past the end is clamped", 99, 5, 12, 3, 3, 10},
		{"page zero becomes one", 0, 5, 12, 1, 3, 0},
		{"negative page becomes one", -4, 5, 12, 1, 3, 0},
		{"empty list has one page", 1, 5, 0, 1, 1, 0},
		{"empty list ignores the page", 7, 5, 0, 1, 1, 0},
		{"zero page size does not divide by zero", 1, 0, 12, 1, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := model.NewPager(tt.page, tt.perPage, tt.total)
			if p.Page != tt.wantPage {
				t.Errorf("Page = %d, want %d", p.Page, tt.wantPage)
			}
			if got := p.TotalPages(); got != tt.wantOfPages {
				t.Errorf("TotalPages = %d, want %d", got, tt.wantOfPages)
			}
			if got := p.Offset(); got != tt.wantOffset {
				t.Errorf("Offset = %d, want %d", got, tt.wantOffset)
			}
		})
	}
}

func TestParsePage(t *testing.T) {
	tests := map[string]int{
		"":      1,
		"1":     1,
		"2":     2,
		"37":    37,
		"0":     1,
		"-3":    1,
		"abc":   1,
		"2abc":  1,
		" 2":    1,
		"1.5":   1,
		"99999": 99999,
	}
	for input, want := range tests {
		if got := model.ParsePage(input); got != want {
			t.Errorf("ParsePage(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestPagerNeighbours(t *testing.T) {
	first := model.NewPager(1, 5, 12)
	if first.HasPrev() || !first.HasNext() || first.Next() != 2 {
		t.Errorf("first page: HasPrev=%v HasNext=%v Next=%d", first.HasPrev(), first.HasNext(), first.Next())
	}
	last := model.NewPager(3, 5, 12)
	if !last.HasPrev() || last.HasNext() || last.Prev() != 2 {
		t.Errorf("last page: HasPrev=%v HasNext=%v Prev=%d", last.HasPrev(), last.HasNext(), last.Prev())
	}
	if only := model.NewPager(1, 5, 0); only.HasPrev() || only.HasNext() {
		t.Error("an empty list has no neighbouring pages")
	}
}
