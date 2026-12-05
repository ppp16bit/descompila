package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os/exec"
	"time"

	caminho "github.com/ppp16bit/descompila/caminho"
)

const (
	maxJobBytes    = 6*(MaxSourceBytes+MaxTotalInputBytes) + 4096
	maxResultBytes = 2 << 20
)

type job struct {
	Source string
	Inputs []string
	Trace  traceMode `json:"trace,omitempty"`
}

type jobResult struct {
	Output          string
	Events          []json.RawMessage
	TraceTruncated  bool `json:",omitempty"`
	Decisions       []DecisionObservation
	Language        caminho.ExecutionResult
	Error           ErrorCode
	InputsConsumed  int
	InputsRemaining int
}

// NewWorker runs each job in a child process. The HTTP server is reached
// only over the socket mounted by the API in production.
func NewWorker(executable string, budget *Budget) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /execute", workerJob(executable, "-run-job", budget))
	mux.HandleFunc("POST /check", workerJob(executable, "-check-job", NewBudget(1)))
	return mux
}

func workerJob(executable, mode string, budget *Budget) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJobBytes))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		release := budget.TryAcquire()
		if release == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer release()
		ctx, cancel := context.WithTimeout(r.Context(), RunTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, mode)
		cmd.Env = []string{"GOMEMLIMIT=96MiB", "GOTRACEBACK=none"}
		cmd.WaitDelay = 250 * time.Millisecond
		out := &jobOutput{}
		cmd.Stdin, cmd.Stdout = bytes.NewReader(data), out
		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				w.WriteHeader(http.StatusRequestTimeout)
			} else {
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out.buffer.Bytes())
	}
}

type jobOutput struct{ buffer bytes.Buffer }

func (w *jobOutput) Write(data []byte) (int, error) {
	if len(data) > maxResultBytes-w.buffer.Len() {
		return 0, errors.New("worker response exceeds its limit")
	}
	return w.buffer.Write(data)
}

func readJob(input io.Reader) (job, error) {
	data, err := io.ReadAll(io.LimitReader(input, maxJobBytes+1))
	if err != nil || len(data) > maxJobBytes {
		return job{}, errors.New("invalid worker request size")
	}
	var request job
	if err := json.Unmarshal(data, &request); err != nil || len(request.Source) > MaxSourceBytes || ValidateInputs(request.Inputs) != nil {
		return job{}, errors.New("invalid worker request")
	}
	switch request.Trace {
	case traceDefault, traceDisabled, traceDecisions:
	default:
		return job{}, errors.New("invalid worker trace mode")
	}
	return request, nil
}

// RunCheckJob returns only static diagnostics for one bounded request.
func RunCheckJob(input io.Reader, output io.Writer, checker SourceChecker) error {
	request, err := readJob(input)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), RunTimeout)
	defer cancel()
	result, err := checker.Check(ctx, request.Source)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(result)
}

// RunJob reads exactly one bounded job from the parent and emits its result.
func RunJob(input io.Reader, output io.Writer, runner Runner) error {
	request, err := readJob(input)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), RunTimeout)
	defer cancel()
	result := runner.Execute(context.WithValue(ctx, traceModeKey{}, request.Trace), request.Source, request.Inputs)
	response := jobResult{
		Output: result.Output, Language: result.Language, Error: ClassifyError(result.Language),
		InputsConsumed: result.InputsConsumed, InputsRemaining: result.InputsRemaining,
		Events: make([]json.RawMessage, 0, len(result.Events)), Decisions: result.Decisions, TraceTruncated: result.TraceTruncated,
	}
	response.Language.Err = nil
	for _, event := range result.Events {
		encoded, err := json.Marshal(event)
		if err != nil {
			return err
		}
		response.Events = append(response.Events, encoded)
	}
	return json.NewEncoder(output).Encode(response)
}

type RemoteRunner struct{ client *http.Client }

func NewRemoteRunner(socketPath string) *RemoteRunner {
	return &RemoteRunner{client: &http.Client{
		Timeout: RunTimeout + time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
			IdleConnTimeout: 30 * time.Second,
		},
	}}
}

func (r *RemoteRunner) Healthy(ctx context.Context) bool {
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://worker/healthz", nil)
	response, err := r.client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusNoContent
}

func (r *RemoteRunner) Check(ctx context.Context, source string) (caminho.SourceDiagnostics, error) {
	var result caminho.SourceDiagnostics
	data, err := json.Marshal(job{Source: source})
	if err != nil || len(data) > maxJobBytes {
		return result, errExecution
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://worker/check", bytes.NewReader(data))
	if err != nil {
		return result, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := r.client.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, errUnavailable
	}
	data, err = io.ReadAll(io.LimitReader(response.Body, maxResultBytes+1))
	if err != nil || len(data) > maxResultBytes || json.Unmarshal(data, &result) != nil {
		return caminho.SourceDiagnostics{}, errExecution
	}
	return result, nil
}

func (r *RemoteRunner) Execute(ctx context.Context, source string, inputs []string) Result {
	data, err := json.Marshal(job{Source: source, Inputs: inputs, Trace: traceModeFromContext(ctx)})
	if err != nil || len(data) > maxJobBytes {
		return failedResult(errExecution, inputs)
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://worker/execute", bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	response, err := r.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return failedResult(ctx.Err(), inputs)
		}
		return failedResult(errUnavailable, inputs)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusRequestTimeout:
		return failedResult(context.DeadlineExceeded, inputs)
	case http.StatusServiceUnavailable:
		return failedResult(errUnavailable, inputs)
	case http.StatusOK:
	default:
		return failedResult(errExecution, inputs)
	}
	data, err = io.ReadAll(io.LimitReader(response.Body, maxResultBytes+1))
	if ctx.Err() != nil {
		return failedResult(ctx.Err(), inputs)
	}
	var outcome jobResult
	if err != nil || len(data) > maxResultBytes || json.Unmarshal(data, &outcome) != nil {
		return failedResult(errExecution, inputs)
	}
	outcome.Language.Err = errorFromWorker(outcome.Error)
	events := make([]any, 0, len(outcome.Events))
	for _, event := range outcome.Events {
		events = append(events, event)
	}
	return Result{Output: outcome.Output, Language: outcome.Language, Events: events, Decisions: outcome.Decisions, TraceTruncated: outcome.TraceTruncated,
		InputsConsumed: outcome.InputsConsumed, InputsRemaining: outcome.InputsRemaining}
}

func errorFromWorker(code ErrorCode) error {
	switch code {
	case "":
		return nil
	case ErrorOutputLimit:
		return errOutputLimit
	case ErrorEventLimit:
		return errEventLimit
	case ErrorTextLimit:
		return caminho.ErrTextLimit
	case ErrorStepLimit:
		return caminho.ErrStepLimit
	case ErrorCancelled:
		return context.Canceled
	case ErrorInputExhausted:
		return errInputExhausted
	default:
		return errExecution
	}
}
