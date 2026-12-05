package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

func listParameters(query url.Values) (int, int, *requestValidationError) {
	for key := range query {
		if key != "limit" && key != "offset" {
			return 0, 0, invalidQuery("Parâmetro de paginação desconhecido: " + key + ".")
		}
	}
	limit, err := integerParameter(query, "limit", defaultListLimit)
	if err != nil || limit < 1 || limit > maxListLimit {
		return 0, 0, invalidQuery("'limit' deve ser um inteiro entre 1 e 100.")
	}
	offset, err := integerParameter(query, "offset", 0)
	if err != nil || offset < 0 {
		return 0, 0, invalidQuery("'offset' deve ser um inteiro maior ou igual a zero.")
	}
	return limit, offset, nil
}

func integerParameter(query url.Values, name string, fallback int) (int, error) {
	values, exists := query[name]
	if !exists {
		return fallback, nil
	}
	if len(values) != 1 || values[0] == "" {
		return 0, errors.New("parâmetro inválido")
	}
	return strconv.Atoi(values[0])
}

func invalidQuery(message string) *requestValidationError {
	return &requestValidationError{status: http.StatusBadRequest, code: "invalid_pagination", message: message}
}
