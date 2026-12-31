package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// AD-25: the client reads the library, gets nil at the revision it holds,
// and each write gives the whole library, on the fake Service of the tests.
func TestLibraryCalls(t *testing.T) {
	ctx := context.Background()
	svc := servicetest.New(t)
	pc, err := service.New(svc.URL, servicetest.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	deck, err := service.New(svc.URL, servicetest.Token2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pc.Library(ctx, 0); err != nil || got != nil {
		t.Fatalf("library nobody wrote to = %+v, %v; want nil", got, err)
	}
	if _, err := pc.Library(ctx, -1); err == nil {
		t.Error("a negative revision must fail")
	}

	key := protocol.SaveKey{System: "nds", TitleID: "SYNTH-1", FormatFamily: "nds-raw-sram", Slot: "battery"}
	sam := protocol.Profile{ID: "aaaaaaaa", Name: "Sam"}
	run := protocol.Playthrough{ID: "bbbbbbbb", ProfileID: sam.ID, Key: key, Name: "Second run"}
	choice := protocol.ActivePlaythrough{ProfileID: sam.ID, Key: key, PlaythroughID: run.ID}

	// A lost answer: the write was applied, the same one changes nothing.
	svc.LoseNextLibraryWrite()
	if _, err := pc.PutProfile(ctx, sam); err == nil {
		t.Error("a lost answer must fail")
	}
	if lib, err := pc.PutProfile(ctx, sam); err != nil || lib.Revision != 1 || lib.Playthroughs == nil {
		t.Errorf("PutProfile again = %+v, %v", lib, err)
	}
	if lib, err := pc.PutPlaythrough(ctx, run); err != nil || lib.Revision != 2 {
		t.Errorf("PutPlaythrough = %+v, %v", lib, err)
	}
	lib, err := pc.PutActive(ctx, choice)
	if err != nil || lib.Revision != 3 || svc.ActivePlaythrough(servicetest.PlayerID, sam.ID, key) != run.ID {
		t.Errorf("PutActive = %+v, %v", lib, err)
	}
	got, err := deck.Library(ctx, 1)
	if err != nil || got == nil || !reflect.DeepEqual(*got, lib) || !reflect.DeepEqual(svc.Library(servicetest.PlayerID), lib) {
		t.Errorf("library of the second Device = %+v, %v; want %+v", got, err, lib)
	}
	if got, err := deck.Library(ctx, 3); err != nil || got != nil {
		t.Errorf("library at its revision = %+v, %v; want nil", got, err)
	}
	if _, err := pc.PutProfile(ctx, protocol.Profile{ID: run.ID, Name: "x"}); !service.IsCode(err, protocol.CodeLibraryIDTaken) {
		t.Errorf("taken id: %v", err)
	}
	if r, w := svc.LibraryReads(), svc.LibraryWrites(); r != 3 || w != 5 {
		t.Errorf("%d reads and %d writes, want 3 and 5", r, w)
	}

	svc.FailNextLibraryWrite(http.StatusInternalServerError, protocol.CodeInternalError)
	if _, err := pc.PutActive(ctx, choice); !service.IsCode(err, protocol.CodeInternalError) {
		t.Errorf("failed write: %v", err)
	}
	svc.RefuseLibrary(http.StatusNotFound, protocol.CodeNotFound)
	if _, err := pc.Library(ctx, 0); !service.IsCode(err, protocol.CodeNotFound) {
		t.Errorf("Service older than the library: %v", err)
	}
}

// A list missing from the answer reads as empty.
func TestLibraryMissingLists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"revision":2}`))
	}))
	defer srv.Close()
	c, err := service.New(srv.URL, servicetest.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Library(context.Background(), 0)
	if err != nil || got == nil || got.Profiles == nil || got.Playthroughs == nil || got.Active == nil {
		t.Errorf("Library = %+v, %v", got, err)
	}
}
