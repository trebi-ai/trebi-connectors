package app

import (
	"sync"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/store"
)

func TestMark(t *testing.T) {
	at := func(n int, id string) store.Cursor {
		return store.Cursor{TS: t0.Add(time.Duration(n) * time.Second), ID: id}
	}
	get := func(m *mark) (store.Cursor, bool) { return m.get() }

	var m mark
	if _, ok := get(&m); ok {
		t.Fatal("a new mark is set")
	}
	m.sent(at(5, "a"))
	if c, ok := get(&m); !ok || c != at(5, "a") {
		t.Fatalf("sent before seed: %+v %v", c, ok)
	}
	m.sent(at(3, "b"))
	if c, _ := get(&m); c != at(5, "a") {
		t.Fatalf("sent moved the mark back: %+v", c)
	}
	m.sent(at(6, "c"))
	if c, _ := get(&m); c != at(6, "c") {
		t.Fatalf("sent did not move the mark forward: %+v", c)
	}
	m.seed(at(1, "s"))
	if c, _ := get(&m); c != at(1, "s") {
		t.Fatalf("seed: %+v", c)
	}

	m.hold()
	m.sent(at(9, "d"))
	if c, _ := get(&m); c != at(1, "s") {
		t.Fatalf("a held mark moved: %+v", c)
	}

	var held mark
	held.hold()
	if _, ok := get(&held); ok {
		t.Fatal("hold sets the mark")
	}
	held.sent(at(2, "e"))
	held.sent(at(4, "f"))
	if c, ok := get(&held); !ok || c != at(2, "e") {
		t.Fatalf("held and not set: %+v %v", c, ok)
	}
}

func TestMarkRace(t *testing.T) {
	var m mark
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := range 200 {
				m.sent(store.Cursor{TS: t0.Add(time.Duration(i*200+j) * time.Second), ID: "x"})
			}
		}()
		go func() {
			defer wg.Done()
			for range 200 {
				m.get()
			}
		}()
	}
	wg.Wait()
	if c, _ := m.get(); !c.TS.Equal(t0.Add(799 * time.Second)) {
		t.Fatalf("mark: %+v", c)
	}
}
