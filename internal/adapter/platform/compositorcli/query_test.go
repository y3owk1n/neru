package compositorcli_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// The test binary doubles as the compositor CLI. TestMain re-enters it as a
// fake CLI when the mode variable is set, so missing, failing, hanging and
// garbage CLIs are real processes on every OS. Cases set the variable with
// t.Setenv.
const (
	fakeCLIModeEnv = "NERU_TEST_COMPOSITOR_CLI_MODE"

	// modeAnswers prints the JSON a well-behaved compositor CLI would.
	modeAnswers = "answers"
	// modeGarbage exits successfully having printed something that is not JSON.
	modeGarbage = "garbage"
	// modeFails exits non-zero, as a CLI whose compositor refused does.
	modeFails = "fails"
	// modeHangs prints nothing and never exits. Only the deadline ends the query.
	modeHangs = "hangs"
)

// fakeCLIExitCode is the status modeFails exits with. Any non-zero value works.
const fakeCLIExitCode = 3

// fakeCLIAnswer is the JSON modeAnswers prints, and answerPayload the shape it
// decodes into.
const fakeCLIAnswer = `{"width": 946, "height": 942}`

type answerPayload struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// fakeCLIGarbage is what modeGarbage prints. Real CLIs that won't answer
// often print a sentence with a window title. Finding this string in an error
// means the error repeated it.
const fakeCLIGarbage = "Refusing: the focused window is <MyPrivateDocument.txt>"

// fakeCLIHang outlasts any case's deadline, so the case measures the deadline.
const fakeCLIHang = 30 * time.Second

func TestMain(m *testing.M) {
	switch os.Getenv(fakeCLIModeEnv) {
	case "":
		os.Exit(m.Run())
	case modeAnswers:
		_, _ = os.Stdout.WriteString(fakeCLIAnswer)

		os.Exit(0)
	case modeGarbage:
		_, _ = os.Stdout.WriteString(fakeCLIGarbage + "\n")

		os.Exit(0)
	case modeFails:
		os.Exit(fakeCLIExitCode)
	case modeHangs:
		time.Sleep(fakeCLIHang)
		os.Exit(0)
	default:
		os.Exit(1)
	}
}

// fakeCLI puts this binary in the given mode for the length of the test and
// returns the name to query it under.
func fakeCLI(t *testing.T, mode string) string {
	t.Helper()
	t.Setenv(fakeCLIModeEnv, mode)

	return os.Args[0]
}

func TestQueryContext_Decodes(t *testing.T) {
	var answer answerPayload

	err := compositorcli.QueryContext(
		context.Background(), &answer, fakeCLI(t, modeAnswers), "-j", "activewindow",
	)
	if err != nil {
		t.Fatalf("QueryContext() error = %v, want nil", err)
	}

	if answer.Width != 946 || answer.Height != 942 {
		t.Errorf("decoded %+v, want the width and height the CLI printed", answer)
	}
}

// TestQueryContext_Failures is for #1493. Queries run under
// the mode handler's lock, so the deadline has to end the query itself.
func TestQueryContext_Failures(t *testing.T) {
	// Spawning dominates the deadline case and is slow on loaded runners. The
	// slack only checks that the deadline ended the query.
	const spawnSlack = 5 * time.Second

	cases := []struct {
		name         string
		mode         string
		cli          string
		timeout      time.Duration
		wantReason   string
		wantCode     derrors.Code
		wantNotFound bool
	}{
		{
			name:         "a CLI that is not installed",
			cli:          "neru-no-such-compositor-cli",
			wantReason:   "could not be run",
			wantCode:     derrors.CodeBridgeFailed,
			wantNotFound: true,
		},
		{
			name:       "a compositor that refused",
			mode:       modeFails,
			wantReason: "exited with an error",
			wantCode:   derrors.CodeBridgeFailed,
		},
		{
			// The one failure the tree already has a word for, so it reuses it.
			name:       "a CLI that never answered",
			mode:       modeHangs,
			timeout:    50 * time.Millisecond,
			wantReason: "did not answer",
			wantCode:   derrors.CodeTimeout,
		},
		{
			name:       "an answer that is not JSON",
			mode:       modeGarbage,
			wantReason: "could not be decoded",
			wantCode:   derrors.CodeBridgeFailed,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			cli := testCase.cli
			if cli == "" {
				cli = fakeCLI(t, testCase.mode)
			}

			ctx := context.Background()

			if testCase.timeout > 0 {
				timed, cancel := context.WithTimeout(ctx, testCase.timeout)
				defer cancel()

				ctx = timed
			}

			var answer answerPayload

			start := time.Now()
			err := compositorcli.QueryContext(ctx, &answer, cli, "-j", "activewindow")
			elapsed := time.Since(start)

			if err == nil {
				t.Fatal("QueryContext() reported success; a failed query must not " +
					"read as a compositor with nothing to report")
			}

			if testCase.timeout > 0 && elapsed > testCase.timeout+spawnSlack {
				t.Errorf("QueryContext() took %v to give up on a %v deadline; a wedged "+
					"compositor CLI must not outlive it", elapsed, testCase.timeout)
			}

			if testCase.wantNotFound &&
				!errors.Is(err, exec.ErrNotFound) && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("QueryContext() error = %v, want it to carry why the CLI "+
					"could not be run", err)
			}

			if !derrors.IsCode(err, testCase.wantCode) {
				t.Errorf("QueryContext() code = %q, want %q",
					derrors.GetCode(err), testCase.wantCode)
			}

			message := derrors.Message(err)
			if !strings.Contains(message, cli) {
				t.Errorf("message %q does not name the CLI %q that failed", message, cli)
			}

			if !strings.Contains(message, testCase.wantReason) {
				t.Errorf("message %q does not say %q, so it does not say what went wrong",
					message, testCase.wantReason)
			}
		})
	}
}

func TestQuery_NoDeadline(t *testing.T) {
	var answer answerPayload

	start := time.Now()
	err := compositorcli.Query(&answer, fakeCLI(t, modeHangs), "-j", "activewindow")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Query() reported success from a CLI that never answered")
	}

	if elapsed >= fakeCLIHang {
		t.Fatalf("Query() waited %v for a CLI that never answers; it must bound "+
			"itself at %v", elapsed, compositorcli.QueryTimeout)
	}
}

func TestQuery_FailureKeepsValue(t *testing.T) {
	answer := answerPayload{Width: 946, Height: 942}

	err := compositorcli.Query(&answer, "neru-no-such-compositor-cli")
	if err == nil {
		t.Fatal("Query() reported success from a CLI that does not exist")
	}

	if answer.Width != 946 || answer.Height != 942 {
		t.Errorf("a failed query overwrote the caller's value with %+v", answer)
	}
}

// TestQueryContext_NoQuotedOutput follows the logging rule in
// AGENTS.md (Conventions).
func TestQueryContext_NoQuotedOutput(t *testing.T) {
	var answer answerPayload

	err := compositorcli.QueryContext(
		context.Background(), &answer, fakeCLI(t, modeGarbage), "-j", "activewindow",
	)
	if err == nil {
		t.Fatal("QueryContext() reported success from a CLI that printed no JSON")
	}

	if strings.Contains(err.Error(), "MyPrivateDocument") {
		t.Errorf("error %q repeats what the CLI printed; the reason must be "+
			"classified, not quoted", err.Error())
	}
}
