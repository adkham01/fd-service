package model

import "strconv"

// Pager describes one page of a paginated list.
type Pager struct {
	Page    int
	PerPage int
	Total   int
}

// NewPager clamps page into the valid range for total items.
func NewPager(page, perPage, total int) Pager {
	p := Pager{PerPage: perPage, Total: total}
	if last := p.TotalPages(); page > last {
		page = last
	}
	if page < 1 {
		page = 1
	}
	p.Page = page
	return p
}

// TotalPages returns the number of pages; an empty list still has one page.
func (p Pager) TotalPages() int {
	if p.PerPage <= 0 || p.Total <= 0 {
		return 1
	}
	return (p.Total + p.PerPage - 1) / p.PerPage
}

// HasPrev and HasNext report whether there is a page before or after this one.
func (p Pager) HasPrev() bool { return p.Page > 1 }
func (p Pager) HasNext() bool { return p.Page < p.TotalPages() }

// Prev and Next are the numbers of the neighbouring pages.
func (p Pager) Prev() int { return p.Page - 1 }
func (p Pager) Next() int { return p.Page + 1 }

// Offset returns how many items come before the current page.
func (p Pager) Offset() int { return (p.Page - 1) * p.PerPage }

// ParsePage reads a ?page= value. Anything that isn't a positive number means page 1.
func ParsePage(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 1
	}
	return n
}
