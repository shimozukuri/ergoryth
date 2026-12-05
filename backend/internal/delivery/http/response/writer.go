package response

import "net/http"

var (
	StatusCodeUninitialized = 0
)

type Writer struct {
	http.ResponseWriter
	statusCode int
}

func NewResponseWriter(w http.ResponseWriter) *Writer {
	return &Writer{
		ResponseWriter: w,
		statusCode:     StatusCodeUninitialized,
	}
}

func (rw *Writer) WriteHeader(statusCode int) {
	rw.ResponseWriter.WriteHeader(statusCode)
	rw.statusCode = statusCode
}

func (rw *Writer) GetStatusCode() int {
	if rw.statusCode == StatusCodeUninitialized {
		return http.StatusOK
	}

	return rw.statusCode
}
