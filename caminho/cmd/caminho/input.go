package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/ppp16bit/descompila/caminho/internal/language"
)

type inputResponse struct {
	text string
	err  error
}

type inputReadRequest struct {
	response chan inputResponse
}

// lineInput owns one reader goroutine for the whole execution. Cancellation
// releases callers even if the underlying reader cannot interrupt a blocking
// Read. Close stops an idle worker but never closes the borrowed reader.
type lineInput struct {
	reader   *bufio.Reader
	requests chan inputReadRequest
	stop     chan struct{}
	start    sync.Once
	close    sync.Once
}

func newLineInput(reader io.Reader) *lineInput {
	return &lineInput{
		reader:   bufio.NewReader(reader),
		requests: make(chan inputReadRequest),
		stop:     make(chan struct{}),
	}
}

func (input *lineInput) Read(ctx context.Context, _ language.InputRequest) (string, error) {
	input.start.Do(func() {
		go input.serve()
	})
	request := inputReadRequest{response: make(chan inputResponse, 1)}
	select {
	case input.requests <- request:
	case <-ctx.Done():
		return "", ctx.Err()
	case <-input.stop:
		return "", errors.New("o leitor de entrada foi encerrado")
	}

	select {
	case response := <-request.response:
		return response.text, response.err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-input.stop:
		return "", errors.New("o leitor de entrada foi encerrado")
	}
}

func (input *lineInput) Close() {
	input.close.Do(func() {
		close(input.stop)
	})
}

func (input *lineInput) serve() {
	for {
		select {
		case request := <-input.requests:
			text, err := readInputLine(input.reader)
			request.response <- inputResponse{text: text, err: err}
		case <-input.stop:
			return
		}
	}
}

func readInputLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && !(err == io.EOF && len(line) > 0) {
		if err == io.EOF {
			return "", fmt.Errorf("nenhuma entrada disponível: %w", err)
		}
		return "", fmt.Errorf("não foi possível ler a entrada: %w", err)
	}
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
	}
	return line, nil
}
