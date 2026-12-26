package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/protocol"
)

const (
	state = `{"v":1,"event":"state","data":{"status":"playing","track":2,"position_ms":0,"volume":40,"shuffle":false,"drive":"ready"}}` + "\n"
	disc  = `{"v":1,"event":"disc","data":{"disc_id":"d1","tracks":[{"title":"One","artist":null,"length_ms":60000},{"title":"Two","artist":"B","length_ms":90000}],"album":{"release":"r1","artist":"A"},"has_cover":true}}` + "\n"
	other = `{"v":1,"event":"disc","data":{"disc_id":"d2","tracks":[],"album":null,"has_cover":false}}` + "\n"
)

type fake struct {
	view  domain.View
	cover image.Image
}

func (f *fake) View(view domain.View, cover image.Image) *image.RGBA {
	f.view, f.cover = view, cover
	return nil
}

func (f *fake) Message(string) *image.RGBA { return nil }

func (f *fake) Cover(data []byte) image.Image { return image.NewUniform(nil) }

func (f *fake) Show(*image.RGBA) error { return nil }

func follow(lines ...string) (*fake, string, error) {
	f := &fake{}
	var sent bytes.Buffer
	err := Follow(strings.NewReader(strings.Join(lines, "")), &sent, f, f)
	return f, sent.String(), err
}

func coverReply() string {
	return `{"v":1,"id":"2","ok":true,"result":{"data":"` + base64.StdEncoding.EncodeToString([]byte("x")) + `"}}` + "\n"
}

func TestFollow_AsksCoverOnceAndDrawsIt(t *testing.T) {
	position := `{"v":1,"event":"position","data":{"track":2,"position_ms":5000}}` + "\n"
	f, sent, err := follow(`{"v":1,"id":"1","ok":true,"result":{}}`+"\n", state, disc, position, coverReply())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"v":1,"id":"1","cmd":"subscribe"}` + "\n" + `{"v":1,"id":"2","cmd":"disc.cover"}` + "\n"
	if sent != want {
		t.Errorf("sent %q, want %q", sent, want)
	}
	current, _ := f.view.Current()
	if current.Title != "Two" || f.view.Position != 5*time.Second || f.cover == nil {
		t.Errorf("got %q at %v, cover %v", current.Title, f.view.Position, f.cover)
	}
}

func TestFollow_DropsCoverOfOldDisc(t *testing.T) {
	f, _, err := follow(disc, other, coverReply())
	if err != nil || f.cover != nil {
		t.Errorf("cover %v, error %v, want none", f.cover, err)
	}
}

func TestFollow_IgnoresReplyOfReplacedRequest(t *testing.T) {
	newer := strings.Replace(disc, `"d1"`, `"d3"`, 1)
	f, _, err := follow(disc, newer, coverReply())
	if err != nil || f.cover != nil {
		t.Errorf("cover %v, error %v, want none", f.cover, err)
	}
}

func TestFollow_IgnoresPositionOfAnotherTrack(t *testing.T) {
	f, _, err := follow(state, `{"v":1,"event":"position","data":{"track":1,"position_ms":9000}}`+"\n")
	if err != nil || f.view.Position != 0 {
		t.Errorf("position %v, error %v, want 0", f.view.Position, err)
	}
}

func TestFollow_RefusesBadInput(t *testing.T) {
	for _, input := range []string{
		"nonsense\n",
		`{"v":2,"event":"state"}` + "\n",
		`{"v":1,"event":"state","data":{}}` + "\n",
		`{"v":1,"id":"1","ok":false}` + "\n",
		strings.Repeat("x", protocol.MaxLine+2),
		`{"v":1`,
	} {
		if _, _, err := follow(input); !errors.Is(err, protocol.ErrProtocol) {
			t.Errorf("Follow(%.30q) = %v, want protocol error", input, err)
		}
	}
}
