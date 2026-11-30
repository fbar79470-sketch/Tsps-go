package construction

import (
	"testing"
)

// ---- bookcase ----

func TestBookcaseList(t *testing.T) {
	s, _ := c1TestShared(t)
	books := s.bookList()
	if len(books) == 0 {
		t.Fatal("bookList should return the enum-5210 books")
	}
	for _, book := range books {
		if book[1] <= 0 {
			t.Errorf("book slot %d has no item id", book[0])
		}
	}
}

func TestBookcaseSearch(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("Bookcase")
	c1House(t, s, p, "STUDY", map[string]string{"bookcase": "OAK_BOOKCASE"})
	caseID := c1ObjectID(s, "OAK_BOOKCASE")
	if caseID == 0 {
		t.Skip("OAK_BOOKCASE has no loc id")
	}
	if !s.searchBookcase(c1ObjEvent(p, caseID, "Search")) {
		t.Fatal("searchBookcase should claim the bookcase")
	}
	if len(sess.interfaces) == 0 {
		t.Error("searchBookcase should open the bookcase interface")
	}
}

func TestBookcaseFoundBook(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("BookcaseFound")
	books := s.bookList()
	if len(books) == 0 {
		t.Skip("no books")
	}
	// Carrying a book marks it found on search.
	p.Inventory().Adds(books[0][1], 1)
	found := s.recordFound(p)
	if !found[books[0][0]] {
		t.Errorf("carried book slot %d should be found", books[0][0])
	}
}
