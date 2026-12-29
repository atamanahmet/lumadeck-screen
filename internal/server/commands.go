package server

import (
	"encoding/json"
	"errors"
	"log"
	"slices"

	"github.com/atamanahmet/lumadeck-screen/internal/animation"
	"github.com/atamanahmet/lumadeck-screen/internal/control"
	"github.com/atamanahmet/lumadeck-screen/internal/domain"
	"github.com/atamanahmet/lumadeck-screen/internal/library"
	"github.com/atamanahmet/lumadeck-screen/internal/screen"
)

const (
	topicScreen     = "screen"
	topicAnimations = "animations"
)

type topics struct {
	screen, animations bool
}

type arguments struct {
	Mode   domain.Mode `json:"mode"`
	Topics *[]string   `json:"topics"`
	Name   string      `json:"name"`
	Size   int64       `json:"size"`
	SHA256 string      `json:"sha256"`
	Upload string      `json:"upload"`
	Offset int64       `json:"offset"`
	Data   []byte      `json:"data"`

	Brightness *int        `json:"brightness"`
	Contrast   *int        `json:"contrast"`
	Gamma      *int        `json:"gamma"`
	Saturation *int        `json:"saturation"`
	Fit        *domain.Fit `json:"fit"`
}

// session is the state of one connection.
type session struct {
	screen  Screen
	library Library
	upload  *library.Upload
}

var invalid = &control.Error{Code: control.CodeInvalidArgs, Message: "args are not valid for this command"}

func (s *session) respond(line []byte) (answer, error) {
	request, failure := control.Parse(line)
	var result any
	var subscribe *topics
	if failure == nil {
		result, subscribe, failure = s.run(request)
	}
	var encoded []byte
	var err error
	if failure != nil {
		encoded, err = control.Fail(request.ID, failure)
	} else {
		encoded, err = control.OK(request.ID, result)
	}
	if err == nil && len(encoded) > control.MaxLine {
		subscribe = nil
		encoded, err = control.Fail("", &control.Error{Code: control.CodeBadRequest, Message: "id is too long"})
	}
	return answer{line: encoded, subscribe: subscribe}, err
}

func (s *session) close() {
	if s.upload != nil {
		s.upload.Abort()
	}
}

func (s *session) run(request control.Request) (any, *topics, *control.Error) {
	var args arguments
	if len(request.Args) > 0 {
		if err := json.Unmarshal(request.Args, &args); err != nil {
			return nil, nil, invalid
		}
	}
	if request.Cmd == "subscribe" {
		return nil, subscription(args.Topics), nil
	}
	result, err := s.command(request.Cmd, args)
	return result, nil, failureOf(err)
}

var errUnknown = errors.New("unknown command")

var errArguments = errors.New("args are not valid for this command")

func (s *session) command(cmd string, args arguments) (any, error) {
	switch cmd {
	case "hello":
		return map[string]any{
			"server":   map[string]string{"name": "lumadeck-screen", "version": "dev"},
			"versions": []int{1},
			"features": []string{"modes", "animations"},
		}, nil
	case "screen.state":
		return control.State(s.screen.State()), nil
	case "screen.set_mode":
		if !args.Mode.Valid() {
			return nil, errArguments
		}
		if err := s.screen.SetMode(args.Mode); err != nil {
			return nil, err
		}
		return control.State(s.screen.State()), nil
	case "screen.set_picture":
		settings, ok := args.picture(s.screen.State().Picture.Fit)
		if !ok {
			return nil, errArguments
		}
		if err := s.screen.SetPicture(settings); err != nil {
			return nil, err
		}
		return control.State(s.screen.State()), nil
	case "anim.list":
		return control.Animations(s.library.List()), nil
	case "anim.select":
		if err := s.screen.Select(args.Name); err != nil {
			return nil, err
		}
		return control.State(s.screen.State()), nil
	case "anim.thumbnail":
		data, err := s.library.Thumbnail(args.Name)
		if err != nil {
			return nil, err
		}
		return map[string][]byte{"data": data}, nil
	case "anim.remove":
		if err := s.library.Remove(args.Name); err != nil {
			return nil, err
		}
		return nil, s.screen.Forget(args.Name)
	case "anim.upload_begin":
		upload, err := s.library.Begin(args.Name, args.Size, args.SHA256)
		if err != nil {
			return nil, err
		}
		s.upload = upload
		return map[string]any{"upload": upload.ID, "chunk_size": library.ChunkSize}, nil
	case "anim.upload_chunk":
		if s.upload == nil || s.upload.ID != args.Upload {
			return nil, library.ErrNotFound
		}
		received, err := s.upload.Add(args.Offset, args.Data)
		if err != nil {
			return nil, err
		}
		return map[string]int64{"received": received}, nil
	case "anim.upload_end":
		if s.upload == nil || s.upload.ID != args.Upload {
			return nil, library.ErrNotFound
		}
		installed, err := s.upload.Finish()
		s.upload = nil
		if err != nil {
			return nil, err
		}
		return control.FromAnimation(installed), nil
	}
	return nil, errUnknown
}

// picture returns the settings when the four colour values are given and all are valid.
// Without fit the current one stays.
func (a arguments) picture(fit domain.Fit) (domain.Picture, bool) {
	if a.Brightness == nil || a.Contrast == nil || a.Gamma == nil || a.Saturation == nil {
		return domain.Picture{}, false
	}
	settings := domain.Picture{Brightness: *a.Brightness, Contrast: *a.Contrast, Gamma: *a.Gamma, Saturation: *a.Saturation, Fit: fit}
	if a.Fit != nil {
		settings.Fit = *a.Fit
	}
	return settings, settings.Valid()
}

func subscription(names *[]string) *topics {
	if names == nil {
		return &topics{screen: true, animations: true}
	}
	return &topics{screen: slices.Contains(*names, topicScreen), animations: slices.Contains(*names, topicAnimations)}
}

// failureOf maps an error to its code. Other errors are logged and sent as internal.
func failureOf(err error) *control.Error {
	if err == nil {
		return nil
	}
	for _, known := range []struct {
		err  error
		code string
	}{
		{errUnknown, control.CodeUnknownCommand},
		{errArguments, control.CodeInvalidArgs},
		{library.ErrUpload, control.CodeInvalidArgs},
		{library.ErrNotFound, control.CodeNotFound},
		{library.ErrExists, control.CodeAlreadyExists},
		{library.ErrTooLarge, control.CodeTooLarge},
		{library.ErrNoSpace, control.CodeNoSpace},
		{library.ErrBusy, control.CodeBusy},
		{animation.ErrInvalid, control.CodeBadAnimation},
		{screen.ErrUnavailable, control.CodeUnavailable},
	} {
		if errors.Is(err, known.err) {
			return &control.Error{Code: known.code, Message: known.err.Error()}
		}
	}
	log.Print(err)
	return &control.Error{Code: control.CodeInternal, Message: "the command failed"}
}
